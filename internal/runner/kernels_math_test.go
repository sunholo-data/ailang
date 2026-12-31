package runner

import (
	"fmt"
	"math"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/bytecode"
)

// TestKernelMathInModuleParity verifies VM-vs-WASM parity for the Phase 1
// in-module transcendentals (sin, cos, tan, exp) combined with pow and lgamma
// in one compiled module (M-KERNEL-MATH-IN-MODULE).
func TestKernelMathInModuleParity(t *testing.T) {
	e := kernelProgram(t, "mathwasm", `import std/math (sin, cos, tan, exp, pow, lgamma)
pure func k_sin(x: float) -> float = sin(x)
export pure func go_sin(x: float) -> float = k_sin(x)
pure func k_cos(x: float) -> float = cos(x)
export pure func go_cos(x: float) -> float = k_cos(x)
pure func k_tan(x: float) -> float = tan(x)
export pure func go_tan(x: float) -> float = k_tan(x)
pure func k_exp(x: float) -> float = exp(x)
export pure func go_exp(x: float) -> float = k_exp(x)
pure func k_mix(x: float) -> float = sin(x) + cos(x) + tan(x) + exp(0.0 - x) + pow(2.0, x) + lgamma(x)
export pure func go_mix(x: float) -> float = k_mix(x)
pure func k_loop(i: int, x: float) -> float =
  if i <= 0 then x else k_loop(i - 1, sin(x) * 0.5 + cos(x) * 0.25 + exp(0.0 - x) * 0.1)
export pure func go_loop(i: int, x: float) -> float = k_loop(i, x)
`)
	mustCompile(t, e, "k_sin", "k_cos", "k_tan", "k_exp", "k_mix", "k_loop")
	on := bothEngines(t, e)

	xs := []float64{
		0, math.Copysign(0, -1), 1, -1, 0.5, -0.5,
		math.Pi, -math.Pi, math.Pi / 2, math.Pi / 4,
		1.0 / (1 << 28), -1.0 / (1 << 28),
		-745.1332191019411, -745.14, 709.7827128933839, 710.0,
		1 << 29, math.Ldexp(1.2345678901234567, 55), 1e22,
		math.Inf(1), math.Inf(-1), math.NaN(),
	}
	for _, x := range xs {
		v := bytecode.NewFloat(x)
		sameOnBoth(t, on, "go_sin", v)
		sameOnBoth(t, on, "go_cos", v)
		sameOnBoth(t, on, "go_tan", v)
		sameOnBoth(t, on, "go_exp", v)
	}
	for _, x := range []float64{0.5, 1.25, 2.5, 4.0} {
		sameOnBoth(t, on, "go_mix", bytecode.NewFloat(x))
	}
	sameOnBoth(t, on, "go_loop", bytecode.NewInt(500), bytecode.NewFloat(1.0))
}

