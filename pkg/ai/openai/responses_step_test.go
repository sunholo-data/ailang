package openai

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/pkg/ai"
)

func TestDetectAPIType_GenerationParsed(t *testing.T) {
	c := NewClient("k")
	cases := []struct {
		model string
		want  APIType
	}{
		{"gpt-4o", APIChatCompletions},
		{"gpt-3.5-turbo", APIChatCompletions},
		{"gpt-5", APIResponses},
		{"gpt-5.6-luna", APIResponses},
		{"gpt-6-luna", APIResponses},
		{"gpt-6.1-terra", APIResponses},
		{"gpt-10-alpha", APIResponses},
		{"o1-preview", APIResponses},
		{"o3-mini", APIResponses},
		{"codex-mini", APIResponses},
	}
	for _, tc := range cases {
		if got := c.detectAPIType(tc.model); got != tc.want {
			t.Errorf("detectAPIType(%q) = %q, want %q", tc.model, got, tc.want)
		}
	}
}

func TestStep_GPT6Luna_RoutesToResponsesWithReasoningCarryOver(t *testing.T) {
	var gotPath string
	var gotBody string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		var raw json.RawMessage
		_ = json.NewDecoder(r.Body).Decode(&raw)
		gotBody = string(raw)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"id":"resp_1","object":"response","model":"gpt-6-luna","status":"completed",
			"output":[
				{"id":"rs_1","type":"reasoning","summary":[{"type":"summary_text","text":"thinking"}],"encrypted_content":"enc_abc"},
				{"type":"function_call","call_id":"call_42","name":"lookup","arguments":"{\"q\":\"hi\"}"}
			],
			"usage":{"input_tokens":20,"output_tokens":15,"total_tokens":35,"input_tokens_details":{"cached_tokens":5},"output_tokens_details":{"reasoning_tokens":6}}
		}`))
	}))
	defer srv.Close()

	c := NewClient("test-key", WithBaseURL(srv.URL))
	priorReason := json.RawMessage(`{"id":"rs_0","type":"reasoning","encrypted_content":"enc_prev"}`)
	resp, err := c.Step(context.Background(), &ai.Request{
		Model:        "gpt-6-luna",
		SystemPrompt: "be helpful",
		Messages: []ai.Message{
			{Role: "user", Content: "first"},
			{Role: "assistant", ReasoningItems: []json.RawMessage{priorReason}, ToolCalls: []ai.ToolCall{{ID: "c0", Name: "init", Arguments: "{}"}}},
			{Role: "tool", ToolCallID: "c0", Content: "ready"},
		},
		Tools: []ai.ToolSchema{{Name: "lookup", Description: "look up", Parameters: `{"type":"object","properties":{"q":{"type":"string"}}}`}},
	})
	if err != nil {
		t.Fatalf("Step(gpt-6-luna): %v", err)
	}
	if gotPath != "/responses" {
		t.Errorf("path = %q, want /responses", gotPath)
	}
	for _, want := range []string{`"store":false`, `"include":["reasoning.encrypted_content"]`, `"enc_prev"`, `"call_id":"c0"`, `"type":"function_call_output"`} {
		if !strings.Contains(gotBody, want) {
			t.Errorf("request body missing %s: %s", want, gotBody)
		}
	}
	if resp.FinishReason != "tool_calls" || len(resp.ToolCalls) != 1 || resp.ToolCalls[0].ID != "call_42" {
		t.Errorf("tool calls = %+v, finish = %q", resp.ToolCalls, resp.FinishReason)
	}
	// Disjoint OutputTokens / ReasonTokens contract (pkg/ai/provider.go).
	if resp.OutputTokens != 9 || resp.ReasonTokens != 6 || resp.CacheReadInputTokens != 5 {
		t.Errorf("tokens out/reason/cache = %d/%d/%d, want 9/6/5", resp.OutputTokens, resp.ReasonTokens, resp.CacheReadInputTokens)
	}
	if len(resp.ReasoningItems) != 1 || !strings.Contains(string(resp.ReasoningItems[0]), `"enc_abc"`) {
		t.Errorf("ReasoningItems = %s, want encrypted reasoning item rs_1", resp.ReasoningItems)
	}
}

func TestStreamStep_GPT6Luna_ResponsesSSE(t *testing.T) {
	var gotPath string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = w.Write([]byte(strings.Join([]string{
			`data: {"type":"response.reasoning_summary_text.delta","delta":"hm"}`,
			`data: {"type":"response.output_text.delta","delta":"ok"}`,
			`data: {"type":"response.output_item.done","item":{"id":"rs_9","type":"reasoning","encrypted_content":"enc_9"}}`,
			`data: {"type":"response.output_item.done","item":{"type":"function_call","call_id":"c9","name":"ping","arguments":"{}"}}`,
			`data: {"type":"response.completed","response":{"model":"gpt-6-luna","status":"completed","usage":{"input_tokens":10,"output_tokens":8,"total_tokens":18,"output_tokens_details":{"reasoning_tokens":3}}}}`,
			"",
		}, "\n\n")))
	}))
	defer srv.Close()

	var chunks int
	var usage ai.StreamUsage
	resp, err := NewClient("k", WithBaseURL(srv.URL)).StreamStep(context.Background(), &ai.Request{
		Model:    "gpt-6-luna",
		Messages: []ai.Message{{Role: "user", Content: "go"}},
	}, func(c ai.StreamChunk) {
		chunks++
		if u, ok := c.(ai.StreamUsage); ok {
			usage = u
		}
	})
	if err != nil {
		t.Fatalf("StreamStep(gpt-6-luna): %v", err)
	}
	if gotPath != "/responses" {
		t.Errorf("path = %q, want /responses", gotPath)
	}
	if resp.Text != "ok" || resp.Reasoning != "hm" || resp.FinishReason != "tool_calls" || len(resp.ToolCalls) != 1 {
		t.Errorf("resp = %+v", resp)
	}
	if resp.OutputTokens != 5 || resp.ReasonTokens != 3 || usage.OutputTokens != 5 || usage.ReasoningTokens != 3 {
		t.Errorf("disjoint tokens wrong: resp=%d/%d usage=%d/%d", resp.OutputTokens, resp.ReasonTokens, usage.OutputTokens, usage.ReasoningTokens)
	}
	if len(resp.ReasoningItems) != 1 || !strings.Contains(string(resp.ReasoningItems[0]), `"enc_9"`) {
		t.Errorf("ReasoningItems = %s", resp.ReasoningItems)
	}
	if chunks != 3 {
		t.Errorf("chunks = %d, want 3", chunks)
	}
}

func TestResponsesStepRejectsMalformedOutputItems(t *testing.T) {
	for _, item := range []string{
		`null`,
		`{}`,
		`{"type":"reasoning","encrypted_content":42}`,
		`{"type":"function_call","arguments":{}}`,
	} {
		t.Run(item, func(t *testing.T) {
			body := `{"output":[` + item + `]}`
			resp, err := ParseResponsesStepResponse([]byte(body), "gpt-6-luna")
			if resp != nil || err == nil || err.Code != ai.CodeProtocolError || err.Retryable {
				t.Errorf("Step got (%+v, %v), want non-retryable protocol error", resp, err)
			}

			stream := "data: " + `{"type":"response.output_item.done","item":` + item + `}` + "\n\n" +
				"data: " + `{"type":"response.completed","response":{}}` + "\n\n"
			resp, err = ParseResponsesStepSSEStream(strings.NewReader(stream), "gpt-6-luna", nil)
			if resp != nil || err == nil || err.Code != ai.CodeProtocolError || err.Retryable {
				t.Errorf("StreamStep got (%+v, %v), want non-retryable protocol error", resp, err)
			}
		})
	}
}

func TestResponsesStepIgnoresUnknownItemShapes(t *testing.T) {
	// Future item kinds need not use the assistant message content schema.
	const item = `{"type":"future_item","content":"opaque"}`
	body := `{"output":[` + item + `]}`
	if _, err := ParseResponsesStepResponse([]byte(body), "gpt-6-luna"); err != nil {
		t.Fatal(err)
	}
	stream := "data: " + `{"type":"response.output_item.done","item":` + item + `}` + "\n\n" +
		"data: " + `{"type":"response.completed","response":{}}` + "\n\n"
	if _, err := ParseResponsesStepSSEStream(strings.NewReader(stream), "gpt-6-luna", nil); err != nil {
		t.Fatal(err)
	}
}

func TestResponsesStepMissingStreamItem(t *testing.T) {
	stream := "data: " + `{"type":"response.output_item.done"}` + "\n\n" +
		"data: " + `{"type":"response.completed","response":{}}` + "\n\n"
	resp, err := ParseResponsesStepSSEStream(strings.NewReader(stream), "gpt-6-luna", nil)
	if resp != nil || err == nil || err.Code != ai.CodeProtocolError || err.Retryable {
		t.Fatalf("got (%+v, %v), want non-retryable protocol error", resp, err)
	}
}

func TestResponsesStreamRefusal(t *testing.T) {
	const item = `{"type":"message","role":"assistant","content":[{"type":"refusal","refusal":"blocked"}]}`
	const done = "data: " + `{"type":"response.completed","response":{"output":[` + item + `]}}` + "\n"
	const delta = "data: " + `{"type":"response.refusal.delta","delta":"blocked"}` + "\n"
	const final = "data: " + `{"type":"response.refusal.done","refusal":"blocked"}` + "\n"
	const message = "data: " + `{"type":"response.output_item.done","item":` + item + `}` + "\n"
	const end = "data: " + `{"type":"response.completed","response":{}}` + "\n"
	for name, stream := range map[string]string{
		"delta":    delta + end,
		"final":    final + end,
		"message":  message + end,
		"terminal": done,
		"repeated": delta + final + message + done,
	} {
		t.Run(name, func(t *testing.T) {
			got, err := ParseResponsesStepSSEStream(strings.NewReader(stream), "gpt-6-luna", nil)
			if got != nil || err == nil || err.Code != ai.CodeContentFilter || err.Retryable || strings.Count(err.Message, "blocked") != 1 {
				t.Fatalf("got %+v, %v, want one non-retryable refusal", got, err)
			}
		})
	}
}

func TestResponsesStepIncompleteFilter(t *testing.T) {
	const body = `{"status":"incomplete","incomplete_details":{"reason":"content_filter"},"usage":{"input_tokens":7}}`
	got, err := ParseResponsesStepResponse([]byte(body), "test")
	if got != nil || err == nil || err.Code != ai.CodeContentFilter || err.Retryable {
		t.Errorf("non-streaming got %+v, %v, want non-retryable filter", got, err)
	}
	stream := "data: " + `{"type":"response.incomplete","response":` + body + `}` + "\n"
	var input int
	got, err = ParseResponsesStepSSEStream(strings.NewReader(stream), "test", func(chunk ai.StreamChunk) {
		if u, ok := chunk.(ai.StreamUsage); ok {
			input = u.InputTokens
		}
	})
	if got != nil || err == nil || err.Code != ai.CodeContentFilter || err.Retryable || input != 7 {
		t.Errorf("streaming got %+v, %v, input=%d, want non-retryable filter after usage", got, err, input)
	}
}

func TestResponsesStreamFailureAfterRefusal(t *testing.T) {
	const stream = "data: " + `{"type":"response.refusal.done","refusal":"blocked"}` + "\n" +
		"data: " + `{"type":"response.failed","response":{"error":{"code":"server_error","message":"failed"}}}` + "\n"
	got, err := ParseResponsesStepSSEStream(strings.NewReader(stream), "test", nil)
	if got != nil || err == nil || err.Code != ai.CodeProtocolError || !strings.Contains(err.Message, "server_error") {
		t.Fatalf("got %+v, %v, want server error", got, err)
	}
}

func TestResponsesTerminalItems(t *testing.T) {
	const reasoning = `{"type":"reasoning","id":"r","encrypted_content":"opaque","extra":42}`
	const first = `{"type":"function_call","call_id":"c1","name":"read","arguments":"{}"}`
	const second = `{"type":"function_call","call_id":"c2","name":"write","arguments":"{\"n\":2}"}`
	const done = "data: " + `{"type":"response.output_item.done","item":` + reasoning + "}" + "\n" +
		"data: " + `{"type":"response.output_item.done","item":` + first + "}" + "\n"
	const final = "data: " + `{"type":"response.completed","response":{"output":[` + reasoning + "," + first + "," + second + "]}}\n"
	for name, stream := range map[string]string{
		"terminal only":       final,
		"partial item events": done + final,
	} {
		t.Run(name, func(t *testing.T) {
			got, err := ParseResponsesStepSSEStream(strings.NewReader(stream), "gpt-6-luna", nil)
			if err != nil {
				t.Fatal(err)
			}
			if got.FinishReason != "tool_calls" || len(got.ToolCalls) != 2 || got.ToolCalls[0].ID != "c1" ||
				got.ToolCalls[1].ID != "c2" || got.ToolCalls[1].Name != "write" || got.ToolCalls[1].Arguments != `{"n":2}` {
				t.Errorf("finish=%q calls=%+v", got.FinishReason, got.ToolCalls)
			}
			if len(got.ReasoningItems) != 1 || string(got.ReasoningItems[0]) != reasoning {
				t.Errorf("reasoning=%s", got.ReasoningItems)
			}
		})
	}
}

func TestResponsesIncompleteSnapshotDoesNotPromotePartialCall(t *testing.T) {
	const stream = `data: {"type":"response.incomplete","response":{"output":[{"type":"function_call","status":"incomplete","call_id":"c","name":"read","arguments":"{"}]}}`
	got, err := ParseResponsesStepSSEStream(strings.NewReader(stream), "test", nil)
	if err != nil || got.FinishReason != "length" || len(got.ToolCalls) != 0 {
		t.Fatalf("got %+v, %v, want length without a callable tool", got, err)
	}
}

func TestResponsesCompletedSnapshotRejectsUnfinishedCall(t *testing.T) {
	const stream = `data: {"type":"response.completed","response":{"output":[{"type":"function_call","status":"incomplete","call_id":"c","name":"read","arguments":"{"}]}}`
	got, err := ParseResponsesStepSSEStream(strings.NewReader(stream), "test", nil)
	if got != nil || err == nil || err.Code != ai.CodeProtocolError || err.Retryable {
		t.Fatalf("got %+v, %v, want non-retryable protocol error", got, err)
	}
}
