package ai

import (
	"context"
	"errors"
	"testing"
)

type captureReasoningProvider struct {
	lastReq *Request
}

func (p *captureReasoningProvider) Generate(_ context.Context, req *Request) (*Response, error) {
	cp := *req
	p.lastReq = &cp
	return &Response{Text: "ok", Model: req.Model}, nil
}

func (p *captureReasoningProvider) Step(_ context.Context, req *Request) (*Response, error) {
	cp := *req
	p.lastReq = &cp
	return &Response{Text: "ok", FinishReason: "stop", Model: req.Model}, nil
}

func (p *captureReasoningProvider) StreamStep(_ context.Context, req *Request, _ func(StreamChunk)) (*Response, error) {
	cp := *req
	p.lastReq = &cp
	return &Response{Text: "ok", FinishReason: "stop", Model: req.Model}, nil
}

func (p *captureReasoningProvider) Name() string { return "capture" }

func TestHandler_WithReasoningEffort_ThreadsAllMethods(t *testing.T) {
	p := &captureReasoningProvider{}
	h := NewHandler(p, "test-model", WithReasoningEffort(ReasoningEffortMax))

	if _, err := h.Call("hi"); err != nil {
		t.Fatalf("Call: %v", err)
	}
	if p.lastReq.ReasoningEffort != ReasoningEffortMax {
		t.Fatalf("Call ReasoningEffort = %q, want %q", p.lastReq.ReasoningEffort, ReasoningEffortMax)
	}

	if _, err := h.CallJson("hi", ""); err != nil {
		t.Fatalf("CallJson: %v", err)
	}
	if p.lastReq.ReasoningEffort != ReasoningEffortMax {
		t.Fatalf("CallJson ReasoningEffort = %q, want %q", p.lastReq.ReasoningEffort, ReasoningEffortMax)
	}

	if _, err := h.CallWithContext(context.Background(), "hi"); err != nil {
		t.Fatalf("CallWithContext: %v", err)
	}
	if p.lastReq.ReasoningEffort != ReasoningEffortMax {
		t.Fatalf("CallWithContext ReasoningEffort = %q, want %q", p.lastReq.ReasoningEffort, ReasoningEffortMax)
	}

	if _, err := h.GenerateWithDetails(context.Background(), "hi"); err != nil {
		t.Fatalf("GenerateWithDetails: %v", err)
	}
	if p.lastReq.ReasoningEffort != ReasoningEffortMax {
		t.Fatalf("GenerateWithDetails ReasoningEffort = %q, want %q", p.lastReq.ReasoningEffort, ReasoningEffortMax)
	}

	msgs := []Message{{Role: "user", Content: "hi"}}
	if _, err := h.StepWithCache("", msgs, nil, nil); err != nil {
		t.Fatalf("StepWithCache: %v", err)
	}
	if p.lastReq.ReasoningEffort != ReasoningEffortMax {
		t.Fatalf("StepWithCache ReasoningEffort = %q, want %q", p.lastReq.ReasoningEffort, ReasoningEffortMax)
	}

	if _, err := h.StepWithStream("", msgs, nil, nil, nil); err != nil {
		t.Fatalf("StepWithStream: %v", err)
	}
	if p.lastReq.ReasoningEffort != ReasoningEffortMax {
		t.Fatalf("StepWithStream ReasoningEffort = %q, want %q", p.lastReq.ReasoningEffort, ReasoningEffortMax)
	}

	// StepWithOptions: empty inherits handler default.
	if _, err := h.StepWithOptions("", msgs, nil, nil, StepOptions{}); err != nil {
		t.Fatalf("StepWithOptions(empty): %v", err)
	}
	if p.lastReq.ReasoningEffort != ReasoningEffortMax {
		t.Fatalf("StepWithOptions(empty) ReasoningEffort = %q, want %q", p.lastReq.ReasoningEffort, ReasoningEffortMax)
	}

	// StepWithOptions: non-empty per-call effort overrides handler default.
	if _, err := h.StepWithOptions("", msgs, nil, nil, StepOptions{ReasoningEffort: ReasoningEffortLow}); err != nil {
		t.Fatalf("StepWithOptions(low): %v", err)
	}
	if p.lastReq.ReasoningEffort != ReasoningEffortLow {
		t.Fatalf("StepWithOptions(low) ReasoningEffort = %q, want %q", p.lastReq.ReasoningEffort, ReasoningEffortLow)
	}
}

