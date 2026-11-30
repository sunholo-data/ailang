package effects

import (
	"fmt"

	"github.com/sunholo-data/ailang/internal/ai"
	"github.com/sunholo-data/ailang/internal/eval"
)

func init() {
	RegisterOp("AI", "embed", aiEmbed)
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
