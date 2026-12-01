package daemon

import (
	"strings"
	"testing"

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
}
