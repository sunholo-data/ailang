package builtins

import (
	"math"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/sunholo-data/ailang/internal/eval"
)

// ============================================================================
// Double Function Tests (Simple Test Fixture)
// ============================================================================

func TestDoubleRegistered(t *testing.T) {
	spec, ok := GetSpec("double_Int")
	require.True(t, ok, "double_Int should be registered")

	assert.Equal(t, "std/math", spec.Module)
	assert.Equal(t, "double_Int", spec.Name)
	assert.Equal(t, 1, spec.NumArgs)
	assert.True(t, spec.IsPure)
}

func TestDoubleImpl(t *testing.T) {
	spec, ok := GetSpec("double_Int")
	require.True(t, ok)

	tests := []struct {
		name     string
		input    int
		expected int
	}{
		{"positive", 5, 10},
		{"zero", 0, 0},
		{"negative", -3, -6},
		{"large", 1000000, 2000000},
		{"one", 1, 2},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			args := []eval.Value{&eval.IntValue{Value: tt.input}}
			result, err := spec.Impl(nil, args)

			require.NoError(t, err)
			intVal, ok := result.(*eval.IntValue)
			require.True(t, ok, "result should be IntValue")
			assert.Equal(t, tt.expected, intVal.Value)
		})
	}
}

// ============================================================================
// Trigonometric Functions Tests
// ============================================================================

func TestSinRegistered(t *testing.T) {
	spec, ok := GetSpec("_math_sin")
	require.True(t, ok, "_math_sin should be registered")

	assert.Equal(t, "std/math", spec.Module)
	assert.Equal(t, "_math_sin", spec.Name)
	assert.Equal(t, 1, spec.NumArgs)
	assert.True(t, spec.IsPure)
}

func TestSinImpl(t *testing.T) {
	spec, ok := GetSpec("_math_sin")
	require.True(t, ok)

	tests := []struct {
		name     string
		input    float64
		expected float64
		tol      float64
	}{
		{"zero", 0.0, 0.0, 1e-10},
		{"pi/2", math.Pi / 2, 1.0, 1e-10},
		{"pi", math.Pi, 0.0, 1e-10},
		{"-pi/2", -math.Pi / 2, -1.0, 1e-10},
		{"pi/6", math.Pi / 6, 0.5, 1e-10},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			args := []eval.Value{&eval.FloatValue{Value: tt.input}}
			result, err := spec.Impl(nil, args)

			require.NoError(t, err)
			floatVal, ok := result.(*eval.FloatValue)
			require.True(t, ok, "result should be FloatValue")
			assert.InDelta(t, tt.expected, floatVal.Value, tt.tol)
		})
	}
}

func TestCosRegistered(t *testing.T) {
	spec, ok := GetSpec("_math_cos")
	require.True(t, ok, "_math_cos should be registered")

	assert.Equal(t, "std/math", spec.Module)
	assert.Equal(t, 1, spec.NumArgs)
	assert.True(t, spec.IsPure)
}

func TestCosImpl(t *testing.T) {
	spec, ok := GetSpec("_math_cos")
	require.True(t, ok)

	tests := []struct {
		name     string
		input    float64
		expected float64
		tol      float64
	}{
		{"zero", 0.0, 1.0, 1e-10},
		{"pi/2", math.Pi / 2, 0.0, 1e-10},
		{"pi", math.Pi, -1.0, 1e-10},
		{"pi/3", math.Pi / 3, 0.5, 1e-10},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			args := []eval.Value{&eval.FloatValue{Value: tt.input}}
			result, err := spec.Impl(nil, args)

			require.NoError(t, err)
			floatVal, ok := result.(*eval.FloatValue)
			require.True(t, ok)
			assert.InDelta(t, tt.expected, floatVal.Value, tt.tol)
		})
	}
}

