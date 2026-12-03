package daemon

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/chenhg5/linker/internal/api"
	"github.com/chenhg5/linker/internal/profile"
	"gopkg.in/yaml.v3"
)

// Fixture secrets: never real.
const (
	ovPW     = "OvAddPw-8h2"
	ovHeader = "Bearer OvHdr-4k9"
)

func parseOverride(t *testing.T, y string) profile.Override {
	t.Helper()
	var o profile.Override
	if err := yaml.Unmarshal([]byte(y), &o); err != nil {
		t.Fatal(err)
	}
	return o
}

func noOverrideSecrets(t *testing.T, where string, v any) {
	t.Helper()
	b, _ := json.Marshal(v)
	for _, x := range []string{ovPW, ovHeader, "OvHdr-4k9"} {
		if strings.Contains(string(b), x) {
			t.Fatalf("%s shows a secret: %s", where, b)
		}
	}
}

const addedOverride = `
name: Added
scope: all
nodes:
  add:
    - {name: TLS node, type: trojan, server: t.example.com, port: 443, password: ` + ovPW + `, tls: {enabled: true, sni: t.example.com}, transport: {type: ws, path: /ws}}
  patch:
    - {match: "^TLS node$", set: {transport.headers: {Authorization: "` + ovHeader + `"}}}
rules:
  prepend: ["DOMAIN-SUFFIX,added.example,TLS node"]
`

func TestOverrideSetDiffAndSecrets(t *testing.T) {
	s, _, _ := newTempService(t)
	rev := s.GetProfile(true).Revision
	pre, err := s.SetOverride(api.OverrideSet{Override: parseOverride(t, addedOverride), DryRun: true})
	if err != nil {
		t.Fatal(err)
	}
	if !pre.DryRun || s.GetProfile(true).Revision != rev {
		t.Fatal("the dry run saved")
	}
	d := pre.Diff
	if strings.Join(d.Nodes.Added, ",") != "TLS node" || len(d.Rules.Added) != 1 || d.Rules.Added[0].At != 1 ||
		!strings.Contains(d.Rules.Added[0].Line, "added.example") || pre.SummaryCode != api.SumOverrideSet {
		t.Fatalf("diff %+v / %+v", d, pre.Change)
	}
	noOverrideSecrets(t, "dry-run diff", pre)

	if _, err := s.SetOverride(api.OverrideSet{Override: parseOverride(t, addedOverride)}); err != nil {
		t.Fatal(err)
	}
	// Turning certificate checks off is called out per node: a patch on a
	// node of the profile, and a node added that way.
	cur := s.GetProfile(true)
	withTLS := strings.Replace(cur.YAML, "proxies:\n", "proxies:\n    - {name: Own TLS, type: trojan, server: o.example.com, port: 443, password: own-pw, tls: {enabled: true}}\n", 1)
	if withTLS == cur.YAML {
		t.Fatalf("fixture:\n%s", cur.YAML)
	}
	if _, err := s.PutProfile(api.Profile{YAML: withTLS, Revision: cur.Revision}); err != nil {
		t.Fatal(err)
	}
	insecure := parseOverride(t, "{name: Insecure, scope: all, nodes: {patch: [{match: \"^Own TLS$\", set: {tls.insecure: true}}], add: [{name: Lax, type: trojan, server: l.example.com, port: 443, password: lax-pw, tls: {enabled: true, insecure: true}}]}}")
	ch, err := s.SetOverride(api.OverrideSet{Override: insecure, DryRun: true})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(ch.Diff.Insecure, ",") != "Own TLS,Lax" {
		t.Fatalf("insecure %v", ch.Diff.Insecure)
	}
	changed := false
	for _, c := range ch.Diff.Nodes.Changed {
		changed = changed || (c.Name == "Own TLS" && c.Field == "tls.insecure" && c.To == "true")
	}
	if !changed {
		t.Fatalf("changed %+v", ch.Diff.Nodes.Changed)
	}
	var warned bool
	for _, w := range ch.Diff.Warnings {
		warned = warned || w.Code == profile.OverrideInsecure
	}
	if !warned {
		t.Fatalf("warnings %+v", ch.Diff.Warnings)
	}

	// Listed without secrets; with them on request.
	l := s.Overrides(false)
	noOverrideSecrets(t, "override list", l)
	if len(l.Overrides) != 1 || !l.Overrides[0].Active || len(l.PatchFields) == 0 {
		t.Fatalf("list %+v", l)
	}
	if b, _ := json.Marshal(s.Overrides(true)); !strings.Contains(string(b), ovPW) || !strings.Contains(string(b), "OvHdr-4k9") {
		t.Fatalf("secrets=true lacks the secrets: %s", b)
	}
	noOverrideSecrets(t, "GET /v1/profile", s.GetProfile(false).YAML)

	// Saved back as listed (placeholders): the secrets stay.
	full := s.GetProfile(true).YAML
	if _, err := s.SetOverride(api.OverrideSet{Override: l.Overrides[0].Override}); err != nil {
		t.Fatal(err)
	}
	if s.GetProfile(true).YAML != full {
		t.Fatalf("round trip changed the profile:\n%s\nwant\n%s", s.GetProfile(true).YAML, full)
	}
	// A placeholder with nothing saved behind it is refused.
	o := l.Overrides[0].Override
	o.Nodes.Add[0].Name = "Renamed"
	if _, err := s.SetOverride(api.OverrideSet{Override: o}); err == nil {
		t.Fatal("a placeholder for a new node was saved")
	}
	o = overrideCopy(l.Overrides[0].Override)
	o.Nodes.Patch[0].Match = "^Other$"
	if _, err := s.SetOverride(api.OverrideSet{Override: o}); err == nil {
		t.Fatal("a masked header without a saved value was saved")
	}
}

