package ollama

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/pkg/ai"
)

func TestOllama_Reasoning_AllPaths_FailClosedBeforeDispatch(t *testing.T) {
	hit := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hit = true
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()

	c, err := NewClient(WithFrozenEndpoint(srv.URL))
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	ctx := context.Background()
	tool := ai.ToolSchema{Name: "t", Description: "d", Parameters: `{"type":"object"}`}

	// Unregistered model with valid effort -> ErrUnsupportedReasoningEffort, 0 HTTP hits.
	for _, tc := range []struct {
		name string
		call func() error
	}{
		{
			name: "generate",
			call: func() error {
				_, err := c.Generate(ctx, &ai.Request{Model: "ollama:unregistered:cloud", UserPrompt: "hi", ReasoningEffort: ai.ReasoningEffortMax})
				return err
			},
		},
		{
			name: "native_step",
			call: func() error {
				_, err := c.Step(ctx, &ai.Request{Model: "ollama:unregistered:cloud", Messages: []ai.Message{{Role: "user", Content: "hi"}}, ReasoningEffort: ai.ReasoningEffortMax})
				return err
			},
		},
		{
			name: "v1_buffered_step",
			call: func() error {
				_, err := c.Step(ctx, &ai.Request{Model: "ollama:unregistered:cloud", Messages: []ai.Message{{Role: "user", Content: "hi"}}, Tools: []ai.ToolSchema{tool}, ReasoningEffort: ai.ReasoningEffortMax})
				return err
			},
		},
		{
			name: "v1_stream_step",
			call: func() error {
				t.Setenv("AILANG_OLLAMA_V1_STREAM", "1")
				_, err := c.StreamStep(ctx, &ai.Request{Model: "ollama:unregistered:cloud", Messages: []ai.Message{{Role: "user", Content: "hi"}}, Tools: []ai.ToolSchema{tool}, ReasoningEffort: ai.ReasoningEffortMax}, func(ai.StreamChunk) {})
				return err
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			hit = false
			err := tc.call()
			if !errors.Is(err, ai.ErrUnsupportedReasoningEffort) {
				t.Fatalf("%s: got %v, want ErrUnsupportedReasoningEffort", tc.name, err)
			}
			if hit {
				t.Fatalf("%s: HTTP request was dispatched for rejected effort", tc.name)
			}
		})
	}
}