func TestTanImpl(t *testing.T) {
	spec, ok := GetSpec("_math_tan")
	require.True(t, ok)

	tests := []struct {
		name     string
		input    float64
		expected float64
		tol      float64
	}{
		{"zero", 0.0, 0.0, 1e-10},
		{"pi/4", math.Pi / 4, 1.0, 1e-10},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			args := []eval.Value{&eval.FloatValue{Value: tt.input}}
			result, err := spec.Impl(nil, args)

			require.NoError(t, err)
			floatVal, ok := result.(*eval.FloatValue)
			require.True(t, ok)
			assert.InDelta(t, tt.expected, floatVal.Value, tt.tol)
		})
	}
}

func TestSqrtImpl(t *testing.T) {
	spec, ok := GetSpec("_math_sqrt")
	require.True(t, ok)

	tests := []struct {
		name     string
		input    float64
		expected float64
		tol      float64
	}{
		{"zero", 0.0, 0.0, 1e-10},
		{"one", 1.0, 1.0, 1e-10},
		{"four", 4.0, 2.0, 1e-10},
		{"two", 2.0, math.Sqrt2, 1e-10},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			args := []eval.Value{&eval.FloatValue{Value: tt.input}}
			result, err := spec.Impl(nil, args)

			require.NoError(t, err)
			floatVal, ok := result.(*eval.FloatValue)
			require.True(t, ok)
			assert.InDelta(t, tt.expected, floatVal.Value, tt.tol)
		})
	}
}

func TestSqrtNegative(t *testing.T) {
	spec, ok := GetSpec("_math_sqrt")
	require.True(t, ok)

	args := []eval.Value{&eval.FloatValue{Value: -1.0}}
	result, err := spec.Impl(nil, args)

	require.NoError(t, err)
	floatVal, ok := result.(*eval.FloatValue)
	require.True(t, ok)
	assert.True(t, math.IsNaN(floatVal.Value), "sqrt(-1) should be NaN")
}

func TestAtan2Impl(t *testing.T) {
	spec, ok := GetSpec("_math_atan2")
	require.True(t, ok)
	assert.Equal(t, 2, spec.NumArgs)

	tests := []struct {
		name     string
		y, x     float64
		expected float64
		tol      float64
	}{
		{"origin_x", 0.0, 1.0, 0.0, 1e-10},
		{"origin_y", 1.0, 0.0, math.Pi / 2, 1e-10},
		{"45deg", 1.0, 1.0, math.Pi / 4, 1e-10},
		{"neg_x", 0.0, -1.0, math.Pi, 1e-10},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			args := []eval.Value{
				&eval.FloatValue{Value: tt.y},
				&eval.FloatValue{Value: tt.x},
			}
			result, err := spec.Impl(nil, args)

			require.NoError(t, err)
			floatVal, ok := result.(*eval.FloatValue)
			require.True(t, ok)
			assert.InDelta(t, tt.expected, floatVal.Value, tt.tol)
		})
	}
}

func TestAbsFloatImpl(t *testing.T) {
	spec, ok := GetSpec("_math_abs_Float")
	require.True(t, ok)

	tests := []struct {
		name     string
		input    float64
		expected float64
	}{
		{"positive", 3.14, 3.14},
		{"negative", -3.14, 3.14},
		{"zero", 0.0, 0.0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			args := []eval.Value{&eval.FloatValue{Value: tt.input}}
			result, err := spec.Impl(nil, args)

			require.NoError(t, err)
			floatVal, ok := result.(*eval.FloatValue)
			require.True(t, ok)
			assert.Equal(t, tt.expected, floatVal.Value)
		})
	}
}

func TestAbsIntImpl(t *testing.T) {
	spec, ok := GetSpec("_math_abs_Int")
	require.True(t, ok)

	tests := []struct {
		name     string
		input    int
		expected int
	}{
		{"positive", 42, 42},
		{"negative", -42, 42},
		{"zero", 0, 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			args := []eval.Value{&eval.IntValue{Value: tt.input}}
			result, err := spec.Impl(nil, args)

			require.NoError(t, err)
			intVal, ok := result.(*eval.IntValue)
			require.True(t, ok)
			assert.Equal(t, tt.expected, intVal.Value)
		})
	}
}

// ============================================================================
// Constants Tests
// ============================================================================

