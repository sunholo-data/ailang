package openai

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/pkg/ai"
)

// TestStreamStep_ParsesContentAndUsage verifies that StreamStep's per-chunk
// callback fires for each non-empty content delta and once for the final
// usage chunk, AND that the accumulated *ai.Response matches what Step
// would have produced for the same logical content.
func TestStreamStep_ParsesContentAndUsage(t *testing.T) {
	// Realistic OpenAI Chat Completions streaming sequence:
	//   - 3 content deltas
	//   - finish_reason chunk (delta empty, finish_reason="stop")
	//   - usage chunk (when stream_options.include_usage:true)
	//   - [DONE] sentinel
	sseBody := strings.Join([]string{
		`data: {"id":"chatcmpl-1","object":"chat.completion.chunk","model":"gpt-4o","choices":[{"index":0,"delta":{"role":"assistant","content":"Hello"},"finish_reason":null}]}`,
		``,
		`data: {"id":"chatcmpl-1","object":"chat.completion.chunk","model":"gpt-4o","choices":[{"index":0,"delta":{"content":", "},"finish_reason":null}]}`,
		``,
		`data: {"id":"chatcmpl-1","object":"chat.completion.chunk","model":"gpt-4o","choices":[{"index":0,"delta":{"content":"world!"},"finish_reason":null}]}`,
		``,
		`data: {"id":"chatcmpl-1","object":"chat.completion.chunk","model":"gpt-4o","choices":[{"index":0,"delta":{},"finish_reason":"stop"}]}`,
		``,
		`data: {"id":"chatcmpl-1","object":"chat.completion.chunk","model":"gpt-4o","choices":[],"usage":{"prompt_tokens":42,"completion_tokens":7,"total_tokens":49,"prompt_tokens_details":{"cached_tokens":10}}}`,
		``,
		`data: [DONE]`,
		``,
	}, "\n")

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = fmt.Fprint(w, sseBody)
	}))
	defer srv.Close()

	client := NewClient("test-key", WithBaseURL(srv.URL), WithHTTPClient(srv.Client()), WithAPIType(APIChatCompletions))

	var contentChunks []string
	var usageChunks []ai.StreamUsage
	onChunk := func(chunk ai.StreamChunk) {
		switch c := chunk.(type) {
		case ai.StreamContentDelta:
			contentChunks = append(contentChunks, c.Text)
		case ai.StreamUsage:
			usageChunks = append(usageChunks, c)
		}
	}

	resp, err := client.StreamStep(context.Background(), &ai.Request{
		Model:    "gpt-4o",
		Messages: []ai.Message{{Role: "user", Content: "say hello"}},
	}, onChunk)
	if err != nil {
		t.Fatalf("StreamStep returned error: %v", err)
	}

	wantText := "Hello, world!"
	if resp.Text != wantText {
		t.Errorf("resp.Text = %q, want %q", resp.Text, wantText)
	}
	if got := strings.Join(contentChunks, ""); got != wantText {
		t.Errorf("concatenated chunks = %q, want %q", got, wantText)
	}
	if len(contentChunks) != 3 {
		t.Errorf("ContentDelta count = %d, want 3 (chunks: %v)", len(contentChunks), contentChunks)
	}

	if len(usageChunks) != 1 {
		t.Fatalf("Usage chunk count = %d, want 1", len(usageChunks))
	}
	gotUsage := usageChunks[0]
	if gotUsage.InputTokens != 42 || gotUsage.OutputTokens != 7 {
		t.Errorf("Usage tokens = %d/%d, want 42/7", gotUsage.InputTokens, gotUsage.OutputTokens)
	}
	if gotUsage.CacheReadInputTokens != 10 {
		t.Errorf("Usage.CacheReadInputTokens = %d, want 10", gotUsage.CacheReadInputTokens)
	}
	// OpenAI doesn't surface cache-creation as a separate count.
	if gotUsage.CacheCreationInputTokens != 0 {
		t.Errorf("Usage.CacheCreationInputTokens = %d, want 0 (OpenAI doesn't surface this)", gotUsage.CacheCreationInputTokens)
	}

	if resp.InputTokens != 42 || resp.OutputTokens != 7 {
		t.Errorf("resp tokens = %d/%d, want 42/7", resp.InputTokens, resp.OutputTokens)
	}
	if resp.CacheReadInputTokens != 10 {
		t.Errorf("resp.CacheReadInputTokens = %d, want 10", resp.CacheReadInputTokens)
	}
	if resp.FinishReason != "stop" {
		t.Errorf("resp.FinishReason = %q, want stop", resp.FinishReason)
	}
	if resp.Model != "gpt-4o" {
		t.Errorf("resp.Model = %q, want gpt-4o", resp.Model)
	}
	if len(resp.ToolCalls) != 0 {
		t.Errorf("resp.ToolCalls len = %d, want 0", len(resp.ToolCalls))
	}
}

