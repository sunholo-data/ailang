package builtins

// Additive std/ai step-usage and streaming-options builtins (#2601,
// M-AI-PROVIDER-SURFACE-V1-2). Lives in its own file so ai_step.go stays
// well under the 800-line ceiling.

import (
	"github.com/sunholo-data/ailang/internal/effects"
	"github.com/sunholo-data/ailang/internal/eval"
	"github.com/sunholo-data/ailang/internal/types"
)

func init() {
	registerAIStepWithUsage()
	registerAIStepWithStreamOptions()
	registerAIStepWithStreamOptionsRecorded()
}

// stepResultWithUsageRecordType mirrors stepResultRecordType plus
// reasoning_tokens (disjoint from output_tokens, matching ai.Response.ReasonTokens).
func stepResultWithUsageRecordType(T *types.Builder) types.Type {
	return T.Record(
		types.Field("message", messageRecordType(T)),
		types.Field("tool_calls", T.List(toolCallRecordType(T))),
		types.Field("finish_reason", T.String()),
		types.Field("input_tokens", T.Int()),
		types.Field("output_tokens", T.Int()),
		types.Field("reasoning_tokens", T.Int()),
		types.Field("cache_read_input_tokens", T.Int()),
		types.Field("cache_creation_input_tokens", T.Int()),
	)
}

func streamEventType(T *types.Builder) types.Type {
	return T.App("AIStreamEvent")
}

func registerAIStepWithUsage() {
	err := RegisterEffectBuiltin(BuiltinSpec{
		Module:  "std/ai",
		Name:    "_ai_step_with_usage",
		NumArgs: 5, // model, messages, tools, cache_breakpoints, options
		Effect:  "AI",
		Type:    makeAIStepWithUsageType,
		Impl:    aiStepWithUsageImpl,
		Metadata: &BuiltinMetadata{
			Description: "Options-aware multi-turn AI completion returning Result[StepResultWithUsage, AIError] including reasoning_tokens",
			LongDesc: `Same contract as _ai_step_with_options, returning StepResultWithUsage which adds
reasoning_tokens (disjoint from output_tokens, matching ai.Response.ReasonTokens).

Supported options JSON keys:
  - "reasoning_effort": "off" | "low" | "medium" | "high" | "xhigh" | "max"
  - "max_output_tokens": positive integer (0 = inherit handler/registry cap)`,
			Params: []ParamDoc{
				{Name: "model", Description: "Model ID (or empty for handler default)"},
				{Name: "messages", Description: "Conversation as list[Message]"},
				{Name: "tools", Description: "Tool catalog as list[ToolSchema]"},
				{Name: "cache_breakpoints", Description: "Opt-in cache hints as list[CacheBreakpoint]"},
				{Name: "options", Description: `JSON options string ("" or "{}" for defaults; supported keys: reasoning_effort, max_output_tokens)`},
			},
			Returns:   "Result[StepResultWithUsage, AIError]",
			SeeAlso:   []string{"_ai_step_with_options", "std/ai.stepWithUsage"},
			Since:     "v1.2.0",
			Stability: StabilityExperimental,
			Tags:      []string{"ai", "result", "reasoning", "usage"},
			Category:  "ai",
		},
	})
	if err != nil {
		panic("failed to register _ai_step_with_usage builtin: " + err.Error())
	}
}

func makeAIStepWithUsageType() types.Type {
	T := types.NewBuilder()
	return T.Func(
		T.String(),
		T.List(messageRecordType(T)),
		T.List(toolSchemaRecordType(T)),
		T.List(cacheBreakpointRecordType(T)),
		T.String(),
	).
		Returns(T.App("Result", stepResultWithUsageRecordType(T), aiErrorRecordType(T))).
		Effects("AI")
}

func aiStepWithUsageImpl(ctx *effects.EffContext, args []eval.Value) (eval.Value, error) {
	if err := ctx.RequireCapWithBudget("AI", ""); err != nil {
		return nil, err
	}
	return effects.Call(ctx, "AI", "stepWithUsage", args)
}