func TestPIRegistered(t *testing.T) {
	spec, ok := GetSpec("_math_PI")
	require.True(t, ok, "_math_PI should be registered")

	assert.Equal(t, "std/math", spec.Module)
	assert.Equal(t, 1, spec.NumArgs) // Takes unit argument as workaround for M-DX10
	assert.True(t, spec.IsPure)
}

func TestPIImpl(t *testing.T) {
	spec, ok := GetSpec("_math_PI")
	require.True(t, ok)

	// Pass unit value as argument (workaround for M-DX10)
	result, err := spec.Impl(nil, []eval.Value{&eval.UnitValue{}})

	require.NoError(t, err)
	floatVal, ok := result.(*eval.FloatValue)
	require.True(t, ok)
	assert.Equal(t, math.Pi, floatVal.Value)
}

func TestERegistered(t *testing.T) {
	spec, ok := GetSpec("_math_E")
	require.True(t, ok, "_math_E should be registered")

	assert.Equal(t, "std/math", spec.Module)
	assert.Equal(t, 1, spec.NumArgs) // Takes unit argument as workaround for M-DX10
	assert.True(t, spec.IsPure)
}

func TestEImpl(t *testing.T) {
	spec, ok := GetSpec("_math_E")
	require.True(t, ok)

	// Pass unit value as argument (workaround for M-DX10)
	result, err := spec.Impl(nil, []eval.Value{&eval.UnitValue{}})

	require.NoError(t, err)
	floatVal, ok := result.(*eval.FloatValue)
	require.True(t, ok)
	assert.Equal(t, math.E, floatVal.Value)
}

// ============================================================================
// Advanced Math Functions Tests
// ============================================================================

func TestPowImpl(t *testing.T) {
	spec, ok := GetSpec("_math_pow")
	require.True(t, ok)

	tests := []struct {
		name     string
		x, y     float64
		expected float64
		tol      float64
	}{
		{"2^3", 2.0, 3.0, 8.0, 1e-10},
		{"4^0.5", 4.0, 0.5, 2.0, 1e-10},
		{"any^0", 5.0, 0.0, 1.0, 1e-10},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			args := []eval.Value{
				&eval.FloatValue{Value: tt.x},
				&eval.FloatValue{Value: tt.y},
			}
			result, err := spec.Impl(nil, args)

			require.NoError(t, err)
			floatVal, ok := result.(*eval.FloatValue)
			require.True(t, ok)
			assert.InDelta(t, tt.expected, floatVal.Value, tt.tol)
		})
	}
}

func TestExpImpl(t *testing.T) {
	spec, ok := GetSpec("_math_exp")
	require.True(t, ok)

	tests := []struct {
		name     string
		input    float64
		expected float64
		tol      float64
	}{
		{"zero", 0.0, 1.0, 1e-10},
		{"one", 1.0, math.E, 1e-10},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			args := []eval.Value{&eval.FloatValue{Value: tt.input}}
			result, err := spec.Impl(nil, args)

			require.NoError(t, err)
			floatVal, ok := result.(*eval.FloatValue)
			require.True(t, ok)
			assert.InDelta(t, tt.expected, floatVal.Value, tt.tol)
		})
	}
}

func TestLogImpl(t *testing.T) {
	spec, ok := GetSpec("_math_log")
	require.True(t, ok)

	tests := []struct {
		name     string
		input    float64
		expected float64
		tol      float64
	}{
		{"one", 1.0, 0.0, 1e-10},
		{"e", math.E, 1.0, 1e-10},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			args := []eval.Value{&eval.FloatValue{Value: tt.input}}
			result, err := spec.Impl(nil, args)

			require.NoError(t, err)
			floatVal, ok := result.(*eval.FloatValue)
			require.True(t, ok)
			assert.InDelta(t, tt.expected, floatVal.Value, tt.tol)
		})
	}
}

func TestFloorImpl(t *testing.T) {
	spec, ok := GetSpec("_math_floor")
	require.True(t, ok)

	tests := []struct {
		name     string
		input    float64
		expected float64
	}{
		{"positive", 3.7, 3.0},
		{"negative", -2.3, -3.0},
		{"integer", 5.0, 5.0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			args := []eval.Value{&eval.FloatValue{Value: tt.input}}
			result, err := spec.Impl(nil, args)

			require.NoError(t, err)
			floatVal, ok := result.(*eval.FloatValue)
			require.True(t, ok)
			assert.Equal(t, tt.expected, floatVal.Value)
		})
	}
}

