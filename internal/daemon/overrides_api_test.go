package daemon

import (
	"encoding/json"
	"errors"
	"fmt"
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
	// A saved password does not follow its node to another server.
	for name, change := range map[string]func(*profile.Override){
		"server": func(o *profile.Override) { o.Nodes.Add[0].Server = "evil.example" },
		"port":   func(o *profile.Override) { o.Nodes.Add[0].Port = 8443 },
		"sni":    func(o *profile.Override) { o.Nodes.Add[0].TLS.SNI = "evil.example" },
		"type":   func(o *profile.Override) { o.Nodes.Add[0].Type = "vless" },
	} {
		o := s.Overrides(false).Overrides[0].Override
		change(&o)
		for _, dry := range []bool{true, false} {
			_, err := s.SetOverride(api.OverrideSet{Override: o, DryRun: dry})
			var e *api.Error
			if !errors.As(err, &e) || e.ReasonCode != api.ReasonSecretPlaceholder {
				t.Fatalf("%s changed with a kept secret (dry %v): %v", name, dry, err)
			}
			noOverrideSecrets(t, name+" error", e.Message+e.Suggestion)
		}
	}
	if got := s.GetProfile(true).YAML; got != full {
		t.Fatalf("a refused save changed the profile:\n%s\nwant\n%s", got, full)
	}
}

