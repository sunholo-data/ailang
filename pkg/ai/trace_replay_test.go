package ai

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/trace"
)

type recordingReplayProvider struct {
	requests []*Request
	stepReqs []*Request
	errFor   map[string]error
}

func (p *recordingReplayProvider) Name() string { return "openrouter" }

func (p *recordingReplayProvider) Generate(_ context.Context, req *Request) (*Response, error) {
	clone := *req
	p.requests = append(p.requests, &clone)
	if err, ok := p.errFor[req.Model]; ok {
		return nil, err
	}
	resp := &Response{
		Text:           `{"ok":true}`,
		Model:          req.Model,
		RequestedModel: req.Model,
		InputTokens:    10,
		OutputTokens:   5,
	}
	if len(req.ResponseModalities) > 0 && req.ResponseModalities[0] == "IMAGE" {
		resp.ImageData = []byte("PNGDATA")
		resp.ImageMIME = "image/png"
	}
	return resp, nil
}

func (p *recordingReplayProvider) Step(_ context.Context, req *Request) (*Response, error) {
	clone := *req
	p.stepReqs = append(p.stepReqs, &clone)
	if err, ok := p.errFor[req.Model]; ok {
		return nil, err
	}
	return &Response{
		Text:           "step-ok",
		Model:          req.Model,
		RequestedModel: req.Model,
		FinishReason:   "stop",
	}, nil
}

func (p *recordingReplayProvider) StreamStep(_ context.Context, req *Request, onChunk func(StreamChunk)) (*Response, error) {
	clone := *req
	p.stepReqs = append(p.stepReqs, &clone)
	if err, ok := p.errFor[req.Model]; ok {
		return nil, err
	}
	if onChunk != nil {
		onChunk(StreamContentDelta{Text: "stream-ok"})
	}
	return &Response{
		Text:           "stream-ok",
		Model:          req.Model,
		RequestedModel: req.Model,
		FinishReason:   "stop",
	}, nil
}

func sampleRoutedBaselineTrace() []trace.TraceEvent {
	return []trace.TraceEvent{
		{
			Version: "1.0",
			Event:   trace.EventModuleStart,
			Module:  &trace.ModuleEvent{Name: "examples/routed_ai", Caps: []string{"IO", "AI"}},
		},
		{
			Version: "1.0",
			Event:   trace.EventEffect,
			Effect:  &trace.EffectEvent{EffectName: "IO", OpName: "println", Args: []string{"starting"}},
		},
		{
			Version: "1.0",
			Event:   trace.EventEffect,
			Effect: &trace.EffectEvent{
				EffectName: "AI",
				OpName:     "call",
				Route: &trace.ResolvedRoute{
					RequestedModel:   "openrouter/auto",
					ResolvedModel:    "anthropic/claude-sonnet-4.5",
					ResolvedProvider: "Anthropic",
				},
			},
		},
		{
			Version: "1.0",
			Event:   trace.EventEffect,
			Effect: &trace.EffectEvent{
				EffectName: "AI",
				OpName:     "callJson",
				Route: &trace.ResolvedRoute{
					RequestedModel:   "openrouter/auto",
					ResolvedModel:    "openai/gpt-5.1",
					ResolvedProvider: "OpenAI",
				},
			},
		},
		{
			Version: "1.0",
			Event:   trace.EventEffect,
			Effect: &trace.EffectEvent{
				EffectName: "AI",
				OpName:     "step",
				Route: &trace.ResolvedRoute{
					RequestedModel:   "openrouter/auto",
					ResolvedModel:    "google/gemini-2.5-pro",
					ResolvedProvider: "Google",
				},
			},
		},
		{
			Version: "1.0",
			Event:   trace.EventEffect,
			Effect: &trace.EffectEvent{
				EffectName: "AI",
				OpName:     "stepWithStream",
				Route: &trace.ResolvedRoute{
					RequestedModel:   "openrouter/auto",
					ResolvedModel:    "deepseek/deepseek-r1",
					ResolvedProvider: "DeepSeek",
				},
			},
		},
		{
			Version: "1.0",
			Event:   trace.EventEffect,
			Effect: &trace.EffectEvent{
				EffectName: "AI",
				OpName:     "callImageBase64",
				Route: &trace.ResolvedRoute{
					RequestedModel:   "openrouter/auto",
					ResolvedModel:    "google/gemini-2.5-flash-image",
					ResolvedProvider: "Google",
				},
			},
		},
	}
}