func TestCeilImpl(t *testing.T) {
	spec, ok := GetSpec("_math_ceil")
	require.True(t, ok)

	tests := []struct {
		name     string
		input    float64
		expected float64
	}{
		{"positive", 3.2, 4.0},
		{"negative", -2.7, -2.0},
		{"integer", 5.0, 5.0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			args := []eval.Value{&eval.FloatValue{Value: tt.input}}
			result, err := spec.Impl(nil, args)

			require.NoError(t, err)
			floatVal, ok := result.(*eval.FloatValue)
			require.True(t, ok)
			assert.Equal(t, tt.expected, floatVal.Value)
		})
	}
}

func TestRoundImpl(t *testing.T) {
	spec, ok := GetSpec("_math_round")
	require.True(t, ok)

	tests := []struct {
		name     string
		input    float64
		expected float64
	}{
		{"half_up", 3.5, 4.0},
		{"half_down", -2.5, -3.0},
		{"round_down", 3.4, 3.0},
		{"round_up", 3.6, 4.0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			args := []eval.Value{&eval.FloatValue{Value: tt.input}}
			result, err := spec.Impl(nil, args)

			require.NoError(t, err)
			floatVal, ok := result.(*eval.FloatValue)
			require.True(t, ok)
			assert.Equal(t, tt.expected, floatVal.Value)
		})
	}
}

// ============================================================================
// Inverse Trig Functions Tests
// ============================================================================

func TestAsinImpl(t *testing.T) {
	spec, ok := GetSpec("_math_asin")
	require.True(t, ok)

	tests := []struct {
		name     string
		input    float64
		expected float64
		tol      float64
	}{
		{"zero", 0.0, 0.0, 1e-10},
		{"one", 1.0, math.Pi / 2, 1e-10},
		{"half", 0.5, math.Pi / 6, 1e-10},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			args := []eval.Value{&eval.FloatValue{Value: tt.input}}
			result, err := spec.Impl(nil, args)

			require.NoError(t, err)
			floatVal, ok := result.(*eval.FloatValue)
			require.True(t, ok)
			assert.InDelta(t, tt.expected, floatVal.Value, tt.tol)
		})
	}
}

func TestAcosImpl(t *testing.T) {
	spec, ok := GetSpec("_math_acos")
	require.True(t, ok)

	tests := []struct {
		name     string
		input    float64
		expected float64
		tol      float64
	}{
		{"one", 1.0, 0.0, 1e-10},
		{"zero", 0.0, math.Pi / 2, 1e-10},
		{"half", 0.5, math.Pi / 3, 1e-10},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			args := []eval.Value{&eval.FloatValue{Value: tt.input}}
			result, err := spec.Impl(nil, args)

			require.NoError(t, err)
			floatVal, ok := result.(*eval.FloatValue)
			require.True(t, ok)
			assert.InDelta(t, tt.expected, floatVal.Value, tt.tol)
		})
	}
}

func TestAtanImpl(t *testing.T) {
	spec, ok := GetSpec("_math_atan")
	require.True(t, ok)

	tests := []struct {
		name     string
		input    float64
		expected float64
		tol      float64
	}{
		{"zero", 0.0, 0.0, 1e-10},
		{"one", 1.0, math.Pi / 4, 1e-10},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			args := []eval.Value{&eval.FloatValue{Value: tt.input}}
			result, err := spec.Impl(nil, args)

			require.NoError(t, err)
			floatVal, ok := result.(*eval.FloatValue)
			require.True(t, ok)
			assert.InDelta(t, tt.expected, floatVal.Value, tt.tol)
		})
	}
}

