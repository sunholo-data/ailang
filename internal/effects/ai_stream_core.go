package effects

import (
	"fmt"

	"github.com/sunholo-data/ailang/internal/eval"
	"github.com/sunholo-data/ailang/pkg/ai"
)

type streamRecordPolicy struct {
	record   bool
	failLoud bool
}

const (
	unencodableStreamChunkErrorPrefix = "unencodable stream chunk"
	recordedDrainMaxChunks            = 256
	recordedDrainMaxBytes             = 1 << 20
)

// aiStreamCore is the single validation, decode, dispatch, delivery, and trace
// implementation shared by both streaming operations. Public wrappers retain
// responsibility for constructing their intentionally different return shapes.
func aiStreamCore(ctx *EffContext, args []eval.Value, opName string, policy streamRecordPolicy) ([]eval.Value, *ai.Response, *ai.AIError, error) {
	model, messagesArg, toolsArg, breakpointsArg, onChunkFn, err := validateStreamArgs(args, opName)
	if err != nil {
		return nil, nil, nil, err
	}
	return aiStreamDispatch(ctx, model, messagesArg, toolsArg, breakpointsArg, onChunkFn, opName, policy, nil, encodeStreamChunk)
}

func aiStreamDispatch(ctx *EffContext, model *eval.StringValue, messagesArg, toolsArg, breakpointsArg *eval.ListValue, onChunkFn eval.Value, opName string, policy streamRecordPolicy, opts *ai.StepOptions, encode func(ai.StreamChunk) eval.Value) ([]eval.Value, *ai.Response, *ai.AIError, error) {
	if ctx.AI == nil {
		return nil, nil, ai.NewAIError(ai.CodeProviderNotFound, ErrNoAIHandler.Error(), false), nil
	}
	if ctx.FnCaller == nil {
		return nil, nil, ai.NewAIError(ai.CodeInternal, opName+": FnCaller not wired (evaluator integration missing)", false), nil
	}

	messages, conversionErr := decodeMessages(messagesArg)
	if conversionErr != nil {
		return nil, nil, schemaAIError(conversionErr), nil
	}
	tools, conversionErr := decodeToolSchemas(toolsArg)
	if conversionErr != nil {
		return nil, nil, schemaAIError(conversionErr), nil
	}
	breakpoints, conversionErr := decodeCacheBreakpoints(breakpointsArg)
	if conversionErr != nil {
		return nil, nil, schemaAIError(conversionErr), nil
	}

	var recorded []eval.Value
	if policy.record {
		recorded = make([]eval.Value, 0, 16)
	}
	providerChunks := 0
	postFailureChunks := 0
	postFailureBytes := 0
	fatalProviderIndex := 0
	drainExhausted := false
	var latchedErr *ai.AIError
	onChunk := func(chunk ai.StreamChunk) {
		if drainExhausted {
			return
		}
		providerChunks++
		if latchedErr != nil {
			postFailureChunks++
			payloadBytes := streamChunkPayloadBytes(chunk)
			if payloadBytes >= recordedDrainMaxBytes-postFailureBytes {
				postFailureBytes = recordedDrainMaxBytes
			} else {
				postFailureBytes += payloadBytes
			}
			if postFailureChunks >= recordedDrainMaxChunks || postFailureBytes >= recordedDrainMaxBytes {
				drainExhausted = true
			}
			return
		}
		encoded := encode(chunk)
		if encoded == nil {
			if policy.failLoud {
				fatalProviderIndex = providerChunks
				latchedErr = ai.NewAIError(ai.CodeInternal,
					fmt.Sprintf("%s at provider index %d; recorded log is an incomplete prefix", unencodableStreamChunkErrorPrefix, fatalProviderIndex), false)
			}
			return
		}
		if policy.record {
			recorded = append(recorded, encoded)
		}
		if _, callErr := ctx.FnCaller(onChunkFn, encoded); callErr != nil {
			ctx.RecordAIEffect(opName+".callback",
				[]string{fmt.Sprintf("chunk:%d", providerChunks)},
				fmt.Sprintf(errResultPrefix, eval.ErrorText(callErr)), nil)
		}
	}

	var resp *ai.Response
	var stepErr error
	if opts != nil {
		resp, stepErr = ctx.AI.StepWithStreamOptions(model.Value, messages, tools, breakpoints, *opts, onChunk)
	} else {
		resp, stepErr = ctx.AI.StepWithStream(model.Value, messages, tools, breakpoints, onChunk)
	}
	var aiErr *ai.AIError
	if latchedErr != nil {
		aiErr = latchedErr
	} else if stepErr != nil {
		aiErr = classifyOpError(stepErr)
	}
	recordStreamTerminalTrace(ctx, opName, model.Value, len(messages), len(tools), len(breakpoints), providerChunks, len(recorded), fatalProviderIndex, drainExhausted, resp, aiErr)
	return recorded, resp, aiErr, nil
}