func TestTraceReplayHandler_PinsToResolvedModelAndBypassesRouting(t *testing.T) {
	prov := &recordingReplayProvider{}
	policy := &AIRoutingPolicy{
		Order:         []string{"anthropic", "openai"},
		AllowFallback: true,
		Prefer:        PreferCheapest,
	}
	base := NewHandler(prov, "openrouter/auto",
		WithRoutingPolicy(policy),
		WithDeclaredAIMode(AIModeFixed),
	)
	baseline := sampleRoutedBaselineTrace()

	if got := FirstBaselineAIModel(baseline, false); got != "anthropic/claude-sonnet-4.5" {
		t.Fatalf("FirstBaselineAIModel(pinned) = %q, want %q", got, "anthropic/claude-sonnet-4.5")
	}
	if got := FirstBaselineAIModel(baseline, true); got != "openrouter/auto" {
		t.Fatalf("FirstBaselineAIModel(reroute) = %q, want %q", got, "openrouter/auto")
	}

	replay := NewTraceReplayHandler(base, baseline)
	if replay.Reroute() {
		t.Fatal("expected default Reroute() == false")
	}

	if _, err := replay.Call("hello"); err != nil {
		t.Fatalf("Call: %v", err)
	}
	if _, err := replay.CallJson("json prompt", ""); err != nil {
		t.Fatalf("CallJson: %v", err)
	}
	if _, err := replay.Step("openrouter/auto", []Message{{Role: "user", Content: "hi"}}, nil); err != nil {
		t.Fatalf("Step: %v", err)
	}
	if _, err := replay.StepWithStream("openrouter/auto", []Message{{Role: "user", Content: "stream"}}, nil, nil, nil); err != nil {
		t.Fatalf("StepWithStream: %v", err)
	}
	if _, err := replay.CallImageBase64("draw a cat", `{"model":"openrouter/auto","aspect_ratio":"1:1"}`); err != nil {
		t.Fatalf("CallImageBase64: %v", err)
	}

	if replay.Cursor() != 5 {
		t.Fatalf("Cursor() = %d, want 5", replay.Cursor())
	}
	if len(replay.Warnings()) != 0 {
		t.Fatalf("unexpected warnings: %+v", replay.Warnings())
	}

	if len(prov.requests) != 3 {
		t.Fatalf("Generate request count = %d, want 3", len(prov.requests))
	}
	wantGenModels := []string{
		"anthropic/claude-sonnet-4.5",
		"openai/gpt-5.1",
		"google/gemini-2.5-flash-image",
	}
	for i, want := range wantGenModels {
		if prov.requests[i].Model != want {
			t.Errorf("Generate[%d].Model = %q, want %q", i, prov.requests[i].Model, want)
		}
		if prov.requests[i].Routing != nil {
			t.Errorf("Generate[%d].Routing = %+v, want nil (pinned replay must bypass routing)", i, prov.requests[i].Routing)
		}
	}

	if len(prov.stepReqs) != 2 {
		t.Fatalf("Step request count = %d, want 2", len(prov.stepReqs))
	}
	wantStepModels := []string{
		"google/gemini-2.5-pro",
		"deepseek/deepseek-r1",
	}
	for i, want := range wantStepModels {
		if prov.stepReqs[i].Model != want {
			t.Errorf("Step[%d].Model = %q, want %q", i, prov.stepReqs[i].Model, want)
		}
		if prov.stepReqs[i].Routing != nil {
			t.Errorf("Step[%d].Routing = %+v, want nil (pinned replay must bypass routing)", i, prov.stepReqs[i].Routing)
		}
	}
}

