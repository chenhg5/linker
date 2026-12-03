package singbox

import (
	"strings"
	"testing"

	"github.com/chenhg5/linker/internal/compile"
	"github.com/chenhg5/linker/internal/profile"
)

// CheckRules names each route rule as connections report it, and the
// compiler says which profile rule each route rule routes for.
func TestCheckRulesNames(t *testing.T) {
	p, err := profile.Parse([]byte(`mode: rule
proxies:
  - {name: hk, type: socks, server: 10.0.0.1, port: 1080}
groups:
  - {name: Proxy, type: select, proxies: [hk]}
rules:
  - DOMAIN-SUFFIX,a.example,DIRECT
  - PROCESS-NAME,Zoom,Proxy
  - IP-CIDR,10.1.0.0/16,DIRECT
  - DOMAIN,b.example,REJECT
  - MATCH,Proxy
`))
	if err != nil {
		t.Fatal(err)
	}
	r, err := p.Resolve(nil)
	if err != nil {
		t.Fatal(err)
	}
	res, err := compile.SingBox(r, compile.Options{})
	if err != nil {
		t.Fatal(err)
	}
	names, err := New().CheckRules(res.JSON())
	if err != nil {
		t.Fatal(err)
	}
	if len(names) != len(res.RuleOrigin) {
		t.Fatalf("%d names for %d route rules", len(names), len(res.RuleOrigin))
	}
	want := map[int]string{0: "domain_suffix=a.example", 1: "process_name=Zoom", 2: "ip_cidr=10.1.0.0/16", 3: "domain=b.example"}
	seen := map[int]bool{}
	for k, o := range res.RuleOrigin {
		if o < 0 {
			continue
		}
		seen[o] = true
		if !strings.Contains(names[k], want[o]) || strings.Contains(names[k], "=>") {
			t.Errorf("route rule %d (profile rule %d): %q, want %q", k, o, names[k], want[o])
		}
	}
	if len(seen) != len(want) {
		t.Fatalf("origins %v", res.RuleOrigin)
	}
}
