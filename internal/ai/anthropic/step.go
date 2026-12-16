package anthropic

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"github.com/sunholo-data/ailang/internal/ai"
	"github.com/sunholo-data/ailang/internal/telemetry"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"
)

// Step is the multi-turn / tool-aware completion entry point introduced by
// M-AI-TOOL-LOOP (v0.17.0). It translates req.Messages + req.Tools into
// Anthropic's Messages API tool-use shape and parses tool_use content blocks
// out of the response into resp.ToolCalls.
//
// Wire shape contract:
//   - SystemPrompt and the system-role entries in req.Messages are sent
//     together as the top-level "system" field (req.SystemText).
//   - User messages with no ToolCallID emit a plain string content.
//   - User messages with a ToolCallID, and Role="tool" messages, emit a
//     content array containing a single tool_result block.
//   - Assistant messages with no ToolCalls emit a plain string content.
//   - Assistant messages with ToolCalls emit a content array combining an
//     optional text block (when Content is non-empty) and one tool_use block
//     per ToolCall. Tool inputs are decoded from the JSON-string Arguments
//     and re-marshaled as a JSON object on the wire (Anthropic requires
//     "input" to be a JSON object, not a string).
//
// Errors are returned as *ai.AIError exclusively. Non-2xx responses are
// classified via ai.ClassifyHTTPError; transport / context errors via
// ai.ClassifyError. The inner error.message field of an Anthropic error
// envelope, when present, is hoisted into the AIError.Message for clarity.
func (c *Client) Step(ctx context.Context, req *ai.Request) (*ai.Response, error) {
	ctx, span := telemetry.StartSpan(ctx, anthropicTracer, "anthropic.step",
		trace.WithAttributes(
			attribute.String("ai.provider", "anthropic"),
			attribute.String("ai.model", req.Model),
			attribute.Int("ai.tools_count", len(req.Tools)),
			attribute.Int("ai.messages_count", len(req.Messages)),
		),
	)
	defer span.End()

	// M-AI-REASONING-EFFORT: resolve reasoning controls BEFORE building/marshaling.
	reasoning, rErr := ai.ResolveReasoning(req, "anthropic", req.Model)
	if rErr != nil {
		ai.RecordSpanError(span, rErr)
		return nil, rErr
	}

	apiReq, aiErr := buildStepRequest(req, reasoning)
	if aiErr != nil {
		ai.RecordSpanError(span, aiErr)
		return nil, aiErr
	}

	jsonBody, err := json.Marshal(apiReq)
	if err != nil {
		e := ai.NewAIError(ai.CodeInternal, fmt.Sprintf("anthropic: failed to marshal request: %v", err), false)
		ai.RecordSpanError(span, e)
		return nil, e
	}

	headers := http.Header{}
	c.applyAuthHeaders(headers)
	var result messagesResponse
	res, err := ai.DoJSON(ctx, ai.JSONCall{
		Provider: "anthropic",
		Client:   c.httpClient,
		URL:      c.baseURL + "/messages",
		Headers:  headers,
		Body:     jsonBody,
	}, &result)
	if res != nil {
		span.SetAttributes(attribute.Int("http.status_code", res.StatusCode))
	}
	if err != nil {
		e := ai.ClassifyError(err)
		ai.RecordSpanError(span, e)
		return nil, e
	}

	inputTotal := result.Usage.totalInputTokens()
	out := &ai.Response{
		InputTokens:              inputTotal,
		OutputTokens:             result.Usage.answerTokens(),
		TotalTokens:              inputTotal + result.Usage.OutputTokens,
		CacheReadInputTokens:     result.Usage.CacheReadInputTokens,
		CacheCreationInputTokens: result.Usage.CacheCreationInputTokens,
		// Thinking/answer split, same source as Generate. Disjoint from
		// OutputTokens (answerTokens subtracts it).
		ReasonTokens: result.Usage.OutputTokensDetails.ThinkingTokens,
		Model:        result.Model,
		FinishReason: mapStopReason(result.StopReason),
	}

	var textParts []string
	for _, block := range result.Content {
		switch block.Type {
		case "text":
			textParts = append(textParts, block.Text)
		case "tool_use":
			// Re-marshal block.Input as the canonical JSON object string
			// for ToolCall.Arguments. block.Input is already a json.RawMessage
			// of the object Anthropic emitted.
			var args string
			if len(block.Input) > 0 {
				args = string(block.Input)
			} else {
				args = "{}"
			}
			out.ToolCalls = append(out.ToolCalls, ai.ToolCall{
				ID:        block.ID,
				Name:      block.Name,
				Arguments: args,
			})
		}
	}
	out.Text = strings.Join(textParts, "\n")

	span.SetAttributes(
		attribute.Int("ai.tokens_in", out.InputTokens),
		attribute.Int("ai.tokens_out", out.OutputTokens),
		attribute.Int("ai.tool_calls", len(out.ToolCalls)),
		attribute.String("ai.finish_reason", out.FinishReason),
	)

	return out, nil
}

