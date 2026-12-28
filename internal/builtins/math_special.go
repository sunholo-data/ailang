package builtins

import (
	"fmt"
	"math"

	"github.com/sunholo-data/ailang/internal/effects"
	"github.com/sunholo-data/ailang/internal/eval"
	"github.com/sunholo-data/ailang/internal/mathx"
	"github.com/sunholo-data/ailang/internal/types"
)

// Core-1 special and IEEE-754 math builtins (std/math @experimental).
//
// Transcendental / multi-op functions (lgamma, erf, erfc, log2, cbrt, hypot)
// go through internal/mathx so results are bit-exact across architectures
// (#1465). Exact IEEE-754 operations (isInf, isFinite, copysign) stay on host
// math per internal/mathx/doc.go.

func registerSpecial() {
	registerFloatPred("_math_isInf", func(x float64) bool { return math.IsInf(x, 0) }, "v1.7.0",
		"Return true if x is +Inf or -Inf",
		[]ParamDoc{{Name: "x", Description: "Float value"}},
		"True for +Inf or -Inf, false for finite values and NaN",
		[]Example{
			{Code: "isInf(1.0 / 0.0)", Description: "Returns true"},
			{Code: "isInf(1.0)", Description: "Returns false"},
		},
		[]string{"math", "float", "inf", "classify"})

	registerFloatPred("_math_isFinite", func(x float64) bool { return !math.IsNaN(x) && !math.IsInf(x, 0) }, "v1.7.0",
		"Return true if x is neither NaN nor ±Inf",
		[]ParamDoc{{Name: "x", Description: "Float value"}},
		"True for finite floats, false for NaN, +Inf, and -Inf",
		[]Example{
			{Code: "isFinite(42.0)", Description: "Returns true"},
			{Code: "isFinite(0.0 / 0.0)", Description: "Returns false"},
		},
		[]string{"math", "float", "finite", "classify"})

	registerSpecialFunc2("_math_copysign", math.Copysign, "v1.7.0",
		"Return a value with the magnitude of x and the sign of y",
		[]ParamDoc{
			{Name: "x", Description: "Magnitude value"},
			{Name: "y", Description: "Sign source value"},
		},
		"x with the sign bit of y",
		[]Example{
			{Code: "copysign(3.0, -1.0)", Description: "Returns -3.0"},
			{Code: "copysign(-3.0, 1.0)", Description: "Returns 3.0"},
		},
		[]string{"math", "float", "copysign", "sign"})

	registerSpecialFunc1("_math_lgamma", mathx.Lgamma, "v1.7.0",
		"Compute natural logarithm of |Gamma(x)| (matches Go math.Lgamma: lgamma(-Inf) = -Inf)",
		[]ParamDoc{{Name: "x", Description: "Float value"}},
		"ln(|Gamma(x)|)",
		[]Example{
			{Code: "lgamma(1.0)", Description: "Returns 0.0"},
			{Code: "lgamma(5.0)", Description: "Returns ln(24) ~ 3.17805"},
		},
		[]string{"math", "special", "lgamma", "gamma"})

	registerSpecialFunc1("_math_erf", mathx.Erf, "v1.7.0",
		"Compute the error function erf(x)",
		[]ParamDoc{{Name: "x", Description: "Float value"}},
		"erf(x) in [-1, 1]",
		[]Example{
			{Code: "erf(0.0)", Description: "Returns 0.0"},
			{Code: "erf(1.0)", Description: "Returns ~0.8427"},
		},
		[]string{"math", "special", "erf", "error"})

	registerSpecialFunc1("_math_erfc", mathx.Erfc, "v1.7.0",
		"Compute the complementary error function erfc(x) = 1 - erf(x)",
		[]ParamDoc{{Name: "x", Description: "Float value"}},
		"erfc(x) in [0, 2]",
		[]Example{
			{Code: "erfc(0.0)", Description: "Returns 1.0"},
			{Code: "erfc(1.0)", Description: "Returns ~0.1573"},
		},
		[]string{"math", "special", "erfc", "error"})

	registerSpecialFunc1("_math_log2", mathx.Log2, "v1.7.0",
		"Compute base-2 logarithm",
		[]ParamDoc{{Name: "x", Description: "Positive float value"}},
		"Base-2 logarithm of x",
		[]Example{
			{Code: "log2(8.0)", Description: "Returns 3.0"},
			{Code: "log2(1.0)", Description: "Returns 0.0"},
		},
		[]string{"math", "log", "log2", "logarithm"})

	registerSpecialFunc1("_math_cbrt", mathx.Cbrt, "v1.7.0",
		"Compute cube root of x",
		[]ParamDoc{{Name: "x", Description: "Any float value"}},
		"Cube root of x",
		[]Example{
			{Code: "cbrt(27.0)", Description: "Returns 3.0"},
			{Code: "cbrt(-8.0)", Description: "Returns -2.0"},
		},
		[]string{"math", "cbrt", "root", "cube"})

	registerSpecialFunc2("_math_hypot", mathx.Hypot, "v1.7.0",
		"Compute sqrt(x*x + y*y) without undue overflow or underflow",
		[]ParamDoc{
			{Name: "x", Description: "First leg"},
			{Name: "y", Description: "Second leg"},
		},
		"sqrt(x*x + y*y)",
		[]Example{
			{Code: "hypot(3.0, 4.0)", Description: "Returns 5.0"},
		},
		[]string{"math", "hypot", "distance", "euclidean"})
}

