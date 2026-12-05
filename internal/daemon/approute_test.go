package daemon

import (
	"testing"

	"github.com/chenhg5/linker/internal/profile"
)

// The automatic groups earlier Linkers made become smart groups in place;
// groups of other shapes, the user's own, stay as they are.
func TestMigrateAutoGroups(t *testing.T) {
	p := &profile.Profile{Groups: []profile.Group{
		{Name: "Proxy", Type: profile.GroupSelect, Proxies: []string{"a"}},
		{Name: "Auto", Type: profile.GroupURLTest, IncludeAll: true, Tolerance: 50},
		{Name: "Auto JP", Type: profile.GroupSelect, Pick: profile.PickSpeed, Country: "JP"},
		{Name: "Mine", Type: profile.GroupSelect, Pick: profile.PickSpeed, Proxies: []string{"a", "b"}},
		{Name: "My test", Type: profile.GroupURLTest, Proxies: []string{"a", "b"}},
		{Name: "Filtered", Type: profile.GroupURLTest, IncludeAll: true, Use: []string{"sub"}, Filter: "HK"},
		{Name: "Smart", Type: profile.GroupSmart, IncludeAll: true},
	}}
	if !migrateAutoGroups(p) {
		t.Fatal("nothing migrated")
	}
	want := map[string]string{"Proxy": "select", "Auto": "smart", "Auto JP": "smart", "Mine": "select", "My test": "url-test", "Filtered": "url-test", "Smart": "smart"}
	for _, g := range p.Groups {
		if g.Type != want[g.Name] {
			t.Errorf("%s: %s, want %s", g.Name, g.Type, want[g.Name])
		}
		if g.Type == profile.GroupSmart && (g.Pick != "" || g.Tolerance != 0) {
			t.Errorf("%s keeps old settings: %+v", g.Name, g)
		}
	}
	if p.Groups[2].Country != "JP" || !p.Groups[1].IncludeAll {
		t.Fatalf("membership lost: %+v", p.Groups)
	}
	if migrateAutoGroups(p) {
		t.Fatal("migrated twice")
	}
	// The migrated groups still count as automatic, so app routes read
	// "auto" and the country.
	isNode := func(string) bool { return false }
	if r := routeOf(p, "Auto", isNode); r != "auto" {
		t.Fatalf("route %q", r)
	}
	if r := routeOf(p, "Auto JP", isNode); r != "JP" {
		t.Fatalf("route %q", r)
	}
	if name, added := ensureAutoGroup(p, "JP"); name != "Auto JP" || added != "" {
		t.Fatalf("ensure JP: %q %q", name, added)
	}
}
