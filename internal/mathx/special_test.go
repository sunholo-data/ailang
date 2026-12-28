package mathx

import (
	"math"
	"testing"
)

func TestSpecialMatchesStdMath(t *testing.T) {
	lgammaFn := func(x float64) float64 {
		v, _ := math.Lgamma(x)
		return v
	}
	fns := []struct {
		name string
		mx   func(float64) float64
		std  func(float64) float64
		xs   []float64
	}{
		{
			"log2", Log2, math.Log2,
			[]float64{math.NaN(), math.Inf(1), math.Inf(-1), -2, math.Copysign(0, -1), 0, math.SmallestNonzeroFloat64, 1e-300, 0.25, 0.5, 1, 1.5, 2, 3, 8, 10, 1024, 1e300},
		},
		{
			"cbrt", Cbrt, math.Cbrt,
			[]float64{math.NaN(), math.Inf(1), math.Inf(-1), math.Copysign(0, -1), 0, math.SmallestNonzeroFloat64, -math.SmallestNonzeroFloat64, 1e-308, -1e-308, 1e-300, -1e-300, 0.125, -0.125, 1, -1, 8, -8, 27, -27, 2, -2, 1e300, -1e300, math.MaxFloat64, -math.MaxFloat64},
		},
		{
			"erf", Erf, math.Erf,
			[]float64{math.NaN(), math.Inf(1), math.Inf(-1), math.Copysign(0, -1), 0, 1e-310, -1e-310, 1e-20, -1e-20, 1e-9, -1e-9, 0.1, -0.1, 0.5, -0.5, 0.84375, -0.84375, 1.0, -1.0, 1.25, -1.25, 2.0, -2.0, 2.86, -2.86, 5.9, -5.9, 6.0, -6.0, 30, -30},
		},
		{
			"erfc", Erfc, math.Erfc,
			[]float64{math.NaN(), math.Inf(1), math.Inf(-1), math.Copysign(0, -1), 0, 1e-20, -1e-20, 0.1, -0.1, 0.25, -0.25, 0.5, -0.5, 0.84375, -0.84375, 1.0, -1.0, 1.25, -1.25, 2.0, -2.0, 2.86, -2.86, 6.0, -6.0, 6.1, -6.1, 20, -20, 27.9, -27.9, 28, -28, 30, -30},
		},
		{
			"lgamma", Lgamma, lgammaFn,
			[]float64{math.NaN(), math.Inf(1), math.Inf(-1), math.Copysign(0, -1), 0, -1, -2, -10, -1e16, 1e-25, -1e-25, 0.1, -0.1, 0.2, -0.2, 0.5, -0.5, 0.8, -0.8, 1.0, 1.1, 1.461632144968362245, 1.8, 2.0, 2.5, 3.5, 4.5, 5.5, 6.5, 7.5, -1.5, -2.5, -3.5, 8.0, 10.0, 100.0, 1e10, 1e20, 1e100},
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
	t.Run("hypot", func(t *testing.T) {
		pairs := [][2]float64{
			{0, 0}, {math.Copysign(0, -1), 0}, {3, 4}, {-3, 4}, {3, -4}, {4, 3},
			{1e200, 1e200}, {1e-200, 1e-200}, {math.MaxFloat64, math.MaxFloat64},
			{math.Inf(1), 1}, {1, math.Inf(-1)}, {math.Inf(-1), math.NaN()}, {math.NaN(), 1},
		}
		for _, p := range pairs {
			got, want := Hypot(p[0], p[1]), math.Hypot(p[0], p[1])
			switch {
			case math.IsNaN(want):
				if !math.IsNaN(got) {
					t.Errorf("hypot(%g, %g) = %g, want NaN", p[0], p[1], got)
				}
			case math.IsInf(want, 0):
				if math.IsInf(want, 1) != math.IsInf(got, 1) || math.IsInf(want, -1) != math.IsInf(got, -1) {
					t.Errorf("hypot(%g, %g) = %g, want %g", p[0], p[1], got, want)
				}
			case want == 0:
				if math.Float64bits(got) != math.Float64bits(want) {
					t.Errorf("hypot(%g, %g) bits = %#x, want %#x", p[0], p[1], math.Float64bits(got), math.Float64bits(want))
				}
			default:
				rel := math.Abs(got-want) / math.Abs(want)
				if rel > 1e-14 {
					t.Errorf("hypot(%g, %g) = %.17g, want %.17g (rel err %g)", p[0], p[1], got, want, rel)
				}
			}
		}
	})
}
