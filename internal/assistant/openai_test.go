package assistant

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/chenhg5/linker/internal/api"
	"github.com/chenhg5/linker/internal/assistant/fakemodel"
)

// Gemini 3 and later sign the first tool call of a round and answer 400
// to the next request when the signature is not sent back as it came. It
// also gives calls made together the same index.
func TestGeminiThoughtSignature(t *testing.T) {
	const sign = `{"google":{"thought_signature":"c2lnbmF0dXJl+/=="}}`
	rounds := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Messages []struct {
				Role  string `json:"role"`
				Calls []struct {
					ID       string          `json:"id"`
					Extra    json.RawMessage `json:"extra_content"`
					Function struct {
						Arguments string `json:"arguments"`
					} `json:"function"`
				} `json:"tool_calls"`
			} `json:"messages"`
		}
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &req)
		w.Header().Set("Content-Type", "text/event-stream")
		tools := 0
		for _, m := range req.Messages {
			if m.Role == "tool" {
				tools++
			}
			if len(m.Calls) == 0 {
				continue
			}
			if len(m.Calls) != 2 || string(m.Calls[0].Extra) != sign || m.Calls[1].Extra != nil ||
				m.Calls[0].ID != "a" || m.Calls[1].ID != "b" || m.Calls[0].Function.Arguments != "{}" {
				t.Errorf("calls came back as %+v", m.Calls)
				http.Error(w, "Function call is missing a thought_signature", http.StatusBadRequest)
				return
			}
		}
		rounds++
		if tools == 0 {
			fmt.Fprintf(w, "data: {\"choices\":[{\"delta\":{\"tool_calls\":[{\"index\":0,\"id\":\"a\",\"type\":\"function\",\"extra_content\":%s,\"function\":{\"name\":\"status\",\"arguments\":\"{}\"}}]}}]}\n\n", sign)
			fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"tool_calls\":[{\"index\":0,\"id\":\"b\",\"type\":\"function\",\"function\":{\"name\":\"status\",\"arguments\":\"{}\"}}]},\"finish_reason\":\"tool_calls\"}]}\n\n")
		} else {
			fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"fine\"},\"finish_reason\":\"stop\"}]}\n\n")
		}
		fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	defer srv.Close()

	h := newHarness(t, func(int, []byte) fakemodel.Reply { return fakemodel.Reply{Text: "not used"} })
	if _, err := h.e.Set(api.AssistantSettings{Provider: strp(ProviderOpenAI), Model: strp("gemini-3.5-flash-lite"), BaseURL: strp(srv.URL + "/v1beta/openai/")}); err != nil {
		t.Fatal(err)
	}
	c := h.send("", "WeChat is slow")
	if lastDone(c) != "end" || rounds != 2 || len(h.apiCalls()) != 2 {
		t.Fatalf("rounds %d, events %v, calls %v", rounds, types(c), h.apiCalls())
	}
}

// What a service attached goes back only to that service, also after the
// conversation was saved and read again.
func TestToolCallExtraStaysWithItsService(t *testing.T) {
	b, err := json.Marshal([]histMsg{{Role: "assistant", Calls: []toolCall{{ID: "a", Name: "status", Input: json.RawMessage("{}"), Extra: json.RawMessage(`{"google":{"thought_signature":"s"}}`), From: "https://one/v1"}}}})
	if err != nil {
		t.Fatal(err)
	}
	var hist []histMsg
	if err := json.Unmarshal(b, &hist); err != nil {
		t.Fatal(err)
	}
	for base, want := range map[string]bool{"https://one/v1": true, "https://two/v1": false} {
		out, _ := json.Marshal(openAIMessages("", hist, base))
		if got := strings.Contains(string(out), `"extra_content":{"google":{"thought_signature":"s"}}`); got != want {
			t.Errorf("%s: %s", base, out)
		}
	}
}
