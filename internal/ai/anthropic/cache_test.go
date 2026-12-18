package anthropic

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/ai"
)

// TestSystemField_Backcompat: empty/nil breakpoints produce wire bytes
// IDENTICAL to today (a bare JSON string). This is the load-bearing
// back-compat assertion from the design doc Conflict Surface section.
func TestSystemField_Backcompat_BareString(t *testing.T) {
	cases := []struct {
		name        string
		breakpoints []ai.CacheBreakpoint
	}{
		{"nil_breakpoints", nil},
		{"empty_breakpoints", []ai.CacheBreakpoint{}},
		{"unrelated_breakpoint", []ai.CacheBreakpoint{{Position: "tool_result", TTL: "ephemeral"}}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			out, err := systemFieldFromPrompt("You are helpful.", tc.breakpoints)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			// Bare JSON-quoted string — exactly the pre-v0.18.4 shape.
			want := `"You are helpful."`
			if string(out) != want {
				t.Errorf("system wire bytes = %s, want %s (back-compat)", string(out), want)
			}
		})
	}
}

func TestSystemField_EmptyPrompt_ReturnsNil(t *testing.T) {
	// Empty system prompt + cache hint = nothing to cache, nil/omit field.
	out, err := systemFieldFromPrompt("", []ai.CacheBreakpoint{
		{Position: "system", TTL: "ephemeral"},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if out != nil {
		t.Errorf("empty prompt should produce nil RawMessage, got %s", string(out))
	}
}

func TestSystemField_WithSystemBreakpoint_ContentArray(t *testing.T) {
	out, err := systemFieldFromPrompt("Cache me.", []ai.CacheBreakpoint{
		{Position: "system", TTL: "ephemeral"},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	// Decode + structural-check (avoid byte-equality on Go's JSON map ordering).
	var blocks []map[string]interface{}
	if err := json.Unmarshal(out, &blocks); err != nil {
		t.Fatalf("expected JSON array, got %s (err: %v)", string(out), err)
	}
	if len(blocks) != 1 {
		t.Fatalf("expected 1 block, got %d", len(blocks))
	}
	b := blocks[0]
	if b["type"] != "text" {
		t.Errorf("block.type = %v, want text", b["type"])
	}
	if b["text"] != "Cache me." {
		t.Errorf("block.text = %v, want \"Cache me.\"", b["text"])
	}
	cc, ok := b["cache_control"].(map[string]interface{})
	if !ok {
		t.Fatalf("expected cache_control object, got %T", b["cache_control"])
	}
	if cc["type"] != "ephemeral" {
		t.Errorf("cache_control.type = %v, want ephemeral", cc["type"])
	}
}

func TestHasSystemBreakpoint(t *testing.T) {
	cases := []struct {
		name        string
		breakpoints []ai.CacheBreakpoint
		want        bool
	}{
		{"nil", nil, false},
		{"empty", []ai.CacheBreakpoint{}, false},
		{"only_system", []ai.CacheBreakpoint{{Position: "system"}}, true},
		{"only_tool_result", []ai.CacheBreakpoint{{Position: "tool_result"}}, false},
		{"system_among_others", []ai.CacheBreakpoint{
			{Position: "tool_result"},
			{Position: "system"},
			{Position: "last_user"},
		}, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := hasSystemBreakpoint(tc.breakpoints); got != tc.want {
				t.Errorf("hasSystemBreakpoint(%+v) = %v, want %v", tc.breakpoints, got, tc.want)
			}
		})
	}
}

// TestBuildStepRequest_NoCache_BackcompatGoldenWire: end-to-end through
// buildStepRequest with no breakpoints. Verifies the full request body's
// `system` field serializes identically to the pre-v0.18.4 wire shape.
func TestBuildStepRequest_NoCache_BackcompatGoldenWire(t *testing.T) {
	req := &ai.Request{
		Model:        "claude-3-5-haiku",
		SystemPrompt: "You are helpful.",
		Messages: []ai.Message{
			{Role: "user", Content: "Hi"},
		},
		MaxTokens: 100,
	}
	apiReq, aiErr := buildStepRequest(req, ai.ReasoningDecision{})
	if aiErr != nil {
		t.Fatalf("buildStepRequest error: %v", aiErr)
	}
	body, err := json.Marshal(apiReq)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	// Must contain a bare JSON string for system, NOT a content array.
	if !strings.Contains(string(body), `"system":"You are helpful."`) {
		t.Errorf("expected bare-string system field, got: %s", string(body))
	}
	// Must NOT contain cache_control.
	if strings.Contains(string(body), "cache_control") {
		t.Errorf("expected no cache_control with empty breakpoints, got: %s", string(body))
	}
}

// TestBuildStepRequest_SystemCacheHint_StampsCacheControl: end-to-end with
// a system breakpoint. Verifies the wire body contains cache_control.
func TestBuildStepRequest_SystemCacheHint_StampsCacheControl(t *testing.T) {
	req := &ai.Request{
		Model:        "claude-3-5-haiku",
		SystemPrompt: "Long stable system prompt...",
		Messages: []ai.Message{
			{Role: "user", Content: "Hi"},
		},
		MaxTokens: 100,
		CacheBreakpoints: []ai.CacheBreakpoint{
			{Position: "system", TTL: "ephemeral"},
		},
	}
	apiReq, aiErr := buildStepRequest(req, ai.ReasoningDecision{})
	if aiErr != nil {
		t.Fatalf("buildStepRequest error: %v", aiErr)
	}
	body, err := json.Marshal(apiReq)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	bodyStr := string(body)
	// Must contain a content array (not a bare string) for system.
	if !strings.Contains(bodyStr, `"system":[{`) {
		t.Errorf("expected system content array, got: %s", bodyStr)
	}
	if !strings.Contains(bodyStr, `"cache_control":{"type":"ephemeral"}`) {
		t.Errorf("expected cache_control:{type:ephemeral}, got: %s", bodyStr)
	}
	// Original system text must still appear inside the array.
	if !strings.Contains(bodyStr, "Long stable system prompt") {
		t.Errorf("system text missing from wire body: %s", bodyStr)
	}
}

// TestBuildStepRequest_NoSystemPrompt_NoFieldEvenWithCacheHint: empty system
// + cache hint = field omitted (nothing to cache).
func TestBuildStepRequest_NoSystemPrompt_NoFieldEvenWithCacheHint(t *testing.T) {
	req := &ai.Request{
		Model:    "claude-3-5-haiku",
		Messages: []ai.Message{{Role: "user", Content: "Hi"}},
		CacheBreakpoints: []ai.CacheBreakpoint{
			{Position: "system", TTL: "ephemeral"},
		},
	}
	apiReq, aiErr := buildStepRequest(req, ai.ReasoningDecision{})
	if aiErr != nil {
		t.Fatalf("buildStepRequest error: %v", aiErr)
	}
	body, err := json.Marshal(apiReq)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if strings.Contains(string(body), `"system"`) {
		t.Errorf("expected system field omitted for empty prompt, got: %s", string(body))
	}
}

// ---------------------------------------------------------------------------
// M-AI-ANTHROPIC-AGENT-CACHE-BREAKPOINTS (v1.1.0): last_user & tool_result
// ---------------------------------------------------------------------------

func TestBuildStepRequest_LastUser_PlainMultiTurn(t *testing.T) {
	req := &ai.Request{
		Model:        "claude-sonnet-5",
		SystemPrompt: "You are helpful.",
		Messages: []ai.Message{
			{Role: "user", Content: "First question"},
			{Role: "assistant", Content: "First answer"},
			{Role: "user", Content: "Follow-up question"},
		},
		CacheBreakpoints: []ai.CacheBreakpoint{
			{Position: "last_user", TTL: "ephemeral"},
		},
	}
	apiReq, aiErr := buildStepRequest(req, ai.ReasoningDecision{})
	if aiErr != nil {
		t.Fatalf("buildStepRequest error: %v", aiErr)
	}
	if apiReq.CacheControl != nil {
		t.Errorf("expected nil top-level CacheControl when no tools, got %+v", apiReq.CacheControl)
	}
	// Earlier user message remains a bare JSON string.
	var firstText string
	if err := json.Unmarshal(apiReq.Messages[0].Content, &firstText); err != nil || firstText != "First question" {
		t.Errorf("messages[0] should remain bare string, got: %s", string(apiReq.Messages[0].Content))
	}
	// Last user message promoted to content array with cache_control.
	var blocks []stepContentBlock
	if err := json.Unmarshal(apiReq.Messages[2].Content, &blocks); err != nil {
		t.Fatalf("messages[2] should be content array, got %s (err: %v)", string(apiReq.Messages[2].Content), err)
	}
	if len(blocks) != 1 || blocks[0].Type != "text" || blocks[0].Text != "Follow-up question" {
		t.Fatalf("unexpected blocks: %+v", blocks)
	}
	if blocks[0].CacheControl == nil || blocks[0].CacheControl.Type != "ephemeral" {
		t.Errorf("expected cache_control:{type:ephemeral}, got %+v", blocks[0].CacheControl)
	}
}

func TestBuildStepRequest_LastUser_Multimodal(t *testing.T) {
	req := &ai.Request{
		Model: "claude-sonnet-5",
		Messages: []ai.Message{
			{
				Role:    "user",
				Content: "Describe this image",
				Images: []ai.ImagePart{
					{Source: "iVBORw0KGgo=", Mime: "image/png"},
				},
			},
		},
		CacheBreakpoints: []ai.CacheBreakpoint{
			{Position: "last_user", TTL: "ephemeral"},
		},
	}
	apiReq, aiErr := buildStepRequest(req, ai.ReasoningDecision{})
	if aiErr != nil {
		t.Fatalf("buildStepRequest error: %v", aiErr)
	}
	var blocks []stepContentBlock
	if err := json.Unmarshal(apiReq.Messages[0].Content, &blocks); err != nil {
		t.Fatalf("unmarshal blocks: %v", err)
	}
	if len(blocks) != 2 {
		t.Fatalf("expected 2 blocks (text + image), got %d", len(blocks))
	}
	if blocks[0].CacheControl != nil {
		t.Errorf("first block (text) should not be stamped, got %+v", blocks[0].CacheControl)
	}
	if blocks[1].Type != "image" || blocks[1].Source == nil || blocks[1].Source.Data != "iVBORw0KGgo=" {
		t.Errorf("image block corrupted: %+v", blocks[1])
	}
	if blocks[1].CacheControl == nil || blocks[1].CacheControl.Type != "ephemeral" {
		t.Errorf("last block (image) should carry cache_control:{type:ephemeral}, got %+v", blocks[1].CacheControl)
	}
}

func TestBuildStepRequest_ToolResult_StampsLastToolResult(t *testing.T) {
	req := &ai.Request{
		Model: "claude-sonnet-5",
		Messages: []ai.Message{
			{Role: "user", Content: "Run tool"},
			{Role: "assistant", ToolCalls: []ai.ToolCall{{ID: "tc_1", Name: "read", Arguments: `{"p":"a"}`}}},
			{Role: "tool", ToolCallID: "tc_1", Content: "result 1"},
			{Role: "assistant", ToolCalls: []ai.ToolCall{{ID: "tc_2", Name: "read", Arguments: `{"p":"b"}`}}},
			{Role: "user", ToolCallID: "tc_2", Content: "result 2"},
		},
		CacheBreakpoints: []ai.CacheBreakpoint{
			{Position: "tool_result", TTL: "ephemeral"},
		},
	}
	apiReq, aiErr := buildStepRequest(req, ai.ReasoningDecision{})
	if aiErr != nil {
		t.Fatalf("buildStepRequest error: %v", aiErr)
	}
	// Earlier tool_result (index 2) must NOT be stamped.
	var firstTool []stepContentBlock
	if err := json.Unmarshal(apiReq.Messages[2].Content, &firstTool); err != nil {
		t.Fatalf("unmarshal messages[2]: %v", err)
	}
	if firstTool[0].CacheControl != nil {
		t.Errorf("earlier tool_result should not carry cache_control")
	}
	// Last tool_result (index 4) MUST be stamped.
	var lastTool []stepContentBlock
	if err := json.Unmarshal(apiReq.Messages[4].Content, &lastTool); err != nil {
		t.Fatalf("unmarshal messages[4]: %v", err)
	}
	if len(lastTool) != 1 || lastTool[0].Type != "tool_result" || lastTool[0].ToolUseID != "tc_2" {
		t.Fatalf("unexpected last tool block: %+v", lastTool)
	}
	if lastTool[0].CacheControl == nil || lastTool[0].CacheControl.Type != "ephemeral" {
		t.Errorf("last tool_result should carry cache_control:{type:ephemeral}, got %+v", lastTool[0].CacheControl)
	}
}

// TestBuildStepRequest_LastUserAndToolResult_DeduplicatesSameBlock verifies
// invariant 1: when the last message is a tool_result (which Anthropic encodes
// as role="user"), passing BOTH "last_user" and "tool_result" stamps once.
func TestBuildStepRequest_LastUserAndToolResult_DeduplicatesSameBlock(t *testing.T) {
	req := &ai.Request{
		Model: "claude-sonnet-5",
		Messages: []ai.Message{
			{Role: "user", Content: "Run tool"},
			{Role: "assistant", ToolCalls: []ai.ToolCall{{ID: "tc_1", Name: "ls", Arguments: `{}`}}},
			{Role: "tool", ToolCallID: "tc_1", Content: "file1.go\nfile2.go"},
		},
		Tools: []ai.ToolSchema{{Name: "ls", Parameters: `{"type":"object"}`}},
		CacheBreakpoints: []ai.CacheBreakpoint{
			{Position: "last_user", TTL: "ephemeral"},
			{Position: "tool_result", TTL: "ephemeral"},
			{Position: "last_user", TTL: "ephemeral"}, // duplicate position
		},
	}
	apiReq, aiErr := buildStepRequest(req, ai.ReasoningDecision{})
	if aiErr != nil {
		t.Fatalf("buildStepRequest error: %v", aiErr)
	}
	body, err := json.Marshal(apiReq)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if count := strings.Count(string(body), `"cache_control"`); count != 1 {
		t.Errorf("expected exactly 1 cache_control marker (deduplicated + no top-level), got %d in %s", count, string(body))
	}
}

func TestBuildStepRequest_LastUserAndToolResult_DifferentBlocks(t *testing.T) {
	req := &ai.Request{
		Model:        "claude-sonnet-5",
		SystemPrompt: "System prompt",
		Messages: []ai.Message{
			{Role: "user", Content: "Run tool"},
			{Role: "assistant", ToolCalls: []ai.ToolCall{{ID: "tc_1", Name: "ls", Arguments: `{}`}}},
			{Role: "tool", ToolCallID: "tc_1", Content: "file1.go"},
			{Role: "assistant", Content: "Done."},
			{Role: "user", Content: "Now summarize."},
		},
		CacheBreakpoints: []ai.CacheBreakpoint{
			{Position: "system", TTL: "ephemeral"},
			{Position: "tool_result", TTL: "ephemeral"},
			{Position: "last_user", TTL: "ephemeral"},
		},
	}
	apiReq, aiErr := buildStepRequest(req, ai.ReasoningDecision{})
	if aiErr != nil {
		t.Fatalf("buildStepRequest error: %v", aiErr)
	}
	body, err := json.Marshal(apiReq)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if count := strings.Count(string(body), `"cache_control"`); count != 3 {
		t.Errorf("expected 3 cache_control markers (system + tool_result + last_user), got %d in %s", count, string(body))
	}
}

// TestBuildStepRequest_ExplicitMessageBreakpoint_SupersedesAutoCacheControl
// verifies invariant 2: explicit "last_user"/"tool_result" suppresses top-level
// apiReq.CacheControl, while empty or ["system"]-only preserves it when tools
// are present.
func TestBuildStepRequest_ExplicitMessageBreakpoint_SupersedesAutoCacheControl(t *testing.T) {
	tools := []ai.ToolSchema{{Name: "ls", Parameters: `{"type":"object"}`}}
	cases := []struct {
		name           string
		breakpoints    []ai.CacheBreakpoint
		wantTopLevelCC bool
	}{
		{"empty_with_tools_keeps_auto", nil, true},
		{"system_only_with_tools_keeps_auto", []ai.CacheBreakpoint{{Position: "system", TTL: "ephemeral"}}, true},
		{"last_user_supersedes_auto", []ai.CacheBreakpoint{{Position: "last_user", TTL: "ephemeral"}}, false},
		{"tool_result_supersedes_auto", []ai.CacheBreakpoint{{Position: "tool_result", TTL: "ephemeral"}}, false},
		{"system_and_last_user_supersedes_auto", []ai.CacheBreakpoint{
			{Position: "system", TTL: "ephemeral"},
			{Position: "last_user", TTL: "ephemeral"},
		}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := &ai.Request{
				Model:            "claude-sonnet-5",
				SystemPrompt:     "sys",
				Messages:         []ai.Message{{Role: "user", Content: "hi"}},
				Tools:            tools,
				CacheBreakpoints: tc.breakpoints,
			}
			apiReq, aiErr := buildStepRequest(req, ai.ReasoningDecision{})
			if aiErr != nil {
				t.Fatalf("buildStepRequest error: %v", aiErr)
			}
			got := apiReq.CacheControl != nil
			if got != tc.wantTopLevelCC {
				t.Errorf("top-level apiReq.CacheControl present = %v, want %v", got, tc.wantTopLevelCC)
			}
		})
	}
}

func TestBuildStepRequest_MissingOrEmptyTargets_CleanNoOp(t *testing.T) {
	cases := []struct {
		name        string
		messages    []ai.Message
		breakpoints []ai.CacheBreakpoint
	}{
		{
			name:        "last_user_with_no_user_message",
			messages:    []ai.Message{{Role: "assistant", Content: "hello"}},
			breakpoints: []ai.CacheBreakpoint{{Position: "last_user", TTL: "ephemeral"}},
		},
		{
			name:        "tool_result_with_no_tool_message",
			messages:    []ai.Message{{Role: "user", Content: "hello"}},
			breakpoints: []ai.CacheBreakpoint{{Position: "tool_result", TTL: "ephemeral"}},
		},
		{
			name:        "last_user_with_empty_text",
			messages:    []ai.Message{{Role: "user", Content: ""}},
			breakpoints: []ai.CacheBreakpoint{{Position: "last_user", TTL: "ephemeral"}},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := &ai.Request{
				Model:            "claude-sonnet-5",
				Messages:         tc.messages,
				CacheBreakpoints: tc.breakpoints,
			}
			apiReq, aiErr := buildStepRequest(req, ai.ReasoningDecision{})
			if aiErr != nil {
				t.Fatalf("buildStepRequest error: %v", aiErr)
			}
			body, err := json.Marshal(apiReq)
			if err != nil {
				t.Fatalf("marshal: %v", err)
			}
			if strings.Contains(string(body), "cache_control") {
				t.Errorf("expected no cache_control for no-op case, got: %s", string(body))
			}
		})
	}
}

func TestStep_And_StreamStep_MessageBreakpoints_WireAndUsageRoundTrip(t *testing.T) {
	req := &ai.Request{
		Model:        "claude-sonnet-5",
		SystemPrompt: strings.Repeat("SYSTEM ", 1000),
		Messages: []ai.Message{
			{Role: "user", Content: "First turn"},
			{Role: "assistant", ToolCalls: []ai.ToolCall{{ID: "tc_1", Name: "echo", Arguments: `{"x":1}`}}},
			{Role: "tool", ToolCallID: "tc_1", Content: "echoed 1"},
			{Role: "assistant", Content: "Got it."},
			{Role: "user", Content: "Continue"},
		},
		Tools: []ai.ToolSchema{{Name: "echo", Parameters: `{"type":"object"}`}},
		CacheBreakpoints: []ai.CacheBreakpoint{
			{Position: "system", TTL: "ephemeral"},
			{Position: "tool_result", TTL: "ephemeral"},
			{Position: "last_user", TTL: "ephemeral"},
		},
	}

	verifyWire := func(t *testing.T, raw map[string]any) {
		t.Helper()
		if _, hasTopCC := raw["cache_control"]; hasTopCC {
			t.Errorf("expected top-level cache_control suppressed, got %v", raw["cache_control"])
		}
		// System is a content array with cache_control.
		sysBlocks, ok := raw["system"].([]any)
		if !ok || len(sysBlocks) != 1 {
			t.Fatalf("expected 1 system block, got %#v", raw["system"])
		}
		if _, ok := sysBlocks[0].(map[string]any)["cache_control"]; !ok {
			t.Errorf("system block missing cache_control")
		}
		msgs, ok := raw["messages"].([]any)
		if !ok || len(msgs) != 5 {
			t.Fatalf("expected 5 messages, got %#v", raw["messages"])
		}
		// Message 2 (tool_result) stamped.
		m2Blocks, ok := msgs[2].(map[string]any)["content"].([]any)
		if !ok || len(m2Blocks) != 1 {
			t.Fatalf("messages[2] expected array, got %#v", msgs[2])
		}
		if _, ok := m2Blocks[0].(map[string]any)["cache_control"]; !ok {
			t.Errorf("messages[2] tool_result block missing cache_control")
		}
		// Message 4 (last user) stamped.
		m4Blocks, ok := msgs[4].(map[string]any)["content"].([]any)
		if !ok || len(m4Blocks) != 1 {
			t.Fatalf("messages[4] expected array, got %#v", msgs[4])
		}
		if _, ok := m4Blocks[0].(map[string]any)["cache_control"]; !ok {
			t.Errorf("messages[4] last_user block missing cache_control")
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
				"id":"msg_step","type":"message","role":"assistant",
				"content":[{"type":"text","text":"ok"}],
				"model":"claude-sonnet-5","stop_reason":"end_turn",
				"usage":{
					"input_tokens":50,
					"cache_creation_input_tokens":1200,
					"cache_read_input_tokens":3400,
					"output_tokens":12
				}
			}`))
		}))
		defer srv.Close()

		c := NewClient("test-key", WithBaseURL(srv.URL))
		resp, err := c.Step(context.Background(), req)
		if err != nil {
			t.Fatalf("Step error: %v", err)
		}
		verifyWire(t, captured)
		if resp.CacheCreationInputTokens != 1200 {
			t.Errorf("CacheCreationInputTokens = %d, want 1200", resp.CacheCreationInputTokens)
		}
		if resp.CacheReadInputTokens != 3400 {
			t.Errorf("CacheReadInputTokens = %d, want 3400", resp.CacheReadInputTokens)
		}
	})

	t.Run("StreamStep", func(t *testing.T) {
		var captured map[string]any
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if err := json.NewDecoder(r.Body).Decode(&captured); err != nil {
				t.Errorf("decode body: %v", err)
			}
			w.Header().Set("Content-Type", "text/event-stream")
			_, _ = w.Write([]byte(
				"event: message_start\n" +
					`data: {"type":"message_start","message":{"id":"msg_s","model":"claude-sonnet-5","role":"assistant","usage":{"input_tokens":50,"cache_creation_input_tokens":800,"cache_read_input_tokens":2600}}}` + "\n\n" +
					"event: content_block_start\n" +
					`data: {"type":"content_block_start","index":0,"content_block":{"type":"text","text":""}}` + "\n\n" +
					"event: content_block_delta\n" +
					`data: {"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"hi"}}` + "\n\n" +
					"event: content_block_stop\n" +
					`data: {"type":"content_block_stop","index":0}` + "\n\n" +
					"event: message_delta\n" +
					`data: {"type":"message_delta","delta":{"stop_reason":"end_turn"},"usage":{"output_tokens":5}}` + "\n\n" +
					"event: message_stop\n" +
					`data: {"type":"message_stop"}` + "\n\n",
			))
		}))
		defer srv.Close()

		c := NewClient("test-key", WithBaseURL(srv.URL))
		var gotUsage *ai.StreamUsage
		resp, err := c.StreamStep(context.Background(), req, func(ch ai.StreamChunk) {
			if u, ok := ch.(ai.StreamUsage); ok {
				cp := u
				gotUsage = &cp
			}
		})
		if err != nil {
			t.Fatalf("StreamStep error: %v", err)
		}
		verifyWire(t, captured)
		if resp.CacheCreationInputTokens != 800 || resp.CacheReadInputTokens != 2600 {
			t.Errorf("StreamStep usage = (create=%d, read=%d), want (800, 2600)",
				resp.CacheCreationInputTokens, resp.CacheReadInputTokens)
		}
		if gotUsage == nil || gotUsage.CacheCreationInputTokens != 800 || gotUsage.CacheReadInputTokens != 2600 {
			t.Errorf("StreamUsage callback = %+v, want (create=800, read=2600)", gotUsage)
		}
	})
}

