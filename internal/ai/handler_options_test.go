package ai

import (
	"context"
	"errors"
	"testing"
)

type captureAllReqProvider struct {
	lastReq *Request
	resp    *Response
}

func (p *captureAllReqProvider) Generate(_ context.Context, req *Request) (*Response, error) {
	cp := *req
	p.lastReq = &cp
	if p.resp != nil {
		return p.resp, nil
	}
	return &Response{Text: "ok", Model: req.Model}, nil
}

func (p *captureAllReqProvider) Step(_ context.Context, req *Request) (*Response, error) {
	cp := *req
	p.lastReq = &cp
	if p.resp != nil {
		return p.resp, nil
	}
	return &Response{Text: "ok", FinishReason: "stop", Model: req.Model}, nil
}

func (p *captureAllReqProvider) Name() string { return "capture" }

type captureStreamReqProvider struct {
	captureAllReqProvider
	chunks []StreamChunk
}

func (p *captureStreamReqProvider) StreamStep(_ context.Context, req *Request, onChunk func(StreamChunk)) (*Response, error) {
	cp := *req
	p.lastReq = &cp
	for _, ch := range p.chunks {
		if onChunk != nil {
			onChunk(ch)
		}
	}
	if p.resp != nil {
		return p.resp, nil
	}
	return &Response{Text: "streamed", FinishReason: "stop", Model: req.Model}, nil
}

func TestParseStepOptions_MaxOutputTokens(t *testing.T) {
	opts, err := ParseStepOptions("")
	if err != nil || opts != (StepOptions{}) {
		t.Fatalf("empty: got (%+v, %v)", opts, err)
	}
	opts, err = ParseStepOptions(`{"reasoning_effort":"high","max_output_tokens":512}`)
	if err != nil {
		t.Fatalf("valid: unexpected err %v", err)
	}
	if opts.ReasoningEffort != "high" || opts.MaxOutputTokens != 512 {
		t.Fatalf("got %+v, want high/512", opts)
	}
	_, err = ParseStepOptions(`{"max_output_tokens":-1}`)
	var aiErr *AIError
	if !errors.As(err, &aiErr) || aiErr.Code != CodeSchemaValidation || aiErr.Retryable {
		t.Fatalf("negative: got %v, want non-retryable SchemaValidation", err)
	}
	_, err = ParseStepOptions(`{"unknown":1}`)
	if !errors.As(err, &aiErr) || aiErr.Code != CodeSchemaValidation || aiErr.Retryable {
		t.Fatalf("unknown: got %v, want non-retryable SchemaValidation", err)
	}
}

func TestHandler_StepWithOptions_MaxOutputTokensExplicit(t *testing.T) {
	p := &captureAllReqProvider{
		resp: &Response{Text: "hi", FinishReason: "stop", InputTokens: 10, OutputTokens: 5, ReasonTokens: 7},
	}
	h := NewHandler(p, "m", WithMaxTokens(4096), WithReasoningEffort("low"))

	// Zero MaxOutputTokens inherits handler cap (not explicit).
	if _, err := h.StepWithOptions("", nil, nil, nil, StepOptions{}); err != nil {
		t.Fatalf("default: %v", err)
	}
	if p.lastReq.MaxTokens != 4096 || p.lastReq.MaxTokensExplicit || p.lastReq.ReasoningEffort != "low" {
		t.Fatalf("default req = %+v", p.lastReq)
	}

	// Positive MaxOutputTokens overrides cap and marks MaxTokensExplicit = true.
	if _, err := h.StepWithOptions("", nil, nil, nil, StepOptions{MaxOutputTokens: 512, ReasoningEffort: "max"}); err != nil {
		t.Fatalf("override: %v", err)
	}
	if p.lastReq.MaxTokens != 512 || !p.lastReq.MaxTokensExplicit || p.lastReq.ReasoningEffort != "max" {
		t.Fatalf("override req = %+v, want 512/explicit/max", p.lastReq)
	}
}

func TestHandler_StepWithStreamOptions_StreamingAndFallback(t *testing.T) {
	// Non-streaming fallback emits ReasoningTokens in synthetic StreamUsage.
	np := &captureAllReqProvider{
		resp: &Response{Text: "fallback", FinishReason: "stop", InputTokens: 11, OutputTokens: 4, ReasonTokens: 9},
	}
	nh := NewHandler(np, "m", WithMaxTokens(4096))
	var gotUsage StreamUsage
	resp, err := nh.StepWithStreamOptions("", nil, nil, nil, StepOptions{MaxOutputTokens: 256, ReasoningEffort: "medium"}, func(ch StreamChunk) {
		if u, ok := ch.(StreamUsage); ok {
			gotUsage = u
		}
	})
	if err != nil {
		t.Fatalf("fallback: %v", err)
	}
	if np.lastReq.MaxTokens != 256 || !np.lastReq.MaxTokensExplicit || np.lastReq.ReasoningEffort != "medium" {
		t.Fatalf("fallback req = %+v", np.lastReq)
	}
	if gotUsage.ReasoningTokens != 9 || gotUsage.OutputTokens != 4 || resp.ReasonTokens != 9 {
		t.Fatalf("fallback usage = %+v resp.ReasonTokens=%d", gotUsage, resp.ReasonTokens)
	}

	// Streaming provider receives options directly.
	sp := &captureStreamReqProvider{
		captureAllReqProvider: captureAllReqProvider{
			resp: &Response{Text: "ans", FinishReason: "stop", InputTokens: 5, OutputTokens: 3, ReasonTokens: 12},
		},
		chunks: []StreamChunk{
			StreamThinkingDelta{Text: "hmm"},
			StreamContentDelta{Text: "ans"},
			StreamUsage{InputTokens: 5, OutputTokens: 3, ReasoningTokens: 12},
		},
	}
	sh := NewHandler(sp, "m", WithMaxTokens(4096))
	var seen []StreamChunk
	if _, err := sh.StepWithStreamOptions("", nil, nil, nil, StepOptions{MaxOutputTokens: 1024, ReasoningEffort: "high"}, func(ch StreamChunk) {
		seen = append(seen, ch)
	}); err != nil {
		t.Fatalf("streaming: %v", err)
	}
	if sp.lastReq.MaxTokens != 1024 || !sp.lastReq.MaxTokensExplicit || sp.lastReq.ReasoningEffort != "high" {
		t.Fatalf("streaming req = %+v", sp.lastReq)
	}
	if u, ok := seen[2].(StreamUsage); !ok || u.ReasoningTokens != 12 {
		t.Fatalf("streaming usage chunk = %#v", seen[2])
	}
}
