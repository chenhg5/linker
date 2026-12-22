package daemon

import (
	"context"
	"errors"
	"github.com/chenhg5/linker/internal/api"
	"github.com/chenhg5/linker/internal/core"
	"github.com/chenhg5/linker/internal/power"
	"testing"
)

type testPowerLease struct {
	done   chan struct{}
	closed bool
}

func (l *testPowerLease) Done() <-chan struct{} { return l.done }
func (l *testPowerLease) Close() error {
	if !l.closed {
		close(l.done)
		l.closed = true
	}
	return nil
}

type powerFWCore struct{ *fwCore }

func (c *powerFWCore) UseRemote(bool) error             { return nil }
func (c *powerFWCore) Remoted() bool                    { return true }
func (c *powerFWCore) HelperReady(context.Context) bool { return true }

func TestGatewayPowerFollowsActualGateway(t *testing.T) {
	on := false
	c := &fwCore{fakeCore: fakeCore{on: &on}, fw: core.ForwardingOn}
	s := gatewayService(t, &powerFWCore{c})
	var leases []*testPowerLease
	s.gatewayPower.acquireIdle = func() (power.Lease, error) {
		l := &testPowerLease{done: make(chan struct{})}
		leases = append(leases, l)
		return l, nil
	}
	yes := true
	ch, err := s.SetGatewayPower(api.GatewayPowerSet{KeepAwake: &yes, DryRun: true})
	if err != nil || !ch.Changed || s.st.GatewayKeepAwake || len(leases) != 0 {
		t.Fatalf("dry run: %+v %v", ch, err)
	}
	if _, err = s.SetGatewayPower(api.GatewayPowerSet{KeepAwake: &yes}); err != nil {
		t.Fatal(err)
	}
	if g := gatewayStatus(s); g.KeepAwake.Held || len(leases) != 0 {
		t.Fatal("held without active gateway")
	}
	s.prof.TUN, s.st.LANGateway = true, true
	startBuilt(t, s)
	if g := gatewayStatus(s); !g.Active || !g.KeepAwake.Held || len(leases) != 1 {
		t.Fatalf("active: %+v", g)
	}
	// A core lost outside the normal Stop path is also released.
	on = false
	s.mu.Lock()
	s.syncGatewayPowerLocked()
	s.mu.Unlock()
	if !leases[0].closed {
		t.Fatal("lost core retained power lease")
	}
	on = true
	s.mu.Lock()
	s.syncGatewayPowerLocked()
	s.mu.Unlock()
	if len(leases) != 2 {
		t.Fatal("recovered gateway not held")
	}
	if _, err = s.SetLANGateway(api.DesktopGatewaySet{Enabled: false}); err != nil {
		t.Fatal(err)
	}
	if !leases[1].closed {
		t.Fatal("gateway off retained hold")
	}
	if g := gatewayStatus(s); g.KeepAwake.Held || !g.KeepAwake.Enabled {
		t.Fatal("preference confused with live hold")
	}
}
func TestGatewayPowerFailureAndShutdown(t *testing.T) {
	on := true
	c := &fwCore{fakeCore: fakeCore{on: &on}, fw: core.ForwardingOn}
	s := gatewayService(t, &powerFWCore{c})
	s.prof.TUN, s.st.LANGateway = true, true
	s.lanGW.started = true
	s.lanGW.forwarding = core.ForwardingOn
	s.gatewayPower.acquireIdle = func() (power.Lease, error) { return nil, power.ErrUnsupported }
	yes := true
	if _, err := s.SetGatewayPower(api.GatewayPowerSet{KeepAwake: &yes}); err != nil {
		t.Fatal(err)
	}
	if g := gatewayStatus(s); g.KeepAwake.Reason != "unsupported" || !g.Active {
		t.Fatal("inhibitor failure broke gateway or hid reason")
	}
	l := &testPowerLease{done: make(chan struct{})}
	s.gatewayPower.acquireIdle = func() (power.Lease, error) { return l, nil }
	s.mu.Lock()
	s.syncGatewayPowerLocked()
	s.mu.Unlock()
	// Even the update handoff, which leaves the core running, releases power.
	s.st.HelperCore = true
	s.Shutdown()
	if !l.closed {
		t.Fatal("handoff shutdown retained hold")
	}
}

func TestGatewayPowerWatcherStops(t *testing.T) {
	on := false
	s := gatewayService(t, fakeCore{on: &on})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	s.WatchGatewayPower(ctx)
	if _, err := s.SetGatewayPower(api.GatewayPowerSet{}); err == nil {
		t.Fatal("empty settings accepted")
	}
}

type powerStopCore struct {
	fakeCore
	before func()
}

func (c *powerStopCore) Stop() error { c.before(); return c.fakeCore.Stop() }
func TestGatewayPowerReleasedBeforeCoreStop(t *testing.T) {
	on := true
	l := &testPowerLease{done: make(chan struct{})}
	c := &powerStopCore{fakeCore: fakeCore{on: &on}, before: func() {
		if !l.closed {
			t.Error("core stopped before power was released")
		}
	}}
	s := gatewayService(t, c)
	s.gatewayPower.idle = l
	if _, err := s.Stop(); err != nil {
		t.Fatal(err)
	}
}

type failedLidLease struct {
	testPowerLease
	err error
}

func (l *failedLidLease) State() power.LidState { return power.LidState{Held: true} }
func (l *failedLidLease) Close() error {
	if l.err != nil {
		return l.err
	}
	return l.testPowerLease.Close()
}
func TestGatewayPowerFailedReleaseIsVisibleAndRetried(t *testing.T) {
	on := false
	s := gatewayService(t, fakeCore{on: &on})
	l := &failedLidLease{testPowerLease: testPowerLease{done: make(chan struct{})}, err: errors.New("synthetic restore failure")}
	s.gatewayPower.lid = l
	s.gatewayPower.lidState.Held = true
	s.mu.Lock()
	s.syncGatewayPowerLocked()
	_, st := s.gatewayPowerStatusLocked()
	s.mu.Unlock()
	if st.Reason != "restore_failed" || !st.Held || st.Enabled {
		t.Fatalf("failure hidden: %+v", st)
	}
	l.err = nil
	s.mu.Lock()
	s.syncGatewayPowerLocked()
	s.mu.Unlock()
	if !l.closed || s.gatewayPower.lid != nil {
		t.Fatal("failed release was not retried")
	}
}