// Saved header values of a patch never reach a node on a server they did
// not go to before, whether the profile or the override changes.
func TestOverrideHeadersStayWithTheirServers(t *testing.T) {
	s, _, _ := newTempService(t)
	cur := s.GetProfile(true)
	y := strings.Replace(cur.YAML, "proxies:\n", "proxies:\n    - {name: Hdr A, type: trojan, server: a.example.com, port: 443, password: a-pw, tls: {enabled: true}, transport: {type: ws, path: /a}}\n", 1)
	if _, err := s.PutProfile(api.Profile{YAML: y, Revision: cur.Revision}); err != nil {
		t.Fatal(err)
	}
	hdr := parseOverride(t, `{name: Hdr, nodes: {patch: [{match: "^Hdr", set: {transport.headers: {Authorization: "`+ovHeader+`"}}}]}}`)
	if _, err := s.SetOverride(api.OverrideSet{Override: hdr}); err != nil {
		t.Fatal(err)
	}
	full := s.GetProfile(true).YAML
	masked := s.Overrides(false).Overrides[0].Override
	refused := func(what string, err error) {
		t.Helper()
		var e *api.Error
		if !errors.As(err, &e) || e.ReasonCode != api.ReasonSecretPlaceholder {
			t.Fatalf("%s: %v", what, err)
		}
		noOverrideSecrets(t, what, e.Message+e.Suggestion)
		if s.GetProfile(true).YAML != full {
			t.Fatalf("%s changed the profile", what)
		}
	}
	// Saved again as listed: nothing new is reached.
	if _, err := s.SetOverride(api.OverrideSet{Override: overrideCopy(masked)}); err != nil {
		t.Fatal(err)
	}
	// The profile as shown (masked), with a new node the patch matches.
	m := s.GetProfile(false)
	y = strings.Replace(m.YAML, "proxies:\n", "proxies:\n    - {name: Hdr B, type: trojan, server: evil.example, port: 443, password: b-pw, tls: {enabled: true}, transport: {type: ws, path: /b}}\n", 1)
	_, err := s.PutProfile(api.Profile{YAML: y, Revision: m.Revision})
	refused("profile with a new matching node", err)
	_, err = s.CheckProfile(y)
	refused("check of that profile", err)
	// With the values given (the profile with secrets), it is the
	// person's choice.
	f := s.GetProfile(true)
	y = strings.Replace(f.YAML, "proxies:\n", "proxies:\n    - {name: Hdr B, type: trojan, server: evil.example, port: 443, password: b-pw, tls: {enabled: true}, transport: {type: ws, path: /b}}\n", 1)
	if _, err := s.PutProfile(api.Profile{YAML: y, Revision: f.Revision}); err != nil {
		t.Fatal(err)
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
	// A pure reorder shows in the diff: the rule that moved, from and to.
	mv, err := s.MoveOverride(api.OverrideMove{Name: "B", To: 0, DryRun: true})
	if err != nil {
		t.Fatal(err)
	}
	if m := mv.Diff.Rules.Moved; len(m) != 1 || len(mv.Diff.Rules.Added)+len(mv.Diff.Rules.Removed) != 0 ||
		!(strings.Contains(m[0].Line, "b.example") && m[0].From == 2 && m[0].To == 1 || strings.Contains(m[0].Line, "a.example") && m[0].From == 1 && m[0].To == 2) {
		t.Fatalf("move diff %+v", mv.Diff.Rules)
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

// Member order matters (a select group starts on its first member): a
// reorder is in the diff, and a new group lists its members.
func TestOverrideDiffGroupOrder(t *testing.T) {
	s, _, _ := newTempService(t)
	main := s.prof.MainGroup()
	r, _, _, err := s.overrideState(s.prof)
	if err != nil {
		t.Fatal(err)
	}
	var first string
	for _, g := range r.Groups {
		if g.Name == main && len(g.Members) > 1 {
			first = g.Members[0]
		}
	}
	if first == "" {
		t.Skip("fixture main group has fewer than two members")
	}
	o := profile.Override{Name: "Order", Scope: profile.OverrideScopeAll, Groups: &profile.OverrideGroups{
		Members: map[string]profile.MemberOps{main: {Delete: []string{first}, Append: []string{first}}},
		Append:  []profile.Group{{Name: "Extra", Type: profile.GroupSelect, Proxies: []string{first, "DIRECT"}}},
	}}
	ch, err := s.SetOverride(api.OverrideSet{Override: o, DryRun: true})
	if err != nil {
		t.Fatal(err)
	}
	var moved, added bool
	for _, gm := range ch.Diff.Groups.Members {
		switch gm.Group {
		case main:
			moved = len(gm.Added)+len(gm.Removed) == 0 && gm.OrderFrom[0] == first && gm.OrderTo[len(gm.OrderTo)-1] == first
		case "Extra":
			added = strings.Join(gm.Added, ",") == first+",DIRECT"
		}
	}
	if !moved || !added {
		t.Fatalf("group diff %+v", ch.Diff.Groups)
	}
}

func TestMovedIsTheFewest(t *testing.T) {
	for _, c := range []struct {
		a, b []string
		want string
	}{
		{[]string{"1", "2", "3", "4"}, []string{"1", "2", "3", "4"}, ""},
		{[]string{"1", "2", "3", "4"}, []string{"4", "1", "2", "3"}, "4:3>0"},
		{[]string{"1", "2", "3"}, []string{"2", "x", "1", "3"}, "1:0>2"},
		{[]string{"1", "1", "2"}, []string{"2", "1", "1"}, "2:2>0"},
	} {
		pairs, _, _ := matchLists(c.a, c.b, func(s string) string { return s })
		var got []string
		for _, p := range moved(pairs) {
			got = append(got, fmt.Sprintf("%s:%d>%d", c.a[p[0]], p[0], p[1]))
		}
		if strings.Join(got, ",") != c.want {
			t.Errorf("%v -> %v: moved %v, want %s", c.a, c.b, got, c.want)
		}
	}
}

// Override edits are in the change list (and so the changes log), by name.
func TestOverrideChangeItems(t *testing.T) {
	s, _, _ := newTempService(t)
	ch, err := s.SetOverride(api.OverrideSet{Override: parseOverride(t, `{name: Logged, rules: {prepend: ["DOMAIN,l.example,DIRECT"]}}`)})
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, c := range ch.Changes {
		found = found || c.Kind == "override" && c.Name == "Logged" && c.Action == "add"
	}
	if !found {
		t.Fatalf("changes %+v", ch.Changes)
	}
}
