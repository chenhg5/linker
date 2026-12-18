package assistant

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/anthropics/anthropic-sdk-go/v2"
	"github.com/anthropics/anthropic-sdk-go/v2/option"
	"github.com/anthropics/anthropic-sdk-go/v2/packages/param"

	"github.com/chenhg5/linker/internal/api"
)

// anthropicProvider calls the Messages API with the official SDK:
// streaming, tool use, prompt caching on the tools and system prompt, and
// server-side refusal fallbacks where the model takes them.
type anthropicProvider struct {
	client anthropic.Client
}

func newAnthropic(c providerConfig) *anthropicProvider {
	opts := []option.RequestOption{option.WithAPIKey(c.Key), option.WithMaxRetries(2)}
	if c.HTTP != nil {
		opts = append(opts, option.WithHTTPClient(c.HTTP))
	}
	if c.BaseURL != "" {
		opts = append(opts, option.WithBaseURL(c.BaseURL))
	}
	return &anthropicProvider{client: anthropic.NewClient(opts...)}
}

func (p *anthropicProvider) call(ctx context.Context, req request, onText func(string)) (reply, error) {
	params := anthropic.BetaMessageNewParams{
		Model:     anthropic.Model(req.Model),
		MaxTokens: req.MaxTokens,
		Messages:  anthropicMessages(req.Messages),
	}
	if req.System != "" {
		params.System = []anthropic.BetaTextBlockParam{{Text: req.System, CacheControl: anthropic.NewBetaCacheControlEphemeralParam()}}
	}
	for i, t := range req.Tools {
		tp := anthropic.BetaToolParam{
			Name:                t.Name,
			Description:         anthropic.String(t.Description),
			InputSchema:         anthropicSchema(t.Schema),
			EagerInputStreaming: anthropic.Bool(true),
		}
		if i == len(req.Tools)-1 {
			// The tool list is byte-stable: cache it (with the system prompt after it).
			tp.CacheControl = anthropic.NewBetaCacheControlEphemeralParam()
		}
		params.Tools = append(params.Tools, anthropic.BetaToolUnionParam{OfTool: &tp})
	}
	if req.Effort != "" {
		params.OutputConfig = anthropic.BetaOutputConfigParam{Effort: anthropic.BetaOutputConfigEffort(req.Effort)}
	}
	if fallbackOK(req.Model) {
		params.Betas = append(params.Betas, anthropic.AnthropicBetaServerSideFallback2026_07_01)
		params.Fallbacks = anthropic.BetaFallbacksParamOfDefault()
	}
	stream := p.client.Beta.Messages.NewStreaming(ctx, params)
	defer stream.Close()
	var msg anthropic.BetaMessage
	text := ""
	for stream.Next() {
		ev := stream.Current()
		if err := msg.Accumulate(ev); err != nil {
			return reply{}, &providerError{code: api.ReasonAssistantProvider, message: "the model's answer could not be read"}
		}
		if d, ok := ev.AsAny().(anthropic.BetaRawContentBlockDeltaEvent); ok {
			if t, ok := d.Delta.AsAny().(anthropic.BetaTextDelta); ok {
				text += t.Text
				if onText != nil {
					onText(text)
				}
			}
		}
	}
	if err := stream.Err(); err != nil {
		return reply{}, anthropicError(err)
	}
	r := reply{}
	for _, b := range msg.Content {
		switch b.Type {
		case "text":
			r.Text += b.Text
		case "tool_use":
			in := json.RawMessage(b.Input)
			if len(in) == 0 {
				in = json.RawMessage("{}")
			}
			r.Calls = append(r.Calls, toolCall{ID: b.ID, Name: b.Name, Input: in})
		}
	}
	switch msg.StopReason {
	case anthropic.BetaStopReasonToolUse:
		r.Stop = "tool_use"
	case anthropic.BetaStopReasonMaxTokens, anthropic.BetaStopReasonModelContextWindowExceeded:
		r.Stop = "max_tokens"
	case anthropic.BetaStopReasonRefusal:
		r.Stop = "refusal"
	default:
		r.Stop = "end"
	}
	raw, err := json.Marshal(msg.ToParam())
	if err != nil {
		return reply{}, &providerError{code: api.ReasonAssistantProvider, message: "the model's answer could not be kept"}
	}
	r.Raw = raw
	u := msg.Usage
	r.Usage.Input, r.Usage.Output = u.InputTokens, u.OutputTokens
	r.Usage.CacheRead, r.Usage.CacheWrite = u.CacheReadInputTokens, u.CacheCreationInputTokens
	return r, nil
}

func anthropicSchema(s map[string]any) anthropic.BetaToolInputSchemaParam {
	out := anthropic.BetaToolInputSchemaParam{Properties: s["properties"]}
	if req, ok := s["required"].([]string); ok {
		out.Required = req
	}
	if out.Properties == nil {
		out.Properties = map[string]any{}
	}
	return out
}

func anthropicMessages(h []histMsg) []anthropic.BetaMessageParam {
	var out []anthropic.BetaMessageParam
	for _, m := range h {
		if m.Role == "assistant" {
			if len(m.Raw) > 0 && m.Provider == ProviderAnthropic {
				a := param.Override[anthropic.BetaAssistantMessageParam](m.Raw)
				out = append(out, anthropic.BetaMessageParam{OfAssistant: &a})
				continue
			}
			var blocks []anthropic.BetaContentBlockParamUnion
			if m.Text != "" {
				blocks = append(blocks, anthropic.NewBetaTextBlock(m.Text))
			}
			for _, c := range m.Calls {
				var in any
				_ = json.Unmarshal(c.Input, &in)
				blocks = append(blocks, anthropic.NewBetaToolUseBlock(c.ID, in, c.Name))
			}
			out = append(out, anthropic.BetaMessageParam{OfAssistant: &anthropic.BetaAssistantMessageParam{Content: blocks}})
			continue
		}
		var blocks []anthropic.BetaContentBlockParamUnion
		for _, r := range m.Results {
			blocks = append(blocks, anthropic.NewBetaToolResultBlock(r.ID, r.Content, r.IsError))
		}
		if m.Text != "" {
			blocks = append(blocks, anthropic.NewBetaTextBlock(m.Text))
		}
		out = append(out, anthropic.NewBetaUserMessage(blocks...))
	}
	return out
}

// anthropicError turns an SDK error into a providerError without the
// request (which carries the key in a header) or the body.
func anthropicError(err error) error {
	var ae *anthropic.Error
	if errors.As(err, &ae) {
		code := api.ReasonAssistantProvider
		switch ae.StatusCode {
		case 401, 403:
			code = api.ReasonAssistantKeyInvalid
		}
		return &providerError{code: code, status: ae.StatusCode, message: fmt.Sprintf("the model service answered HTTP %d", ae.StatusCode)}
	}
	if errors.Is(err, context.Canceled) {
		return err
	}
	return &providerError{code: api.ReasonAssistantNetwork, message: "the model service could not be reached"}
}
