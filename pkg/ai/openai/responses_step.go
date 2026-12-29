package openai

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/sunholo-data/ailang/pkg/ai"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"
)

// responsesStepRequest is the /v1/responses wire shape for multi-turn tool
// steps (gpt-5*, gpt-6*, o1*, o3*, codex). Always sends store:false and
// include:["reasoning.encrypted_content"] so reasoning items carry across
// stateless tool turns.
type responsesStepRequest struct {
	Model             string              `json:"model"`
	Input             []any               `json:"input"`
	Tools             []responsesToolDef  `json:"tools,omitempty"`
	ToolChoice        string              `json:"tool_choice,omitempty"`
	ParallelToolCalls *bool               `json:"parallel_tool_calls,omitempty"`
	Reasoning         *responsesReasoning `json:"reasoning,omitempty"`
	Include           []string            `json:"include,omitempty"`
	MaxOutputTokens   int                 `json:"max_output_tokens,omitempty"`
	Temperature       float64             `json:"temperature,omitempty"`
	Stream            bool                `json:"stream,omitempty"`
	Store             bool                `json:"store"`
}

type responsesToolDef struct {
	Type        string          `json:"type"`
	Name        string          `json:"name"`
	Description string          `json:"description,omitempty"`
	Parameters  json.RawMessage `json:"parameters"`
	Strict      bool            `json:"strict"`
}

type responsesContentPart struct {
	Type     string `json:"type"`
	Text     string `json:"text,omitempty"`
	ImageURL string `json:"image_url,omitempty"`
}

type responsesMessageItem struct {
	Type    string                 `json:"type"`
	Role    string                 `json:"role"`
	Content []responsesContentPart `json:"content"`
}

type responsesFunctionCallItem struct {
	Type      string `json:"type"`
	CallID    string `json:"call_id"`
	Name      string `json:"name"`
	Arguments string `json:"arguments"`
}

type responsesFunctionOutputItem struct {
	Type   string `json:"type"`
	CallID string `json:"call_id"`
	Output string `json:"output"`
}

