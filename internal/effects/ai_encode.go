package effects

import (
	"github.com/sunholo-data/ailang/internal/eval"
	"github.com/sunholo-data/ailang/pkg/ai"
)

// encodeStreamChunk converts a Go ai.StreamChunk variant into the matching
// AILANG `StreamChunk` ADT. Mirrors the type definitions in std/ai.ail
// (see M-AI-STEP-STREAMING design doc for shape contract).
//
//	ai.StreamContentDelta{Text}  → ContentDelta(string)
//	ai.StreamThinkingDelta{Text} → ThinkingDelta(string)  (v0.18.8)
//	ai.StreamUsage{...}          → Usage({input_tokens, output_tokens,
//	                                     cache_read_input_tokens,
//	                                     cache_creation_input_tokens})
func encodeStreamChunk(chunk ai.StreamChunk) eval.Value {
	switch c := chunk.(type) {
	case ai.StreamContentDelta:
		return &eval.TaggedValue{
			ModulePath: "std/ai",
			TypeName:   "StreamChunk",
			CtorName:   "ContentDelta",
			Fields:     []eval.Value{&eval.StringValue{Value: c.Text}},
		}
	case ai.StreamThinkingDelta:
		return &eval.TaggedValue{
			ModulePath: "std/ai",
			TypeName:   "StreamChunk",
			CtorName:   "ThinkingDelta",
			Fields:     []eval.Value{&eval.StringValue{Value: c.Text}},
		}
	case ai.StreamUsage:
		usageRec := &eval.RecordValue{
			Fields: map[string]eval.Value{
				"input_tokens":                &eval.IntValue{Value: c.InputTokens},
				"output_tokens":               &eval.IntValue{Value: c.OutputTokens},
				"cache_read_input_tokens":     &eval.IntValue{Value: c.CacheReadInputTokens},
				"cache_creation_input_tokens": &eval.IntValue{Value: c.CacheCreationInputTokens},
			},
		}
		return &eval.TaggedValue{
			ModulePath: "std/ai",
			TypeName:   "StreamChunk",
			CtorName:   "Usage",
			Fields:     []eval.Value{usageRec},
		}
	default:
		return nil
	}
}

// makeOkStringResult builds Ok(string) — for callResult / callJsonResult.
func makeOkStringResult(s string) eval.Value {
	return &eval.TaggedValue{
		ModulePath: "std/result",
		TypeName:   "Result",
		CtorName:   "Ok",
		Fields:     []eval.Value{&eval.StringValue{Value: s}},
	}
}

// makeOkMediaCallResult builds Ok(MediaCallResult record) — for callMediaResult.
func makeOkMediaCallResult(resp *ai.Response) eval.Value {
	rec := &eval.RecordValue{
		Fields: map[string]eval.Value{
			"text":          &eval.StringValue{Value: resp.Text},
			"input_tokens":  &eval.IntValue{Value: resp.InputTokens},
			"output_tokens": &eval.IntValue{Value: resp.OutputTokens},
		},
	}
	return &eval.TaggedValue{
		ModulePath: "std/result",
		TypeName:   "Result",
		CtorName:   "Ok",
		Fields:     []eval.Value{rec},
	}
}

// encodeStreamEvent converts a Go ai.StreamChunk variant into the matching
// AILANG `AIStreamEvent` ADT (M-AI-PROVIDER-SURFACE-V1-2, #2601). Preserves
// legacy encodeStreamChunk / StreamChunk untouched for backwards compatibility.
//
//	ai.StreamContentDelta{Text}  → TextDelta(string)
//	ai.StreamThinkingDelta{Text} → ReasonDelta(string)
//	ai.StreamUsage{...}          → UsageDetail({input_tokens, output_tokens,
//	                                           reasoning_tokens,
//	                                           cache_read_input_tokens,
//	                                           cache_creation_input_tokens})
func encodeStreamEvent(chunk ai.StreamChunk) eval.Value {
	switch c := chunk.(type) {
	case ai.StreamContentDelta:
		return &eval.TaggedValue{
			ModulePath: "std/ai",
			TypeName:   "AIStreamEvent",
			CtorName:   "TextDelta",
			Fields:     []eval.Value{&eval.StringValue{Value: c.Text}},
		}
	case ai.StreamThinkingDelta:
		return &eval.TaggedValue{
			ModulePath: "std/ai",
			TypeName:   "AIStreamEvent",
			CtorName:   "ReasonDelta",
			Fields:     []eval.Value{&eval.StringValue{Value: c.Text}},
		}
	case ai.StreamUsage:
		usageRec := &eval.RecordValue{
			Fields: map[string]eval.Value{
				"input_tokens":                &eval.IntValue{Value: c.InputTokens},
				"output_tokens":               &eval.IntValue{Value: c.OutputTokens},
				"reasoning_tokens":            &eval.IntValue{Value: c.ReasoningTokens},
				"cache_read_input_tokens":     &eval.IntValue{Value: c.CacheReadInputTokens},
				"cache_creation_input_tokens": &eval.IntValue{Value: c.CacheCreationInputTokens},
			},
		}
		return &eval.TaggedValue{
			ModulePath: "std/ai",
			TypeName:   "AIStreamEvent",
			CtorName:   "UsageDetail",
			Fields:     []eval.Value{usageRec},
		}
	default:
		return nil
	}
}