func TestHandler_WithAllowUnverifiedReasoningEffort_ThreadsAllMethods(t *testing.T) {
	allow, err := ParseUnverifiedEffortAllowlist("ollama:deepseek-v4.1-flash:cloud")
	if err != nil {
		t.Fatalf("ParseUnverifiedEffortAllowlist: %v", err)
	}
	p := &captureReasoningProvider{}
	h := NewHandler(p, "deepseek-v4.1-flash:cloud", WithAllowUnverifiedReasoningEffort(allow))
	msgs := []Message{{Role: "user", Content: "hi"}}

	checks := []struct {
		name string
		run  func() error
	}{
		{"Call", func() error { _, e := h.Call("hi"); return e }},
		{"CallJson", func() error { _, e := h.CallJson("hi", ""); return e }},
		{"CallWithContext", func() error { _, e := h.CallWithContext(context.Background(), "hi"); return e }},
		{"GenerateWithDetails", func() error { _, e := h.GenerateWithDetails(context.Background(), "hi"); return e }},
		{"StepWithOptions", func() error { _, e := h.StepWithOptions("", msgs, nil, nil, StepOptions{}); return e }},
		{"StepWithStreamOptions", func() error { _, e := h.StepWithStreamOptions("", msgs, nil, nil, StepOptions{}, nil); return e }},
	}
	for _, tc := range checks {
		p.lastReq = nil
		if err := tc.run(); err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		if p.lastReq == nil || p.lastReq.AllowUnverifiedReasoningEffort != allow {
			t.Fatalf("%s: AllowUnverifiedReasoningEffort was not forwarded", tc.name)
		}
	}
}

func TestParseStepOptions(t *testing.T) {
	// Empty and {} succeed with zero value.
	for _, raw := range []string{"", "   ", "{}"} {
		opts, err := ParseStepOptions(raw)
		if err != nil {
			t.Fatalf("ParseStepOptions(%q): unexpected error %v", raw, err)
		}
		if opts != (StepOptions{}) {
			t.Fatalf("ParseStepOptions(%q) = %+v, want zero", raw, opts)
		}
	}

	// Valid effort levels succeed.
	for _, level := range []string{"off", "low", "medium", "high", "xhigh", "max"} {
		opts, err := ParseStepOptions(`{"reasoning_effort":"` + level + `"}`)
		if err != nil {
			t.Fatalf("ParseStepOptions(%s): unexpected error %v", level, err)
		}
		if opts.ReasoningEffort != level {
			t.Fatalf("got %q, want %q", opts.ReasoningEffort, level)
		}
	}

	// Unknown keys, invalid values, malformed JSON, trailing tokens fail loudly with SchemaValidation.
	for _, bad := range []string{
		`{"unknown_key": true}`,
		`{"reasoning_effort": "turbo"}`,
		`{"reasoning_effort": 42}`,
		`not json`,
		`{}{}`,
	} {
		_, err := ParseStepOptions(bad)
		if err == nil {
			t.Fatalf("ParseStepOptions(%q): expected error, got nil", bad)
		}
		var aiErr *AIError
		if !errors.As(err, &aiErr) {
			t.Fatalf("ParseStepOptions(%q): error %T is not *AIError", bad, err)
		}
		if aiErr.Code != CodeSchemaValidation || aiErr.Retryable {
			t.Fatalf("ParseStepOptions(%q): code=%q retryable=%v, want non-retryable SchemaValidation", bad, aiErr.Code, aiErr.Retryable)
		}
	}
}
