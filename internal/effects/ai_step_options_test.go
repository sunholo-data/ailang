package effects

import (
	"context"
	"testing"

	"github.com/sunholo-data/ailang/internal/ai"
	"github.com/sunholo-data/ailang/internal/eval"
)

// Compile-time checks: all built-in handlers satisfy AIHandlerWithOptions.
var (
	_ AIHandlerWithOptions = (*ai.Handler)(nil)
	_ AIHandlerWithOptions = (*StubAIHandler)(nil)
	_ AIHandlerWithOptions = (*FixtureAIHandler)(nil)
	_ AIHandlerWithOptions = (*HostAIHandler)(nil)
)

type captureStepProvider struct {
	lastReq *ai.Request
}

func (p *captureStepProvider) Generate(_ context.Context, req *ai.Request) (*ai.Response, error) {
	cp := *req
	p.lastReq = &cp
	return &ai.Response{Text: "ok", Model: req.Model}, nil
}

func (p *captureStepProvider) Step(_ context.Context, req *ai.Request) (*ai.Response, error) {
	cp := *req
	p.lastReq = &cp
	return &ai.Response{Text: "ok", FinishReason: "stop", Model: req.Model}, nil
}

func (p *captureStepProvider) Name() string { return "capture" }

func stepOptionsArgs(model, options string) []eval.Value {
	return []eval.Value{
		&eval.StringValue{Value: model},
		&eval.ListValue{Elements: []eval.Value{
			messageRecordVal("user", "hi", nil, ""),
		}},
		&eval.ListValue{Elements: []eval.Value{}},
		&eval.ListValue{Elements: []eval.Value{}},
		&eval.StringValue{Value: options},
	}
}

func TestAIStepWithOptions_PrecedenceAndValidation(t *testing.T) {
	p := &captureStepProvider{}
	h := ai.NewHandler(p, "default-model", ai.WithReasoningEffort(ai.ReasoningEffortHigh))
	ctx := &EffContext{AI: NewAIContext(h)}

	// 1. Empty options "" inherits handler default ("high").
	out, err := aiStepWithOptions(ctx, stepOptionsArgs("", ""))
	if err != nil {
		t.Fatalf("unexpected Go error: %v", err)
	}
	if tagged := out.(*eval.TaggedValue); tagged.CtorName != "Ok" {
		t.Fatalf("expected Ok, got %s: %v", tagged.CtorName, tagged.Fields)
	}
	if p.lastReq.ReasoningEffort != ai.ReasoningEffortHigh {
		t.Fatalf("empty options: ReasoningEffort = %q, want high", p.lastReq.ReasoningEffort)
	}

	// 2. Empty object "{}" inherits handler default ("high").
	out, err = aiStepWithOptions(ctx, stepOptionsArgs("", "{}"))
	if err != nil {
		t.Fatalf("unexpected Go error: %v", err)
	}
	if tagged := out.(*eval.TaggedValue); tagged.CtorName != "Ok" {
		t.Fatalf("expected Ok, got %s", tagged.CtorName)
	}
	if p.lastReq.ReasoningEffort != ai.ReasoningEffortHigh {
		t.Fatalf("{} options: ReasoningEffort = %q, want high", p.lastReq.ReasoningEffort)
	}

	// 3. Per-call {"reasoning_effort":"max"} overrides handler default.
	out, err = aiStepWithOptions(ctx, stepOptionsArgs("", `{"reasoning_effort":"max"}`))
	if err != nil {
		t.Fatalf("unexpected Go error: %v", err)
	}
	if tagged := out.(*eval.TaggedValue); tagged.CtorName != "Ok" {
		t.Fatalf("expected Ok, got %s", tagged.CtorName)
	}
	if p.lastReq.ReasoningEffort != ai.ReasoningEffortMax {
		t.Fatalf("override options: ReasoningEffort = %q, want max", p.lastReq.ReasoningEffort)
	}

	// 4. Unknown JSON key fails loudly with Err(AIError{code: "SchemaValidation", retryable: false}).
	for _, bad := range []string{
		`{"unknown_key": "x"}`,
		`{"reasoning_effort": "bogus"}`,
		`{not-json`,
	} {
		out, err = aiStepWithOptions(ctx, stepOptionsArgs("", bad))
		if err != nil {
			t.Fatalf("bad options %q: unexpected Go error %v", bad, err)
		}
		tagged := out.(*eval.TaggedValue)
		if tagged.CtorName != "Err" {
			t.Fatalf("bad options %q: expected Err, got %s", bad, tagged.CtorName)
		}
		errRec := tagged.Fields[0].(*eval.RecordValue)
		code := errRec.Fields["code"].(*eval.StringValue).Value
		retryable := errRec.Fields["retryable"].(*eval.BoolValue).Value
		if code != string(ai.CodeSchemaValidation) || retryable {
			t.Fatalf("bad options %q: got code=%q retryable=%v, want SchemaValidation/false", bad, code, retryable)
		}
	}
}

func TestAIStepWithOptions_PlainAIHandlerFallbackAndReject(t *testing.T) {
	// fakeStepHandler implements AIHandler but NOT AIHandlerWithOptions.
	h := &fakeStepHandler{
		stepResp: &ai.Response{Text: "ok", FinishReason: "stop"},
	}
	ctx := &EffContext{AI: NewAIContext(h)}

	// Empty options fall back to StepWithCache.
	out, err := aiStepWithOptions(ctx, stepOptionsArgs("m", "{}"))
	if err != nil {
		t.Fatalf("unexpected Go error: %v", err)
	}
	if tagged := out.(*eval.TaggedValue); tagged.CtorName != "Ok" {
		t.Fatalf("empty options on plain handler: got %s, want Ok", tagged.CtorName)
	}

	// Non-empty options fail loudly with CapabilityNotSupported.
	out, err = aiStepWithOptions(ctx, stepOptionsArgs("m", `{"reasoning_effort":"max"}`))
	if err != nil {
		t.Fatalf("unexpected Go error: %v", err)
	}
	tagged := out.(*eval.TaggedValue)
	if tagged.CtorName != "Err" {
		t.Fatalf("non-empty options on plain handler: got %s, want Err", tagged.CtorName)
	}
	errRec := tagged.Fields[0].(*eval.RecordValue)
	if code := errRec.Fields["code"].(*eval.StringValue).Value; code != string(ai.CodeCapabilityNotSupported) {
		t.Fatalf("code = %q, want CapabilityNotSupported", code)
	}
}