func TestCumulativeCachePrefixTooSmall(t *testing.T) {
	// claude-sonnet-5 minimum is 1024 tokens (~4096 bytes).
	longHistory := strings.Repeat("a", 5000) // ~1250 tokens

	cases := []struct {
		name           string
		req            *ai.Request
		position       string
		wantApplicable bool
		wantTooSmall   bool
	}{
		{
			name: "short_final_turn_in_long_conversation_does_not_warn",
			req: &ai.Request{
				Model:        "claude-sonnet-5",
				SystemPrompt: "short sys",
				Messages: []ai.Message{
					{Role: "user", Content: longHistory},
					{Role: "assistant", Content: "ok"},
					{Role: "user", Content: "continue"},
				},
				CacheBreakpoints: []ai.CacheBreakpoint{{Position: "last_user", TTL: "ephemeral"}},
			},
			position:       "last_user",
			wantApplicable: true,
			wantTooSmall:   false,
		},
		{
			name: "short_final_turn_with_large_system_and_tools_does_not_warn",
			req: &ai.Request{
				Model:        "claude-sonnet-5",
				SystemPrompt: strings.Repeat("s", 2500),
				Tools:        []ai.ToolSchema{{Name: "search", Description: strings.Repeat("d", 2000), Parameters: `{"type":"object"}`}},
				Messages:     []ai.Message{{Role: "user", Content: "continue"}},
				CacheBreakpoints: []ai.CacheBreakpoint{
					{Position: "last_user", TTL: "ephemeral"},
				},
			},
			position:       "last_user",
			wantApplicable: true,
			wantTooSmall:   false,
		},
		{
			name: "short_entire_conversation_warns_last_user",
			req: &ai.Request{
				Model:            "claude-sonnet-5",
				SystemPrompt:     "short",
				Messages:         []ai.Message{{Role: "user", Content: "hi"}},
				CacheBreakpoints: []ai.CacheBreakpoint{{Position: "last_user", TTL: "ephemeral"}},
			},
			position:       "last_user",
			wantApplicable: true,
			wantTooSmall:   true,
		},
		{
			name: "short_tool_result_in_long_conversation_does_not_warn",
			req: &ai.Request{
				Model: "claude-sonnet-5",
				Messages: []ai.Message{
					{Role: "user", Content: longHistory},
					{Role: "assistant", ToolCalls: []ai.ToolCall{{ID: "tc_1", Name: "ok", Arguments: `{}`}}},
					{Role: "tool", ToolCallID: "tc_1", Content: "ok"},
				},
				CacheBreakpoints: []ai.CacheBreakpoint{{Position: "tool_result", TTL: "ephemeral"}},
			},
			position:       "tool_result",
			wantApplicable: true,
			wantTooSmall:   false,
		},
		{
			name: "short_entire_conversation_warns_tool_result",
			req: &ai.Request{
				Model: "claude-sonnet-5",
				Messages: []ai.Message{
					{Role: "user", Content: "hi"},
					{Role: "assistant", ToolCalls: []ai.ToolCall{{ID: "tc_1", Name: "ok", Arguments: `{}`}}},
					{Role: "tool", ToolCallID: "tc_1", Content: "ok"},
				},
				CacheBreakpoints: []ai.CacheBreakpoint{{Position: "tool_result", TTL: "ephemeral"}},
			},
			position:       "tool_result",
			wantApplicable: true,
			wantTooSmall:   true,
		},
		{
			name: "no_target_message_not_applicable",
			req: &ai.Request{
				Model:            "claude-sonnet-5",
				Messages:         []ai.Message{{Role: "user", Content: "hi"}},
				CacheBreakpoints: []ai.CacheBreakpoint{{Position: "tool_result", TTL: "ephemeral"}},
			},
			position:       "tool_result",
			wantApplicable: false,
			wantTooSmall:   false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, _, applicable, tooSmall := cumulativeCachePrefixTooSmall(tc.req, tc.position)
			if applicable != tc.wantApplicable {
				t.Errorf("applicable = %v, want %v", applicable, tc.wantApplicable)
			}
			if tooSmall != tc.wantTooSmall {
				t.Errorf("tooSmall = %v, want %v", tooSmall, tc.wantTooSmall)
			}
			// Also ensure warnIfCachePrefixTooSmall runs cleanly without panic.
			warnIfCachePrefixTooSmall(tc.req)
		})
	}
}
