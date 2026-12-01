package daemon

import (
	"context"
	"fmt"
	"time"

	"github.com/chenhg5/linker/internal/api"
	"github.com/chenhg5/linker/internal/core"
)

// WatchFallback logs when a fallback group moves to another member: the
// switch happens inside the core (which may run in the Linker Helper), so
// the daemon looks every few seconds.
func (s *Service) WatchFallback(ctx context.Context) {
	tick := time.NewTicker(5 * time.Second)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			s.checkFallback()
		}
	}
}

func (s *Service) checkFallback() {
	s.mu.Lock()
	var groups []core.GroupState
	if s.core.Running() {
		groups, _ = s.core.Groups()
	}
	s.mu.Unlock()
	s.noteFallback(groups)
}

// noteFallback compares the fallback groups' current members with the
// last look and logs each switch with its reason.
func (s *Service) noteFallback(groups []core.GroupState) {
	s.fallbackMu.Lock()
	defer s.fallbackMu.Unlock()
	now := map[string]string{}
	for _, g := range groups {
		if g.Type != "fallback" || g.Selected == "" {
			continue
		}
		now[g.Name] = g.Selected
		prev := s.fallbackNow[g.Name]
		if prev == "" || prev == g.Selected {
			continue
		}
		if why := g.Unhealthy[prev]; why != "" {
			// A failover like an automatic group's (see WatchAlerts): coded,
			// so it can become a notification.
			text := fmt.Sprintf("%s: %s → %s (fallback: %s is unavailable: %s)", g.Name, prev, g.Selected, prev, why)
			s.eventCode("select", note(api.EvGroupFailover, text, "group", g.Name, "from", prev, "to", g.Selected))
			continue
		}
		if indexOf(g.Members, g.Selected) < indexOf(g.Members, prev) {
			s.event("select", "%s: %s → %s (fallback: %s is back)", g.Name, prev, g.Selected, g.Selected)
			continue
		}
		s.event("select", "%s: %s → %s (fallback)", g.Name, prev, g.Selected)
	}
	s.fallbackNow = now
}

func indexOf(list []string, s string) int {
	for i, v := range list {
		if v == s {
			return i
		}
	}
	return len(list)
}
