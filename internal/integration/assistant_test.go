package integration

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/chenhg5/linker/internal/api"
	"github.com/chenhg5/linker/internal/assistant/fakemodel"
)

// The assistant through the CLI against a real core: set up (the key on
// stdin), ask, get a proposal, apply it; the rule is then in the profile
// and the recovery point is named for Undo.
func TestAssistantThroughCLI(t *testing.T) {
	h := newHarness(t)
	model := &fakemodel.Server{Script: func(n int, body []byte) fakemodel.Reply {
		switch n {
		case 0:
			return fakemodel.Reply{Text: "Let me check.", Calls: []fakemodel.Call{{Name: "explain_route", Input: map[string]any{"host": "example.org"}}}}
		case 1:
			return fakemodel.Reply{Calls: []fakemodel.Call{{Name: "add_rule", Input: map[string]any{"rule": "DOMAIN-SUFFIX,example.org,DIRECT"}}}}
		}
		return fakemodel.Reply{Text: "Apply the card to send example.org direct."}
	}}
	srv := httptest.NewServer(model)
	defer srv.Close()

	if code, _, _ := h.run("assistant", "set-key", "--provider", "openai", "--key", "sk-on-the-command-line"); code == 0 {
		t.Fatal("a key on the command line was taken")
	}
	// The key goes with the address: set the address first.
	h.ok(nil, "assistant", "set", "--provider", "openai", "--base-url", srv.URL+"/v1", "--model", "fake-model")
	if code, out, errs := h.runIn("sk-openai-fixture-key-123456\n", "assistant", "set-key", "--provider", "openai", "--key", "-"); code != 0 {
		t.Fatalf("set-key: %d %s %s", code, out, errs)
	}
	var st api.Assistant
	h.ok(&st, "assistant", "show")
	if !st.Ready || !st.KeySet || st.Provider != "openai" {
		t.Fatalf("show = %+v", st)
	}

	code, out, errs := h.run("assistant", "ask", "--text", "send example.org direct")
	if code != 0 {
		t.Fatalf("ask: %d %s %s", code, out, errs)
	}
	var res struct {
		Conversation string               `json:"conversation"`
		Events       []api.AssistantEvent `json:"events"`
	}
	if err := json.Unmarshal([]byte(out), &res); err != nil {
		t.Fatal(err)
	}
	var p *api.AssistantProposal
	for _, ev := range res.Events {
		if ev.Proposal != nil {
			p = ev.Proposal
		}
	}
	if p == nil || p.Status != api.ProposalPending {
		t.Fatalf("no pending proposal in %s", out)
	}
	if h.model(model) != 3 {
		t.Fatalf("%d model calls", h.model(model))
	}
	if auth := model.Headers()[0].Get("Authorization"); auth != "Bearer sk-openai-fixture-key-123456" {
		t.Fatalf("authorization = %q", auth)
	}
	_, before, _ := h.run("rule", "list")
	if strings.Contains(before, "example.org") {
		t.Fatal("the proposal changed the rules before it was applied")
	}
	if code, _, _ := h.run("assistant", "apply", "--proposal", p.ID, "--dry-run"); code != 10 {
		t.Fatalf("apply --dry-run exit %d", code)
	}
	var applied api.AssistantApplied
	h.ok(&applied, "assistant", "apply", "--proposal", p.ID)
	if applied.Proposal.Status != api.ProposalApplied || applied.Proposal.BackupID == "" {
		t.Fatalf("applied = %+v", applied.Proposal)
	}
	if _, after, _ := h.run("rule", "list"); !strings.Contains(after, "DOMAIN-SUFFIX,example.org,DIRECT") {
		t.Fatalf("rules = %s", after)
	}
	var list []api.AssistantConversationInfo
	h.ok(&list, "assistant", "list")
	if len(list) != 1 || list[0].ID != res.Conversation {
		t.Fatalf("list = %+v", list)
	}
	h.ok(nil, "assistant", "remove", "--id", "all")
	// The key never shows.
	_, out, _ = h.run("assistant", "show")
	if strings.Contains(out, "sk-openai-fixture") {
		t.Fatal("assistant show prints the key")
	}
}

func (h *harness) model(m *fakemodel.Server) int { return len(m.Bodies()) }
