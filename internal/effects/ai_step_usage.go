package effects

import (
	"fmt"

	"github.com/sunholo-data/ailang/internal/eval"
	"github.com/sunholo-data/ailang/pkg/ai"
)

func init() {
	RegisterOp("AI", "stepWithUsage", aiStepWithUsage)
	RegisterOp("AI", "stepWithStreamOptions", aiStepWithStreamOptions)
	RegisterOp("AI", "stepWithStreamOptionsRecorded", aiStepWithStreamOptionsRecorded)
}

// aiStepWithUsage implements AI.stepWithUsage(model, messages, tools,
// cache_breakpoints, options) -> Result[StepResultWithUsage, AIError].
// Same contract as stepWithOptions, returning StepResultWithUsage with
// reasoning_tokens (disjoint from output_tokens, #2601).
func aiStepWithUsage(ctx *EffContext, args []eval.Value) (eval.Value, error) {
	if len(args) < 5 {
		return nil, fmt.Errorf("E_AI_TYPE_ERROR: stepWithUsage: expected 5 arguments, got %d", len(args))
	}
	model, ok := args[0].(*eval.StringValue)
	if !ok {
		return nil, fmt.Errorf("E_AI_TYPE_ERROR: stepWithUsage: expected string model, got %T", args[0])
	}
	messagesArg, ok := args[1].(*eval.ListValue)
	if !ok {
		return nil, fmt.Errorf("E_AI_TYPE_ERROR: stepWithUsage: expected list[Message] messages, got %T", args[1])
	}
	toolsArg, ok := args[2].(*eval.ListValue)
	if !ok {
		return nil, fmt.Errorf("E_AI_TYPE_ERROR: stepWithUsage: expected list[ToolSchema] tools, got %T", args[2])
	}
	breakpointsArg, ok := args[3].(*eval.ListValue)
	if !ok {
		return nil, fmt.Errorf("E_AI_TYPE_ERROR: stepWithUsage: expected list[CacheBreakpoint] cache_breakpoints, got %T", args[3])
	}
	optionsArg, ok := args[4].(*eval.StringValue)
	if !ok {
		return nil, fmt.Errorf("E_AI_TYPE_ERROR: stepWithUsage: expected string options, got %T", args[4])
	}
	if ctx.AI == nil {
		return makeAIErrorResultRecord(ai.NewAIError(ai.CodeProviderNotFound, ErrNoAIHandler.Error(), false)), nil
	}

	messages, conversionErr := decodeMessages(messagesArg)
	if conversionErr != nil {
		return makeAIErrorResultRecord(ai.NewAIError(ai.CodeSchemaValidation, conversionErr.Error(), false)), nil
	}
	tools, conversionErr := decodeToolSchemas(toolsArg)
	if conversionErr != nil {
		return makeAIErrorResultRecord(ai.NewAIError(ai.CodeSchemaValidation, conversionErr.Error(), false)), nil
	}
	breakpoints, conversionErr := decodeCacheBreakpoints(breakpointsArg)
	if conversionErr != nil {
		return makeAIErrorResultRecord(ai.NewAIError(ai.CodeSchemaValidation, conversionErr.Error(), false)), nil
	}
	opts, optErr := ai.ParseStepOptions(optionsArg.Value)
	if optErr != nil {
		return makeAIErrorResultRecord(classifyOpError(optErr)), nil
	}

	resp, err := ctx.AI.runStep(ctx, model.Value, messages, tools, stepCall{breakpoints: breakpoints, opts: &opts})
	if err != nil {
		aiErr := classifyOpError(err)
		ctx.RecordAIEffect("stepWithUsage",
			[]string{truncateForTrace(model.Value), fmt.Sprintf("messages:%d tools:%d cache:%d", len(messages), len(tools), len(breakpoints))},
			fmt.Sprintf(errResultPrefix, aiErr.Code),
			ctx.AI.LastRoutingMetadata(),
		)
		return makeAIErrorResultRecord(aiErr), nil
	}

	ctx.RecordAIEffect("stepWithUsage",
		[]string{truncateForTrace(model.Value), fmt.Sprintf("messages:%d tools:%d cache:%d", len(messages), len(tools), len(breakpoints))},
		fmt.Sprintf("text:%s tool_calls:%d finish:%s reason_tokens:%d cache_read:%d cache_create:%d", truncateForTrace(resp.Text), len(resp.ToolCalls), resp.FinishReason, resp.ReasonTokens, resp.CacheReadInputTokens, resp.CacheCreationInputTokens),
		ctx.AI.LastRoutingMetadata(),
	)
	return makeOkStepResultWithUsage(resp), nil
}