func TestOllama_Reasoning_RegisteredModel_WirePayloads(t *testing.T) {
	restore := ai.OverrideReasoningCapabilitiesForTest(map[string]map[string]map[string]bool{
		"ollama": {
			"deepseek-v4.1-flash:cloud": {
				ai.ReasoningEffortOff:   true,
				ai.ReasoningEffortLow:   true,
				ai.ReasoningEffortHigh:  true,
				ai.ReasoningEffortXHigh: true,
				ai.ReasoningEffortMax:   true,
			},
		},
	})
	defer restore()

	var capturedPath, capturedBody string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		capturedPath = r.URL.Path
		capturedBody = string(b)
		switch r.URL.Path {
		case "/api/generate":
			w.Header().Set("Content-Type", "application/x-ndjson")
			_, _ = w.Write([]byte(`{"model":"deepseek-v4.1-flash:cloud","response":"ok","done":true}` + "\n"))
		case "/api/chat":
			w.Header().Set("Content-Type", "application/x-ndjson")
			_, _ = w.Write([]byte(`{"model":"deepseek-v4.1-flash:cloud","message":{"role":"assistant","content":"ok"},"done":true}` + "\n"))
		case "/v1/chat/completions":
			if strings.Contains(capturedBody, `"stream":true`) {
				w.Header().Set("Content-Type", "text/event-stream")
				_, _ = w.Write([]byte("data: {\"id\":\"1\",\"choices\":[{\"index\":0,\"delta\":{\"content\":\"ok\"},\"finish_reason\":\"stop\"}]}\n\n"))
				_, _ = w.Write([]byte("data: [DONE]\n\n"))
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"id": "1", "model": "deepseek-v4.1-flash:cloud",
				"choices": []map[string]any{{"index": 0, "message": map[string]any{"role": "assistant", "content": "ok"}, "finish_reason": "stop"}},
			})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	c, err := NewClient(WithFrozenEndpoint(srv.URL))
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	ctx := context.Background()
	tool := ai.ToolSchema{Name: "t", Description: "d", Parameters: `{"type":"object"}`}

	// 1. Native /api/generate with "max" -> "think":"max"
	if _, err := c.Generate(ctx, &ai.Request{Model: "ollama:deepseek-v4.1-flash:cloud", UserPrompt: "hi", ReasoningEffort: ai.ReasoningEffortMax}); err != nil {
		t.Fatalf("Generate max: %v", err)
	}
	if capturedPath != "/api/generate" || !strings.Contains(capturedBody, `"think":"max"`) {
		t.Fatalf("Generate max: path=%s body=%s", capturedPath, capturedBody)
	}

	// 2. Native /api/generate with "off" -> "think":false
	if _, err := c.Generate(ctx, &ai.Request{Model: "deepseek-v4.1-flash:cloud", UserPrompt: "hi", ReasoningEffort: ai.ReasoningEffortOff}); err != nil {
		t.Fatalf("Generate off: %v", err)
	}
	if !strings.Contains(capturedBody, `"think":false`) {
		t.Fatalf("Generate off: body=%s", capturedBody)
	}

	// 3. Native /api/generate unset -> omits "think"
	if _, err := c.Generate(ctx, &ai.Request{Model: "deepseek-v4.1-flash:cloud", UserPrompt: "hi"}); err != nil {
		t.Fatalf("Generate unset: %v", err)
	}
	if strings.Contains(capturedBody, `"think"`) {
		t.Fatalf("Generate unset leaked think: %s", capturedBody)
	}

	// 4. Native /api/chat Step with "xhigh" -> "think":"xhigh"
	if _, err := c.Step(ctx, &ai.Request{Model: "deepseek-v4.1-flash:cloud", Messages: []ai.Message{{Role: "user", Content: "hi"}}, ReasoningEffort: ai.ReasoningEffortXHigh}); err != nil {
		t.Fatalf("native Step xhigh: %v", err)
	}
	if capturedPath != "/api/chat" || !strings.Contains(capturedBody, `"think":"xhigh"`) {
		t.Fatalf("native Step xhigh: path=%s body=%s", capturedPath, capturedBody)
	}

	// 5. Native /api/chat Step with "off" -> "think":false
	if _, err := c.Step(ctx, &ai.Request{Model: "deepseek-v4.1-flash:cloud", Messages: []ai.Message{{Role: "user", Content: "hi"}}, ReasoningEffort: ai.ReasoningEffortOff}); err != nil {
		t.Fatalf("native Step off: %v", err)
	}
	if !strings.Contains(capturedBody, `"think":false`) {
		t.Fatalf("native Step off: body=%s", capturedBody)
	}

	// 6. Buffered /v1 Step (with tools) validates against "ollama" and emits reasoning_effort:"max"
	if _, err := c.Step(ctx, &ai.Request{Model: "ollama:deepseek-v4.1-flash:cloud", Messages: []ai.Message{{Role: "user", Content: "hi"}}, Tools: []ai.ToolSchema{tool}, ReasoningEffort: ai.ReasoningEffortMax}); err != nil {
		t.Fatalf("v1 buffered Step max: %v", err)
	}
	if capturedPath != "/v1/chat/completions" || !strings.Contains(capturedBody, `"reasoning_effort":"max"`) {
		t.Fatalf("v1 buffered Step max: path=%s body=%s", capturedPath, capturedBody)
	}

	// 7. Buffered /v1 Step with "off" emits reasoning_effort:"none"
	if _, err := c.Step(ctx, &ai.Request{Model: "deepseek-v4.1-flash:cloud", Messages: []ai.Message{{Role: "user", Content: "hi"}}, Tools: []ai.ToolSchema{tool}, ReasoningEffort: ai.ReasoningEffortOff}); err != nil {
		t.Fatalf("v1 buffered Step off: %v", err)
	}
	if !strings.Contains(capturedBody, `"reasoning_effort":"none"`) {
		t.Fatalf("v1 buffered Step off: body=%s", capturedBody)
	}

	// 8. Streamed /v1 StreamStep validates against "ollama" and emits reasoning_effort:"max"
	t.Setenv("AILANG_OLLAMA_V1_STREAM", "1")
	if _, err := c.StreamStep(ctx, &ai.Request{Model: "deepseek-v4.1-flash:cloud", Messages: []ai.Message{{Role: "user", Content: "hi"}}, Tools: []ai.ToolSchema{tool}, ReasoningEffort: ai.ReasoningEffortMax}, func(ai.StreamChunk) {}); err != nil {
		t.Fatalf("v1 stream Step max: %v", err)
	}
	if capturedPath != "/v1/chat/completions" || !strings.Contains(capturedBody, `"reasoning_effort":"max"`) {
		t.Fatalf("v1 stream Step max: path=%s body=%s", capturedPath, capturedBody)
	}
}

