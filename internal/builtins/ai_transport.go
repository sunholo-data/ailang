package builtins

import (
	"github.com/sunholo-data/ailang/internal/effects"
	"github.com/sunholo-data/ailang/internal/eval"
	"github.com/sunholo-data/ailang/internal/types"
)

func init() {
	registerAITransportPostJson()
	registerAITransportPostSseFold()
	registerAITransportReportUsage()
}

func aiHttpHeaderRecordType(T *types.Builder) types.Type {
	return T.Record(
		types.Field("name", T.String()),
		types.Field("value", T.String()),
	)
}

func aiHttpReplyRecordType(T *types.Builder) types.Type {
	return T.Record(
		types.Field("status", T.Int()),
		types.Field("headers", T.List(aiHttpHeaderRecordType(T))),
		types.Field("body", T.String()),
	)
}

func aiUsageSummaryRecordType(T *types.Builder) types.Type {
	return T.Record(
		types.Field("model", T.String()),
		types.Field("input_tokens", T.Int()),
		types.Field("output_tokens", T.Int()),
		types.Field("reasoning_tokens", T.Int()),
		types.Field("cache_read_input_tokens", T.Int()),
		types.Field("cache_creation_input_tokens", T.Int()),
		types.Field("finish_reason", T.String()),
	)
}

func registerAITransportPostJson() {
	err := RegisterEffectBuiltin(BuiltinSpec{
		Module:  "std/ai/transport",
		Name:    "_ai_transport_post_json",
		NumArgs: 4, // route, path, bodyJson, headers
		Effect:  "AI",
		Type:    makeAITransportPostJsonType,
		Impl:    aiTransportPostJsonImpl,
		Metadata: &BuiltinMetadata{
			Description: "Single-shot host-keyed JSON HTTP POST over a configured AI route",
			LongDesc: `Posts bodyJson to the relative path on the configured AI route, keeping
provider credentials and origin confinement strictly inside the Go host. Charges
1 AI budget unit. Returns Ok(AIHttpReply) for all completed HTTP statuses
(including non-2xx) so pure codecs can decode vendor error bodies.`,
			Params: []ParamDoc{
				{Name: "route", Description: "Configured route name (\"\" for primary --ai handler)"},
				{Name: "path", Description: "Relative path starting with '/' (no scheme, host, or '..')"},
				{Name: "bodyJson", Description: "Request body JSON string"},
				{Name: "headers", Description: "Non-secret vendor protocol headers"},
			},
			Returns:   "Result[AIHttpReply, AIError]",
			Since:     "v1.7.0",
			Stability: StabilityExperimental,
			Tags:      []string{"ai", "transport", "http"},
			Category:  "ai",
		},
	})
	if err != nil {
		panic("failed to register _ai_transport_post_json builtin: " + err.Error())
	}
}

func makeAITransportPostJsonType() types.Type {
	T := types.NewBuilder()
	return T.Func(
		T.String(),
		T.String(),
		T.String(),
		T.List(aiHttpHeaderRecordType(T)),
	).Returns(
		T.App("Result", aiHttpReplyRecordType(T), aiErrorRecordType(T)),
	).Effects("AI")
}

func aiTransportPostJsonImpl(ctx *effects.EffContext, args []eval.Value) (eval.Value, error) {
	if err := ctx.RequireCapWithBudget("AI", ""); err != nil {
		return nil, err
	}
	return effects.Call(ctx, "AI", "transportPostJson", args)
}

