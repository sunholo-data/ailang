package effects

import (
	"fmt"

	"github.com/sunholo-data/ailang/internal/ai"
	"github.com/sunholo-data/ailang/internal/eval"
)

func init() {
	RegisterOp("AI", "embed", aiEmbed)
	RegisterOp("AI", "embedBatch", aiEmbedBatch)
}

func aiEmbed(ctx *EffContext, args []eval.Value) (eval.Value, error) {
	if len(args) != 1 {
		return nil, fmt.Errorf("AI.embed expects one argument")
	}
	input, ok := args[0].(*eval.StringValue)
	if !ok {
		return nil, fmt.Errorf("AI.embed expects a string, got %T", args[0])
	}
	if ctx.Embedder == nil {
		return makeErrResult(makeAIErrorRecord(ai.NewAIError(ai.CodeProviderNotFound, "no embedding provider configured", false))), nil
	}
	vector, err := ctx.Embedder.Embed(input.Value)
	if err != nil {
		return makeErrResult(makeAIErrorRecord(classifyOpError(err))), nil
	}
	values := make([]eval.Value, len(vector))
	for i, value := range vector {
		values[i] = &eval.FloatValue{Value: float64(value)}
	}
	return makeOkResult(&eval.ListValue{Elements: values}), nil
}

func aiEmbedBatch(ctx *EffContext, args []eval.Value) (eval.Value, error) {
	if len(args) != 1 {
		return nil, fmt.Errorf("AI.embedBatch expects one argument")
	}
	listVal, ok := args[0].(*eval.ListValue)
	if !ok {
		return nil, fmt.Errorf("AI.embedBatch expects a list of strings, got %T", args[0])
	}
	texts := make([]string, len(listVal.Elements))
	for i, elem := range listVal.Elements {
		strVal, ok := elem.(*eval.StringValue)
		if !ok {
			return nil, fmt.Errorf("AI.embedBatch expects string elements, got %T at index %d", elem, i)
		}
		texts[i] = strVal.Value
	}
	if ctx.Embedder == nil {
		return makeErrResult(makeAIErrorRecord(ai.NewAIError(ai.CodeProviderNotFound, "no embedding provider configured", false))), nil
	}
	if len(texts) == 0 {
		return makeOkResult(&eval.ListValue{Elements: []eval.Value{}}), nil
	}
	vectors, err := ctx.Embedder.EmbedBatch(texts)
	if err != nil {
		return makeErrResult(makeAIErrorRecord(classifyOpError(err))), nil
	}
	if len(vectors) != len(texts) {
		return makeErrResult(makeAIErrorRecord(ai.NewAIError(
			ai.CodeProtocolError,
			fmt.Sprintf("embedding provider returned %d vectors for %d inputs", len(vectors), len(texts)),
			false,
		))), nil
	}
	outer := make([]eval.Value, len(vectors))
	for i, vector := range vectors {
		values := make([]eval.Value, len(vector))
		for j, value := range vector {
			values[j] = &eval.FloatValue{Value: float64(value)}
		}
		outer[i] = &eval.ListValue{Elements: values}
	}
	return makeOkResult(&eval.ListValue{Elements: outer}), nil
}