// TestKernelMathPhase2Parity verifies end-to-end AILANG -> bytecode VM vs
// compiled WebAssembly kernel parity for all 22 M-KERNEL-MATH-IN-MODULE Phase 2
// functions (log/expm1/pow, hyperbolic, inverse trig, cbrt/hypot/round/copysign,
// isInf/isFinite).
func TestKernelMathPhase2Parity(t *testing.T) {
	unary := []string{
		"log", "log10", "log2", "log1p", "expm1",
		"sinh", "cosh", "tanh", "asinh", "acosh", "atanh",
		"asin", "acos", "atan", "cbrt", "round",
	}
	binary := []string{"pow", "atan2", "hypot", "copysign"}
	preds := []string{"isInf", "isFinite"}

	var src strings.Builder
	var compiled []string
	src.WriteString("import std/math as M\n")
	for _, n := range unary {
		fmt.Fprintf(&src, "pure func k_%s(x: float) -> float = M.%s(x)\nexport pure func go_%s(x: float) -> float = k_%s(x)\n", n, n, n, n)
		compiled = append(compiled, "k_"+n)
	}
	for _, n := range binary {
		fmt.Fprintf(&src, "pure func k_%s(a: float, b: float) -> float = M.%s(a, b)\nexport pure func go_%s(a: float, b: float) -> float = k_%s(a, b)\n", n, n, n, n)
		compiled = append(compiled, "k_"+n)
	}
	for _, n := range preds {
		fmt.Fprintf(&src, "pure func k_%s(x: float) -> bool = M.%s(x)\nexport pure func go_%s(x: float) -> bool = k_%s(x)\n", n, n, n, n)
		compiled = append(compiled, "k_"+n)
	}

	e := kernelProgram(t, "mathp2", src.String())
	mustCompile(t, e, compiled...)
	on := bothEngines(t, e)

	unaryInputs := []float64{
		0, math.Copysign(0, -1), -2.5, -1, -0.5, -1e-12, 1e-12, 0.5, 0.7, 1, 1.5, 2, 10, 25,
		math.SmallestNonzeroFloat64, math.Inf(1), math.Inf(-1), math.NaN(),
	}
	for _, n := range append(append([]string(nil), unary...), preds...) {
		for _, x := range unaryInputs {
			sameOnBoth(t, on, "go_"+n, bytecode.NewFloat(x))
		}
	}
	pairInputs := [][2]float64{
		{0, 0}, {math.Copysign(0, -1), -3}, {2, 10}, {1.7, 3.3}, {-2, 3}, {-2, 0.5},
		{3, 4}, {-1, -2}, {1e200, 1e200}, {math.Inf(1), math.NaN()}, {math.Inf(-1), 2}, {math.NaN(), -1},
	}
	for _, n := range binary {
		for _, p := range pairInputs {
			sameOnBoth(t, on, "go_"+n, bytecode.NewFloat(p[0]), bytecode.NewFloat(p[1]))
		}
	}
}

// TestKernelMathPhase3Parity verifies end-to-end AILANG -> bytecode VM vs
// compiled WebAssembly kernel parity for all three M-KERNEL-MATH-IN-MODULE
// Phase 3 special functions (erf, erfc, lgamma), including tight loops and
// boundary inputs (subnormals, negative integers, negative fractions, large
// arguments, and infinities/NaN).
func TestKernelMathPhase3Parity(t *testing.T) {
	e := kernelProgram(t, "mathp3", `import std/math (erf, erfc, lgamma)
pure func k_erf(x: float) -> float = erf(x)
export pure func go_erf(x: float) -> float = k_erf(x)
pure func k_erfc(x: float) -> float = erfc(x)
export pure func go_erfc(x: float) -> float = k_erfc(x)
pure func k_lgamma(x: float) -> float = lgamma(x)
export pure func go_lgamma(x: float) -> float = k_lgamma(x)
pure func k_loop(i: int, x: float) -> float =
  if i <= 0 then x else k_loop(i - 1, erf(x) * 0.4 + erfc(x) * 0.3 + lgamma(x + 2.0) * 0.1)
export pure func go_loop(i: int, x: float) -> float = k_loop(i, x)
`)
	mustCompile(t, e, "k_erf", "k_erfc", "k_lgamma", "k_loop")
	on := bothEngines(t, e)

	xs := []float64{
		0, math.Copysign(0, -1), math.SmallestNonzeroFloat64, -math.SmallestNonzeroFloat64,
		-28.5, -6.5, -3.0, -2.375, -1.625, -1.0, -0.84375, -0.5, -0.25, -1e-12,
		1e-12, 0.25, 0.5, 0.84375, 0.9, 1.0, 1.25, 1.5, 2.0, 2.5, 3.5, 5.5, 6.0, 7.5, 8.0, 28.0, 100.0,
		-(float64(1<<52) - 0.5), -float64(1 << 52), float64(1 << 58),
		math.Inf(1), math.Inf(-1), math.NaN(),
	}
	for _, x := range xs {
		v := bytecode.NewFloat(x)
		sameOnBoth(t, on, "go_erf", v)
		sameOnBoth(t, on, "go_erfc", v)
		sameOnBoth(t, on, "go_lgamma", v)
	}
	sameOnBoth(t, on, "go_loop", bytecode.NewInt(500), bytecode.NewFloat(0.75))
}