// streamChunkPayloadBytes accounts for post-failure provider payload without
// retaining or encoding it. Token usage chunks have no text/JSON payload.
func streamChunkPayloadBytes(chunk ai.StreamChunk) int {
	switch c := chunk.(type) {
	case ai.StreamContentDelta:
		return len(c.Text)
	case ai.StreamThinkingDelta:
		return len(c.Text)
	default:
		return 0
	}
}

func validateStreamArgs(args []eval.Value, opName string) (*eval.StringValue, *eval.ListValue, *eval.ListValue, *eval.ListValue, eval.Value, error) {
	if len(args) < 5 {
		return nil, nil, nil, nil, nil, fmt.Errorf("E_AI_TYPE_ERROR: %s: expected 5 arguments, got %d", opName, len(args))
	}
	model, ok := args[0].(*eval.StringValue)
	if !ok {
		return nil, nil, nil, nil, nil, fmt.Errorf("E_AI_TYPE_ERROR: %s: expected string model, got %T", opName, args[0])
	}
	messages, ok := args[1].(*eval.ListValue)
	if !ok {
		return nil, nil, nil, nil, nil, fmt.Errorf("E_AI_TYPE_ERROR: %s: expected list[Message] messages, got %T", opName, args[1])
	}
	tools, ok := args[2].(*eval.ListValue)
	if !ok {
		return nil, nil, nil, nil, nil, fmt.Errorf("E_AI_TYPE_ERROR: %s: expected list[ToolSchema] tools, got %T", opName, args[2])
	}
	breakpoints, ok := args[3].(*eval.ListValue)
	if !ok {
		return nil, nil, nil, nil, nil, fmt.Errorf("E_AI_TYPE_ERROR: %s: expected list[CacheBreakpoint] cache_breakpoints, got %T", opName, args[3])
	}
	if args[4] == nil {
		return nil, nil, nil, nil, nil, fmt.Errorf("E_AI_TYPE_ERROR: %s: on_chunk callback is nil", opName)
	}
	return model, messages, tools, breakpoints, args[4], nil
}

func schemaAIError(err error) *ai.AIError {
	return ai.NewAIError(ai.CodeSchemaValidation, err.Error(), false)
}

func recordStreamTerminalTrace(ctx *EffContext, opName, model string, messageCount, toolCount, cacheCount, providerChunks, deliveredChunks, fatalProviderIndex int, drainExhausted bool, resp *ai.Response, aiErr *ai.AIError) {
	counts := fmt.Sprintf("messages:%d tools:%d cache:%d provider_chunks:%d delivered_chunks:%d", messageCount, toolCount, cacheCount, providerChunks, deliveredChunks)
	if fatalProviderIndex > 0 {
		counts += fmt.Sprintf(" fatal_provider_index:%d", fatalProviderIndex)
	}
	if drainExhausted {
		counts += " drain_exhausted:true"
	}
	result := ""
	if aiErr != nil {
		result = fmt.Sprintf(errResultPrefix, aiErr.Code)
	} else {
		result = fmt.Sprintf("text:%s tool_calls:%d finish:%s cache_read:%d cache_create:%d", truncateForTrace(resp.Text), len(resp.ToolCalls), resp.FinishReason, resp.CacheReadInputTokens, resp.CacheCreationInputTokens)
	}
	ctx.RecordAIEffect(opName, []string{truncateForTrace(model), counts}, result, ctx.AI.LastRoutingMetadata())
}