func TestTraceReplayHandler_ReroutePreservesLiveRouting(t *testing.T) {
	prov := &recordingReplayProvider{}
	policy := &AIRoutingPolicy{
		Order:         []string{"anthropic", "openai"},
		AllowFallback: true,
		Prefer:        PreferCheapest,
	}
	base := NewHandler(prov, "openrouter/auto",
		WithRoutingPolicy(policy),
		WithDeclaredAIMode(AIModeRouteable),
	)
	replay := NewTraceReplayHandler(base, sampleRoutedBaselineTrace(), WithTraceReplayReroute(true))
	if !replay.Reroute() {
		t.Fatal("expected Reroute() == true")
	}

	if _, err := replay.Call("hello"); err != nil {
		t.Fatalf("Call: %v", err)
	}
	if _, err := replay.Step("openrouter/auto", []Message{{Role: "user", Content: "hi"}}, nil); err != nil {
		t.Fatalf("Step: %v", err)
	}

	if len(prov.requests) != 1 {
		t.Fatalf("Generate count = %d, want 1", len(prov.requests))
	}
	if prov.requests[0].Model != "openrouter/auto" {
		t.Errorf("Generate[0].Model = %q, want openrouter/auto", prov.requests[0].Model)
	}
	if prov.requests[0].Routing == nil || prov.requests[0].Routing.Prefer != PreferCheapest {
		t.Errorf("Generate[0].Routing = %+v, want live routing policy", prov.requests[0].Routing)
	}

	if len(prov.stepReqs) != 1 {
		t.Fatalf("Step count = %d, want 1", len(prov.stepReqs))
	}
	if prov.stepReqs[0].Model != "openrouter/auto" {
		t.Errorf("Step[0].Model = %q, want openrouter/auto", prov.stepReqs[0].Model)
	}
	if prov.stepReqs[0].Routing == nil || prov.stepReqs[0].Routing.Prefer != PreferCheapest {
		t.Errorf("Step[0].Routing = %+v, want live routing policy", prov.stepReqs[0].Routing)
	}
}

func TestTraceReplayHandler_UnavailableResolvedModel_EmitsStructuredWarning(t *testing.T) {
	baseline := []trace.TraceEvent{
		{
			Version: "1.0",
			Event:   trace.EventEffect,
			Effect: &trace.EffectEvent{
				EffectName: "AI",
				OpName:     "call",
				Route: &trace.ResolvedRoute{
					RequestedModel: "openrouter/auto",
					ResolvedModel:  "retired/old-model-v0",
				},
			},
		},
	}

	t.Run("provider_returns_model_not_found", func(t *testing.T) {
		prov := &recordingReplayProvider{
			errFor: map[string]error{
				"retired/old-model-v0": NewAIError(
					CodeModelNotFound,
					"openrouter API error (status 404): retired/old-model-v0 is not a valid model ID",
					false,
				),
			},
		}
		base := NewHandler(prov, "openrouter/auto", WithRoutingPolicy(&AIRoutingPolicy{Prefer: PreferCheapest}))
		var callbackWarnings []TraceReplayWarning
		replay := NewTraceReplayHandler(base, baseline,
			WithTraceReplayWarningHandler(func(w TraceReplayWarning) {
				callbackWarnings = append(callbackWarnings, w)
			}),
		)

		_, err := replay.Call("test")
		if err == nil {
			t.Fatal("expected error for unavailable resolved_model, got nil")
		}
		var aiErr *AIError
		if !errors.As(err, &aiErr) || aiErr.Code != CodeModelNotFound {
			t.Fatalf("expected CodeModelNotFound AIError, got %v", err)
		}
		if len(prov.requests) != 1 {
			t.Fatalf("provider called %d times, want 1 (must not silently fall back to live routing)", len(prov.requests))
		}
		if len(callbackWarnings) != 1 || len(replay.Warnings()) != 1 {
			t.Fatalf("warnings = %+v / callback = %+v, want 1 structured warning", replay.Warnings(), callbackWarnings)
		}
		w := replay.Warnings()[0]
		if w.Code != ReplayWarnResolvedModelUnavailable {
			t.Errorf("warning.Code = %q, want %q", w.Code, ReplayWarnResolvedModelUnavailable)
		}
		if w.CallIndex != 0 || w.OpName != "call" {
			t.Errorf("warning index/op = %d/%q, want 0/call", w.CallIndex, w.OpName)
		}
		if w.RequestedModel != "openrouter/auto" || w.ResolvedModel != "retired/old-model-v0" {
			t.Errorf("warning models = %q -> %q, want openrouter/auto -> retired/old-model-v0", w.RequestedModel, w.ResolvedModel)
		}
		if !strings.Contains(w.Message, "retired/old-model-v0") {
			t.Errorf("warning.Message = %q, expected resolved_model mention", w.Message)
		}
	})

	t.Run("model_checker_reports_unavailable", func(t *testing.T) {
		prov := &recordingReplayProvider{}
		base := NewHandler(prov, "openrouter/auto")
		var gotWarning TraceReplayWarning
		replay := NewTraceReplayHandler(base, baseline,
			WithTraceReplayModelChecker(func(model string) (bool, string) {
				if model == "retired/old-model-v0" {
					return false, "removed from provider catalog"
				}
				return true, ""
			}),
			WithTraceReplayWarningHandler(func(w TraceReplayWarning) {
				gotWarning = w
			}),
		)

		_, err := replay.Call("test")
		if err == nil {
			t.Fatal("expected error when model checker reports resolved_model unavailable")
		}
		var aiErr *AIError
		if !errors.As(err, &aiErr) || aiErr.Code != CodeModelNotFound {
			t.Fatalf("expected CodeModelNotFound AIError, got %v", err)
		}
		if len(prov.requests) != 0 {
			t.Fatalf("expected 0 provider calls when preflight model checker fails, got %d", len(prov.requests))
		}
		if gotWarning.Code != ReplayWarnResolvedModelUnavailable {
			t.Fatalf("gotWarning = %+v, want Code=%s", gotWarning, ReplayWarnResolvedModelUnavailable)
		}
		if !strings.Contains(gotWarning.Message, "removed from provider catalog") {
			t.Errorf("gotWarning.Message = %q, want checker reason", gotWarning.Message)
		}
	})
}