func registerFloatPred(name string, fn func(float64) bool, since, desc string, params []ParamDoc, returns string, examples []Example, tags []string) {
	impl := func(ctx *effects.EffContext, args []eval.Value) (eval.Value, error) {
		a, ok := args[0].(*eval.FloatValue)
		if !ok {
			return nil, fmt.Errorf("%s: expected FloatValue for arg 0, got %T", name, args[0])
		}
		return &eval.BoolValue{Value: fn(a.Value)}, nil
	}
	typeFunc := func() types.Type {
		T := types.NewBuilder()
		return T.Func(T.Float()).Returns(T.Bool()).Build()
	}
	if err := RegisterEffectBuiltin(BuiltinSpec{
		Module:  "std/math",
		Name:    name,
		NumArgs: 1,
		IsPure:  true,
		Type:    typeFunc,
		Impl:    impl,
		Metadata: &BuiltinMetadata{
			Description: desc,
			Params:      params,
			Returns:     returns,
			Examples:    examples,
			Since:       since,
			Stability:   StabilityExperimental,
			Tags:        tags,
			Category:    "math",
		},
	}); err != nil {
		panic(fmt.Sprintf("failed to register %s: %v", name, err))
	}
}

func registerSpecialFunc1(name string, fn func(float64) float64, since, desc string, params []ParamDoc, returns string, examples []Example, tags []string) {
	impl := func(ctx *effects.EffContext, args []eval.Value) (eval.Value, error) {
		a, ok := args[0].(*eval.FloatValue)
		if !ok {
			return nil, fmt.Errorf("%s: expected FloatValue for arg 0, got %T", name, args[0])
		}
		return &eval.FloatValue{Value: fn(a.Value)}, nil
	}
	typeFunc := func() types.Type {
		T := types.NewBuilder()
		return T.Func(T.Float()).Returns(T.Float()).Build()
	}
	if err := RegisterEffectBuiltin(BuiltinSpec{
		Module:  "std/math",
		Name:    name,
		NumArgs: 1,
		IsPure:  true,
		Type:    typeFunc,
		Impl:    impl,
		Metadata: &BuiltinMetadata{
			Description: desc,
			Params:      params,
			Returns:     returns,
			Examples:    examples,
			Since:       since,
			Stability:   StabilityExperimental,
			Tags:        tags,
			Category:    "math",
		},
	}); err != nil {
		panic(fmt.Sprintf("failed to register %s: %v", name, err))
	}
}

func registerSpecialFunc2(name string, fn func(float64, float64) float64, since, desc string, params []ParamDoc, returns string, examples []Example, tags []string) {
	impl := func(ctx *effects.EffContext, args []eval.Value) (eval.Value, error) {
		a, ok := args[0].(*eval.FloatValue)
		if !ok {
			return nil, fmt.Errorf("%s: expected FloatValue for arg 0, got %T", name, args[0])
		}
		b, ok := args[1].(*eval.FloatValue)
		if !ok {
			return nil, fmt.Errorf("%s: expected FloatValue for arg 1, got %T", name, args[1])
		}
		return &eval.FloatValue{Value: fn(a.Value, b.Value)}, nil
	}
	typeFunc := func() types.Type {
		T := types.NewBuilder()
		return T.Func(T.Float(), T.Float()).Returns(T.Float()).Build()
	}
	if err := RegisterEffectBuiltin(BuiltinSpec{
		Module:  "std/math",
		Name:    name,
		NumArgs: 2,
		IsPure:  true,
		Type:    typeFunc,
		Impl:    impl,
		Metadata: &BuiltinMetadata{
			Description: desc,
			Params:      params,
			Returns:     returns,
			Examples:    examples,
			Since:       since,
			Stability:   StabilityExperimental,
			Tags:        tags,
			Category:    "math",
		},
	}); err != nil {
		panic(fmt.Sprintf("failed to register %s: %v", name, err))
	}
}
