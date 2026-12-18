package openrouter

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/sunholo-data/ailang/internal/ai"
	"github.com/sunholo-data/ailang/internal/ai/openai"
)

// helper — build a minimal ChatStepRequest with a system message in slot 0.
func minimalChatReq(systemText string) *openai.ChatStepRequest {
	systemRaw, _ := json.Marshal(systemText)
	userRaw, _ := json.Marshal("hi")
	return &openai.ChatStepRequest{
		Model: "anthropic/claude-3-5-haiku",
		Messages: []openai.ChatStepMessage{
			{Role: "system", Content: systemRaw},
			{Role: "user", Content: userRaw},
		},
	}
}

func TestProviderKeyForRoute(t *testing.T) {
	cases := map[string]string{
		"anthropic/claude-3-5-haiku":  "openrouter_routed_to_anthropic",
		"openai/gpt-4o-mini":          "openrouter_routed_to_openai",
		"google/gemini-2.5-flash":     "openrouter_routed_to_gemini",
		"mistralai/mixtral-8x7b":      "openrouter_routed_to_unknown",
		"unknown-provider/some-model": "openrouter_routed_to_unknown",
	}
	for model, want := range cases {
		t.Run(model, func(t *testing.T) {
			if got := providerKeyForRoute(model); got != want {
				t.Errorf("providerKeyForRoute(%q) = %q, want %q", model, got, want)
			}
		})
	}
}