// TestStreamStep_ParsesToolCallFragments verifies that fragmented tool_calls
// across multiple chunks reassemble into single Response.ToolCalls entries
// with assembled JSON arguments.
func TestStreamStep_ParsesToolCallFragments(t *testing.T) {
	// Tool-call fragments: id+name on first fragment, arguments split
	// across 3 fragments (mirrors realistic OpenAI streaming behaviour).
	sseBody := strings.Join([]string{
		`data: {"id":"chatcmpl-2","object":"chat.completion.chunk","model":"gpt-4o","choices":[{"index":0,"delta":{"role":"assistant","tool_calls":[{"index":0,"id":"call_xyz","type":"function","function":{"name":"get_weather","arguments":""}}]}}]}`,
		``,
		`data: {"id":"chatcmpl-2","object":"chat.completion.chunk","model":"gpt-4o","choices":[{"index":0,"delta":{"tool_calls":[{"index":0,"function":{"arguments":"{\"city\":"}}]}}]}`,
		``,
		`data: {"id":"chatcmpl-2","object":"chat.completion.chunk","model":"gpt-4o","choices":[{"index":0,"delta":{"tool_calls":[{"index":0,"function":{"arguments":"\"London\"}"}}]}}]}`,
		``,
		`data: {"id":"chatcmpl-2","object":"chat.completion.chunk","model":"gpt-4o","choices":[{"index":0,"delta":{},"finish_reason":"tool_calls"}]}`,
		``,
		`data: {"id":"chatcmpl-2","object":"chat.completion.chunk","model":"gpt-4o","choices":[],"usage":{"prompt_tokens":50,"completion_tokens":12,"total_tokens":62}}`,
		``,
		`data: [DONE]`,
		``,
	}, "\n")

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = fmt.Fprint(w, sseBody)
	}))
	defer srv.Close()

	client := NewClient("test-key", WithBaseURL(srv.URL), WithHTTPClient(srv.Client()), WithAPIType(APIChatCompletions))
	resp, err := client.StreamStep(context.Background(), &ai.Request{
		Model:    "gpt-4o",
		Messages: []ai.Message{{Role: "user", Content: "weather?"}},
	}, func(_ ai.StreamChunk) {})
	if err != nil {
		t.Fatalf("StreamStep returned error: %v", err)
	}

	if len(resp.ToolCalls) != 1 {
		t.Fatalf("ToolCalls len = %d, want 1", len(resp.ToolCalls))
	}
	tc := resp.ToolCalls[0]
	if tc.ID != "call_xyz" {
		t.Errorf("ToolCall.ID = %q, want call_xyz", tc.ID)
	}
	if tc.Name != "get_weather" {
		t.Errorf("ToolCall.Name = %q, want get_weather", tc.Name)
	}
	if tc.Arguments != `{"city":"London"}` {
		t.Errorf("ToolCall.Arguments = %q, want %q", tc.Arguments, `{"city":"London"}`)
	}
	if resp.FinishReason != "tool_calls" {
		t.Errorf("resp.FinishReason = %q, want tool_calls", resp.FinishReason)
	}
}

