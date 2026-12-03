package daemon

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/chenhg5/linker/internal/api"
)

// Override rules are the person's own: temporary rules (and modules) go
// before them, device rules first of all.
func TestOverrideRulesAfterLayers(t *testing.T) {
	s, _, _ := newTempService(t)
	s.mu.Lock()
	cp := s.prof.Clone()
	s.mu.Unlock()
	y, _ := cp.Marshal()
	y = append(y, []byte(`overrides:
  - {name: Mine, scope: all, rules: {prepend: ["DOMAIN-SUFFIX,mine.example,DIRECT"], append: ["DOMAIN-SUFFIX,last.example,DIRECT"]}}
`)...)
	p := s.GetProfile(true)
	if _, err := s.PutProfile(api.Profile{YAML: string(y), Revision: p.Revision}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.RouteSite(api.SiteRouteRequest{Domain: "chatgpt.com", Via: "node:us", Temporary: api.Temporary{For: "2h"}}); err != nil {
		t.Fatal(err)
	}
	r := builtRules(t, s)
	at := func(sub string) int {
		for i, l := range r {
			if strings.Contains(l, sub) {
				return i
			}
		}
		t.Fatalf("no rule with %q in %q", sub, r)
		return -1
	}
	if !(at("SRC-IP-CIDR") < at("chatgpt.com") && at("chatgpt.com") < at("mine.example") && at("mine.example") < at("last.example") && at("last.example") == len(r)-2) {
		t.Fatalf("rule order %q", r)
	}
	// The saved profile keeps the override as written.
	if strings.Count(s.GetProfile(true).YAML, "mine.example") != 1 {
		t.Fatalf("profile:\n%s", s.GetProfile(true).YAML)
	}
}

// A node an override adds carries secrets like any node: hidden in the
// profile shown without secrets, kept when that is saved back.
func TestOverrideAddedNodeSecrets(t *testing.T) {
	const pw, uuid = "OverridePw-5t1", "7c1e2d3f-4a5b-4c6d-8e7f-9a0b1c2d3e4f"
	home := t.TempDir()
	prof := `proxies: []
subscriptions:
  - {name: air, url: "https://sub.example.com/s?token=Tok-` + pw + `"}
groups:
  - {name: Proxy, type: select, proxies: [DIRECT]}
rules: ["MATCH,Proxy"]
overrides:
  - name: Extra
    scope: subscription:air
    nodes:
      add:
        - {name: Backup, type: trojan, server: b.example.com, port: 443, password: ` + pw + `}
        - uri: "vless://` + uuid + `@v.example.com:443?security=tls#Backup VL"
`
	if err := os.WriteFile(filepath.Join(home, "profile.yaml"), []byte(prof), 0o600); err != nil {
		t.Fatal(err)
	}
	off := false
	s, err := New(Config{Home: home, Core: fakeCore{on: &off}, SystemProxy: nopProxy{}})
	if err != nil {
		t.Fatal(err)
	}
	full := s.GetProfile(true)
	masked := s.GetProfile(false)
	if strings.Contains(masked.YAML, pw) || strings.Contains(masked.YAML, uuid) {
		t.Fatalf("secret shown:\n%s", masked.YAML)
	}
	if !strings.Contains(masked.YAML, "vless://***@v.example.com:443") {
		t.Fatalf("masked link:\n%s", masked.YAML)
	}
	if _, err := s.PutProfile(api.Profile{YAML: masked.YAML, Revision: masked.Revision}); err != nil {
		t.Fatal(err)
	}
	if got := s.GetProfile(true).YAML; got != full.YAML {
		t.Fatalf("round trip changed the profile:\n%s\nwant\n%s", got, full.YAML)
	}
	// A placeholder in a node the override did not have is refused.
	bad := strings.Replace(masked.YAML, "name: Backup,", "name: Renamed,", 1)
	if bad == masked.YAML {
		bad = strings.Replace(masked.YAML, "name: Backup\n", "name: Renamed\n", 1)
	}
	if _, err := s.PutProfile(api.Profile{YAML: bad, Revision: s.GetProfile(false).Revision}); err == nil {
		t.Fatalf("a placeholder without an original was saved:\n%s", bad)
	}
}
