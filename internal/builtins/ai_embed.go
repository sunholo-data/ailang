package builtins

import (
	"github.com/sunholo-data/ailang/internal/effects"
	"github.com/sunholo-data/ailang/internal/eval"
	"github.com/sunholo-data/ailang/internal/types"
)

func init() {
	err := RegisterEffectBuiltin(BuiltinSpec{
		Module:  "std/ai",
		Name:    "_ai_embed",
		NumArgs: 1,
		Effect:  "AI",
		Type: func() types.Type {
			T := types.NewBuilder()
			return T.Func(T.String()).Returns(T.App("Result", T.List(T.Float()), aiErrorRecordType(T))).Effects("AI")
		},
		Impl: func(ctx *effects.EffContext, args []eval.Value) (eval.Value, error) {
			return effects.Call(ctx, "AI", "embed", args)
		},
		Metadata: &BuiltinMetadata{
			Description: "Embed text using the configured provider",
			Params:      []ParamDoc{{Name: "text", Description: "Text to embed"}},
			Returns:     "Result[[float], AIError]",
			Since:       "v1.1.0",
			Stability:   StabilityExperimental,
			Category:    "ai",
		},
	})
	if err != nil {
		panic("failed to register _ai_embed: " + err.Error())
	}

	err = RegisterEffectBuiltin(BuiltinSpec{
		Module:  "std/ai",
		Name:    "_ai_embed_batch",
		NumArgs: 1,
		Effect:  "AI",
		Type: func() types.Type {
			T := types.NewBuilder()
			return T.Func(T.List(T.String())).Returns(T.App("Result", T.List(T.List(T.Float())), aiErrorRecordType(T))).Effects("AI")
		},
		Impl: func(ctx *effects.EffContext, args []eval.Value) (eval.Value, error) {
			return effects.Call(ctx, "AI", "embedBatch", args)
		},
		Metadata: &BuiltinMetadata{
			Description: "Embed multiple texts in order using the configured provider",
			Params:      []ParamDoc{{Name: "texts", Description: "List of texts to embed"}},
			Returns:     "Result[[[float]], AIError]",
			Since:       "v1.1.0",
			Stability:   StabilityExperimental,
			Category:    "ai",
		},
	})
	if err != nil {
		panic("failed to register _ai_embed_batch: " + err.Error())
	}
}