func TestOllama_Reasoning_UnverifiedOptIn_WirePayloads(t *testing.T) {
	allow, err := ai.ParseUnverifiedEffortAllowlist("ollama:deepseek-v4.1-flash:cloud,ollama:gemini-helium")
	if err != nil {
		t.Fatalf("ParseUnverifiedEffortAllowlist: %v", err)
	}

	var capturedPath, capturedBody string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		capturedPath = r.URL.Path
		capturedBody = string(b)
		switch r.URL.Path {
		case "/api/generate":
			w.Header().Set("Content-Type", "application/x-ndjson")
			_, _ = w.Write([]byte(`{"model":"deepseek-v4.1-flash:cloud","response":"ok","done":true}` + "\n"))
		case "/v1/chat/completions":
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"id": "1", "model": "deepseek-v4.1-flash:cloud",
				"choices": []map[string]any{{"index": 0, "message": map[string]any{"role": "assistant", "content": "ok"}, "finish_reason": "stop"}},
			})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	c, err := NewClient(WithFrozenEndpoint(srv.URL))
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	ctx := context.Background()
	tool := ai.ToolSchema{Name: "t", Description: "d", Parameters: `{"type":"object"}`}

	// Native /api/generate with opt-in emits "think":"low".
	if _, err := c.Generate(ctx, &ai.Request{
		Model:                          "ollama:deepseek-v4.1-flash:cloud",
		UserPrompt:                     "hi",
		ReasoningEffort:                ai.ReasoningEffortLow,
		AllowUnverifiedReasoningEffort: allow,
	}); err != nil {
		t.Fatalf("Generate opted-in: %v", err)
	}
	if capturedPath != "/api/generate" || !strings.Contains(capturedBody, `"think":"low"`) {
		t.Fatalf("Generate opted-in: path=%s body=%s", capturedPath, capturedBody)
	}

	// /v1 tool Step with opt-in forwards allowlist and emits reasoning_effort:"low".
	if _, err := c.Step(ctx, &ai.Request{
		Model:                          "ollama:deepseek-v4.1-flash:cloud",
		Messages:                       []ai.Message{{Role: "user", Content: "hi"}},
		Tools:                          []ai.ToolSchema{tool},
		ReasoningEffort:                ai.ReasoningEffortLow,
		AllowUnverifiedReasoningEffort: allow,
	}); err != nil {
		t.Fatalf("v1 Step opted-in deepseek: %v", err)
	}
	if capturedPath != "/v1/chat/completions" || !strings.Contains(capturedBody, `"reasoning_effort":"low"`) {
		t.Fatalf("v1 Step opted-in deepseek: path=%s body=%s", capturedPath, capturedBody)
	}

	// /v1 tool Step for gemini-helium behind ollama emits reasoning_effort:"medium".
	if _, err := c.Step(ctx, &ai.Request{
		Model:                          "ollama:gemini-helium",
		Messages:                       []ai.Message{{Role: "user", Content: "hi"}},
		Tools:                          []ai.ToolSchema{tool},
		ReasoningEffort:                ai.ReasoningEffortMedium,
		AllowUnverifiedReasoningEffort: allow,
	}); err != nil {
		t.Fatalf("v1 Step opted-in gemini-helium: %v", err)
	}
	if !strings.Contains(capturedBody, `"reasoning_effort":"medium"`) {
		t.Fatalf("v1 Step opted-in gemini-helium: body=%s", capturedBody)
	}

	// Unlisted model still fails closed with zero HTTP hits.
	capturedPath = ""
	if _, err := c.Step(ctx, &ai.Request{
		Model:                          "ollama:unlisted:cloud",
		Messages:                       []ai.Message{{Role: "user", Content: "hi"}},
		Tools:                          []ai.ToolSchema{tool},
		ReasoningEffort:                ai.ReasoningEffortLow,
		AllowUnverifiedReasoningEffort: allow,
	}); !errors.Is(err, ai.ErrUnsupportedReasoningEffort) {
		t.Fatalf("unlisted model: got %v, want ErrUnsupportedReasoningEffort", err)
	}
	if capturedPath != "" {
		t.Fatalf("unlisted model dispatched HTTP request to %s", capturedPath)
	}
}