// stepMessage / stepContentBlock / stepToolDef define the on-the-wire shape
// for the Step request body. They are distinct from the Generate-only types
// in client.go because Generate's messageContent.Content is a plain string,
// while Step needs json.RawMessage to support both string and content-array.
type stepMessagesRequest struct {
	Model       string          `json:"model"`
	MaxTokens   int             `json:"max_tokens"`
	System      json.RawMessage `json:"system,omitempty"`
	Messages    []stepMessage   `json:"messages"`
	Temperature float64         `json:"temperature,omitempty"`
	Tools       []stepToolDef   `json:"tools,omitempty"`
	// Stream is set true by StreamStep (M-AI-STEP-STREAMING v0.18.7) to
	// switch the wire format to SSE. omitempty keeps the non-streaming
	// Step request bit-for-bit identical to pre-v0.18.7 wire bytes.
	Stream bool `json:"stream,omitempty"`
	// Thinking carries the thinking control (M-AI-REASONING-EFFORT, v0.31.0).
	// Nil (omitempty) keeps the Step/StreamStep wire body byte-identical to
	// pre-v0.31.0 when no reasoning control is requested.
	Thinking *thinkingBlock `json:"thinking,omitempty"`
	// OutputConfig carries the qualitative effort for adaptive-thinking models
	// (Opus 4.7 and later), which no longer accept thinking.budget_tokens.
	OutputConfig *outputConfig `json:"output_config,omitempty"`
	// CacheControl is Anthropic's request-level automatic cache marker: the
	// cache point moves to the last cacheable block on every call, so a tool
	// loop reads its whole prior history from cache. Set for every request
	// that carries tools (see buildStepRequest).
	CacheControl *cacheControlBlock `json:"cache_control,omitempty"`
}

type stepMessage struct {
	Role    string          `json:"role"`
	Content json.RawMessage `json:"content"`
}

type stepToolDef struct {
	Name        string          `json:"name"`
	Description string          `json:"description,omitempty"`
	InputSchema json.RawMessage `json:"input_schema"`
}

// stepContentBlock is the wire shape for content blocks in a content array.
// Tool inputs and tool results are JSON values on the wire — modeled as
// json.RawMessage to preserve fidelity.
type stepContentBlock struct {
	Type      string          `json:"type"`
	Text      string          `json:"text,omitempty"`
	ID        string          `json:"id,omitempty"`
	Name      string          `json:"name,omitempty"`
	Input     json.RawMessage `json:"input,omitempty"`
	ToolUseID string          `json:"tool_use_id,omitempty"`
	Content   json.RawMessage `json:"content,omitempty"`
	// Source carries the base64 payload for "image" blocks (M-STD-AI-VISION-INPUT).
	// It is a pointer with omitempty so text/tool_use/tool_result blocks — which
	// never set it — marshal byte-for-byte as before.
	Source *stepImageSource `json:"source,omitempty"`
	// CacheControl carries Anthropic's per-block cache marker
	// (M-AI-ANTHROPIC-AGENT-CACHE-BREAKPOINTS, v1.1.0). Nil (omitempty) keeps
	// uncached blocks byte-identical to prior versions.
	CacheControl *cacheControlBlock `json:"cache_control,omitempty"`
}

// stepImageSource is the Anthropic wire shape for an image block's source.
// Anthropic requires raw base64 in Data with MediaType supplied separately.
type stepImageSource struct {
	Type      string `json:"type"`
	MediaType string `json:"media_type"`
	Data      string `json:"data"`
}

