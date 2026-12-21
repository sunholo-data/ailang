package effects

import (
	"bufio"
	"encoding/json"
	"errors"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/ai"
	"github.com/sunholo-data/ailang/internal/eval"
)

// Compile-time checks: all built-in handlers satisfy AIHandlerWithStreamOptions.
var (
	_ AIHandlerWithStreamOptions = (*ai.Handler)(nil)
	_ AIHandlerWithStreamOptions = (*StubAIHandler)(nil)
	_ AIHandlerWithStreamOptions = (*FixtureAIHandler)(nil)
	_ AIHandlerWithStreamOptions = (*HostAIHandler)(nil)
)

type streamUsageTestHandler struct {
	fakeStepHandler
	lastOpts ai.StepOptions
	chunks   []ai.StreamChunk
	resp     *ai.Response
	err      error
}

func (h *streamUsageTestHandler) StepWithOptions(_ string, _ []ai.Message, _ []ai.ToolSchema, _ []ai.CacheBreakpoint, opts ai.StepOptions) (*ai.Response, error) {
	h.lastOpts = opts
	return h.resp, h.err
}

func (h *streamUsageTestHandler) StepWithStreamOptions(_ string, _ []ai.Message, _ []ai.ToolSchema, _ []ai.CacheBreakpoint, opts ai.StepOptions, onChunk func(ai.StreamChunk)) (*ai.Response, error) {
	h.lastOpts = opts
	for _, ch := range h.chunks {
		if onChunk != nil {
			onChunk(ch)
		}
	}
	return h.resp, h.err
}

func TestAIStepWithUsage_ReasoningTokensAndMaxOutputTokens(t *testing.T) {
	h := &streamUsageTestHandler{
		resp: &ai.Response{Text: "done", FinishReason: "stop", InputTokens: 10, OutputTokens: 20, ReasonTokens: 30},
	}
	ctx := NewEffContext(nil)
	ctx.AI = NewAIContext(h)

	out, err := aiStepWithUsage(ctx, stepOptionsArgs("", `{"max_output_tokens":512,"reasoning_effort":"high"}`))
	if err != nil {
		t.Fatalf("aiStepWithUsage: %v", err)
	}
	tagged := out.(*eval.TaggedValue)
	if tagged.CtorName != "Ok" {
		t.Fatalf("want Ok, got %s: %v", tagged.CtorName, tagged.Fields)
	}
	rec := tagged.Fields[0].(*eval.RecordValue)
	if rec.Fields["output_tokens"].(*eval.IntValue).Value != 20 || rec.Fields["reasoning_tokens"].(*eval.IntValue).Value != 30 {
		t.Fatalf("unexpected usage fields: %+v", rec.Fields)
	}
	if h.lastOpts.MaxOutputTokens != 512 || h.lastOpts.ReasoningEffort != "high" {
		t.Fatalf("handler opts = %+v", h.lastOpts)
	}

	// Negative max_output_tokens returns Err(SchemaValidation).
	out, err = aiStepWithUsage(ctx, stepOptionsArgs("", `{"max_output_tokens":-1}`))
	if err != nil {
		t.Fatalf("negative: %v", err)
	}
	errRec := out.(*eval.TaggedValue).Fields[0].(*eval.RecordValue)
	if errRec.Fields["code"].(*eval.StringValue).Value != ai.CodeSchemaValidation {
		t.Fatalf("negative code = %v, want SchemaValidation", errRec.Fields["code"])
	}
}

