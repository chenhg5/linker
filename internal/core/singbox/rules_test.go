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

// The names line up with the compiler's rules one for one also when it
// adds rules of its own: dns.hosts aliases (copies of the rules for the
// alias), the resolve an IP rule needs, and the DNS policy's direct rules.
func TestCheckRulesNamesCount(t *testing.T) {
	p, err := profile.Parse([]byte(`mode: rule
proxies:
  - {name: hk, type: socks, server: 10.0.0.1, port: 1080}
groups:
  - {name: Proxy, type: select, proxies: [hk]}
dns:
  hosts:
    alias.example: real.example
    fixed.example: 10.9.9.9
  policy:
    - {match: corp.example, server: direct}
rules:
  - DOMAIN-SUFFIX,real.example,Proxy
  - DOMAIN,corp.example,DIRECT
  - IP-CIDR,10.1.0.0/16,DIRECT
  - GEOIP,CN,DIRECT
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
		t.Fatalf("%d names for %d route rules:\n%q\n%v", len(names), len(res.RuleOrigin), names, res.RuleOrigin)
	}
	// Linker's own rules (resolve, sniff, ...) have no profile rule; every
	// profile rule but MATCH has at least one route rule.
	seen := map[int]bool{}
	own := 0
	for _, o := range res.RuleOrigin {
		if o < 0 {
			own++
			continue
		}
		seen[o] = true
	}
	if own == 0 || len(seen) != 4 {
		t.Fatalf("origins %v", res.RuleOrigin)
	}
}