func validateStreamOptionsArgs(args []eval.Value, opName string) (*eval.StringValue, *eval.ListValue, *eval.ListValue, *eval.ListValue, *eval.StringValue, eval.Value, error) {
	if len(args) < 6 {
		return nil, nil, nil, nil, nil, nil, fmt.Errorf("E_AI_TYPE_ERROR: %s: expected 6 arguments, got %d", opName, len(args))
	}
	model, ok := args[0].(*eval.StringValue)
	if !ok {
		return nil, nil, nil, nil, nil, nil, fmt.Errorf("E_AI_TYPE_ERROR: %s: expected string model, got %T", opName, args[0])
	}
	messages, ok := args[1].(*eval.ListValue)
	if !ok {
		return nil, nil, nil, nil, nil, nil, fmt.Errorf("E_AI_TYPE_ERROR: %s: expected list[Message] messages, got %T", opName, args[1])
	}
	tools, ok := args[2].(*eval.ListValue)
	if !ok {
		return nil, nil, nil, nil, nil, nil, fmt.Errorf("E_AI_TYPE_ERROR: %s: expected list[ToolSchema] tools, got %T", opName, args[2])
	}
	breakpoints, ok := args[3].(*eval.ListValue)
	if !ok {
		return nil, nil, nil, nil, nil, nil, fmt.Errorf("E_AI_TYPE_ERROR: %s: expected list[CacheBreakpoint] cache_breakpoints, got %T", opName, args[3])
	}
	options, ok := args[4].(*eval.StringValue)
	if !ok {
		return nil, nil, nil, nil, nil, nil, fmt.Errorf("E_AI_TYPE_ERROR: %s: expected string options, got %T", opName, args[4])
	}
	if args[5] == nil {
		return nil, nil, nil, nil, nil, nil, fmt.Errorf("E_AI_TYPE_ERROR: %s: on_event callback is nil", opName)
	}
	return model, messages, tools, breakpoints, options, args[5], nil
}

// aiStepWithStreamOptions implements AI.stepWithStreamOptions(model, messages,
// tools, cache_breakpoints, options, on_event) -> Result[StepResultWithUsage, AIError].
func aiStepWithStreamOptions(ctx *EffContext, args []eval.Value) (eval.Value, error) {
	model, messages, tools, breakpoints, optionsArg, onEvent, err := validateStreamOptionsArgs(args, "stepWithStreamOptions")
	if err != nil {
		return nil, err
	}
	opts, optErr := ai.ParseStepOptions(optionsArg.Value)
	if optErr != nil {
		return makeAIErrorResultRecord(classifyOpError(optErr)), nil
	}
	_, resp, aiErr, callErr := aiStreamDispatch(ctx, model, messages, tools, breakpoints, onEvent, "stepWithStreamOptions", streamRecordPolicy{}, &opts, encodeStreamEvent)
	if callErr != nil {
		return nil, callErr
	}
	if aiErr != nil {
		return makeAIErrorResultRecord(aiErr), nil
	}
	return makeOkStepResultWithUsage(resp), nil
}

// aiStepWithStreamOptionsRecorded implements AI.stepWithStreamOptionsRecorded(
// model, messages, tools, cache_breakpoints, options, on_event)
// -> RecordedStreamWithUsage.
func aiStepWithStreamOptionsRecorded(ctx *EffContext, args []eval.Value) (eval.Value, error) {
	model, messages, tools, breakpoints, optionsArg, onEvent, err := validateStreamOptionsArgs(args, "stepWithStreamOptionsRecorded")
	if err != nil {
		return nil, err
	}
	opts, optErr := ai.ParseStepOptions(optionsArg.Value)
	if optErr != nil {
		return makeRecordedStreamWithUsage(nil, makeAIErrorResultRecord(classifyOpError(optErr))), nil
	}
	recorded, resp, aiErr, callErr := aiStreamDispatch(ctx, model, messages, tools, breakpoints, onEvent, "stepWithStreamOptionsRecorded", streamRecordPolicy{record: true, failLoud: true}, &opts, encodeStreamEvent)
	if callErr != nil {
		return nil, callErr
	}
	if aiErr != nil {
		return makeRecordedStreamWithUsage(recorded, makeAIErrorResultRecord(aiErr)), nil
	}
	return makeRecordedStreamWithUsage(recorded, makeOkStepResultWithUsage(resp)), nil
}

// makeRecordedStreamWithUsage builds { events: [AIStreamEvent], outcome: Result[StepResultWithUsage, AIError] }.
func makeRecordedStreamWithUsage(events []eval.Value, outcome eval.Value) eval.Value {
	if events == nil {
		events = []eval.Value{}
	}
	return &eval.RecordValue{
		Fields: map[string]eval.Value{
			"events":  &eval.ListValue{Elements: events},
			"outcome": outcome,
		},
	}
}