func TestOverrideEnableMoveRemove(t *testing.T) {
	s, _, _ := newTempService(t)
	for _, n := range []string{"A", "B"} {
		if _, err := s.SetOverride(api.OverrideSet{Override: parseOverride(t, "{name: "+n+", rules: {prepend: [\"DOMAIN,"+strings.ToLower(n)+".example,DIRECT\"]}}")}); err != nil {
			t.Fatal(err)
		}
	}
	if l := s.Overrides(false); l.Overrides[0].Scope != profile.OverrideScopeAll {
		t.Fatalf("default scope %q", l.Overrides[0].Scope)
	}
	ch, err := s.EnableOverride(api.OverrideEnable{Name: "A"})
	if err != nil || ch.SummaryCode != api.SumOverrideDisabled || len(ch.Diff.Rules.Removed) != 1 {
		t.Fatalf("disable: %+v %v", ch, err)
	}
	if l := s.Overrides(false); l.Overrides[0].On() || l.Overrides[0].Active {
		t.Fatalf("still on: %+v", l.Overrides[0])
	}
	if ch, err := s.EnableOverride(api.OverrideEnable{Name: "A", Enabled: true}); err != nil || ch.SummaryCode != api.SumOverrideEnabled || strings.Contains(s.GetProfile(true).YAML, "enabled:") {
		t.Fatalf("enable: %+v %v", ch, err)
	}
	if _, err := s.MoveOverride(api.OverrideMove{Name: "B", To: 0}); err != nil {
		t.Fatal(err)
	}
	if l := s.Overrides(false); l.Overrides[0].Name != "B" {
		t.Fatalf("order %s, %s", l.Overrides[0].Name, l.Overrides[1].Name)
	}
	if r := builtRules(t, s); !strings.Contains(r[1], "b.example") || !strings.Contains(r[2], "a.example") {
		t.Fatalf("rules after move %q", r)
	}
	if _, err := s.MoveOverride(api.OverrideMove{Name: "B", To: 5}); err == nil {
		t.Fatal("moved out of range")
	}
	if _, err := s.RemoveOverride(api.OverrideName{Name: "A"}); err != nil {
		t.Fatal(err)
	}
	for _, f := range []func() error{
		func() error { _, err := s.RemoveOverride(api.OverrideName{Name: "A"}); return err },
		func() error { _, err := s.EnableOverride(api.OverrideEnable{Name: "A"}); return err },
	} {
		var ae *api.Error
		if err := f(); err == nil || !strings.Contains(err.Error(), `no override "A"`) {
			t.Fatalf("missing override: %v", err)
		} else if errors.As(err, &ae) && ae.Code != api.CodeNotFound {
			t.Fatalf("code %s", ae.Code)
		}
	}
	// An invalid override is refused, naming it.
	if _, err := s.SetOverride(api.OverrideSet{Override: parseOverride(t, "{name: Bad, nodes: {patch: [{match: \".\", set: {password: x}}]}}")}); err == nil || !strings.Contains(err.Error(), `override "Bad"`) {
		t.Fatalf("invalid: %v", err)
	}
}