func TestAIStepWithStreamOptions_AndRecorded_EventsAndLegacyCompat(t *testing.T) {
	h := &streamUsageTestHandler{
		chunks: []ai.StreamChunk{
			ai.StreamThinkingDelta{Text: "plan"},
			ai.StreamContentDelta{Text: "ans"},
			ai.StreamUsage{InputTokens: 4, OutputTokens: 6, ReasoningTokens: 15, CacheReadInputTokens: 2, CacheCreationInputTokens: 1},
		},
		resp: &ai.Response{Text: "ans", FinishReason: "stop", InputTokens: 4, OutputTokens: 6, ReasonTokens: 15, CacheReadInputTokens: 2, CacheCreationInputTokens: 1},
	}
	var seen []eval.Value
	ctx := NewEffContext(nil)
	ctx.AI = NewAIContext(h)
	ctx.FnCaller = func(_ eval.Value, arg eval.Value) (eval.Value, error) {
		seen = append(seen, arg)
		return &eval.UnitValue{}, nil
	}
	cb := &eval.StringValue{Value: "cb"}
	args := append(stepOptionsArgs("", `{"max_output_tokens":300,"reasoning_effort":"medium"}`), cb)

	out, err := aiStepWithStreamOptions(ctx, args)
	if err != nil {
		t.Fatalf("aiStepWithStreamOptions: %v", err)
	}
	if tagged := out.(*eval.TaggedValue); tagged.CtorName != "Ok" {
		t.Fatalf("want Ok, got %s", tagged.CtorName)
	}
	if h.lastOpts.MaxOutputTokens != 300 || h.lastOpts.ReasoningEffort != "medium" {
		t.Fatalf("handler opts = %+v", h.lastOpts)
	}
	if len(seen) != 3 {
		t.Fatalf("len(seen) = %d, want 3", len(seen))
	}
	if seen[0].(*eval.TaggedValue).CtorName != "ReasonDelta" || seen[1].(*eval.TaggedValue).CtorName != "TextDelta" {
		t.Fatalf("unexpected delta tags: %s %s", seen[0].(*eval.TaggedValue).CtorName, seen[1].(*eval.TaggedValue).CtorName)
	}
	usageEvt := seen[2].(*eval.TaggedValue)
	if usageEvt.CtorName != "UsageDetail" {
		t.Fatalf("want UsageDetail, got %s", usageEvt.CtorName)
	}
	if got := usageEvt.Fields[0].(*eval.RecordValue).Fields["reasoning_tokens"].(*eval.IntValue).Value; got != 15 {
		t.Fatalf("UsageDetail.reasoning_tokens = %d, want 15", got)
	}

	// Legacy encodeStreamChunk must NOT expose reasoning_tokens.
	legacy := encodeStreamChunk(ai.StreamUsage{InputTokens: 1, OutputTokens: 2, ReasoningTokens: 99}).(*eval.TaggedValue)
	if _, exists := legacy.Fields[0].(*eval.RecordValue).Fields["reasoning_tokens"]; exists {
		t.Fatalf("legacy StreamChunk.Usage leaked reasoning_tokens")
	}

	// Recorded variant preserves events even on Err outcome.
	h.err = ai.NewAIError(ai.CodeRateLimit, "429", true)
	recOut, err := aiStepWithStreamOptionsRecorded(ctx, args)
	if err != nil {
		t.Fatalf("recorded: %v", err)
	}
	rec := recOut.(*eval.RecordValue)
	events := rec.Fields["events"].(*eval.ListValue).Elements
	if len(events) != 3 {
		t.Fatalf("recorded events len = %d, want 3", len(events))
	}
	outcome := rec.Fields["outcome"].(*eval.TaggedValue)
	if outcome.CtorName != "Err" {
		t.Fatalf("want Err outcome, got %s", outcome.CtorName)
	}
}

type failingImageHandler struct {
	imageRecordingHandler
	err error
	raw string
}

func (h *failingImageHandler) CallImageBase64(_, options string) (string, error) {
	h.calls++
	h.lastOptions = options
	if h.err != nil {
		return "", h.err
	}
	if h.raw != "" {
		return h.raw, nil
	}
	return `{"base64":"YWJj","mime_type":"image/png"}`, nil
}

func (h *failingImageHandler) CallImageBase64WithRefs(_ string, refs []ai.ImagePart, options string) (string, error) {
	h.calls++
	h.lastOptions, h.lastRefs = options, refs
	if h.err != nil {
		return "", h.err
	}
	return `{"base64":"eHl6","mime_type":"image/webp"}`, nil
}