// TestStreamStep_ParsesReasoningContent verifies that o1/o3 reasoning
// models' delta.reasoning_content surfaces as ai.StreamThinkingDelta
// AND that reasoning text does NOT leak into Response.Text (which by
// API contract is content-only).
// (M-AI-STEP-STREAMING-THINKING, v0.18.8)
func TestStreamStep_ParsesReasoningContent(t *testing.T) {
	// Realistic OpenAI o1 streaming sequence: 2 reasoning_content deltas
	// (the model thinking), then 2 content deltas (the actual answer).
	sseBody := strings.Join([]string{
		`data: {"id":"chatcmpl-th","object":"chat.completion.chunk","model":"o1-mini","choices":[{"index":0,"delta":{"role":"assistant","reasoning_content":"Let me work through"},"finish_reason":null}]}`,
		``,
		`data: {"id":"chatcmpl-th","object":"chat.completion.chunk","model":"o1-mini","choices":[{"index":0,"delta":{"reasoning_content":" this carefully."},"finish_reason":null}]}`,
		``,
		`data: {"id":"chatcmpl-th","object":"chat.completion.chunk","model":"o1-mini","choices":[{"index":0,"delta":{"content":"The "},"finish_reason":null}]}`,
		``,
		`data: {"id":"chatcmpl-th","object":"chat.completion.chunk","model":"o1-mini","choices":[{"index":0,"delta":{"content":"answer."},"finish_reason":null}]}`,
		``,
		`data: {"id":"chatcmpl-th","object":"chat.completion.chunk","model":"o1-mini","choices":[{"index":0,"delta":{},"finish_reason":"stop"}]}`,
		``,
		`data: {"id":"chatcmpl-th","object":"chat.completion.chunk","model":"o1-mini","choices":[],"usage":{"prompt_tokens":40,"completion_tokens":12,"total_tokens":52}}`,
		``,
		`data: [DONE]`,
		``,
	}, "\n")

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = fmt.Fprint(w, sseBody)
	}))
	defer srv.Close()

	client := NewClient("test-key", WithBaseURL(srv.URL), WithHTTPClient(srv.Client()), WithAPIType(APIChatCompletions))
	var contentChunks, thinkingChunks []string
	resp, err := client.StreamStep(context.Background(), &ai.Request{
		Model:    "o1-mini",
		Messages: []ai.Message{{Role: "user", Content: "think please"}},
	}, func(chunk ai.StreamChunk) {
		switch c := chunk.(type) {
		case ai.StreamContentDelta:
			contentChunks = append(contentChunks, c.Text)
		case ai.StreamThinkingDelta:
			thinkingChunks = append(thinkingChunks, c.Text)
		}
	})
	if err != nil {
		t.Fatalf("StreamStep returned error: %v", err)
	}

	if len(thinkingChunks) != 2 {
		t.Errorf("ThinkingDelta count = %d, want 2 (chunks: %v)", len(thinkingChunks), thinkingChunks)
	}
	if got := strings.Join(thinkingChunks, ""); got != "Let me work through this carefully." {
		t.Errorf("thinking concat = %q", got)
	}
	if len(contentChunks) != 2 {
		t.Errorf("ContentDelta count = %d, want 2", len(contentChunks))
	}

	// CRITICAL: reasoning text MUST NOT appear in Response.Text.
	if resp.Text != "The answer." {
		t.Errorf("resp.Text = %q, want %q (reasoning must NOT leak)", resp.Text, "The answer.")
	}
}

