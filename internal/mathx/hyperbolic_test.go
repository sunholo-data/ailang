package mathx

import (
	"math"
	"testing"
)

func TestHyperbolicAndExpLogMatchesStdMath(t *testing.T) {
	fns := []struct {
		name string
		mx   func(float64) float64
		std  func(float64) float64
		xs   []float64
	}{
		{
			"expm1", Expm1, math.Expm1,
			[]float64{math.NaN(), math.Inf(1), math.Inf(-1), math.Copysign(0, -1), 0, 1e-20, -1e-20, 1e-12, -1e-12, 0.1, -0.1, 0.34, -0.34, 0.5, -0.5, 1, -1, 2, -2, 10, -10, 40, -40, 700, 710, -750},
		},
		{
			"log1p", Log1p, math.Log1p,
			[]float64{math.NaN(), math.Inf(1), math.Inf(-1), -2, -1, -0.999, -0.5, -0.3, -1e-10, -1e-20, math.Copysign(0, -1), 0, 1e-20, 1e-12, 1e-6, 0.2, 0.41, 0.5, 1, 2, 10, 1e16, 1e100},
		},
		{
			"sinh", Sinh, math.Sinh,
			[]float64{math.NaN(), math.Inf(1), math.Inf(-1), math.Copysign(0, -1), 0, 1e-12, -1e-12, 0.25, -0.25, 0.5, -0.5, 1, -1, 10, -10, 22, -22, 710},
		},
		{
			"cosh", Cosh, math.Cosh,
			[]float64{math.NaN(), math.Inf(1), math.Inf(-1), math.Copysign(0, -1), 0, 1e-12, -1e-12, 0.5, -0.5, 1, -1, 10, -10, 22, -22, 710},
		},
		{
			"tanh", Tanh, math.Tanh,
			[]float64{math.NaN(), math.Inf(1), math.Inf(-1), math.Copysign(0, -1), 0, 1e-12, -1e-12, 0.3, -0.3, 0.625, -0.625, 1, -1, 10, -10, 50, -50},
		},
		{
			"asinh", Asinh, math.Asinh,
			[]float64{math.NaN(), math.Inf(1), math.Inf(-1), math.Copysign(0, -1), 0, 1e-12, -1e-12, 0.5, -0.5, 2, -2, 10, -10, 1e9, -1e9},
		},
		{
			"acosh", Acosh, math.Acosh,
			[]float64{math.NaN(), math.Inf(1), math.Inf(-1), 0, 0.99, 1, 1 + 1e-12, 1.5, 2, 10, 1e9},
		},
		{
			"atanh", Atanh, math.Atanh,
			[]float64{math.NaN(), math.Inf(1), math.Inf(-1), -2, -1, -0.99, -0.5, -0.25, -1e-12, math.Copysign(0, -1), 0, 1e-12, 0.25, 0.5, 0.99, 1, 2},
		},
	}
	for _, tc := range fns {
		t.Run(tc.name, func(t *testing.T) {
			for _, x := range tc.xs {
				got, want := tc.mx(x), tc.std(x)
				switch {
				case math.IsNaN(want):
					if !math.IsNaN(got) {
						t.Errorf("%s(%g) = %g, want NaN", tc.name, x, got)
					}
				case math.IsInf(want, 0):
					if math.IsInf(want, 1) != math.IsInf(got, 1) || math.IsInf(want, -1) != math.IsInf(got, -1) {
						t.Errorf("%s(%g) = %g, want %g", tc.name, x, got, want)
					}
				case want == 0:
					if math.Float64bits(got) != math.Float64bits(want) {
						t.Errorf("%s(%g) bits = %#x, want %#x", tc.name, x, math.Float64bits(got), math.Float64bits(want))
					}
				default:
					rel := math.Abs(got-want) / math.Abs(want)
					if rel > 1e-14 {
						t.Errorf("%s(%g) = %.17g, want %.17g (rel err %g)", tc.name, x, got, want, rel)
					}
				}
			}
		})
	}
}