// BuildResponsesStepRequest translates an ai.Request into a /v1/responses
// request body carrying reasoning items and tool schemas.
func BuildResponsesStepRequest(req *ai.Request, reasoning ai.ReasoningDecision, stream bool) (*responsesStepRequest, *ai.AIError) {
	out := &responsesStepRequest{
		Model:   req.Model,
		Include: []string{"reasoning.encrypted_content"},
		Stream:  stream,
		Store:   false,
	}
	if req.MaxTokens > 0 {
		out.MaxOutputTokens = req.MaxTokens
	}
	if req.Temperature > 0 {
		out.Temperature = req.Temperature
	}
	if reasoning.Kind == ai.ReasoningEffortKind {
		effort := reasoning.Effort
		if effort == ai.ReasoningEffortOff {
			effort = "none"
		}
		out.Reasoning = &responsesReasoning{Effort: effort}
	}

	hasSystem := false
	for _, m := range req.Messages {
		if m.Role == "system" {
			hasSystem = true
			break
		}
	}
	if req.SystemPrompt != "" && !hasSystem {
		out.Input = append(out.Input, responsesMessageItem{
			Type:    "message",
			Role:    "developer",
			Content: []responsesContentPart{{Type: "input_text", Text: req.SystemPrompt}},
		})
	}

	msgs := req.Messages
	if len(msgs) == 0 && req.UserPrompt != "" {
		msgs = []ai.Message{{Role: "user", Content: req.UserPrompt}}
	}

	for i, m := range msgs {
		switch m.Role {
		case "system":
			out.Input = append(out.Input, responsesMessageItem{
				Type:    "message",
				Role:    "developer",
				Content: []responsesContentPart{{Type: "input_text", Text: m.Content}},
			})
		case "user":
			if m.ToolCallID != "" {
				out.Input = append(out.Input, responsesFunctionOutputItem{
					Type:   "function_call_output",
					CallID: m.ToolCallID,
					Output: m.Content,
				})
				continue
			}
			imgs, mediaErr := ai.ExtractLegacyImages("openai", m)
			if mediaErr != nil {
				return nil, mediaErr
			}
			parts := make([]responsesContentPart, 0, len(imgs)+1)
			if m.Content != "" || len(imgs) == 0 {
				parts = append(parts, responsesContentPart{Type: "input_text", Text: m.Content})
			}
			for _, img := range imgs {
				parts = append(parts, responsesContentPart{
					Type:     "input_image",
					ImageURL: toDataURI(img.Source, img.Mime),
				})
			}
			out.Input = append(out.Input, responsesMessageItem{
				Type:    "message",
				Role:    "user",
				Content: parts,
			})
		case "tool":
			if _, mediaErr := ai.ExtractLegacyImages("openai", m); mediaErr != nil {
				return nil, mediaErr
			}
			out.Input = append(out.Input, responsesFunctionOutputItem{
				Type:   "function_call_output",
				CallID: m.ToolCallID,
				Output: m.Content,
			})
		case "assistant":
			for _, rawItem := range m.ReasoningItems {
				if len(rawItem) > 0 {
					out.Input = append(out.Input, rawItem)
				}
			}
			if m.Content != "" {
				out.Input = append(out.Input, responsesMessageItem{
					Type:    "message",
					Role:    "assistant",
					Content: []responsesContentPart{{Type: "output_text", Text: m.Content}},
				})
			}
			for _, tc := range m.ToolCalls {
				args := tc.Arguments
				if args == "" {
					args = "{}"
				}
				out.Input = append(out.Input, responsesFunctionCallItem{
					Type:      "function_call",
					CallID:    tc.ID,
					Name:      tc.Name,
					Arguments: args,
				})
			}
		default:
			return nil, ai.NewAIError(ai.CodeInternal,
				fmt.Sprintf("openai: unknown message role %q at messages[%d]", m.Role, i), false)
		}
	}

	for i, ts := range req.Tools {
		var schema json.RawMessage
		if ts.Parameters == "" {
			schema = json.RawMessage(`{"type":"object","properties":{}}`)
		} else {
			var probe any
			if err := json.Unmarshal([]byte(ts.Parameters), &probe); err != nil {
				return nil, ai.NewAIError(ai.CodeInternal,
					fmt.Sprintf("openai: tools[%d].Parameters is not valid JSON: %v", i, err), false)
			}
			schema = json.RawMessage(ts.Parameters)
		}
		out.Tools = append(out.Tools, responsesToolDef{
			Type:        "function",
			Name:        ts.Name,
			Description: ts.Description,
			Parameters:  schema,
			Strict:      false,
		})
	}
	if len(out.Tools) > 0 {
		t := true
		out.ParallelToolCalls = &t
		out.ToolChoice = "auto"
	}

	return out, nil
}

func (c *Client) stepResponses(ctx context.Context, req *ai.Request, reasoning ai.ReasoningDecision, span trace.Span) (*ai.Response, error) {
	apiReq, aiErr := BuildResponsesStepRequest(req, reasoning, false)
	if aiErr != nil {
		ai.RecordSpanError(span, aiErr)
		return nil, aiErr
	}
	jsonBody, err := json.Marshal(apiReq)
	if err != nil {
		e := ai.NewAIError(ai.CodeInternal, fmt.Sprintf("openai: failed to marshal responses request: %v", err), false)
		ai.RecordSpanError(span, e)
		return nil, e
	}
	url := c.baseURL + "/responses"
	res, err := ai.DoJSON(ctx, ai.JSONCall{
		Provider: "openai",
		Client:   c.httpClient,
		URL:      url,
		Headers:  c.authHeader(),
		Body:     jsonBody,
	}, nil)
	if res != nil {
		span.SetAttributes(attribute.Int("http.status_code", res.StatusCode))
		logAIWire(url, jsonBody, res.Body)
	}
	if err != nil {
		e := ai.ClassifyError(err)
		ai.RecordSpanError(span, e)
		return nil, e
	}
	out, parseErr := ParseResponsesStepResponse(res.Body, req.Model)
	if parseErr != nil {
		ai.RecordSpanError(span, parseErr)
		return nil, parseErr
	}
	span.SetAttributes(
		attribute.Int("ai.tokens_in", out.InputTokens),
		attribute.Int("ai.tokens_out", out.OutputTokens),
		attribute.Int("ai.reasoning_tokens", out.ReasonTokens),
		attribute.Int("ai.tool_calls", len(out.ToolCalls)),
		attribute.String("ai.finish_reason", out.FinishReason),
	)
	return out, nil
}