func TestAICallImageBase64Result_OkAndErrors(t *testing.T) {
	h := &failingImageHandler{}
	ctx := NewEffContext(nil)
	ctx.AI = NewAIContext(h)

	out, err := aiCallImageBase64Result(ctx, []eval.Value{&eval.StringValue{Value: "cat"}, &eval.StringValue{Value: "{}"}})
	if err != nil {
		t.Fatalf("unexpected Go error: %v", err)
	}
	tagged := out.(*eval.TaggedValue)
	if tagged.CtorName != "Ok" {
		t.Fatalf("want Ok, got %s", tagged.CtorName)
	}
	rec := tagged.Fields[0].(*eval.RecordValue)
	if rec.Fields["base64"].(*eval.StringValue).Value != "YWJj" || rec.Fields["mime_type"].(*eval.StringValue).Value != "image/png" {
		t.Fatalf("payload = %+v", rec.Fields)
	}

	// Provider error becomes Err(AIError) without throwing.
	h.err = ai.NewAIError(ai.CodeRateLimit, "quota", true)
	out, err = aiCallImageBase64Result(ctx, []eval.Value{&eval.StringValue{Value: "cat"}, &eval.StringValue{Value: "{}"}})
	if err != nil {
		t.Fatalf("provider err threw Go error: %v", err)
	}
	errRec := out.(*eval.TaggedValue).Fields[0].(*eval.RecordValue)
	if errRec.Fields["code"].(*eval.StringValue).Value != ai.CodeRateLimit || !errRec.Fields["retryable"].(*eval.BoolValue).Value {
		t.Fatalf("errRec = %+v", errRec.Fields)
	}

	// Invalid refs on WithRefsResult become Err(SchemaValidation).
	h.err = nil
	out, err = aiCallImageBase64WithRefsResult(ctx, []eval.Value{
		&eval.StringValue{Value: "cat"},
		refsList(ai.ImagePart{Source: "", Mime: "image/png"}),
		&eval.StringValue{Value: "{}"},
	})
	if err != nil {
		t.Fatalf("invalid refs threw Go error: %v", err)
	}
	if out.(*eval.TaggedValue).Fields[0].(*eval.RecordValue).Fields["code"].(*eval.StringValue).Value != ai.CodeSchemaValidation {
		t.Fatalf("expected SchemaValidation")
	}

	// Nil AI context becomes Err(ProviderNotFound).
	nilCtx := NewEffContext(nil)
	out, err = aiCallImageBase64Result(nilCtx, []eval.Value{&eval.StringValue{Value: "cat"}, &eval.StringValue{Value: "{}"}})
	if err != nil {
		t.Fatalf("nil ctx threw: %v", err)
	}
	if out.(*eval.TaggedValue).Fields[0].(*eval.RecordValue).Fields["code"].(*eval.StringValue).Value != ai.CodeProviderNotFound {
		t.Fatalf("expected ProviderNotFound")
	}
}

