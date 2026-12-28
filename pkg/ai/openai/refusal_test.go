package openai

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/pkg/ai"
)

func TestClassifyRefusal(t *testing.T) {
	tests := []struct {
		name         string
		finishReason string
		refusalText  string
		wantNil      bool
		wantMsg      string
	}{
		{
			name:         "ordinary stop passes through",
			finishReason: "stop",
			refusalText:  "",
			wantNil:      true,
		},
		{
			name:         "ordinary length passes through",
			finishReason: "length",
			refusalText:  "",
			wantNil:      true,
		},
		{
			name:         "ordinary tool_calls passes through",
			finishReason: "tool_calls",
			refusalText:  "",
			wantNil:      true,
		},
		{
			name:         "content_filter with refusal text",
			finishReason: "content_filter",
			refusalText:  "blocked fixture",
			wantMsg:      `openai: model refused (finish_reason=content_filter, refusal="blocked fixture")`,
		},
		{
			name:         "content_filter without refusal text",
			finishReason: "content_filter",
			refusalText:  "",
			wantMsg:      `openai: model refused (finish_reason=content_filter)`,
		},
		{
			name:         "refusal text with stop finish_reason",
			finishReason: "stop",
			refusalText:  "I cannot comply with that request.",
			wantMsg:      `openai: model refused (finish_reason=stop, refusal="I cannot comply with that request.")`,
		},
		{
			name:         "refusal text with empty finish_reason",
			finishReason: "",
			refusalText:  "policy block",
			wantMsg:      `openai: model refused (refusal="policy block")`,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := ClassifyRefusal("openai", tc.finishReason, tc.refusalText)
			if tc.wantNil {
				if got != nil {
					t.Fatalf("ClassifyRefusal() = %+v, want nil", got)
				}
				return
			}
			if got == nil {
				t.Fatal("ClassifyRefusal() = nil, want *ai.AIError")
			}
			if got.Code != ai.CodeContentFilter {
				t.Errorf("Code = %q, want %q", got.Code, ai.CodeContentFilter)
			}
			if got.Retryable {
				t.Error("Retryable = true, want false")
			}
			if got.Message != tc.wantMsg {
				t.Errorf("Message = %q, want %q", got.Message, tc.wantMsg)
			}
			if ai.ShouldRetry(got) {
				t.Error("ai.ShouldRetry(got) = true, want false")
			}
		})
	}
}

func TestStep_RefusalAndContentFilter(t *testing.T) {
	tests := []struct {
		name         string
		body         string
		wantContains []string
	}{
		{
			name: "reporter fixture: refusal + content_filter",
			body: `{"id":"chatcmpl-x","object":"chat.completion","model":"gpt-5",
				"choices":[{"index":0,"message":{"role":"assistant","content":"","refusal":"blocked fixture"},"finish_reason":"content_filter"}],
				"usage":{"prompt_tokens":2,"completion_tokens":0,"total_tokens":2}}`,
			wantContains: []string{"finish_reason=content_filter", `refusal="blocked fixture"`},
		},
		{
			name: "content_filter only without refusal text",
			body: `{"id":"chatcmpl-cf","object":"chat.completion","model":"gpt-5",
				"choices":[{"index":0,"message":{"role":"assistant","content":""},"finish_reason":"content_filter"}],
				"usage":{"prompt_tokens":5,"completion_tokens":0,"total_tokens":5}}`,
			wantContains: []string{"finish_reason=content_filter"},
		},
		{
			name: "refusal with stop finish_reason",
			body: `{"id":"chatcmpl-rs","object":"chat.completion","model":"gpt-5",
				"choices":[{"index":0,"message":{"role":"assistant","content":null,"refusal":"I cannot assist with that."},"finish_reason":"stop"}],
				"usage":{"prompt_tokens":4,"completion_tokens":6,"total_tokens":10}}`,
			wantContains: []string{"finish_reason=stop", `refusal="I cannot assist with that."`},
		},
		{
			name: "refusal not mis-lifted into Hermes tool_calls",
			body: `{"id":"chatcmpl-rh","object":"chat.completion","model":"gpt-5",
				"choices":[{"index":0,"message":{"role":"assistant","content":"<tool_call>{\"name\":\"run\",\"arguments\":{}}</tool_call>","refusal":"blocked"},"finish_reason":"content_filter"}],
				"usage":{"prompt_tokens":3,"completion_tokens":1,"total_tokens":4}}`,
			wantContains: []string{"finish_reason=content_filter", `refusal="blocked"`},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				writeCannedChatResponse(w, tc.body)
			}))
			defer server.Close()

			client := NewClient("test-key", WithBaseURL(server.URL), WithAPIType(APIChatCompletions))
			resp, err := client.Step(context.Background(), &ai.Request{
				Model:    "gpt-5",
				Messages: []ai.Message{{Role: "user", Content: "x"}},
			})
			if resp != nil {
				t.Fatalf("resp = %+v, want nil", resp)
			}
			var aiErr *ai.AIError
			if !errors.As(err, &aiErr) {
				t.Fatalf("err = %T (%v), want *ai.AIError", err, err)
			}
			if aiErr.Code != ai.CodeContentFilter {
				t.Errorf("Code = %q, want %q", aiErr.Code, ai.CodeContentFilter)
			}
			if aiErr.Retryable {
				t.Error("Retryable = true, want false")
			}
			if ai.ShouldRetry(err) {
				t.Error("ai.ShouldRetry(err) = true, want false")
			}
			for _, sub := range tc.wantContains {
				if !strings.Contains(aiErr.Message, sub) {
					t.Errorf("Message = %q, want to contain %q", aiErr.Message, sub)
				}
			}
		})
	}
}

