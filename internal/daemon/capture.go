package daemon

import (
	"context"
	"log"
	"net"
	"strconv"
	"time"

	"github.com/chenhg5/linker/internal/api"
	"github.com/chenhg5/linker/internal/sysproxy"
)

// captureLocked is Status.Capture: what sends this computer's traffic to
// a running Linker. Callers hold s.mu; sp is the OS proxy as read (nil
// where there is none).
func (s *Service) captureLocked(running bool, sp *sysproxy.Status) string {
	if !running || s.mobile() || s.server {
		return ""
	}
	if s.prof.TUN {
		return api.CaptureTUN
	}
	if sp != nil && sp.Enabled {
		if host, port, err := s.listenHostPort(); err == nil && sameProxyServer(sp.Server, host, port) {
			return api.CaptureSystemProxy
		}
	}
	return api.CaptureNone
}

// Re-applying a system proxy that something else keeps changing would be a
// tug of war: at most this many times per window, then Linker leaves it and
// Home says nothing sends it traffic. The guard, which the person asked
// for, has a shorter window.
const (
	proxyReapplyMax    = 3
	proxyReapplyWindow = time.Hour
	proxyGuardWindow   = 10 * time.Minute
)

// The guard looks every proxyGuardEvery whether the setting may have
// changed; without it, and whatever that says, the proxy is checked every
// proxyCheckEvery.
const (
	proxyGuardEvery = 3 * time.Second
	proxyCheckEvery = 15 * time.Second
)

// WatchSystemProxy checks that the system proxy Linker turned on is still
// on (checkSystemProxy).
func (s *Service) WatchSystemProxy(ctx context.Context) {
	if s.mobile() || s.server {
		return
	}
	tick := time.NewTicker(proxyGuardEvery)
	defer tick.Stop()
	checked := time.Now()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-tick.C:
			if now.Sub(checked) < proxyCheckEvery-proxyGuardEvery/2 && !s.proxyMayHaveChanged() {
				continue
			}
			checked = now
			s.checkSystemProxy(time.Now())
		}
	}
}

// proxyMayHaveChanged: the guard is on and something wrote the system's
// proxy settings since it last looked.
func (s *Service) proxyMayHaveChanged() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.st.SystemProxyGuard || !s.st.SystemProxy {
		return false
	}
	o, ok := s.sys.(interface{ Stamp() string })
	if !ok {
		return true
	}
	stamp := o.Stamp()
	changed := stamp == "" || stamp != s.proxyStamp
	s.proxyStamp = stamp
	return changed
}

// checkSystemProxy: Linker turned the system proxy on and the core runs,
// but the OS no longer points at it. Turned off (by a settings page, a
// network change, another tool): turn it back on, a few times at most.
// Pointing at another program's proxy: that program took over; Linker
// leaves it and stops counting the proxy as its own, unless the guard is on
// (settings system_proxy_guard), which puts Linker's back.
func (s *Service) checkSystemProxy(now time.Time) {
	running := s.core.Running()
	s.mu.Lock()
	defer s.mu.Unlock()
	if !running || !s.st.SystemProxy {
		return
	}
	host, port, err := s.listenHostPort()
	if err != nil {
		return
	}
	guard, window := s.st.SystemProxyGuard, proxyReapplyWindow
	read := s.sys.Get
	if guard {
		window = proxyGuardWindow
		if h, ok := s.sys.(interface {
			Held(string) (sysproxy.Status, error)
		}); ok {
			read = func() (sysproxy.Status, error) { return h.Held(net.JoinHostPort(host, strconv.Itoa(port))) }
		}
	}
	sp, err := read()
	if err != nil || (sp.Enabled && sameProxyServer(sp.Server, host, port)) {
		return
	}
	s.forgetSystemProxy()
	if sp.Enabled && !guard {
		s.st.SystemProxy = false
		s.saveState()
		s.event("network", "the system proxy now points at %s, another program's proxy: Linker leaves it", sp.Server)
		return
	}
	kept := s.proxyReapplied[:0]
	for _, t := range s.proxyReapplied {
		if now.Sub(t) < window {
			kept = append(kept, t)
		}
	}
	s.proxyReapplied = kept
	if len(kept) >= proxyReapplyMax {
		s.st.SystemProxy = false
		s.saveState()
		if guard {
			s.eventCode("network", sum(api.EvProxyContested, "another program keeps changing the system proxy: Linker stopped putting it back; turn the system proxy on again when you want it"))
			return
		}
		s.event("network", "the system proxy keeps being turned off outside Linker: left off; turn it on again on Home")
		return
	}
	if guard {
		// A try that fails counts too: it would fail again in 3 seconds.
		s.proxyReapplied = append(s.proxyReapplied, now)
	}
	if err := s.enableSystemProxy(); err != nil {
		log.Printf("linkerd: the system proxy was changed outside Linker and could not be set again: %v", err)
		return
	}
	s.saveState()
	if guard {
		was := "off"
		if sp.Enabled {
			was = "pointing at " + sp.Server
		}
		log.Printf("linkerd: the system proxy was %s: set back to %s:%d", was, host, port)
		s.eventCode("network", sum(api.EvProxyRestored, "another program changed the system proxy: Linker put it back"))
		return
	}
	s.proxyReapplied = append(s.proxyReapplied, now)
	s.event("network", "the system proxy was turned off outside Linker: turned it back on (%s:%d)", host, port)
}
