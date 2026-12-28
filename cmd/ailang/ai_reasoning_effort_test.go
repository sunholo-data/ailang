package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/effects"
	"github.com/sunholo-data/ailang/pkg/ai"
)

func TestAISetup_ValidateReasoningEffort(t *testing.T) {
	for _, valid := range []string{"", "off", "low", "medium", "high", "xhigh", "max"} {
		if err := (aiSetup{ReasoningEffort: valid}).validateReasoningEffort(); err != nil {
			t.Errorf("validateReasoningEffort(%q): unexpected error %v", valid, err)
		}
	}
	for _, invalid := range []string{"turbo", "HIGH", "none", "minimal"} {
		err := (aiSetup{ReasoningEffort: invalid}).validateReasoningEffort()
		if err == nil {
			t.Errorf("validateReasoningEffort(%q): expected error, got nil", invalid)
			continue
		}
		if !strings.Contains(err.Error(), "--ai-reasoning-effort") {
			t.Errorf("validateReasoningEffort(%q): error %q should name flag", invalid, err.Error())
		}
	}
}

func TestPrepareAndSetupAIHandler_RejectsInvalidReasoningEffortEarly(t *testing.T) {
	effCtx := effects.NewEffContext(nil)
	cfg := aiSetup{Stub: true, ReasoningEffort: "bogus"}

	if err := prepareRunAIHandler(effCtx, cfg, nil, nil); err == nil {
		t.Fatal("prepareRunAIHandler: expected error for invalid reasoning effort, got nil")
	}
	if err := setupAIHandler(effCtx, cfg, nil, nil); err == nil {
		t.Fatal("setupAIHandler: expected error for invalid reasoning effort, got nil")
	}
}

func TestAISetup_ResolveAllowUnverifiedEffort_Precedence(t *testing.T) {
	// Default unset -> nil (strict refusal).
	t.Setenv("AILANG_AI_ALLOW_UNVERIFIED_EFFORT", "")
	if allow, err := (aiSetup{}).resolveAllowUnverifiedEffort(); err != nil || allow != nil {
		t.Fatalf("unset: got (%v, %v), want (nil, nil)", allow, err)
	}

	// Env fallback applies when flag is empty.
	t.Setenv("AILANG_AI_ALLOW_UNVERIFIED_EFFORT", "ollama:deepseek-v4.1-flash:cloud")
	allow, err := (aiSetup{}).resolveAllowUnverifiedEffort()
	if err != nil {
		t.Fatalf("env fallback: unexpected error %v", err)
	}
	if !allow.Allows("ollama", "deepseek-v4.1-flash:cloud") || allow.Allows("openai", "gpt-6-luna") {
		t.Fatalf("env fallback matcher mismatch: %v", allow)
	}

	// Flag "false" / "0" overrides an inherited enabled env var.
	t.Setenv("AILANG_AI_ALLOW_UNVERIFIED_EFFORT", "1")
	for _, off := range []string{"0", "false", "FALSE"} {
		allow, err := (aiSetup{AllowUnverifiedEffort: off}).resolveAllowUnverifiedEffort()
		if err != nil || allow != nil {
			t.Fatalf("flag %q overriding env=1: got (%v, %v), want (nil, nil)", off, allow, err)
		}
	}

	// Non-empty flag replaces env var completely.
	allow, err = (aiSetup{AllowUnverifiedEffort: "openai:gpt-6-luna"}).resolveAllowUnverifiedEffort()
	if err != nil {
		t.Fatalf("flag override: unexpected error %v", err)
	}
	if !allow.Allows("openai", "gpt-6-luna") || allow.Allows("ollama", "deepseek-v4.1-flash:cloud") {
		t.Fatalf("flag override matcher mismatch: %v", allow)
	}

	// Malformed flag and env fail loudly naming the source.
	if _, err := (aiSetup{AllowUnverifiedEffort: "1,ollama:*"}).resolveAllowUnverifiedEffort(); err == nil || !strings.Contains(err.Error(), "--ai-allow-unverified-effort") {
		t.Fatalf("malformed flag: got %v, want error naming --ai-allow-unverified-effort", err)
	}
	t.Setenv("AILANG_AI_ALLOW_UNVERIFIED_EFFORT", "a,,b")
	if _, err := (aiSetup{}).resolveAllowUnverifiedEffort(); err == nil || !strings.Contains(err.Error(), "AILANG_AI_ALLOW_UNVERIFIED_EFFORT") {
		t.Fatalf("malformed env: got %v, want error naming AILANG_AI_ALLOW_UNVERIFIED_EFFORT", err)
	}

	// Both prepareRunAIHandler and setupAIHandler reject malformed opt-in early.
	t.Setenv("AILANG_AI_ALLOW_UNVERIFIED_EFFORT", "")
	badCfg := aiSetup{Stub: true, AllowUnverifiedEffort: "1,foo"}
	if err := prepareRunAIHandler(effects.NewEffContext(nil), badCfg, nil, nil); err == nil {
		t.Fatal("prepareRunAIHandler: expected error for malformed allowlist")
	}
	if err := setupAIHandler(effects.NewEffContext(nil), badCfg, nil, nil); err == nil {
		t.Fatal("setupAIHandler: expected error for malformed allowlist")
	}
}