func TestTraceReplayHandler_BackCompat_UnroutedAndJSONL(t *testing.T) {
	jsonl := strings.Join([]string{
		`{"version":"1.0","event":"effect","timestamp_ns":1,"effect":{"effect_name":"AI","op_name":"call"}}`,
		`{"version":"1.0","event":"effect","timestamp_ns":2,"effect":{"effect_name":"AI","op_name":"call","route":{"requested_model":"openrouter/auto","resolved_model":"anthropic/claude-sonnet-4.5"}}}`,
	}, "\n")

	prov := &recordingReplayProvider{}
	base := NewHandler(prov, "gemini-2.5-flash")
	replay, err := NewTraceReplayHandlerFromJSONL(base, strings.NewReader(jsonl))
	if err != nil {
		t.Fatalf("NewTraceReplayHandlerFromJSONL: %v", err)
	}

	// Event 0: unrouted pre-M3 event -> keeps base handler model ("gemini-2.5-flash").
	if _, err := replay.Call("first"); err != nil {
		t.Fatalf("first Call: %v", err)
	}
	// Event 1: routed event -> pins to "anthropic/claude-sonnet-4.5".
	if _, err := replay.Call("second"); err != nil {
		t.Fatalf("second Call: %v", err)
	}
	// Event 2 (past baseline length): falls through to base handler cleanly.
	if _, err := replay.Call("third"); err != nil {
		t.Fatalf("third Call: %v", err)
	}

	want := []string{"gemini-2.5-flash", "anthropic/claude-sonnet-4.5", "gemini-2.5-flash"}
	if len(prov.requests) != len(want) {
		t.Fatalf("requests = %d, want %d", len(prov.requests), len(want))
	}
	for i, w := range want {
		if prov.requests[i].Model != w {
			t.Errorf("requests[%d].Model = %q, want %q", i, prov.requests[i].Model, w)
		}
	}

	// Malformed JSONL must fail loudly (no silent fallback).
	if _, err := NewTraceReplayHandlerFromJSONL(base, strings.NewReader("{bad-json\n")); err == nil {
		t.Fatal("expected error on malformed trace JSONL, got nil")
	}
}