// TestStreamStep_ParsesOpenRouterReasoningField verifies that
// delta.reasoning (OpenRouter's normalized reasoning field) surfaces as
// ai.StreamThinkingDelta — alongside the existing delta.reasoning_content
// (OpenAI o1/o3 direct API spec) handling.
//
// This was the v0.18.9 bug: deepseek-r1 / anthropic-via-OR / qwen-thinking
// all stream reasoning through OpenRouter via `delta.reasoning`, NOT
// `delta.reasoning_content`. v0.18.8 only read the latter — so EVERY
// OR-routed thinking model dropped reasoning silently. Confirmed by
// direct-curl probe of openrouter.ai/api/v1.
func TestStreamStep_ParsesOpenRouterReasoningField(t *testing.T) {
	// Realistic OpenRouter SSE for deepseek-r1: 3 reasoning chunks via
	// delta.reasoning (with reasoning_details metadata), then 1 content
	// chunk via delta.content, then finish.
	sseBody := strings.Join([]string{
		`data: {"id":"gen-1","object":"chat.completion.chunk","model":"deepseek/deepseek-r1","choices":[{"index":0,"delta":{"role":"assistant","reasoning":"I need","reasoning_details":[{"type":"reasoning.text","text":"I need","format":"unknown","index":0}]},"finish_reason":null}]}`,
		``,
		`data: {"id":"gen-1","object":"chat.completion.chunk","model":"deepseek/deepseek-r1","choices":[{"index":0,"delta":{"reasoning":" to add"},"finish_reason":null}]}`,
		``,
		`data: {"id":"gen-1","object":"chat.completion.chunk","model":"deepseek/deepseek-r1","choices":[{"index":0,"delta":{"reasoning":" 5+7."},"finish_reason":null}]}`,
		``,
		`data: {"id":"gen-1","object":"chat.completion.chunk","model":"deepseek/deepseek-r1","choices":[{"index":0,"delta":{"content":"12"},"finish_reason":null}]}`,
		``,
		`data: {"id":"gen-1","object":"chat.completion.chunk","model":"deepseek/deepseek-r1","choices":[{"index":0,"delta":{},"finish_reason":"stop"}]}`,
		``,
		`data: {"id":"gen-1","object":"chat.completion.chunk","model":"deepseek/deepseek-r1","choices":[],"usage":{"prompt_tokens":15,"completion_tokens":3,"total_tokens":18}}`,
		``,
		`data: [DONE]`,
		``,
	}, "\n")

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = fmt.Fprint(w, sseBody)
	}))
	defer srv.Close()

	client := NewClient("test-key", WithBaseURL(srv.URL), WithHTTPClient(srv.Client()), WithAPIType(APIChatCompletions))
	var contentChunks, thinkingChunks []string
	resp, err := client.StreamStep(context.Background(), &ai.Request{
		Model:    "deepseek/deepseek-r1",
		Messages: []ai.Message{{Role: "user", Content: "5+7?"}},
	}, func(chunk ai.StreamChunk) {
		switch c := chunk.(type) {
		case ai.StreamContentDelta:
			contentChunks = append(contentChunks, c.Text)
		case ai.StreamThinkingDelta:
			thinkingChunks = append(thinkingChunks, c.Text)
		}
	})
	if err != nil {
		t.Fatalf("StreamStep returned error: %v", err)
	}
	if len(thinkingChunks) != 3 {
		t.Errorf("ThinkingDelta count = %d, want 3 (chunks: %v)", len(thinkingChunks), thinkingChunks)
	}
	if got := strings.Join(thinkingChunks, ""); got != "I need to add 5+7." {
		t.Errorf("thinking concat = %q, want %q", got, "I need to add 5+7.")
	}
	if resp.Text != "12" {
		t.Errorf("resp.Text = %q, want %q (reasoning must NOT leak)", resp.Text, "12")
	}
}

// TestStreamStep_StreamFlagAndOptionsSet verifies that StreamStep sends
// "stream":true AND "stream_options":{"include_usage":true} — the latter
// is what makes OpenAI emit a final usage chunk at all.
func TestStreamStep_StreamFlagAndOptionsSet(t *testing.T) {
	var capturedBody []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		buf := make([]byte, r.ContentLength)
		_, _ = r.Body.Read(buf)
		capturedBody = buf
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{},\"finish_reason\":\"stop\"}]}\n\ndata: [DONE]\n\n")
	}))
	defer srv.Close()

	client := NewClient("k", WithBaseURL(srv.URL), WithHTTPClient(srv.Client()), WithAPIType(APIChatCompletions))
	_, err := client.StreamStep(context.Background(), &ai.Request{
		Model:    "gpt-4o",
		Messages: []ai.Message{{Role: "user", Content: "x"}},
	}, func(_ ai.StreamChunk) {})
	if err != nil {
		t.Fatalf("StreamStep returned error: %v", err)
	}
	body := string(capturedBody)
	if !strings.Contains(body, `"stream":true`) {
		t.Errorf("request body missing stream:true: %s", body)
	}
	if !strings.Contains(body, `"include_usage":true`) {
		t.Errorf("request body missing include_usage:true: %s", body)
	}
}

