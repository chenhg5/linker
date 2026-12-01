package daemon

import (
	"strings"
	"testing"

	"github.com/chenhg5/linker/internal/api"
	"github.com/chenhg5/linker/internal/core"
)

func TestFallbackSwitchEvents(t *testing.T) {
	s := &Service{}
	g := func(sel string, down map[string]string) []core.GroupState {
		return []core.GroupState{{Name: "Backup", Type: "fallback", Members: []string{"HK", "JP", "US"}, Selected: sel, Unhealthy: down},
			{Name: "Proxy", Type: "select", Members: []string{"HK"}, Selected: "HK"}}
	}
	s.noteFallback(g("HK", nil))                                                                // first look: nothing to log
	s.noteFallback(g("HK", nil))                                                                // no change
	s.noteFallback(g("JP", map[string]string{"HK": "3 connection failures in a row: refused"})) // down
	s.noteFallback(g("HK", nil))                                                                // back
	s.noteFallback(nil)                                                                         // core stopped: forget
	s.noteFallback(g("JP", nil))                                                                // first look again
	var texts []string
	for _, e := range s.Events(0).Events {
		texts = append(texts, e.Kind+" "+e.Text)
	}
	want := "select Backup: HK → JP (fallback: HK is unavailable: 3 connection failures in a row: refused)\nselect Backup: JP → HK (fallback: HK is back)"
	if strings.Join(texts, "\n") != want {
		t.Fatalf("events:\n%s", strings.Join(texts, "\n"))
	}
	// Leaving a member that is down is a failover (it can be notified);
	// going back is not.
	evs := s.Events(0).Events
	if c, a := evs[0].Code, evs[0].Args; c != api.EvGroupFailover || a["group"] != "Backup" || a["from"] != "HK" || a["to"] != "JP" {
		t.Fatalf("failover event: code %q args %v", c, a)
	}
	if evs[1].Code != "" {
		t.Fatalf("switch back has code %q", evs[1].Code)
	}
}

func TestFallbackFailoverNotifies(t *testing.T) {
	s := &Service{}
	if _, err := s.SetNotifications(api.NotificationSettings{Settings: map[string]bool{api.NoteFailover: true}}); err != nil {
		t.Fatal(err)
	}
	s.noteFallback([]core.GroupState{{Name: "Backup", Type: "fallback", Members: []string{"HK", "JP"}, Selected: "HK"}})
	s.noteFallback([]core.GroupState{{Name: "Backup", Type: "fallback", Members: []string{"HK", "JP"}, Selected: "JP", Unhealthy: map[string]string{"HK": "health check failed: timeout"}}})
	n := s.Notifications(0)
	if len(n.Recent) != 1 || n.Recent[0].Code != api.EvGroupFailover || n.Recent[0].Args["from"] != "HK" {
		t.Fatalf("notifications: %+v", n.Recent)
	}
}