// makeOkStepResult builds Ok(StepResult record) — for step.
func makeOkStepResult(resp *ai.Response) eval.Value {
	return buildOkStepResult(resp, false)
}

// makeOkStepResultWithUsage builds Ok(StepResultWithUsage record), adding
// reasoning_tokens (disjoint from output_tokens, #2601).
func makeOkStepResultWithUsage(resp *ai.Response) eval.Value {
	return buildOkStepResult(resp, true)
}

func buildOkStepResult(resp *ai.Response, withReasoning bool) eval.Value {
	// Build the assistant Message record. Every field of the closed
	// std/ai.Message type must be present (#572): responses carry no
	// media input, so media is always the empty list.
	msgRec := &eval.RecordValue{
		Fields: map[string]eval.Value{
			"role":         &eval.StringValue{Value: "assistant"},
			"content":      &eval.StringValue{Value: resp.Text},
			"tool_calls":   encodeToolCalls(resp.ToolCalls),
			"tool_call_id": &eval.StringValue{Value: ""},
			"media":        &eval.ListValue{Elements: []eval.Value{}},
		},
	}
	fields := map[string]eval.Value{
		"message":                     msgRec,
		"tool_calls":                  encodeToolCalls(resp.ToolCalls),
		"finish_reason":               &eval.StringValue{Value: resp.FinishReason},
		"input_tokens":                &eval.IntValue{Value: resp.InputTokens},
		"output_tokens":               &eval.IntValue{Value: resp.OutputTokens},
		"cache_read_input_tokens":     &eval.IntValue{Value: resp.CacheReadInputTokens},
		"cache_creation_input_tokens": &eval.IntValue{Value: resp.CacheCreationInputTokens},
	}
	if withReasoning {
		fields["reasoning_tokens"] = &eval.IntValue{Value: resp.ReasonTokens}
	}
	stepResult := &eval.RecordValue{Fields: fields}
	return &eval.TaggedValue{
		ModulePath: "std/result",
		TypeName:   "Result",
		CtorName:   "Ok",
		Fields:     []eval.Value{stepResult},
	}
}

// encodeToolCalls builds an AILANG list[ToolCall] from a Go slice.
func encodeToolCalls(calls []ai.ToolCall) eval.Value {
	elems := make([]eval.Value, 0, len(calls))
	for _, c := range calls {
		elems = append(elems, &eval.RecordValue{
			Fields: map[string]eval.Value{
				"id":        &eval.StringValue{Value: c.ID},
				"name":      &eval.StringValue{Value: c.Name},
				"arguments": &eval.StringValue{Value: c.Arguments},
			},
		})
	}
	return &eval.ListValue{Elements: elems}
}

// makeAIErrorResultRecord builds Err(AIError record) for any AI op that
// surfaces a typed failure. AIError shape: {code, message, retryable},
// matching std/ai/streaming.AIError byte-for-byte.
func makeAIErrorResultRecord(e *ai.AIError) eval.Value {
	return &eval.TaggedValue{ModulePath: "std/result", TypeName: "Result", CtorName: "Err", Fields: []eval.Value{makeAIErrorRecord(e)}}
}

func makeAIErrorRecord(e *ai.AIError) *eval.RecordValue {
	if e == nil {
		e = ai.NewAIError(ai.CodeInternal, "nil AIError surfaced from effect op", false)
	}
	return &eval.RecordValue{Fields: map[string]eval.Value{
		"code":      &eval.StringValue{Value: e.Code},
		"message":   &eval.StringValue{Value: e.Message},
		"retryable": &eval.BoolValue{Value: e.Retryable},
	}}
}