// TestStreamStep_HTTPError verifies that non-2xx responses surface as a
// typed *ai.AIError with the inner OpenAI error message hoisted.
func TestStreamStep_HTTPError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = fmt.Fprint(w, `{"error":{"message":"Incorrect API key","type":"invalid_request_error","code":"invalid_api_key"}}`)
	}))
	defer srv.Close()

	client := NewClient("bad-key", WithBaseURL(srv.URL), WithHTTPClient(srv.Client()), WithAPIType(APIChatCompletions))
	_, err := client.StreamStep(context.Background(), &ai.Request{
		Model:    "gpt-4o",
		Messages: []ai.Message{{Role: "user", Content: "hi"}},
	}, func(_ ai.StreamChunk) {})
	if err == nil {
		t.Fatal("StreamStep returned nil error for 401 response")
	}
	aiErr, ok := err.(*ai.AIError)
	if !ok {
		t.Fatalf("error type = %T, want *ai.AIError", err)
	}
	if !strings.Contains(aiErr.Message, "Incorrect API key") {
		t.Errorf("AIError.Message = %q, want it to contain 'Incorrect API key'", aiErr.Message)
	}
}

// TestParseChatStepSSEStream_OllamaV1Fixture replays REAL ollama /v1 wire bytes
// through the shared SSE parser (M-OLLAMA-V1-STREAMING-IDLE-TIMEOUT, ailang#618
// AC-M4.1).
//
// The fixture is not a hand-written mock: it is the verbatim capture of a
// qwen3.6:35b-a3b-mxfp8 tool-calling turn recorded off the rig on 2026-08-10 and
// committed at internal/ai/ollama/testdata/ollama_v1_stream_toolcall.sse. Its
// shape — 48 `delta.reasoning` chunks with `content:""`, then ONE chunk carrying
// the whole tool call, then a bare `finish_reason:"tool_calls"` chunk, then a
// choices-empty usage chunk, then `[DONE]` — is what the ollama streaming branch
// actually has to survive. Pinning it here means a future ollama emission change
// (or a parser regression) fails a sub-second unit test instead of a GPU run.
//
// Every asserted value below was read out of the fixture first, not copied from
// the design doc: `wc -c` = 13077 B / 104 lines; the tool call is on line 97; the
// finish reason on line 99; the usage block on line 101.
//
// This test reads the committed fixture in place (the ollama package's testdata
// dir) rather than duplicating it, so there is exactly one copy of the wire bytes
// in the repo and no way for the two to drift apart.
func TestParseChatStepSSEStream_OllamaV1Fixture(t *testing.T) {
	fixture := filepath.Join("..", "ollama", "testdata", "ollama_v1_stream_toolcall.sse")
	f, err := os.Open(fixture) //nolint:gosec // fixed test fixture path
	if err != nil {
		t.Fatalf("open fixture %s: %v", fixture, err)
	}
	defer func() { _ = f.Close() }()

	// onChunk is non-nil: the streaming ollama branch passes a real callback
	// (controller ruling E-1), so exercise the nil-check-free path here too.
	var thinking, content int
	resp, aiErr := ParseChatStepSSEStream(f, "requested-model-should-be-overridden", func(chunk ai.StreamChunk) {
		switch chunk.(type) {
		case ai.StreamThinkingDelta:
			thinking++
		case ai.StreamContentDelta:
			content++
		}
	})
	if aiErr != nil {
		t.Fatalf("ParseChatStepSSEStream returned error: %v", aiErr)
	}

	// --- Tool call: exactly one, fully assembled ---
	if len(resp.ToolCalls) != 1 {
		t.Fatalf("ToolCalls len = %d, want 1", len(resp.ToolCalls))
	}
	tc := resp.ToolCalls[0]
	if tc.Name != "get_weather" {
		t.Errorf("ToolCall.Name = %q, want get_weather", tc.Name)
	}
	if tc.ID != "call_1p3mekpr" {
		t.Errorf("ToolCall.ID = %q, want call_1p3mekpr (fixture line 97)", tc.ID)
	}
	// JSON-equal, not string-equal: key order is not part of the contract, but
	// the assembled *content* is. Under mutation R10 (dropping the argument
	// fragment concatenation in streamstep.go) this collapses to `{}` and fails,
	// which is what proves this test reads the assembly path and not just the
	// parser.
	var gotArgs, wantArgs map[string]any
	if err := json.Unmarshal([]byte(tc.Arguments), &gotArgs); err != nil {
		t.Fatalf("ToolCall.Arguments %q is not valid JSON: %v", tc.Arguments, err)
	}
	if err := json.Unmarshal([]byte(`{"city":"Paris"}`), &wantArgs); err != nil {
		t.Fatalf("want-arguments literal is not valid JSON: %v", err)
	}
	if !reflect.DeepEqual(gotArgs, wantArgs) {
		t.Errorf("ToolCall.Arguments = %q, want JSON-equal to {\"city\":\"Paris\"}", tc.Arguments)
	}

	// --- Finish reason: mapped from the wire's "tool_calls" ---
	if resp.FinishReason != "tool_calls" {
		t.Errorf("FinishReason = %q, want tool_calls (fixture line 99)", resp.FinishReason)
	}

	// --- Usage: from the choices-empty final chunk (fixture line 101) ---
	if resp.InputTokens != 294 {
		t.Errorf("InputTokens = %d, want 294", resp.InputTokens)
	}
	if resp.OutputTokens != 80 {
		t.Errorf("OutputTokens = %d, want 80", resp.OutputTokens)
	}
	if resp.TotalTokens != 374 {
		t.Errorf("TotalTokens = %d, want 374", resp.TotalTokens)
	}

	// --- Shape of the turn, as measured from the fixture ---
	// 48 reasoning deltas and ZERO content deltas: every `content` field in the
	// fixture is the empty string. This is the exact shape that motivated the
	// M3 reasoning-parity work — the model's whole visible output is reasoning
	// text, which the streamed path would otherwise discard. Asserted here so
	// that a future re-capture with a different shape is a loud test failure
	// rather than a silent change of what this fixture is evidence for.
	if thinking != 48 {
		t.Errorf("thinking deltas = %d, want 48", thinking)
	}
	if content != 0 {
		t.Errorf("content deltas = %d, want 0 (every content field in the fixture is \"\")", content)
	}
	if resp.Text != "" {
		t.Errorf("Response.Text = %q, want empty (the fixture carries no content)", resp.Text)
	}
	// The model name is lifted off the wire, overriding the requested one.
	if resp.Model != "qwen3.6:35b-a3b-mxfp8" {
		t.Errorf("Model = %q, want qwen3.6:35b-a3b-mxfp8", resp.Model)
	}
}