func (c *Client) streamStepResponses(ctx context.Context, req *ai.Request, reasoning ai.ReasoningDecision, onChunk func(ai.StreamChunk), span trace.Span) (*ai.Response, error) {
	apiReq, aiErr := BuildResponsesStepRequest(req, reasoning, true)
	if aiErr != nil {
		ai.RecordSpanError(span, aiErr)
		return nil, aiErr
	}
	jsonBody, err := json.Marshal(apiReq)
	if err != nil {
		e := ai.NewAIError(ai.CodeInternal, fmt.Sprintf("openai: failed to marshal responses stream request: %v", err), false)
		ai.RecordSpanError(span, e)
		return nil, e
	}
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/responses", bytes.NewReader(jsonBody))
	if err != nil {
		e := ai.ClassifyError(err)
		ai.RecordSpanError(span, e)
		return nil, e
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Accept", "text/event-stream")
	httpReq.Header.Set("Authorization", "Bearer "+c.apiKey)

	httpResp, err := c.httpClient.Do(httpReq)
	if err != nil {
		e := ai.ClassifyError(err)
		ai.RecordSpanError(span, e)
		return nil, e
	}
	defer func() { _ = httpResp.Body.Close() }()

	span.SetAttributes(attribute.Int("http.status_code", httpResp.StatusCode))
	if httpResp.StatusCode < 200 || httpResp.StatusCode >= 300 {
		body, _ := io.ReadAll(httpResp.Body)
		e := ClassifyChatHTTPErrorFor("openai", httpResp.StatusCode, body)
		ai.RecordSpanError(span, e)
		return nil, e
	}

	out, parseErr := ParseResponsesStepSSEStream(httpResp.Body, req.Model, onChunk)
	if parseErr != nil {
		ai.RecordSpanError(span, parseErr)
		return nil, parseErr
	}
	span.SetAttributes(
		attribute.Int("ai.tokens_in", out.InputTokens),
		attribute.Int("ai.tokens_out", out.OutputTokens),
		attribute.Int("ai.reasoning_tokens", out.ReasonTokens),
		attribute.Int("ai.tool_calls", len(out.ToolCalls)),
		attribute.String("ai.finish_reason", out.FinishReason),
	)
	return out, nil
}

// Decode the discriminator first so new item kinds can have their own wire
// shapes. Dropping a malformed known item can lose a tool call or the
// encrypted reasoning needed to continue the next turn.
func decodeResponsesStepItem(raw json.RawMessage) (responsesOutputItem, *ai.AIError) {
	var header struct {
		Type string `json:"type"`
	}
	if err := json.Unmarshal(raw, &header); err != nil {
		return responsesOutputItem{}, ai.NewAIError(ai.CodeProtocolError,
			fmt.Sprintf("openai: invalid responses output item: %v", err), false)
	}

	var item responsesOutputItem
	switch header.Type {
	case "":
		return item, ai.NewAIError(ai.CodeProtocolError, "openai: missing responses output item type", false)
	case "message", "reasoning", "function_call":
		if err := json.Unmarshal(raw, &item); err != nil {
			return responsesOutputItem{}, ai.NewAIError(ai.CodeProtocolError,
				fmt.Sprintf("openai: invalid %s output item: %v", header.Type, err), false)
		}
	default:
		item.Type = header.Type
	}
	return item, nil
}

// ParseResponsesStepResponse decodes a non-streaming /v1/responses body into
// an ai.Response with disjoint OutputTokens/ReasonTokens and carried-over
// ReasoningItems.
func ParseResponsesStepResponse(body []byte, requestedModel string) (*ai.Response, *ai.AIError) {
	var raw struct {
		Model             string               `json:"model"`
		Status            string               `json:"status"`
		IncompleteDetails *responsesIncomplete `json:"incomplete_details,omitempty"`
		Output            []json.RawMessage    `json:"output"`
		Usage             responsesUsage       `json:"usage"`
	}
	if err := json.Unmarshal(body, &raw); err != nil {
		return nil, ai.NewAIError(ai.CodeProtocolError,
			fmt.Sprintf("openai: failed to parse responses body: %v", err), false)
	}
	var textParts []string
	var refusalParts []string
	var reasoningParts []string
	var reasoningItems []json.RawMessage
	var toolCalls []ai.ToolCall

	for _, rawItem := range raw.Output {
		item, err := decodeResponsesStepItem(rawItem)
		if err != nil {
			return nil, err
		}
		switch item.Type {
		case "reasoning":
			reasoningItems = append(reasoningItems, append(json.RawMessage(nil), rawItem...))
			for _, s := range item.Summary {
				if s.Text != "" {
					reasoningParts = append(reasoningParts, s.Text)
				}
			}
		case "message":
			if item.Role == "assistant" {
				for _, c := range item.Content {
					switch c.Type {
					case "output_text":
						textParts = append(textParts, c.Text)
					case "refusal":
						r := c.Refusal
						if r == "" {
							r = c.Text
						}
						refusalParts = append(refusalParts, r)
					}
				}
			}
		case "function_call":
			args := item.Arguments
			if args == "" {
				args = "{}"
			}
			toolCalls = append(toolCalls, ai.ToolCall{
				ID:        item.CallID,
				Name:      item.Name,
				Arguments: args,
			})
		}
	}

	if len(refusalParts) > 0 {
		if e := ClassifyRefusal("openai", "refusal", strings.Join(refusalParts, "\n")); e != nil {
			return nil, e
		}
	}

	model := raw.Model
	if model == "" {
		model = requestedModel
	}
	reasoningTokens := raw.Usage.OutputDetails.ReasoningTokens
	outputTokens := raw.Usage.OutputTokens
	if reasoningTokens > 0 {
		outputTokens = max(outputTokens-reasoningTokens, 0)
	}
	finish := "stop"
	if len(toolCalls) > 0 {
		finish = "tool_calls"
	}
	if raw.Status == "incomplete" {
		finish = "length"
		if raw.IncompleteDetails != nil && raw.IncompleteDetails.Reason != "" && raw.IncompleteDetails.Reason != "max_output_tokens" {
			finish = raw.IncompleteDetails.Reason
		}
	}
	return &ai.Response{
		Text:                 strings.Join(textParts, "\n"),
		Reasoning:            strings.Join(reasoningParts, ""),
		ReasoningItems:       reasoningItems,
		InputTokens:          raw.Usage.InputTokens,
		CacheReadInputTokens: raw.Usage.InputDetails.CachedTokens,
		OutputTokens:         outputTokens,
		ReasonTokens:         reasoningTokens,
		TotalTokens:          raw.Usage.TotalTokens,
		Model:                model,
		ToolCalls:            toolCalls,
		FinishReason:         finish,
	}, nil
}

// ParseResponsesStepSSEStream consumes a /v1/responses SSE stream into an
// ai.Response with disjoint OutputTokens/ReasonTokens and carried-over
// ReasoningItems.
func ParseResponsesStepSSEStream(body io.Reader, requestedModel string, onChunk func(ai.StreamChunk)) (*ai.Response, *ai.AIError) {
	out := &ai.Response{Model: requestedModel, RequestedModel: requestedModel}
	var text, reasoning strings.Builder
	var refusalParts []string
	terminal := false

	sc := bufio.NewScanner(body)
	sc.Buffer(make([]byte, 0, 64*1024), 16*1024*1024)
	for sc.Scan() {
		line := strings.TrimSuffix(sc.Text(), "\r")
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		payload := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if payload == "" || payload == "[DONE]" {
			continue
		}
		var ev struct {
			Type     string          `json:"type"`
			Delta    string          `json:"delta"`
			Refusal  string          `json:"refusal"`
			Code     string          `json:"code"`
			Message  string          `json:"message"`
			Item     json.RawMessage `json:"item"`
			Response *struct {
				Model             string               `json:"model"`
				Status            string               `json:"status"`
				IncompleteDetails *responsesIncomplete `json:"incomplete_details"`
				Error             *struct {
					Code    string `json:"code"`
					Message string `json:"message"`
				} `json:"error"`
				Usage *responsesUsage `json:"usage"`
			} `json:"response"`
		}
		if err := json.Unmarshal([]byte(payload), &ev); err != nil {
			return nil, ai.NewAIError(ai.CodeProtocolError,
				fmt.Sprintf("openai: bad responses stream event: %v", err), false)
		}
		switch ev.Type {
		case "response.output_text.delta":
			text.WriteString(ev.Delta)
			if onChunk != nil && ev.Delta != "" {
				onChunk(ai.StreamContentDelta{Text: ev.Delta})
			}
		case "response.refusal.delta":
			if ev.Delta != "" {
				refusalParts = append(refusalParts, ev.Delta)
			}
		case "response.reasoning_summary_text.delta", "response.reasoning_text.delta":
			reasoning.WriteString(ev.Delta)
			if onChunk != nil && ev.Delta != "" {
				onChunk(ai.StreamThinkingDelta{Text: ev.Delta})
			}
		case "response.output_item.done":
			item, err := decodeResponsesStepItem(ev.Item)
			if err != nil {
				return nil, err
			}
			switch item.Type {
			case "function_call":
				args := item.Arguments
				if args == "" {
					args = "{}"
				}
				out.ToolCalls = append(out.ToolCalls, ai.ToolCall{
					ID:        item.CallID,
					Name:      item.Name,
					Arguments: args,
				})
			case "reasoning":
				out.ReasoningItems = append(out.ReasoningItems, append(json.RawMessage(nil), ev.Item...))
			}
		case "error":
			return nil, ai.NewAIError(ai.CodeProtocolError, fmt.Sprintf("openai: responses stream error %s: %s", ev.Code, ev.Message), true)
		case "response.failed":
			msg := "response failed"
			if ev.Response != nil && ev.Response.Error != nil {
				msg = ev.Response.Error.Code + ": " + ev.Response.Error.Message
			}
			return nil, ai.NewAIError(ai.CodeProtocolError, "openai: "+msg, true)
		case "response.completed", "response.incomplete":
			terminal = true
			out.FinishReason = "stop"
			if len(out.ToolCalls) > 0 {
				out.FinishReason = "tool_calls"
			}
			if ev.Response != nil {
				if ev.Response.Model != "" {
					out.Model = ev.Response.Model
				}
				if ev.Type == "response.incomplete" || ev.Response.Status == "incomplete" {
					out.FinishReason = "length"
					if d := ev.Response.IncompleteDetails; d != nil && d.Reason != "" && d.Reason != "max_output_tokens" {
						out.FinishReason = d.Reason
					}
				}
				if u := ev.Response.Usage; u != nil {
					reasoningTokens := u.OutputDetails.ReasoningTokens
					outputTokens := u.OutputTokens
					if reasoningTokens > 0 {
						outputTokens = max(outputTokens-reasoningTokens, 0)
					}
					out.InputTokens = u.InputTokens
					out.OutputTokens = outputTokens
					out.ReasonTokens = reasoningTokens
					out.TotalTokens = u.TotalTokens
					out.CacheReadInputTokens = u.InputDetails.CachedTokens
					if onChunk != nil {
						onChunk(ai.StreamUsage{
							InputTokens:          out.InputTokens,
							OutputTokens:         out.OutputTokens,
							ReasoningTokens:      out.ReasonTokens,
							CacheReadInputTokens: out.CacheReadInputTokens,
						})
					}
				}
			}
		}
	}
	if err := sc.Err(); err != nil {
		return nil, ai.ClassifyError(err)
	}
	if len(refusalParts) > 0 {
		if e := ClassifyRefusal("openai", "refusal", strings.Join(refusalParts, "")); e != nil {
			return nil, e
		}
	}
	if !terminal {
		return nil, ai.NewAIError(ai.CodeProtocolError, "openai: responses stream ended without response.completed", true)
	}
	out.Text = text.String()
	out.Reasoning = reasoning.String()
	return out, nil
}