func TestAIContext_MultiProviderRouting_AndLazyCopy(t *testing.T) {
	primary := &imageRecordingHandler{}
	gemini := &failingImageHandler{}
	lookup := func(model string) (string, string, bool) {
		switch model {
		case "sonnet-or":
			return "openrouter", "anthropic/claude-sonnet-4-6", true
		case "gem-img":
			return "gemini", "gemini-2.5-flash-image", true
		case "gpt-5":
			return "openai", "gpt-5", true
		}
		return "", "", false
	}

	base := NewLazyAIContext(func() (*AIContext, error) {
		return NewAIContext(primary), nil
	}).WithPrimaryProvider("openrouter").
		WithProviderHandler("google", gemini, nil). // alias normalized to "gemini"
		WithRouteModelLookup(lookup)

	// Text step routes to primary (openrouter).
	if _, err := base.Step("sonnet-or", nil, nil); err != nil {
		t.Fatalf("Step sonnet-or: %v", err)
	}
	if primary.calls != 0 || gemini.calls != 0 {
		// fakeStepHandler doesn't increment image calls; verify gemini wasn't hit.
		t.Fatalf("unexpected image calls primary=%d gemini=%d", primary.calls, gemini.calls)
	}

	// Image call with explicit prefix routes to gemini handler with stripped model.
	if _, err := base.CallImageBase64("hero", `{"model":"gemini/gemini-2.5-flash-image"}`); err != nil {
		t.Fatalf("CallImageBase64 prefix: %v", err)
	}
	if gemini.calls != 1 || optionsModel(t, gemini.lastOptions) != "gemini-2.5-flash-image" {
		t.Fatalf("gemini calls=%d opts=%s", gemini.calls, gemini.lastOptions)
	}

	// Friendly models.yml name routes to gemini handler with api_name.
	if _, err := base.CallImageBase64("hero", `{"model":"gem-img"}`); err != nil {
		t.Fatalf("CallImageBase64 friendly: %v", err)
	}
	if gemini.calls != 2 || optionsModel(t, gemini.lastOptions) != "gemini-2.5-flash-image" {
		t.Fatalf("gemini friendly calls=%d opts=%s", gemini.calls, gemini.lastOptions)
	}

	// Unconfigured provider in models.yml fails loudly with ModelNotAllowed + hint.
	_, err := base.Step("gpt-5", nil, nil)
	var aiErr *ai.AIError
	if !errors.As(err, &aiErr) || aiErr.Code != ai.CodeModelNotAllowed || !strings.Contains(aiErr.Message, "--ai-route openai=") {
		t.Fatalf("unconfigured gpt-5: got %v, want ModelNotAllowed with --ai-route hint", err)
	}
}

func TestHostAIHandler_StreamOptionsAndReasoningTokens(t *testing.T) {
	dir, err := os.MkdirTemp("", "ailang-aihost-*")
	if err != nil {
		t.Fatalf("MkdirTemp: %v", err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	sock := filepath.Join(dir, "host.sock")
	ln, err := net.Listen("unix", sock)
	if err != nil {
		t.Skipf("unix socket listen unavailable in sandbox: %v", err)
	}
	defer ln.Close()

	var gotReq HostAIRequest
	go func() {
		conn, aErr := ln.Accept()
		if aErr != nil {
			return
		}
		defer conn.Close()
		line, _ := bufio.NewReader(conn).ReadBytes('\n')
		_ = json.Unmarshal(line, &gotReq)
		_, _ = conn.Write([]byte(`{"chunk":"content_delta","text":"hi"}` + "\n"))
		_, _ = conn.Write([]byte(`{"chunk":"usage","tokens_in":7,"tokens_out":3,"reason_tokens":11}` + "\n"))
		_, _ = conn.Write([]byte(`{"ok":true,"output":"hi","tokens_in":7,"tokens_out":3,"reason_tokens":11,"finish_reason":"stop"}` + "\n"))
	}()

	h, err := NewHostAIHandler(sock, WithHostAIDefaultModel("test-model"))
	if err != nil {
		t.Fatalf("NewHostAIHandler: %v", err)
	}
	var gotUsage ai.StreamUsage
	resp, err := h.StepWithStreamOptions("", nil, nil, nil, ai.StepOptions{ReasoningEffort: "high", MaxOutputTokens: 256}, func(ch ai.StreamChunk) {
		if u, ok := ch.(ai.StreamUsage); ok {
			gotUsage = u
		}
	})
	if err != nil {
		t.Fatalf("StepWithStreamOptions: %v", err)
	}
	if gotReq.Op != "step_with_stream_options" || !strings.Contains(gotReq.Options, `"max_output_tokens":256`) {
		t.Fatalf("gotReq = %+v", gotReq)
	}
	if gotUsage.ReasoningTokens != 11 || resp.ReasonTokens != 11 {
		t.Fatalf("usage=%+v resp.ReasonTokens=%d, want 11", gotUsage, resp.ReasonTokens)
	}
}
