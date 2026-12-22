package daemon

import (
	"testing"

	"github.com/chenhg5/linker/internal/core"
	"github.com/chenhg5/linker/internal/profile"
)

func TestChinaDirect(t *testing.T) {
	for rules, want := range map[string]bool{
		"GEOSITE,cn,DIRECT":                       true,
		"GEOIP,CN,DIRECT":                         true,
		"AND,((GEOSITE,cn),(NETWORK,tcp)),DIRECT": true,
		"GEOSITE,cn,Proxy":                        false,
		"GEOSITE,google,DIRECT":                   false,
	} {
		p := &profile.Profile{Rules: []string{rules, "MATCH,Proxy"}}
		if got := chinaDirect(p); got != want {
			t.Errorf("%s: %v, want %v", rules, got, want)
		}
	}
}

func TestFindBySource(t *testing.T) {
	conns := []core.Connection{
		{ID: "lan", SourceIP: "192.168.1.9", SourcePort: "5000"},
		{ID: "old", SourceIP: "127.0.0.1", SourcePort: "5000"},
		{ID: "new", SourceIP: "127.0.0.1", SourcePort: "5000"},
		{ID: "other", SourceIP: "::1", SourcePort: "6000"},
	}
	if c := findBySource(conns, 5000); c == nil || c.ID != "new" {
		t.Fatalf("5000: %+v", c)
	}
	if c := findBySource(conns, 6000); c == nil || c.ID != "other" {
		t.Fatalf("6000: %+v", c)
	}
	if c := findBySource(conns, 7000); c != nil {
		t.Fatalf("7000: %+v", c)
	}
}

func TestRuleLinesFinal(t *testing.T) {
	rules := []profile.Rule{
		{Type: profile.RuleGeoSite, Value: "cn", Policy: "DIRECT", Line: "GEOSITE,cn,DIRECT"},
		{Type: profile.RuleMatch, Policy: "Proxy", Line: "MATCH,Proxy"},
	}
	m := ruleLines([]string{"sniff", "rule_set=geosite-cn"}, []int{-1, 0}, rules, true)
	if m["rule_set=geosite-cn"] != "GEOSITE,cn,DIRECT" || m["final"] != "MATCH,Proxy" || m["sniff"] != "" {
		t.Fatalf("rule mode: %v", m)
	}
	if m := ruleLines(nil, nil, rules, false); m["final"] != "" {
		t.Fatalf("global mode: %v", m)
	}
}
