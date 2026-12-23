//go:build !ailang_lang

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/clikit"
	"github.com/sunholo-data/ailang/internal/effects"
	"github.com/sunholo-data/ailang/pkg/ai"
)

// Compile-time check that *ai.TraceReplayHandler satisfies every AI handler
// capability interface inspected by internal/effects.
var (
	_ effects.AIHandler                  = (*ai.TraceReplayHandler)(nil)
	_ effects.AIHandlerWithRouting       = (*ai.TraceReplayHandler)(nil)
	_ effects.AIHandlerWithImageRefs     = (*ai.TraceReplayHandler)(nil)
	_ effects.AIHandlerWithOptions       = (*ai.TraceReplayHandler)(nil)
	_ effects.AIHandlerWithStreamOptions = (*ai.TraceReplayHandler)(nil)
	_ effects.AIMediaHandler             = (*ai.TraceReplayHandler)(nil)
	_ effects.AISpeechHandler            = (*ai.TraceReplayHandler)(nil)
	_ effects.AISpeechUsageHandler       = (*ai.TraceReplayHandler)(nil)
)

func writeTempTraceJSONL(t *testing.T, lines ...string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "baseline.jsonl")
	content := strings.Join(lines, "\n") + "\n"
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatalf("write trace jsonl: %v", err)
	}
	return p
}

func TestSetupAIHandler_ReplayTracePinAndReroute(t *testing.T) {
	t.Setenv("OPENROUTER_API_KEY", "test-or-key")
	t.Setenv(clikit.EnvReplayTrace, "")
	t.Setenv(clikit.EnvReplayReroute, "")

	tracePath := writeTempTraceJSONL(t,
		`{"version":"1.0","event":"module_start","timestamp_ns":1,"module":{"name":"demo","caps":["AI"]}}`,
		`{"version":"1.0","event":"effect","timestamp_ns":2,"effect":{"effect_name":"AI","op_name":"call","route":{"requested_model":"openrouter/auto","resolved_model":"anthropic/claude-sonnet-4.5","resolved_provider":"Anthropic"}}}`,
	)

	// Default replay (Reroute=false) with empty Model infers the OpenRouter
	// model from the baseline trace and wraps the handler in *ai.TraceReplayHandler.
	effCtx := effects.NewEffContext(nil)
	effCtx.Grant(effects.NewCapability("AI"))
	if err := setupAIHandler(effCtx, aiSetup{ReplayTrace: tracePath}, nil, nil); err != nil {
		t.Fatalf("setupAIHandler(pinned): %v", err)
	}
	if effCtx.AI == nil {
		t.Fatal("expected effCtx.AI to be configured from baseline replay trace")
	}

	// Malformed replay trace fails loudly at setup (no silent fallback).
	badPath := filepath.Join(t.TempDir(), "corrupt.jsonl")
	if err := os.WriteFile(badPath, []byte("{corrupt\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := setupAIHandler(effects.NewEffContext(nil), aiSetup{Model: "openrouter/auto", ReplayTrace: badPath}, nil, nil); err == nil {
		t.Fatal("expected setupAIHandler to fail loudly on corrupt replay trace")
	}
	if err := prepareRunAIHandler(effects.NewEffContext(nil), aiSetup{Model: "openrouter/auto", ReplayTrace: badPath}, nil, nil); err == nil {
		t.Fatal("expected prepareRunAIHandler to fail loudly on corrupt replay trace")
	}
}