func TestStreamStep_RefusalAndContentFilter(t *testing.T) {
	tests := []struct {
		name         string
		sseLines     []string
		wantContains []string
	}{
		{
			name: "refusal + content_filter in single chunk",
			sseLines: []string{
				`data: {"id":"chatcmpl-1","object":"chat.completion.chunk","model":"gpt-5","choices":[{"index":0,"delta":{"role":"assistant","content":"","refusal":"blocked fixture"},"finish_reason":"content_filter"}]}`,
				`data: {"id":"chatcmpl-1","object":"chat.completion.chunk","model":"gpt-5","choices":[],"usage":{"prompt_tokens":2,"completion_tokens":0,"total_tokens":2}}`,
				`data: [DONE]`,
			},
			wantContains: []string{"finish_reason=content_filter", `refusal="blocked fixture"`},
		},
		{
			name: "split SSE refusal chunks + later content_filter + trailing usage",
			sseLines: []string{
				`data: {"id":"chatcmpl-2","object":"chat.completion.chunk","model":"gpt-5","choices":[{"index":0,"delta":{"role":"assistant","refusal":"I cannot "}}]}`,
				`data: {"id":"chatcmpl-2","object":"chat.completion.chunk","model":"gpt-5","choices":[{"index":0,"delta":{"refusal":"help with "}}]}`,
				`data: {"id":"chatcmpl-2","object":"chat.completion.chunk","model":"gpt-5","choices":[{"index":0,"delta":{"refusal":"that request."}}]}`,
				`data: {"id":"chatcmpl-2","object":"chat.completion.chunk","model":"gpt-5","choices":[{"index":0,"delta":{},"finish_reason":"content_filter"}]}`,
				`data: {"id":"chatcmpl-2","object":"chat.completion.chunk","model":"gpt-5","choices":[],"usage":{"prompt_tokens":7,"completion_tokens":4,"total_tokens":11}}`,
				`data: [DONE]`,
			},
			wantContains: []string{"finish_reason=content_filter", `refusal="I cannot help with that request."`},
		},
		{
			name: "content_filter without refusal text",
			sseLines: []string{
				`data: {"id":"chatcmpl-3","object":"chat.completion.chunk","model":"gpt-5","choices":[{"index":0,"delta":{"role":"assistant","content":""},"finish_reason":"content_filter"}]}`,
				`data: [DONE]`,
			},
			wantContains: []string{"finish_reason=content_filter"},
		},
		{
			name: "refusal text with stop finish_reason",
			sseLines: []string{
				`data: {"id":"chatcmpl-4","object":"chat.completion.chunk","model":"gpt-5","choices":[{"index":0,"delta":{"role":"assistant","refusal":"policy decline"}}]}`,
				`data: {"id":"chatcmpl-4","object":"chat.completion.chunk","model":"gpt-5","choices":[{"index":0,"delta":{},"finish_reason":"stop"}]}`,
				`data: [DONE]`,
			},
			wantContains: []string{"finish_reason=stop", `refusal="policy decline"`},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "text/event-stream")
				for _, line := range tc.sseLines {
					fmt.Fprintln(w, line)
				}
			}))
			defer srv.Close()

			client := NewClient("test-key", WithBaseURL(srv.URL), WithHTTPClient(srv.Client()), WithAPIType(APIChatCompletions))
			var contentDeltas int
			resp, err := client.StreamStep(context.Background(), &ai.Request{
				Model:    "gpt-5",
				Messages: []ai.Message{{Role: "user", Content: "x"}},
			}, func(c ai.StreamChunk) {
				if _, ok := c.(ai.StreamContentDelta); ok {
					contentDeltas++
				}
			})
			if resp != nil {
				t.Fatalf("resp = %+v, want nil", resp)
			}
			if contentDeltas != 0 {
				t.Errorf("contentDeltas = %d, want 0 (refusal deltas must not fire StreamContentDelta)", contentDeltas)
			}
			var aiErr *ai.AIError
			if !errors.As(err, &aiErr) {
				t.Fatalf("err = %T (%v), want *ai.AIError", err, err)
			}
			if aiErr.Code != ai.CodeContentFilter {
				t.Errorf("Code = %q, want %q", aiErr.Code, ai.CodeContentFilter)
			}
			if aiErr.Retryable {
				t.Error("Retryable = true, want false")
			}
			if ai.ShouldRetry(err) {
				t.Error("ai.ShouldRetry(err) = true, want false")
			}
			for _, sub := range tc.wantContains {
				if !strings.Contains(aiErr.Message, sub) {
					t.Errorf("Message = %q, want to contain %q", aiErr.Message, sub)
				}
			}
		})
	}
}