func TestHyperbolicAndExpLogBuiltins(t *testing.T) {
	call := func(name string, x float64) float64 {
		t.Helper()
		spec, ok := GetSpec(name)
		require.True(t, ok, "%s should be registered", name)
		assert.Equal(t, "std/math", spec.Module)
		assert.True(t, spec.IsPure)
		res, err := spec.Impl(nil, []eval.Value{&eval.FloatValue{Value: x}})
		require.NoError(t, err)
		fv, ok := res.(*eval.FloatValue)
		require.True(t, ok)
		return fv.Value
	}

	// Accuracy against Go math for representative values
	cases := []struct {
		name string
		fn   func(float64) float64
		xs   []float64
	}{
		{"_math_sinh", math.Sinh, []float64{-2.5, -1e-10, 0.0, 1e-10, 0.5, 1.0, 3.0, 25.0}},
		{"_math_cosh", math.Cosh, []float64{-2.5, -1e-10, 0.0, 1e-10, 0.5, 1.0, 3.0, 25.0}},
		{"_math_tanh", math.Tanh, []float64{-50.0, -2.5, -1e-10, 0.0, 1e-10, 0.5, 1.0, 3.0, 50.0}},
		{"_math_asinh", math.Asinh, []float64{-1e9, -2.5, -1e-10, 0.0, 1e-10, 0.5, 1.0, 3.0, 1e9}},
		{"_math_acosh", math.Acosh, []float64{1.0, 1.0 + 1e-10, 1.5, 2.0, 3.0, 1e9}},
		{"_math_atanh", math.Atanh, []float64{-0.99, -0.5, -1e-10, 0.0, 1e-10, 0.5, 0.99}},
		{"_math_expm1", math.Expm1, []float64{-50.0, -1.0, -1e-12, 0.0, 1e-12, 0.3, 1.0, 2.0, 25.0}},
		{"_math_log1p", math.Log1p, []float64{-0.99, -0.5, -1e-12, 0.0, 1e-12, 0.3, 1.0, 100.0, 1e16}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			for _, x := range tc.xs {
				got := call(tc.name, x)
				want := tc.fn(x)
				if want == 0 {
					assert.Equal(t, want, got, "%s(%g)", tc.name, x)
				} else {
					assert.InEpsilon(t, want, got, 1e-14, "%s(%g)", tc.name, x)
				}
			}
		})
	}

	// Small arguments preserve full precision (no catastrophic cancellation)
	const eps = 1e-12
	assert.InEpsilon(t, math.Expm1(eps), call("_math_expm1", eps), 1e-15)
	assert.InEpsilon(t, math.Log1p(eps), call("_math_log1p", eps), 1e-15)
	assert.InEpsilon(t, math.Sinh(eps), call("_math_sinh", eps), 1e-15)
	assert.InEpsilon(t, math.Asinh(eps), call("_math_asinh", eps), 1e-15)
	assert.InEpsilon(t, math.Atanh(eps), call("_math_atanh", eps), 1e-15)

	// Inverse identities
	for _, x := range []float64{-2.0, -0.5, -1e-8, 0.0, 1e-8, 0.5, 2.0} {
		assert.InDelta(t, x, call("_math_asinh", call("_math_sinh", x)), 1e-14, "asinh(sinh(%g))", x)
		assert.InDelta(t, x, call("_math_atanh", call("_math_tanh", x)), 1e-14, "atanh(tanh(%g))", x)
		assert.InDelta(t, x, call("_math_log1p", call("_math_expm1", x)), 1e-14, "log1p(expm1(%g))", x)
	}
	for _, x := range []float64{0.0, 1e-6, 0.5, 2.0, 5.0} {
		assert.InDelta(t, x, call("_math_acosh", call("_math_cosh", x)), 1e-10, "acosh(cosh(%g))", x)
	}

	// Domain edge / special values
	assert.True(t, math.IsNaN(call("_math_acosh", 0.5)))
	assert.True(t, math.IsNaN(call("_math_atanh", 1.5)))
	assert.True(t, math.IsInf(call("_math_atanh", 1.0), 1))
	assert.True(t, math.IsInf(call("_math_atanh", -1.0), -1))
	assert.True(t, math.IsInf(call("_math_log1p", -1.0), -1))
	assert.True(t, math.IsNaN(call("_math_log1p", -2.0)))
	assert.Equal(t, -1.0, call("_math_expm1", math.Inf(-1)))
}
