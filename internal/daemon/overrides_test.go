package daemon

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/chenhg5/linker/internal/api"
	"github.com/chenhg5/linker/internal/route"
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

// putOverrides saves the temp service's profile with these overrides.
func putOverrides(t *testing.T, s *Service, overrides string) error {
	t.Helper()
	cur := s.GetProfile(true)
	_, err := s.PutProfile(api.Profile{YAML: cur.YAML + overrides, Revision: cur.Revision})
	return err
}

// route explain reports rule indexes into the person's own rules, and an
// override's rule as layer override:<name>, also with a temporary rule laid
// in between.
func TestOverrideExplainIndexes(t *testing.T) {
	s, _, _ := newTempService(t)
	// tempProfile rules: 0 device, 1 example.org DIRECT, 2 MATCH.
	if err := putOverrides(t, s, `overrides:
  - {name: Mine, scope: all, rules: {prepend: ["DOMAIN-SUFFIX,mine.example,DIRECT"], append: ["DOMAIN-SUFFIX,last.example,DIRECT"]}}
`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.RouteSite(api.SiteRouteRequest{Domain: "chatgpt.com", Via: "node:us", Temporary: api.Temporary{For: "2h"}}); err != nil {
		t.Fatal(err)
	}
	explain := func(host string) *route.Explanation {
		t.Helper()
		ex, err := s.Explain(t.Context(), api.ExplainRequest{Request: route.Request{Host: host}})
		if err != nil {
			t.Fatal(err)
		}
		return ex
	}
	if ex := explain("www.mine.example"); ex.Layer != "override:Mine" || ex.RuleIndex != nil {
		t.Fatalf("override prepend: layer %q index %v", ex.Layer, ex.RuleIndex)
	}
	if ex := explain("a.last.example"); ex.Layer != "override:Mine" || ex.RuleIndex != nil {
		t.Fatalf("override append: layer %q index %v", ex.Layer, ex.RuleIndex)
	}
	if ex := explain("example.org"); ex.Layer != "" || ex.RuleIndex == nil || *ex.RuleIndex != 1 {
		t.Fatalf("person's rule: layer %q index %v", ex.Layer, ex.RuleIndex)
	}
	if ex := explain("unmatched.example"); ex.Layer != "" || ex.RuleIndex == nil || *ex.RuleIndex != 2 {
		t.Fatalf("MATCH: layer %q index %v", ex.Layer, ex.RuleIndex)
	}
}

// Group and rule checks of overrides apply when saving, although the
// daemon resolves a copy with them already applied.
func TestOverrideRouteErrorsRefusedOnSave(t *testing.T) {
	s, _, _ := newTempService(t)
	cases := map[string]string{
		"select first": `overrides: [{name: A, scope: all, groups: {prepend: [{name: G, type: select, proxies: [DIRECT]}]}}]`,
		"main deleted": `overrides: [{name: A, scope: all, groups: {delete: [Proxy]}}]`,
		"clash":        `overrides: [{name: A, scope: all, groups: {append: [{name: Proxy, type: url-test, proxies: [hk]}]}}]`,
		"bad rule":     `overrides: [{name: A, scope: all, rules: {prepend: ["DOMAIN,x.example"]}}]`,
	}
	for name, y := range cases {
		if err := putOverrides(t, s, y+"\n"); err == nil || !strings.Contains(err.Error(), `override "A"`) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestOverrideWarningsInProfileCheck(t *testing.T) {
	s, _, _ := newTempService(t)
	cur := s.GetProfile(true)
	ch, err := s.CheckProfile(cur.YAML + `overides: [{name: typo}]
overrides:
  - {name: A, scope: all, rules: {delete: ["DOMAIN,nothing.example,DIRECT"]}, nodes: {patch: [{match: "^hk$", set: {tls.insecure: true}}]}}
`)
	if err != nil {
		t.Fatal(err)
	}
	all := strings.Join(ch.Warnings, "\n")
	for _, want := range []string{`override "A": rules.delete: no rule`, `unknown profile key "overides"`} {
		if !strings.Contains(all, want) {
			t.Errorf("no warning %q in:\n%s", want, all)
		}
	}
}