// TestApplyCacheHints_AnthropicRoute_StampsCacheControl: the load-bearing
// happy-path test. anthropic/... model + system breakpoint = wire body has
// cache_control on the system message's content array.
func TestApplyCacheHints_AnthropicRoute_StampsCacheControl(t *testing.T) {
	req := minimalChatReq("Long stable system prompt for caching")
	err := applyCacheHintsForRoute(req, "anthropic/claude-3-5-haiku", []ai.CacheBreakpoint{
		{Position: "system", TTL: "ephemeral"},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	systemContent := req.Messages[0].Content
	// System message Content should now be a JSON array, not a bare string.
	var blocks []map[string]interface{}
	if err := json.Unmarshal(systemContent, &blocks); err != nil {
		t.Fatalf("expected JSON array Content, got %s (err: %v)", string(systemContent), err)
	}
	if len(blocks) != 1 {
		t.Fatalf("expected 1 block, got %d", len(blocks))
	}
	cc, ok := blocks[0]["cache_control"].(map[string]interface{})
	if !ok {
		t.Fatalf("expected cache_control object, got %T", blocks[0]["cache_control"])
	}
	if cc["type"] != "ephemeral" {
		t.Errorf("cache_control.type = %v, want ephemeral", cc["type"])
	}
	// Original text preserved.
	if blocks[0]["text"] != "Long stable system prompt for caching" {
		t.Errorf("text mismatch: %v", blocks[0]["text"])
	}
	// User message untouched.
	var userText string
	if err := json.Unmarshal(req.Messages[1].Content, &userText); err != nil {
		t.Errorf("user content corrupted: %s", string(req.Messages[1].Content))
	}
}

// TestApplyCacheHints_EmptyBreakpoints_NoMutation: load-bearing back-compat
// — no breakpoints means the wire body must be UNCHANGED.
func TestApplyCacheHints_EmptyBreakpoints_NoMutation(t *testing.T) {
	original := minimalChatReq("hello")
	originalSystemBytes := string(original.Messages[0].Content)

	err := applyCacheHintsForRoute(original, "anthropic/claude-3-5-haiku", nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if string(original.Messages[0].Content) != originalSystemBytes {
		t.Errorf("nil breakpoints mutated wire bytes: got %s, want %s",
			string(original.Messages[0].Content), originalSystemBytes)
	}
}

func TestApplyCacheHints_OpenAIRoute_NoMutation_WithWarning(t *testing.T) {
	ai.WarnOnceCacheHintIgnored("force-fresh-state-marker", "x") // burn an unrelated key
	req := minimalChatReq("hello")
	originalSystemBytes := string(req.Messages[0].Content)

	err := applyCacheHintsForRoute(req, "openai/gpt-4o-mini", []ai.CacheBreakpoint{
		{Position: "system", TTL: "ephemeral"},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	// OpenAI route: no mutation, warning emitted (warning visibility tested in
	// internal/ai/cache_warnings_test.go; here we only verify no mutation).
	if string(req.Messages[0].Content) != originalSystemBytes {
		t.Errorf("openai route should not mutate wire: got %s", string(req.Messages[0].Content))
	}
}

func TestApplyCacheHints_GoogleRoute_NoMutation(t *testing.T) {
	req := minimalChatReq("hello")
	originalSystemBytes := string(req.Messages[0].Content)

	err := applyCacheHintsForRoute(req, "google/gemini-2.5-flash", []ai.CacheBreakpoint{
		{Position: "system", TTL: "ephemeral"},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if string(req.Messages[0].Content) != originalSystemBytes {
		t.Errorf("google route should not mutate wire: got %s", string(req.Messages[0].Content))
	}
}

func TestApplyCacheHints_UnknownRoute_NoMutation_NoWarning(t *testing.T) {
	req := minimalChatReq("hello")
	originalSystemBytes := string(req.Messages[0].Content)

	err := applyCacheHintsForRoute(req, "mistralai/mixtral-8x7b", []ai.CacheBreakpoint{
		{Position: "system", TTL: "ephemeral"},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if string(req.Messages[0].Content) != originalSystemBytes {
		t.Errorf("unknown route should not mutate wire: got %s", string(req.Messages[0].Content))
	}
}

func TestStampAnthropicCacheControl_NoSystemMessage_NoMutation(t *testing.T) {
	// Build a request with NO system message — only user.
	userRaw, _ := json.Marshal("hi")
	req := &openai.ChatStepRequest{
		Model: "anthropic/claude-3-5-haiku",
		Messages: []openai.ChatStepMessage{
			{Role: "user", Content: userRaw},
		},
	}
	original := string(req.Messages[0].Content)
	err := stampAnthropicCacheControl(req, []ai.CacheBreakpoint{
		{Position: "system", TTL: "ephemeral"},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if string(req.Messages[0].Content) != original {
		t.Errorf("user message should not be mutated when no system present")
	}
}

func TestStampAnthropicCacheControl_NoSystemBreakpoint_NoMutation(t *testing.T) {
	req := minimalChatReq("hi")
	original := string(req.Messages[0].Content)
	err := stampAnthropicCacheControl(req, []ai.CacheBreakpoint{
		{Position: "tool_result", TTL: "ephemeral"}, // not "system"
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if string(req.Messages[0].Content) != original {
		t.Errorf("non-system breakpoint should not mutate system message")
	}
}

// TestStampAnthropicCacheControl_AlreadyContentArray_DoesNotDoubleWrap:
// if Content is already a JSON array, stamp the last block in place rather than
// double-wrapping it into a stringified text block.
func TestStampAnthropicCacheControl_AlreadyContentArray_DoesNotDoubleWrap(t *testing.T) {
	pre := json.RawMessage(`[{"type":"text","text":"hi"}]`)
	req := &openai.ChatStepRequest{
		Model: "anthropic/claude-3-5-haiku",
		Messages: []openai.ChatStepMessage{
			{Role: "system", Content: pre},
		},
	}
	err := stampAnthropicCacheControl(req, []ai.CacheBreakpoint{
		{Position: "system", TTL: "ephemeral"},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	var blocks []map[string]any
	if err := json.Unmarshal(req.Messages[0].Content, &blocks); err != nil {
		t.Fatalf("expected JSON array, got: %s (err: %v)", string(req.Messages[0].Content), err)
	}
	if len(blocks) != 1 {
		t.Fatalf("expected 1 block (no double-wrap), got %d: %s", len(blocks), string(req.Messages[0].Content))
	}
	if blocks[0]["text"] != "hi" {
		t.Errorf("block[0].text = %v, want \"hi\"", blocks[0]["text"])
	}
	cc, ok := blocks[0]["cache_control"].(map[string]any)
	if !ok || cc["type"] != "ephemeral" {
		t.Errorf("block[0].cache_control = %#v, want {type:ephemeral}", blocks[0]["cache_control"])
	}
}

// ---------------------------------------------------------------------------
// M-AI-ANTHROPIC-AGENT-CACHE-BREAKPOINTS (v1.1.0): last_user & tool_result
// ---------------------------------------------------------------------------

func TestApplyCacheHints_AnthropicRoute_LastUser_BareString(t *testing.T) {
	sysRaw, _ := json.Marshal("sys")
	u1Raw, _ := json.Marshal("first user turn")
	a1Raw, _ := json.Marshal("assistant reply")
	u2Raw, _ := json.Marshal("second user turn")
	req := &openai.ChatStepRequest{
		Model: "anthropic/claude-sonnet-4-6",
		Messages: []openai.ChatStepMessage{
			{Role: "system", Content: sysRaw},
			{Role: "user", Content: u1Raw},
			{Role: "assistant", Content: a1Raw},
			{Role: "user", Content: u2Raw},
		},
	}
	err := applyCacheHintsForRoute(req, req.Model, []ai.CacheBreakpoint{
		{Position: "last_user", TTL: "ephemeral"},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	// System and earlier user message untouched.
	if string(req.Messages[0].Content) != string(sysRaw) {
		t.Errorf("system message should be untouched, got %s", string(req.Messages[0].Content))
	}
	if string(req.Messages[1].Content) != string(u1Raw) {
		t.Errorf("first user message should be untouched, got %s", string(req.Messages[1].Content))
	}
	// Last user message promoted to content array with cache_control.
	var blocks []map[string]any
	if err := json.Unmarshal(req.Messages[3].Content, &blocks); err != nil {
		t.Fatalf("expected array for last user, got %s", string(req.Messages[3].Content))
	}
	if len(blocks) != 1 || blocks[0]["type"] != "text" || blocks[0]["text"] != "second user turn" {
		t.Fatalf("unexpected blocks: %#v", blocks)
	}
	cc, ok := blocks[0]["cache_control"].(map[string]any)
	if !ok || cc["type"] != "ephemeral" {
		t.Errorf("expected cache_control:{type:ephemeral}, got %#v", blocks[0]["cache_control"])
	}
}

func TestApplyCacheHints_AnthropicRoute_LastUser_MultimodalArray(t *testing.T) {
	multi := json.RawMessage(`[{"type":"text","text":"describe"},{"type":"image_url","image_url":{"url":"data:image/png;base64,abc"}}]`)
	req := &openai.ChatStepRequest{
		Model: "anthropic/claude-sonnet-4-6",
		Messages: []openai.ChatStepMessage{
			{Role: "user", Content: multi},
		},
	}
	err := applyCacheHintsForRoute(req, req.Model, []ai.CacheBreakpoint{
		{Position: "last_user", TTL: "ephemeral"},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	var blocks []map[string]any
	if err := json.Unmarshal(req.Messages[0].Content, &blocks); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if len(blocks) != 2 {
		t.Fatalf("expected 2 blocks, got %d", len(blocks))
	}
	if _, hasCC := blocks[0]["cache_control"]; hasCC {
		t.Errorf("first block should not have cache_control")
	}
	if blocks[1]["type"] != "image_url" {
		t.Errorf("second block type = %v, want image_url", blocks[1]["type"])
	}
	imgURL, ok := blocks[1]["image_url"].(map[string]any)
	if !ok || imgURL["url"] != "data:image/png;base64,abc" {
		t.Errorf("image_url corrupted: %#v", blocks[1]["image_url"])
	}
	cc, ok := blocks[1]["cache_control"].(map[string]any)
	if !ok || cc["type"] != "ephemeral" {
		t.Errorf("expected cache_control on last block, got %#v", blocks[1]["cache_control"])
	}
}

func TestApplyCacheHints_AnthropicRoute_ToolResult_And_Combined(t *testing.T) {
	sysRaw, _ := json.Marshal("system instructions")
	u1Raw, _ := json.Marshal("run tools")
	t1Raw, _ := json.Marshal("first tool output")
	t2Raw, _ := json.Marshal("second tool output")
	u2Raw, _ := json.Marshal("continue")

	req := &openai.ChatStepRequest{
		Model: "anthropic/claude-sonnet-4-6",
		Messages: []openai.ChatStepMessage{
			{Role: "system", Content: sysRaw},
			{Role: "user", Content: u1Raw},
			{Role: "tool", ToolCallID: "c1", Content: t1Raw},
			{Role: "tool", ToolCallID: "c2", Content: t2Raw},
			{Role: "user", Content: u2Raw},
		},
	}
	err := applyCacheHintsForRoute(req, req.Model, []ai.CacheBreakpoint{
		{Position: "system", TTL: "ephemeral"},
		{Position: "tool_result", TTL: "ephemeral"},
		{Position: "last_user", TTL: "ephemeral"},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	// Earlier user (1) and earlier tool (2) untouched.
	if string(req.Messages[1].Content) != string(u1Raw) {
		t.Errorf("messages[1] should be untouched, got %s", string(req.Messages[1].Content))
	}
	if string(req.Messages[2].Content) != string(t1Raw) {
		t.Errorf("messages[2] should be untouched, got %s", string(req.Messages[2].Content))
	}
	// System (0), last tool (3), and last user (4) each stamped once.
	for _, idx := range []int{0, 3, 4} {
		var blocks []map[string]any
		if err := json.Unmarshal(req.Messages[idx].Content, &blocks); err != nil {
			t.Fatalf("messages[%d] expected array, got %s", idx, string(req.Messages[idx].Content))
		}
		cc, ok := blocks[len(blocks)-1]["cache_control"].(map[string]any)
		if !ok || cc["type"] != "ephemeral" {
			t.Errorf("messages[%d] missing cache_control: %s", idx, string(req.Messages[idx].Content))
		}
	}
}

func TestApplyCacheHints_AnthropicRoute_MissingOrEmptyTargets_NoOp(t *testing.T) {
	emptyStr, _ := json.Marshal("")
	req := &openai.ChatStepRequest{
		Model: "anthropic/claude-sonnet-4-6",
		Messages: []openai.ChatStepMessage{
			{Role: "system", Content: emptyStr},
			{Role: "user", Content: emptyStr},
			{Role: "tool", ToolCallID: "c1", Content: json.RawMessage(`[{"type":"text","text":""}]`)},
		},
	}
	before, _ := json.Marshal(req)
	err := applyCacheHintsForRoute(req, req.Model, []ai.CacheBreakpoint{
		{Position: "system", TTL: "ephemeral"},
		{Position: "last_user", TTL: "ephemeral"},
		{Position: "tool_result", TTL: "ephemeral"},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	after, _ := json.Marshal(req)
	if string(after) != string(before) {
		t.Errorf("empty targets should not mutate wire bytes:\nbefore: %s\nafter:  %s", string(before), string(after))
	}
}

func TestApplyCacheHints_NonAnthropicRoutes_MessageBreakpoints_NoMutation(t *testing.T) {
	models := []string{
		"openai/gpt-4o-mini",
		"google/gemini-2.5-flash",
		"mistralai/mixtral-8x7b",
	}
	bps := []ai.CacheBreakpoint{
		{Position: "system", TTL: "ephemeral"},
		{Position: "last_user", TTL: "ephemeral"},
		{Position: "tool_result", TTL: "ephemeral"},
	}
	for _, model := range models {
		t.Run(model, func(t *testing.T) {
			sysRaw, _ := json.Marshal("sys")
			userRaw, _ := json.Marshal("hi")
			toolRaw, _ := json.Marshal("res")
			req := &openai.ChatStepRequest{
				Model: model,
				Messages: []openai.ChatStepMessage{
					{Role: "system", Content: sysRaw},
					{Role: "user", Content: userRaw},
					{Role: "tool", ToolCallID: "c1", Content: toolRaw},
				},
			}
			before, _ := json.Marshal(req)
			if err := applyCacheHintsForRoute(req, model, bps); err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			after, _ := json.Marshal(req)
			if string(after) != string(before) {
				t.Errorf("%s should be no-op, got:\nbefore: %s\nafter:  %s", model, string(before), string(after))
			}
		})
	}
}

func TestOpenRouter_Step_And_StreamStep_AnthropicBreakpoints_WireShape(t *testing.T) {
	req := &ai.Request{
		Model:        "anthropic/claude-sonnet-4-6",
		SystemPrompt: "System instructions",
		Messages: []ai.Message{
			{Role: "user", Content: "Run ls"},
			{Role: "assistant", ToolCalls: []ai.ToolCall{{ID: "c1", Name: "ls", Arguments: `{}`}}},
			{Role: "tool", ToolCallID: "c1", Content: "a.go"},
			{Role: "assistant", Content: "Listed."},
			{Role: "user", Content: "Thanks"},
		},
		Tools: []ai.ToolSchema{{Name: "ls", Parameters: `{"type":"object"}`}},
		CacheBreakpoints: []ai.CacheBreakpoint{
			{Position: "system", TTL: "ephemeral"},
			{Position: "tool_result", TTL: "ephemeral"},
			{Position: "last_user", TTL: "ephemeral"},
		},
	}

	verifyWire := func(t *testing.T, raw map[string]any) {
		t.Helper()
		msgs, ok := raw["messages"].([]any)
		if !ok || len(msgs) != 6 {
			t.Fatalf("expected 6 messages (sys + 5), got %#v", raw["messages"])
		}
		for _, idx := range []int{0, 3, 5} {
			m := msgs[idx].(map[string]any)
			blocks, ok := m["content"].([]any)
			if !ok || len(blocks) != 1 {
				t.Fatalf("messages[%d] (%s) expected content array, got %#v", idx, m["role"], m["content"])
			}
			cc, ok := blocks[0].(map[string]any)["cache_control"].(map[string]any)
			if !ok || cc["type"] != "ephemeral" {
				t.Errorf("messages[%d] (%s) missing cache_control: %#v", idx, m["role"], blocks[0])
			}
		}
		// Earlier user message (index 1) remains a plain string.
		if _, ok := msgs[1].(map[string]any)["content"].(string); !ok {
			t.Errorf("messages[1] should remain a bare string, got %#v", msgs[1])
		}
	}

	t.Run("Step", func(t *testing.T) {
		var captured map[string]any
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if err := json.NewDecoder(r.Body).Decode(&captured); err != nil {
				t.Errorf("decode body: %v", err)
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{
				"id":"chatcmpl-1","model":"anthropic/claude-sonnet-4-6",
				"choices":[{"index":0,"message":{"role":"assistant","content":"ok"},"finish_reason":"stop"}],
				"usage":{"prompt_tokens":100,"completion_tokens":5,"total_tokens":105}
			}`))
		}))
		defer srv.Close()

		c := NewClient("test-key", WithBaseURL(srv.URL))
		if _, err := c.Step(context.Background(), req); err != nil {
			t.Fatalf("Step error: %v", err)
		}
		verifyWire(t, captured)
	})

	t.Run("StreamStep", func(t *testing.T) {
		var captured map[string]any
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if err := json.NewDecoder(r.Body).Decode(&captured); err != nil {
				t.Errorf("decode body: %v", err)
			}
			w.Header().Set("Content-Type", "text/event-stream")
			_, _ = w.Write([]byte(
				`data: {"id":"chatcmpl-1","model":"anthropic/claude-sonnet-4-6","choices":[{"index":0,"delta":{"role":"assistant","content":"ok"},"finish_reason":null}]}` + "\n\n" +
					`data: {"id":"chatcmpl-1","model":"anthropic/claude-sonnet-4-6","choices":[{"index":0,"delta":{},"finish_reason":"stop"}],"usage":{"prompt_tokens":100,"completion_tokens":5,"total_tokens":105}}` + "\n\n" +
					"data: [DONE]\n\n",
			))
		}))
		defer srv.Close()

		c := NewClient("test-key", WithBaseURL(srv.URL))
		if _, err := c.StreamStep(context.Background(), req, nil); err != nil {
			t.Fatalf("StreamStep error: %v", err)
		}
		verifyWire(t, captured)
	})
}