func TestStreamStepInBandError(t *testing.T) {
	for _, tc := range []struct {
		name, fields, wantCode string
		retryable              bool
	}{
		{"overloaded", `"code":503`, ai.CodeInternal, true},
		{"omlx kernel unavailable", `"type":"server_error"`, ai.CodeInternal, true},
		{"slow down", `"code":"rate_limit_exceeded"`, ai.CodeRateLimit, true},
		{"input too long", `"code":"context_length_exceeded"`, ai.CodeContextLength, false},
		{"bad credentials", `"type":"authentication_error"`, ai.CodeAuthFailed, false},
		{"bad input", `"type":"invalid_request_error"`, ai.CodeProtocolError, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "text/event-stream")
				fmt.Fprintln(w, `data: {"choices":[{"delta":{"content":"partial"}}]}`)
				fmt.Fprintf(w, `data: {"error":{%s,"message":%q},"choices":[{"delta":{"content":"ignore"}}]}`+"\n", tc.fields, tc.name)
				fmt.Fprintln(w, `data: {"usage":{"prompt_tokens":12}}`)
			}))
			defer srv.Close()
			client := NewClient("k", WithBaseURL(srv.URL), WithHTTPClient(srv.Client()), WithAPIType(APIChatCompletions))
			var chunks []ai.StreamChunk
			resp, err := client.StreamStep(context.Background(), &ai.Request{Model: "gpt-4o", Messages: []ai.Message{{Role: "user", Content: "x"}}}, func(c ai.StreamChunk) { chunks = append(chunks, c) })
			typed, ok := err.(*ai.AIError)
			if resp != nil || !ok || typed == nil || typed.Code != tc.wantCode || typed.Retryable != tc.retryable || !strings.Contains(typed.Message, tc.name) {
				t.Fatalf("response=%+v error=%+v", resp, err)
			}
			if !reflect.DeepEqual(chunks, []ai.StreamChunk{ai.StreamContentDelta{Text: "partial"}}) {
				t.Fatalf("chunks=%#v", chunks)
			}
		})
	}
}
