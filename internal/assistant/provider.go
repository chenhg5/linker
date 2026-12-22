package assistant

import (
	"context"
	"encoding/json"
	"net/http"

	"github.com/chenhg5/linker/internal/api"
)

// histMsg is one message of a conversation's history, in a form every
// provider can rebuild its own request from.
type histMsg struct {
	Role string `json:"role"` // user or assistant
	// Text is what the person wrote (user) or the model's reply (assistant).
	Text string `json:"text,omitempty"`
	// Results answer the previous assistant message's tool calls (user).
	Results []toolResult `json:"results,omitempty"`
	// Calls are the tool calls an assistant message made.
	Calls []toolCall `json:"calls,omitempty"`
	// Raw is the provider's own form of an assistant message, sent back
	// unchanged (Anthropic: thinking blocks must be returned as they came).
	Raw      json.RawMessage `json:"raw,omitempty"`
	Provider string          `json:"provider,omitempty"`
	// Reasoning is an assistant message's reasoning_content (DeepSeek's
	// and Kimi's thinking), sent back unchanged to the service it came
	// from, From: DeepSeek refuses a request with tools that leaves it
	// out of any earlier assistant message. Never shown or logged.
	Reasoning string `json:"reasoning,omitempty"`
	From      string `json:"from,omitempty"`
}

type toolCall struct {
	ID    string          `json:"id"`
	Name  string          `json:"name"`
	Input json.RawMessage `json:"input"`
	// Extra is what the service attached to the call (extra_content in
	// OpenAI's format), sent back unchanged to the same service, From:
	// Gemini 3 and later refuse the next round without the thought
	// signature in it.
	Extra json.RawMessage `json:"extra,omitempty"`
	From  string          `json:"from,omitempty"`
}

type toolResult struct {
	ID      string `json:"id"`
	Content string `json:"content"`
	IsError bool   `json:"is_error,omitempty"`
}

// toolDef is a tool as offered to the model.
type toolDef struct {
	Name        string
	Description string
	Schema      map[string]any
}

// request is one model call.
type request struct {
	Model     string
	Effort    string
	System    string
	Tools     []toolDef
	Messages  []histMsg
	MaxTokens int64
}

// reply is what one model call produced.
type reply struct {
	Text  string
	Calls []toolCall
	Raw   json.RawMessage
	// Reasoning is the reasoning_content the service streamed, kept apart
	// from Text; From is the service's base URL.
	Reasoning, From string
	// Stop: end, tool_use, max_tokens, refusal.
	Stop  string
	Usage api.AssistantUsage
}

// provider runs model calls. onText gets the reply's text so far while it
// streams.
type provider interface {
	call(ctx context.Context, req request, onText func(string)) (reply, error)
}

// providerConfig is what a provider needs.
type providerConfig struct {
	Kind    string
	Key     string
	BaseURL string
	HTTP    *http.Client
}

func newProvider(c providerConfig) provider {
	if c.Kind == ProviderOpenAI {
		return &openAI{c}
	}
	return newAnthropic(c)
}

// providerError is a failed model call, with a reason code
// (assistant.key_invalid, assistant.provider, assistant.network) and a
// masked message.
type providerError struct {
	code    string
	status  int
	message string
}

func (e *providerError) Error() string { return e.message }