// buildStepRequest translates an ai.Request into the Anthropic Messages API
// request body. Returns *ai.AIError on translation failure (e.g. malformed
// JSON in a ToolCall.Arguments).
func buildStepRequest(req *ai.Request, reasoning ai.ReasoningDecision) (*stepMessagesRequest, *ai.AIError) {
	maxTokens := req.MaxTokens
	if maxTokens <= 0 {
		maxTokens = 4096
	}

	apiReq := &stepMessagesRequest{
		Model:     req.Model,
		MaxTokens: maxTokens,
	}
	tb, oc, tErr := thinkingConfigFor(reasoning, req.Model)
	if tErr != nil {
		return nil, tErr
	}
	apiReq.Thinking = tb
	apiReq.OutputConfig = oc
	systemField, err := systemFieldFromPrompt(req.SystemText(), req.CacheBreakpoints)
	if err != nil {
		return nil, ai.NewAIError(ai.CodeInternal,
			fmt.Sprintf("anthropic: failed to marshal system field: %v", err), false)
	}
	apiReq.System = systemField
	// A request with tools is an agent loop that resends its whole history
	// every turn. Without a moving cache point only a declared system
	// breakpoint was cached and the history was billed at the full input
	// rate on every turn — measured 2026-10-12, motoko on Haiku 5.5 sent 3.6M
	// uncached input tokens on one task where pi (which marks the latest
	// message) sent 66. The automatic marker costs a 1.25x write on new tokens
	// and reads at 0.1x, so it wins from the second turn on.
	if len(req.Tools) > 0 && !hasMessageBreakpoint(req.CacheBreakpoints) {
		apiReq.CacheControl = &cacheControlBlock{Type: "ephemeral"}
	}
	if req.Temperature > 0 {
		apiReq.Temperature = req.Temperature
	}

	for i, m := range req.Messages {
		switch m.Role {
		case "system":
			// Carried in the top-level system field (req.SystemText).
			continue

		case "user":
			if m.ToolCallID != "" {
				if _, mediaErr := ai.ExtractLegacyImages("anthropic", ai.Message{Role: "tool", Media: m.Media, Images: m.Images}); mediaErr != nil {
					return nil, mediaErr
				}
				// User-with-ToolCallID is a tool result message.
				block := stepContentBlock{
					Type:      "tool_result",
					ToolUseID: m.ToolCallID,
					Content:   json.RawMessage(strconvJSONString(m.Content)),
				}
				blocks := []stepContentBlock{block}
				raw, err := json.Marshal(blocks)
				if err != nil {
					return nil, ai.NewAIError(ai.CodeInternal,
						fmt.Sprintf("anthropic: failed to marshal tool_result content for messages[%d]: %v", i, err), false)
				}
				apiReq.Messages = append(apiReq.Messages, stepMessage{Role: "user", Content: raw})
			} else if imgs, mediaErr := ai.ExtractLegacyImages("anthropic", m); mediaErr != nil {
				return nil, mediaErr
			} else if len(imgs) > 0 {
				// Vision input (M-STD-AI-VISION-INPUT): emit a content array with
				// an optional leading text block followed by one image block per
				// image. Anthropic requires raw base64 in data with media_type
				// separate.
				var blocks []stepContentBlock
				if m.Content != "" {
					blocks = append(blocks, stepContentBlock{Type: "text", Text: m.Content})
				}
				for _, img := range imgs {
					mediaType, data := splitDataURI(img.Source, img.Mime)
					blocks = append(blocks, stepContentBlock{
						Type: "image",
						Source: &stepImageSource{
							Type:      "base64",
							MediaType: mediaType,
							Data:      data,
						},
					})
				}
				raw, err := json.Marshal(blocks)
				if err != nil {
					return nil, ai.NewAIError(ai.CodeInternal,
						fmt.Sprintf("anthropic: failed to marshal user image content for messages[%d]: %v", i, err), false)
				}
				apiReq.Messages = append(apiReq.Messages, stepMessage{Role: "user", Content: raw})
			} else {
				raw, err := json.Marshal(m.Content)
				if err != nil {
					return nil, ai.NewAIError(ai.CodeInternal,
						fmt.Sprintf("anthropic: failed to marshal user content for messages[%d]: %v", i, err), false)
				}
				apiReq.Messages = append(apiReq.Messages, stepMessage{Role: "user", Content: raw})
			}

		case "tool":
			if _, mediaErr := ai.ExtractLegacyImages("anthropic", m); mediaErr != nil {
				return nil, mediaErr
			}
			// Tool-result feedback — Anthropic models this as a user message
			// with a content array containing a tool_result block.
			block := stepContentBlock{
				Type:      "tool_result",
				ToolUseID: m.ToolCallID,
				Content:   json.RawMessage(strconvJSONString(m.Content)),
			}
			blocks := []stepContentBlock{block}
			raw, err := json.Marshal(blocks)
			if err != nil {
				return nil, ai.NewAIError(ai.CodeInternal,
					fmt.Sprintf("anthropic: failed to marshal tool content for messages[%d]: %v", i, err), false)
			}
			apiReq.Messages = append(apiReq.Messages, stepMessage{Role: "user", Content: raw})

		case "assistant":
			if len(m.ToolCalls) == 0 {
				raw, err := json.Marshal(m.Content)
				if err != nil {
					return nil, ai.NewAIError(ai.CodeInternal,
						fmt.Sprintf("anthropic: failed to marshal assistant content for messages[%d]: %v", i, err), false)
				}
				apiReq.Messages = append(apiReq.Messages, stepMessage{Role: "assistant", Content: raw})
			} else {
				var blocks []stepContentBlock
				if m.Content != "" {
					blocks = append(blocks, stepContentBlock{Type: "text", Text: m.Content})
				}
				for j, tc := range m.ToolCalls {
					// Decode arguments string (JSON object) so we can
					// re-marshal as a JSON object on the wire — Anthropic
					// requires "input" to be an object, not a string.
					var input json.RawMessage
					if tc.Arguments == "" {
						input = json.RawMessage("{}")
					} else {
						var probe any
						if err := json.Unmarshal([]byte(tc.Arguments), &probe); err != nil {
							return nil, ai.NewAIError(ai.CodeInternal,
								fmt.Sprintf("anthropic: tool_call[%d].Arguments is not valid JSON for messages[%d]: %v", j, i, err), false)
						}
						input = json.RawMessage(tc.Arguments)
					}
					blocks = append(blocks, stepContentBlock{
						Type:  "tool_use",
						ID:    tc.ID,
						Name:  tc.Name,
						Input: input,
					})
				}
				raw, err := json.Marshal(blocks)
				if err != nil {
					return nil, ai.NewAIError(ai.CodeInternal,
						fmt.Sprintf("anthropic: failed to marshal assistant content for messages[%d]: %v", i, err), false)
				}
				apiReq.Messages = append(apiReq.Messages, stepMessage{Role: "assistant", Content: raw})
			}

		default:
			return nil, ai.NewAIError(ai.CodeInternal,
				fmt.Sprintf("anthropic: unknown message role %q at messages[%d]", m.Role, i), false)
		}
	}

	for i, ts := range req.Tools {
		var schema json.RawMessage
		if ts.Parameters == "" {
			schema = json.RawMessage(`{"type":"object"}`)
		} else {
			var probe any
			if err := json.Unmarshal([]byte(ts.Parameters), &probe); err != nil {
				return nil, ai.NewAIError(ai.CodeInternal,
					fmt.Sprintf("anthropic: tools[%d].Parameters is not valid JSON: %v", i, err), false)
			}
			schema = json.RawMessage(ts.Parameters)
		}
		apiReq.Tools = append(apiReq.Tools, stepToolDef{
			Name:        ts.Name,
			Description: ts.Description,
			InputSchema: schema,
		})
	}

	if err := applyStepMessageBreakpoints(apiReq, req.CacheBreakpoints); err != nil {
		return nil, ai.NewAIError(ai.CodeInternal,
			fmt.Sprintf("anthropic: failed to apply message cache breakpoints: %v", err), false)
	}

	warnIfCachePrefixTooSmall(req)

	return apiReq, nil
}

