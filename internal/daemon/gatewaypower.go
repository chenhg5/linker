package daemon

import (
	"context"
	"errors"
	"github.com/chenhg5/linker/internal/api"
	"github.com/chenhg5/linker/internal/core"
	"github.com/chenhg5/linker/internal/power"
	"runtime"
	"time"
)

type gatewayPowerRun struct {
	idle                power.Lease
	lid                 core.GatewayLidLease
	idleState, lidState api.GatewayPowerHold
	acquireIdle         func() (power.Lease, error) // isolated tests never change host power settings
}

func (s *Service) gatewayPowerStatusLocked() (api.GatewayPowerHold, api.GatewayPowerHold) {
	a, b := s.gatewayPower.idleState, s.gatewayPower.lidState
	a.Supported = !s.mobile() && lanGatewaySupported()
	b.Supported = !s.mobile() && runtime.GOOS == "darwin"
	a.Enabled, b.Enabled = s.st.GatewayKeepAwake, s.st.GatewayKeepLidAwake
	for _, st := range []*api.GatewayPowerHold{&a, &b} {
		if !st.Enabled && st.Reason != "restore_failed" {
			st.Held = false
			st.Reason = "off"
		} else if !st.Supported {
			st.Held = false
			st.Reason = "unsupported"
		} else if st.Reason == "" && !st.Held {
			st.Reason = "gateway_inactive"
		}
	}
	return a, b
}

func ended(l power.Lease) bool {
	if l == nil {
		return false
	}
	select {
	case <-l.Done():
		return true
	default:
		return false
	}
}

// All lifecycle transitions and the watcher hold s.mu. No Wails callback
// is involved. Unexpected core/helper exit releases within one watcher tick;
// OS handles/-w and the Helper's live connection also cover process death.
func (s *Service) syncGatewayPowerLocked() {
	// Release explicit off choices before even checking a possibly stalled
	// core. Off-by-default also needs no periodic Helper RPC.
	if !s.st.GatewayKeepAwake {
		s.releaseGatewayIdleLocked()
	}
	if !s.st.GatewayKeepLidAwake {
		s.releaseGatewayLidLocked()
	}
	if !s.st.GatewayKeepAwake && !s.st.GatewayKeepLidAwake {
		return
	}
	g := s.lanGatewayStatus()
	if g == nil || !g.Active {
		s.releaseGatewayPowerLocked()
		return
	}
	p := &s.gatewayPower
	if !s.st.GatewayKeepAwake || ended(p.idle) {
		s.releaseGatewayIdleLocked()
	}
	if !s.st.GatewayKeepLidAwake || ended(p.lid) {
		s.releaseGatewayLidLocked()
	}
	if s.st.GatewayKeepAwake && p.idle == nil {
		acquire := p.acquireIdle
		if acquire == nil {
			acquire = power.AcquireIdle
		}
		l, err := acquire()
		p.idleState = api.GatewayPowerHold{Held: err == nil}
		if err != nil {
			p.idleState.Reason = "failed"
			p.idleState.Detail = shortError(err)
			if errors.Is(err, power.ErrUnsupported) {
				p.idleState.Reason = "unsupported"
			}
		} else {
			p.idle = l
		}
	}
	if s.st.GatewayKeepLidAwake && runtime.GOOS == "darwin" && p.lid == nil {
		p.lidState = api.GatewayPowerHold{Reason: "helper_outdated"}
		if k, ok := s.core.(core.GatewayLidKeeper); ok {
			l, err := k.KeepGatewayLid(context.Background())
			if err != nil {
				p.lidState.Detail = shortError(err)
				if !errors.Is(err, core.ErrHelperTooOld) {
					p.lidState.Reason = "failed"
				}
			} else {
				p.lid = l
				v := l.State()
				p.lidState = api.GatewayPowerHold{Held: v.Held, Reason: v.Reason, Detail: v.Detail}
			}
		}
	}
}

func (s *Service) releaseGatewayIdleLocked() {
	p := &s.gatewayPower
	if p.idle != nil {
		if err := p.idle.Close(); err != nil {
			s.event("gateway", "idle sleep release: %v", err)
		}
	}
	p.idle = nil
	p.idleState = api.GatewayPowerHold{}
}
func (s *Service) releaseGatewayLidLocked() {
	p := &s.gatewayPower
	if p.lid != nil {
		if err := p.lid.Close(); err != nil {
			p.lidState.Reason = "restore_failed"
			p.lidState.Detail = shortError(err)
			return
		}
	}
	p.lid = nil
	p.lidState = api.GatewayPowerHold{}
}
func (s *Service) releaseGatewayPowerLocked() {
	s.releaseGatewayIdleLocked()
	s.releaseGatewayLidLocked()
}

func (s *Service) WatchGatewayPower(ctx context.Context) {
	if s.mobile() {
		return
	}
	t := time.NewTicker(time.Second)
	defer t.Stop()
	defer func() { s.mu.Lock(); s.releaseGatewayPowerLocked(); s.mu.Unlock() }()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			s.mu.Lock()
			s.syncGatewayPowerLocked()
			s.mu.Unlock()
		}
	}
}

func (s *Service) SetGatewayPower(q api.GatewayPowerSet) (api.Change, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.mobile() || !lanGatewaySupported() {
		return api.Change{}, errorf(api.CodeUnsupported, "", "gateway sleep settings are only available on computers")
	}
	if q.KeepAwake == nil && q.KeepLidAwake == nil {
		return api.Change{}, errorf(api.CodeBadRequest, "", "set keep_awake or keep_lid_awake")
	}
	if q.KeepLidAwake != nil && *q.KeepLidAwake && runtime.GOOS != "darwin" {
		return api.Change{}, errorf(api.CodeUnsupported, "", "closed-lid sleep control is macOS only")
	}
	a, b := s.st.GatewayKeepAwake, s.st.GatewayKeepLidAwake
	if q.KeepAwake != nil {
		a = *q.KeepAwake
	}
	if q.KeepLidAwake != nil {
		b = *q.KeepLidAwake
	}
	ch := api.Change{DryRun: q.DryRun, Revision: s.rev, Changed: a != s.st.GatewayKeepAwake || b != s.st.GatewayKeepLidAwake, Summary: "gateway sleep preferences updated", SummaryCode: api.SumGatewayPower}
	if b {
		ch.Warnings = append(ch.Warnings, "Closed-lid operation is system-wide, increases heat and battery use. Never put a running Mac in a bag.")
	}
	if q.DryRun || !ch.Changed {
		return ch, nil
	}
	s.st.GatewayKeepAwake, s.st.GatewayKeepLidAwake = a, b
	s.saveState()
	s.syncGatewayPowerLocked()
	ch.Applied = true
	return ch, nil
}