func registerAIStepWithStreamOptions() {
	err := RegisterEffectBuiltin(BuiltinSpec{
		Module:  "std/ai",
		Name:    "_ai_step_with_stream_options",
		NumArgs: 6, // model, messages, tools, cache_breakpoints, options, on_event
		Effect:  "AI",
		Type:    makeAIStepWithStreamOptionsType,
		Impl:    aiStepWithStreamOptionsImpl,
		Metadata: &BuiltinMetadata{
			Description: "Streaming multi-turn AI completion with per-call options JSON and reasoning_tokens in UsageDetail",
			LongDesc: `Streaming counterpart of _ai_step_with_usage. Accepts an options JSON string
(reasoning_effort, max_output_tokens) and emits AIStreamEvent values (TextDelta,
ReasonDelta, UsageDetail including reasoning_tokens).`,
			Params: []ParamDoc{
				{Name: "model", Description: "Model ID (or empty for handler default)"},
				{Name: "messages", Description: "Conversation as list[Message]"},
				{Name: "tools", Description: "Tool catalog as list[ToolSchema]"},
				{Name: "cache_breakpoints", Description: "Opt-in cache hints as list[CacheBreakpoint]"},
				{Name: "options", Description: `JSON options string ("" or "{}" for defaults; supported keys: reasoning_effort, max_output_tokens)`},
				{Name: "on_event", Description: "Callback (AIStreamEvent) -> () ! {e}; its effects propagate to the caller"},
			},
			Returns:   "Result[StepResultWithUsage, AIError]",
			SeeAlso:   []string{"_ai_step_with_stream", "_ai_step_with_usage", "std/ai.stepWithStreamOptions"},
			Since:     "v1.2.0",
			Stability: StabilityExperimental,
			Tags:      []string{"ai", "result", "streaming", "reasoning", "usage"},
			Category:  "ai",
		},
	})
	if err != nil {
		panic("failed to register _ai_step_with_stream_options builtin: " + err.Error())
	}
}

func makeAIStepWithStreamOptionsType() types.Type {
	T := types.NewBuilder()
	onEventType := T.Func(streamEventType(T)).Returns(T.Unit()).RowTail("e").Build()
	return T.Func(
		T.String(),
		T.List(messageRecordType(T)),
		T.List(toolSchemaRecordType(T)),
		T.List(cacheBreakpointRecordType(T)),
		T.String(),
		onEventType,
	).
		Returns(T.App("Result", stepResultWithUsageRecordType(T), aiErrorRecordType(T))).
		RowTail("e").Effects("AI")
}

func aiStepWithStreamOptionsImpl(ctx *effects.EffContext, args []eval.Value) (eval.Value, error) {
	if err := ctx.RequireCapWithBudget("AI", ""); err != nil {
		return nil, err
	}
	return effects.Call(ctx, "AI", "stepWithStreamOptions", args)
}

func registerAIStepWithStreamOptionsRecorded() {
	err := RegisterEffectBuiltin(BuiltinSpec{
		Module:  "std/ai",
		Name:    "_ai_step_with_stream_options_recorded",
		NumArgs: 6, // model, messages, tools, cache_breakpoints, options, on_event
		Effect:  "AI",
		Type:    makeAIStepWithStreamOptionsRecordedType,
		Impl:    aiStepWithStreamOptionsRecordedImpl,
		Metadata: &BuiltinMetadata{
			Description: "Recorded streaming multi-turn AI completion with per-call options JSON and reasoning_tokens in UsageDetail",
			LongDesc: `Identical to _ai_step_with_stream_options except it also returns the ordered
list of emitted AIStreamEvent values alongside the final outcome on both Ok and Err.`,
			Params: []ParamDoc{
				{Name: "model", Description: "Model ID (or empty for handler default)"},
				{Name: "messages", Description: "Conversation as list[Message]"},
				{Name: "tools", Description: "Tool catalog as list[ToolSchema]"},
				{Name: "cache_breakpoints", Description: "Opt-in cache hints as list[CacheBreakpoint]"},
				{Name: "options", Description: `JSON options string ("" or "{}" for defaults; supported keys: reasoning_effort, max_output_tokens)`},
				{Name: "on_event", Description: "Callback (AIStreamEvent) -> () ! {e}; its effects propagate to the caller"},
			},
			Returns:   "{ events: [AIStreamEvent], outcome: Result[StepResultWithUsage, AIError] }",
			SeeAlso:   []string{"_ai_step_with_stream_options", "_ai_step_with_stream_recorded", "std/ai.stepWithStreamOptionsRecorded"},
			Since:     "v1.2.0",
			Stability: StabilityExperimental,
			Tags:      []string{"ai", "result", "streaming", "recorded", "reasoning", "usage"},
			Category:  "ai",
		},
	})
	if err != nil {
		panic("failed to register _ai_step_with_stream_options_recorded builtin: " + err.Error())
	}
}

func makeAIStepWithStreamOptionsRecordedType() types.Type {
	T := types.NewBuilder()
	onEventType := T.Func(streamEventType(T)).Returns(T.Unit()).RowTail("e").Build()
	return T.Func(
		T.String(),
		T.List(messageRecordType(T)),
		T.List(toolSchemaRecordType(T)),
		T.List(cacheBreakpointRecordType(T)),
		T.String(),
		onEventType,
	).
		Returns(T.Record(
			types.Field("events", T.List(streamEventType(T))),
			types.Field("outcome", T.App("Result", stepResultWithUsageRecordType(T), aiErrorRecordType(T))),
		)).
		RowTail("e").Effects("AI")
}

func aiStepWithStreamOptionsRecordedImpl(ctx *effects.EffContext, args []eval.Value) (eval.Value, error) {
	if err := ctx.RequireCapWithBudget("AI", ""); err != nil {
		return nil, err
	}
	return effects.Call(ctx, "AI", "stepWithStreamOptionsRecorded", args)
}