func TestStreamStep_ErrorEnvelopeWinsOverRefusal(t *testing.T) {
	// Precedence rule (D5): an explicit in-band error envelope returns immediately
	// per-chunk, so the end-of-stream refusal classifier does not double-fire.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprintln(w, `data: {"choices":[{"index":0,"delta":{"role":"assistant","refusal":"partial refusal"}}]}`)
		fmt.Fprintln(w, `data: {"error":{"code":503,"message":"upstream overloaded"}}`)
		fmt.Fprintln(w, `data: {"choices":[{"index":0,"delta":{},"finish_reason":"content_filter"}]}`)
		fmt.Fprintln(w, `data: [DONE]`)
	}))
	defer srv.Close()

	client := NewClient("test-key", WithBaseURL(srv.URL), WithHTTPClient(srv.Client()), WithAPIType(APIChatCompletions))
	resp, err := client.StreamStep(context.Background(), &ai.Request{
		Model:    "gpt-5",
		Messages: []ai.Message{{Role: "user", Content: "x"}},
	}, nil)
	if resp != nil {
		t.Fatalf("resp = %+v, want nil", resp)
	}
	var aiErr *ai.AIError
	if !errors.As(err, &aiErr) {
		t.Fatalf("err = %T (%v), want *ai.AIError", err, err)
	}
	if aiErr.Code != ai.CodeInternal {
		t.Errorf("Code = %q, want %q (error envelope must win over refusal)", aiErr.Code, ai.CodeInternal)
	}
	if !aiErr.Retryable {
		t.Error("Retryable = false, want true for 503 error envelope")
	}
}

func TestResponsesAPI_RefusalContentItem(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintln(w, `{
			"id": "resp-refusal-1",
			"object": "response",
			"model": "gpt-5.1-codex",
			"output": [{
				"type": "message",
				"status": "completed",
				"role": "assistant",
				"content": [{"type": "refusal", "refusal": "cannot fulfill codex request"}]
			}],
			"usage": {"input_tokens": 10, "output_tokens": 5, "total_tokens": 15}
		}`)
	}))
	defer srv.Close()

	client := NewClient("test-key", WithBaseURL(srv.URL), WithHTTPClient(srv.Client()))
	resp, err := client.Generate(context.Background(), &ai.Request{
		Model:      "gpt-5.1-codex",
		UserPrompt: "test",
	})
	if resp != nil {
		t.Fatalf("resp = %+v, want nil", resp)
	}
	var aiErr *ai.AIError
	if !errors.As(err, &aiErr) {
		t.Fatalf("err = %T (%v), want *ai.AIError", err, err)
	}
	if aiErr.Code != ai.CodeContentFilter {
		t.Errorf("Code = %q, want %q", aiErr.Code, ai.CodeContentFilter)
	}
	if aiErr.Retryable {
		t.Error("Retryable = true, want false")
	}
	if !strings.Contains(aiErr.Message, "cannot fulfill codex request") {
		t.Errorf("Message = %q, want to contain refusal text", aiErr.Message)
	}
}