func TestPrepareAndSetupAIHandler_ThreadsAllowUnverifiedEffortAndRoutes(t *testing.T) {
	var capturedPaths []string
	var capturedBodies []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/tags" {
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `{"models":[]}`)
			return
		}
		b, _ := io.ReadAll(r.Body)
		capturedPaths = append(capturedPaths, r.URL.Path)
		capturedBodies = append(capturedBodies, string(b))
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/responses" {
			_, _ = io.WriteString(w, `{"id":"resp_1","model":"gpt-6-luna","status":"completed","output":[{"type":"message","role":"assistant","content":[{"type":"output_text","text":"ok"}]}]}`)
			return
		}
		_, _ = io.WriteString(w, `{"id":"1","model":"deepseek-v4.1-flash:cloud","choices":[{"index":0,"message":{"role":"assistant","content":"ok"},"finish_reason":"stop"}]}`)
	}))
	defer srv.Close()

	t.Setenv("OLLAMA_HOST", srv.URL)
	t.Setenv("OPENAI_BASE_URL", srv.URL)
	t.Setenv("OPENAI_API_KEY", "test-key")
	t.Setenv("AILANG_AI_ALLOW_UNVERIFIED_EFFORT", "")

	msgs := []ai.Message{{Role: "user", Content: "hi"}}
	tools := []ai.ToolSchema{{Name: "noop", Description: "d", Parameters: `{"type":"object"}`}}
	cfg := aiSetup{
		Model:                 "ollama:deepseek-v4.1-flash:cloud",
		ReasoningEffort:       "low",
		AllowUnverifiedEffort: "ollama:deepseek-v4.1-flash:cloud,openai:gpt-6-luna",
		Routes:                []string{"openai=gpt-6-luna"},
	}

	// prepareRunAIHandler (deferred `ailang run` path) threads opt-in to primary AND secondary route.
	capturedPaths = nil
	capturedBodies = nil
	ctx := effects.NewEffContext(nil)
	if err := prepareRunAIHandler(ctx, cfg, nil, nil); err != nil {
		t.Fatalf("prepareRunAIHandler: %v", err)
	}
	if _, err := ctx.AI.Step("", msgs, tools); err != nil {
		t.Fatalf("primary ollama Step via prepareRunAIHandler: %v", err)
	}
	if _, err := ctx.AI.StepWithOptions("openai:gpt-6-luna", msgs, tools, nil, ai.StepOptions{ReasoningEffort: ai.ReasoningEffortOff}); err != nil {
		t.Fatalf("route openai Step via prepareRunAIHandler: %v", err)
	}
	if len(capturedBodies) != 2 {
		t.Fatalf("expected 2 wire calls, got %d: %v", len(capturedBodies), capturedBodies)
	}
	if capturedPaths[0] != "/v1/chat/completions" || !strings.Contains(capturedBodies[0], `"reasoning_effort":"low"`) {
		t.Fatalf("primary ollama call path=%s missing reasoning_effort=low: %s", capturedPaths[0], capturedBodies[0])
	}
	if capturedPaths[1] != "/responses" || !strings.Contains(capturedBodies[1], `"reasoning":{"effort":"none"}`) {
		t.Fatalf("secondary openai call path=%s missing reasoning.effort=none: %s", capturedPaths[1], capturedBodies[1])
	}

	// setupAIHandler (eager path) threads opt-in to primary AND secondary route.
	capturedPaths = nil
	capturedBodies = nil
	eagerCtx := effects.NewEffContext(nil)
	if err := setupAIHandler(eagerCtx, cfg, nil, nil); err != nil {
		t.Fatalf("setupAIHandler: %v", err)
	}
	if _, err := eagerCtx.AI.Step("", msgs, tools); err != nil {
		t.Fatalf("primary ollama Step via setupAIHandler: %v", err)
	}
	if _, err := eagerCtx.AI.StepWithOptions("gpt6-luna", msgs, tools, nil, ai.StepOptions{ReasoningEffort: ai.ReasoningEffortOff}); err != nil {
		t.Fatalf("route openai Step via setupAIHandler: %v", err)
	}
	if len(capturedBodies) != 2 {
		t.Fatalf("expected 2 eager wire calls, got %d: %v", len(capturedBodies), capturedBodies)
	}
	if capturedPaths[0] != "/v1/chat/completions" || !strings.Contains(capturedBodies[0], `"reasoning_effort":"low"`) {
		t.Fatalf("eager primary ollama call path=%s missing reasoning_effort=low: %s", capturedPaths[0], capturedBodies[0])
	}
	if capturedPaths[1] != "/responses" || !strings.Contains(capturedBodies[1], `"reasoning":{"effort":"none"}`) {
		t.Fatalf("eager secondary openai call path=%s missing reasoning.effort=none: %s", capturedPaths[1], capturedBodies[1])
	}
}
