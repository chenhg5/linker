package daemon

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/chenhg5/linker/internal/api"
	"github.com/chenhg5/linker/internal/profile"
)

const cvrPW = "CvrPw-6t1" // fixture, never real

func TestImportCVR(t *testing.T) {
	s, _, _ := newTempService(t)
	main := s.prof.MainGroup()
	merge := `
prepend-proxies:
  - {name: Lax, type: trojan, server: l.example.com, port: 443, password: ` + cvrPW + `, skip-cert-verify: true}
prepend-rules:
  - RULE-SET,streaming,Lax
  - DOMAIN,gone.example,NoSuchGroup
  - MATCH,DIRECT
rule-providers:
  streaming: {type: http, behavior: domain, url: "https://lists.example/streaming.yaml"}
dns: {enable: true}
`
	rev := s.GetProfile(true).Revision
	pre, err := s.ImportCVR(api.OverrideImportCVR{YAML: merge, Name: "From CVR", DryRun: true})
	if err != nil {
		t.Fatal(err)
	}
	if s.GetProfile(true).Revision != rev {
		t.Fatal("the preview saved")
	}
	b, _ := json.Marshal(pre)
	if strings.Contains(string(b), cvrPW) {
		t.Fatalf("the preview shows the password: %s", b)
	}
	if strings.Join(pre.Diff.Insecure, ",") != "Lax" || strings.Join(pre.Diff.Nodes.Added, ",") != "Lax" || len(pre.Diff.Rules.Added) != 1 {
		t.Fatalf("diff %+v", pre.Diff)
	}
	if len(pre.RuleSets) != 1 || pre.Override.Name != "From CVR" || pre.Override.Nodes.Add[0].Password != secretPlaceholder {
		t.Fatalf("result %+v", pre)
	}
	if main != "" && strings.Join(pre.Override.Groups.Members[main].Prepend, ",") != "Lax" {
		t.Fatalf("main group members %+v", pre.Override.Groups)
	}
	var skipped []string
	for _, w := range pre.Skipped {
		skipped = append(skipped, w.Item)
	}
	if got := strings.Join(skipped, "|"); !strings.Contains(got, "dns") || !strings.Contains(got, "NoSuchGroup") || !strings.Contains(got, "MATCH") {
		t.Fatalf("skipped %s", got)
	}

	if _, err := s.ImportCVR(api.OverrideImportCVR{YAML: merge, Name: "From CVR"}); err != nil {
		t.Fatal(err)
	}
	full := s.GetProfile(true).YAML
	if !strings.Contains(full, cvrPW) || !strings.Contains(full, "lists.example/streaming.yaml") {
		t.Fatalf("saved profile lacks the node or rule list:\n%s", full)
	}
	if l := s.Overrides(false); len(l.Overrides) != 1 || l.Overrides[0].Name != "From CVR" {
		t.Fatalf("list %+v", l)
	}
	// Imported again: replaced in place, the rule list not added twice.
	if _, err := s.ImportCVR(api.OverrideImportCVR{YAML: merge, Name: "From CVR"}); err != nil {
		t.Fatal(err)
	}
	if n := len(s.prof.RuleSets); strings.Count(s.GetProfile(true).YAML, "lists.example/streaming.yaml") != 1 || len(s.prof.Overrides) != 1 {
		t.Fatalf("re-import: %d rule sets, %d overrides", n, len(s.prof.Overrides))
	}

	for name, req := range map[string]api.OverrideImportCVR{
		"script":  {YAML: "function main(config) { return config }"},
		"nothing": {YAML: "dns: {enable: true}\nmode: global\n"},
		"big":     {YAML: strings.Repeat("#", maxCVRBytes+1)},
	} {
		_, err := s.ImportCVR(req)
		var e *api.Error
		if !errors.As(err, &e) {
			t.Fatalf("%s: %v", name, err)
		}
		if name == "big" && !strings.Contains(e.Message, profile.OverrideTooLarge) {
			t.Fatalf("big: %v", e)
		}
	}
}
