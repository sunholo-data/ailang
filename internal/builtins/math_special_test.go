package builtins

import (
	"math"
	"testing"

	"github.com/sunholo-data/ailang/internal/eval"
)

func TestSpecialMathBuiltins(t *testing.T) {
	call1Bool := func(name string, x float64) bool {
		t.Helper()
		spec, ok := GetSpec(name)
		if !ok {
			t.Fatalf("%s not registered", name)
		}
		res, err := spec.Impl(nil, []eval.Value{&eval.FloatValue{Value: x}})
		if err != nil {
			t.Fatalf("%s(%v): %v", name, x, err)
		}
		return res.(*eval.BoolValue).Value
	}
	call2Float := func(name string, x, y float64) float64 {
		t.Helper()
		spec, ok := GetSpec(name)
		if !ok {
			t.Fatalf("%s not registered", name)
		}
		res, err := spec.Impl(nil, []eval.Value{&eval.FloatValue{Value: x}, &eval.FloatValue{Value: y}})
		if err != nil {
			t.Fatalf("%s(%v, %v): %v", name, x, y, err)
		}
		return res.(*eval.FloatValue).Value
	}

	// isInf / isFinite
	for _, tc := range []struct {
		x      float64
		inf    bool
		finite bool
	}{
		{0, false, true},
		{math.Copysign(0, -1), false, true},
		{42.5, false, true},
		{math.MaxFloat64, false, true},
		{-math.MaxFloat64, false, true},
		{math.Inf(1), true, false},
		{math.Inf(-1), true, false},
		{math.NaN(), false, false},
	} {
		if got := call1Bool("_math_isInf", tc.x); got != tc.inf {
			t.Errorf("_math_isInf(%v) = %v, want %v", tc.x, got, tc.inf)
		}
		if got := call1Bool("_math_isFinite", tc.x); got != tc.finite {
			t.Errorf("_math_isFinite(%v) = %v, want %v", tc.x, got, tc.finite)
		}
	}

	// copysign
	for _, tc := range []struct{ x, y, want float64 }{
		{3, -1, -3},
		{-3, 1, 3},
		{0, -1, math.Copysign(0, -1)},
		{math.Copysign(0, -1), 1, 0},
		{math.Inf(1), -1, math.Inf(-1)},
	} {
		got := call2Float("_math_copysign", tc.x, tc.y)
		if math.Float64bits(got) != math.Float64bits(tc.want) {
			t.Errorf("_math_copysign(%v, %v) bits = %#x, want %#x", tc.x, tc.y, math.Float64bits(got), math.Float64bits(tc.want))
		}
	}
	if !math.IsNaN(call2Float("_math_copysign", math.NaN(), -1)) {
		t.Error("_math_copysign(NaN, -1) should be NaN")
	}
	if !math.Signbit(call2Float("_math_copysign", math.NaN(), -1)) {
		t.Error("_math_copysign(NaN, -1) should have negative sign bit")
	}
}