// strconvJSONString quotes s as a JSON string literal. Uses json.Marshal to
// guarantee correct escaping (newlines, quotes, control chars, unicode).
func strconvJSONString(s string) string {
	b, err := json.Marshal(s)
	if err != nil {
		// json.Marshal of a string only fails on invalid UTF-8 in pathological
		// cases. Fall back to a safe empty string — caller has already
		// committed to the wire shape.
		return `""`
	}
	return string(b)
}

// splitDataURI normalizes an image source into (mediaType, rawBase64) as
// required by Anthropic's image block: the base64 payload must be raw, with the
// media type carried separately. If source is a data URI
// ("data:<mime>;base64,<payload>"), the declared mime is preferred and the
// prefix is stripped. Otherwise source is treated as raw base64 and the
// fallback mime is used.
func splitDataURI(source, mime string) (mediaType, data string) {
	if strings.HasPrefix(source, "data:") {
		// data:<media_type>[;...];base64,<payload>
		if comma := strings.IndexByte(source, ','); comma >= 0 {
			meta := source[len("data:"):comma]
			payload := source[comma+1:]
			declared := meta
			if semi := strings.IndexByte(meta, ';'); semi >= 0 {
				declared = meta[:semi]
			}
			if declared != "" {
				return declared, payload
			}
			return mime, payload
		}
	}
	return mime, source
}

// mapStopReason converts Anthropic's stop_reason into the normalized
// ai.Response.FinishReason vocabulary. Empty input maps to "" (back-compat).
func mapStopReason(reason string) string {
	switch reason {
	case "end_turn", "stop_sequence":
		return "stop"
	case "tool_use":
		return "tool_calls"
	case "max_tokens":
		return "length"
	case "":
		return ""
	default:
		return "error"
	}
}