func registerAITransportPostSseFold() {
	err := RegisterEffectBuiltin(BuiltinSpec{
		Module:  "std/ai/transport",
		Name:    "_ai_transport_post_sse_fold",
		NumArgs: 6, // route, path, bodyJson, headers, init, onFrame
		Effect:  "AI",
		Type:    makeAITransportPostSseFoldType,
		Impl:    aiTransportPostSseFoldImpl,
		Metadata: &BuiltinMetadata{
			Description: "Streaming host-keyed SSE/NDJSON HTTP POST folding frames with an accumulator",
			LongDesc: `Posts bodyJson to the relative path on the configured AI route and folds
SSE events (when Content-Type starts with text/event-stream) or NDJSON lines
through onFrame. Charges 1 AI budget unit. Non-2xx pre-stream HTTP errors
return Err(AIError).`,
			Params: []ParamDoc{
				{Name: "route", Description: "Configured route name (\"\" for primary --ai handler)"},
				{Name: "path", Description: "Relative path starting with '/' (no scheme, host, or '..')"},
				{Name: "bodyJson", Description: "Request body JSON string"},
				{Name: "headers", Description: "Non-secret vendor protocol headers"},
				{Name: "init", Description: "Initial accumulator value"},
				{Name: "onFrame", Description: "Callback (s, SseFrame) -> Result[FoldStep[s], AIError] ! {e}"},
			},
			Returns:   "Result[s, AIError]",
			Since:     "v1.7.0",
			Stability: StabilityExperimental,
			Tags:      []string{"ai", "transport", "sse", "ndjson", "fold"},
			Category:  "ai",
		},
	})
	if err != nil {
		panic("failed to register _ai_transport_post_sse_fold builtin: " + err.Error())
	}
}

func makeAITransportPostSseFoldType() types.Type {
	T := types.NewBuilder()
	s := T.Var("s")
	foldStepType := &types.TApp{
		Constructor: &types.TCon{Name: "FoldStep", Module: "std/ai/transport"},
		Args:        []types.Type{s},
	}
	onFrameRet := T.App("Result", foldStepType, aiErrorRecordType(T))
	onFrameType := T.Func(s, T.Con("SseFrame")).Returns(onFrameRet).RowTail("e").Effects()
	return T.Func(
		T.String(),
		T.String(),
		T.String(),
		T.List(aiHttpHeaderRecordType(T)),
		s,
		onFrameType,
	).Returns(
		T.App("Result", s, aiErrorRecordType(T)),
	).RowTail("e").Effects("AI")
}

func aiTransportPostSseFoldImpl(ctx *effects.EffContext, args []eval.Value) (eval.Value, error) {
	if err := ctx.RequireCapWithBudget("AI", ""); err != nil {
		return nil, err
	}
	return effects.Call(ctx, "AI", "transportPostSseFold", args)
}

func registerAITransportReportUsage() {
	err := RegisterEffectBuiltin(BuiltinSpec{
		Module:     "std/ai/transport",
		Name:       "_ai_transport_report_usage",
		NumArgs:    1, // usage: AIUsageSummary
		Effect:     "AI",
		SkipBudget: true,
		Type:       makeAITransportReportUsageType,
		Impl:       aiTransportReportUsageImpl,
		Metadata: &BuiltinMetadata{
			Description: "Report normalized token/model usage onto the active OTLP span and AIContext",
			LongDesc: `Records an AIUsageSummary reported by a pure provider codec onto the
active OTLP span (when recording) and AIContext. Requires AI capability but
charges 0 budget units.`,
			Params: []ParamDoc{
				{Name: "usage", Description: "AIUsageSummary record"},
			},
			Returns:   "()",
			Since:     "v1.7.0",
			Stability: StabilityExperimental,
			Tags:      []string{"ai", "transport", "telemetry", "usage"},
			Category:  "ai",
		},
	})
	if err != nil {
		panic("failed to register _ai_transport_report_usage builtin: " + err.Error())
	}
}

func makeAITransportReportUsageType() types.Type {
	T := types.NewBuilder()
	return T.Func(aiUsageSummaryRecordType(T)).Returns(T.Unit()).Effects("AI")
}

func aiTransportReportUsageImpl(ctx *effects.EffContext, args []eval.Value) (eval.Value, error) {
	if err := ctx.RequireCap("AI"); err != nil {
		return nil, err
	}
	return effects.Call(ctx, "AI", "transportReportUsage", args)
}
