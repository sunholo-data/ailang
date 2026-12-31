package kernel

import (
	"bytes"
	"context"
	"math"
	"testing"

	"github.com/sunholo-data/ailang/internal/bytecode"
	"github.com/sunholo-data/ailang/internal/gen/stmt"
	"github.com/sunholo-data/ailang/internal/mathx"
)

var phase3UnaryNames = []string{"erf", "erfc", "lgamma"}

func phase3SweepInputs(name string) []float64 {
	const sweepN = 20000
	gen := func(seed uint64, draw func(r *mathxSplitmix) float64) []float64 {
		r := &mathxSplitmix{s: seed}
		xs := append([]float64(nil), mathxSpecials...)
		for range sweepN {
			xs = append(xs, draw(r))
		}
		return xs
	}
	switch name {
	case "erf":
		return gen(14, func(r *mathxSplitmix) float64 {
			switch r.next() % 3 {
			case 0:
				return r.span(-1.5, 1.5)
			case 1:
				return r.span(-8, 8)
			default:
				return r.span(-1e-6, 1e-6)
			}
		})
	case "erfc":
		return gen(15, func(r *mathxSplitmix) float64 {
			switch r.next() % 3 {
			case 0:
				return r.span(-1.5, 1.5)
			case 1:
				return r.span(-8, 30)
			default:
				return r.span(-1e-6, 1e-6)
			}
		})
	case "lgamma":
		return gen(16, func(r *mathxSplitmix) float64 {
			switch r.next() % 4 {
			case 0:
				return r.span(0, 10)
			case 1:
				return r.span(-10, 0)
			case 2:
				return r.span(8, 1e6)
			default:
				return r.anyFinite()
			}
		})
	default:
		panic("unexpected phase3 sweep name: " + name)
	}
}

func TestMathWasmPhase3NoHostImports(t *testing.T) {
	ported := map[string]bool{"erf": true, "erfc": true, "lgamma": true}
	for _, h := range hostFuncs {
		if ported[h.name] {
			t.Errorf("%q is still in hostFuncs; Phase 3 must emit it in-module", h.name)
		}
	}
	raw := encode(nil, nil, 1)
	for name := range ported {
		needle := append([]byte{byte(len("host"))}, "host"...)
		needle = append(needle, byte(len(name)))
		needle = append(needle, name...)
		if bytes.Contains(raw, needle) {
			t.Errorf("encoded wasm module still imports host.%s", name)
		}
	}
}

func TestMathWasmPhase3LazyEmission(t *testing.T) {
	check := func(prog *stmt.Program, entry string, want, forbid []string) {
		a := analyse(prog, Options{All: true})
		hs := a.write(a.choose([]string{entry}), false)
		for _, k := range want {
			if _, ok := hs.index[k]; !ok {
				t.Errorf("%s missing %s (keys: %v)", entry, k, hs.index)
			}
		}
		for _, k := range forbid {
			if _, ok := hs.index[k]; ok {
				t.Errorf("%s unexpectedly emitted %s", entry, k)
			}
		}
	}
	check(makeUnaryMathProgram("erf"), "m.f_erf",
		[]string{"math:erf", "math:erfP0Q0", "math:erfP1Q1", "math:erfcRS", "math:exp"},
		[]string{"math:erfc", "math:lgamma", "math:sinPi", "math:log", "math:sin", "math:cos"})
	check(makeUnaryMathProgram("erfc"), "m.f_erfc",
		[]string{"math:erfc", "math:erfP0Q0", "math:erfP1Q1", "math:erfcRS", "math:exp"},
		[]string{"math:erf", "math:lgamma", "math:sinPi", "math:log", "math:sin", "math:cos"})
	check(makeUnaryMathProgram("lgamma"), "m.f_lgamma",
		[]string{"math:lgamma", "math:sinPi", "math:log", "math:sin", "math:cos"},
		[]string{"math:erf", "math:erfc", "math:exp"})
}

func TestMathWasmPhase3WrongArityRefused(t *testing.T) {
	flt, x := stmt.PrimitiveType{Kind: stmt.PrimFloat}, stmt.VarRef{Name: "x"}
	p := &stmt.Program{FuncDecls: []stmt.FuncDecl{
		{Module: "m", Name: "erf0", Params: []stmt.Param{{Name: "x", Type: flt}}, ReturnType: flt,
			Return: stmt.Call{Func: stmt.GlobalRef{Module: "std/math", Name: "erf"}, Args: nil}},
		{Module: "m", Name: "erfc2", Params: []stmt.Param{{Name: "x", Type: flt}}, ReturnType: flt,
			Return: stmt.Call{Func: stmt.GlobalRef{Module: "std/math", Name: "erfc"}, Args: []stmt.Expr{x, x}}},
		{Module: "m", Name: "lgamma2", Params: []stmt.Param{{Name: "x", Type: flt}}, ReturnType: flt,
			Return: stmt.Call{Func: stmt.GlobalRef{Module: "std/math", Name: "lgamma"}, Args: []stmt.Expr{x, x}}},
	}}
	why := Explain(p)
	for _, name := range []string{"m.erf0", "m.erfc2", "m.lgamma2"} {
		if why[name] == "" {
			t.Errorf("%s was not refused", name)
		}
	}
}

func TestMathWasmPhase3BitParity(t *testing.T) {
	// Pinned SHA-256 digests copied verbatim from internal/mathx/golden_test.go.
	goldenDigests := map[string]string{
		"erf":    "48b6a10cf4e380534e1544056d7d8e17711d98f3c218936ca6f44f1611deb4fc",
		"erfc":   "a5873efcb65057a9732f29fa209788d0966943a9bf73cb40ad2bc55df4ae65e8",
		"lgamma": "ebe83011e4f1999a4efe1542d99232c107f5c2d316bc9b9c6f9b745d2a0be524",
	}
	refs := map[string]func(float64) float64{
		"erf":    mathx.Erf,
		"erfc":   mathx.Erfc,
		"lgamma": mathx.Lgamma,
	}

	// Extra adversarial inputs straddling every branch threshold in Erf, Erfc,
	// Lgamma, and sinPi (subnormals, Tiny/VeryTiny, 0.25, 0.84375, 1.25, 1/0.35,
	// 6, 28, negative integers, negative fractions in all 8 sinPi octants,
	// 2^52, 2^53, 2^58, and Lgamma's x<2 sub-interval boundaries).
	const (
		veryTiny = 2.848094538889218e-306
		ymin     = 1.461632144968362245
	)
	extra := []float64{
		0, math.Copysign(0, -1), math.SmallestNonzeroFloat64, -math.SmallestNonzeroFloat64,
		math.Nextafter(veryTiny, 0), veryTiny, math.Nextafter(veryTiny, 1),
		-math.Nextafter(veryTiny, 0), -veryTiny, -math.Nextafter(veryTiny, 1),
		math.Ldexp(1, -70), math.Nextafter(math.Ldexp(1, -70), 0), math.Nextafter(math.Ldexp(1, -70), 1),
		-math.Ldexp(1, -70), -math.Nextafter(math.Ldexp(1, -70), 0), -math.Nextafter(math.Ldexp(1, -70), 1),
		math.Ldexp(1, -56), math.Nextafter(math.Ldexp(1, -56), 0), math.Nextafter(math.Ldexp(1, -56), 1),
		-math.Ldexp(1, -56), math.Ldexp(1, -28), math.Nextafter(math.Ldexp(1, -28), 0),
		0.25, math.Nextafter(0.25, 0), math.Nextafter(0.25, 1), -0.25, -math.Nextafter(0.25, 0), -math.Nextafter(0.25, 1),
		0.84375, math.Nextafter(0.84375, 0), math.Nextafter(0.84375, 1),
		-0.84375, -math.Nextafter(0.84375, 0), -math.Nextafter(0.84375, 1),
		1.25, math.Nextafter(1.25, 0), math.Nextafter(1.25, 2),
		-1.25, -math.Nextafter(1.25, 0), -math.Nextafter(1.25, 2),
		1 / 0.35, math.Nextafter(1/0.35, 0), math.Nextafter(1/0.35, 4),
		-1 / 0.35, -math.Nextafter(1/0.35, 0), -math.Nextafter(1/0.35, 4),
		6.0, math.Nextafter(6.0, 0), math.Nextafter(6.0, 7.0),
		-6.0, -math.Nextafter(6.0, 0), -math.Nextafter(6.0, 7.0),
		28.0, math.Nextafter(28.0, 0), math.Nextafter(28.0, 29.0),
		-28.0, -math.Nextafter(28.0, 0), -math.Nextafter(28.0, 29.0),
		// Lgamma [0, 2) sub-intervals and [2, 8) integer cascade
		0.2, ymin - 1 - 0.27, math.Nextafter(ymin-1-0.27, 0), 0.5,
		ymin - 1 + 0.27, math.Nextafter(ymin-1+0.27, 0), 0.9, math.Nextafter(0.9, 1),
		1.0, 1.1, ymin - 0.27, math.Nextafter(ymin-0.27, 0), ymin,
		ymin + 0.27, math.Nextafter(ymin+0.27, 0), 1.9, 2.0,
		2.5, 3.0, 3.5, 4.0, 4.5, 5.0, 5.5, 6.5, 7.0, 7.5, 7.999999999999, 8.0,
		// Negative inputs covering all 8 sinPi octants + negative integers + large negatives
		-0.1, -0.24, -0.375, -0.5, -0.625, -0.875, -1.0, -1.125, -1.375, -1.5, -1.625, -1.875,
		-2.0, -2.125, -2.375, -2.625, -2.875, -3.0, -10.0, -10.25, -10.5, -10.75,
		-(float64(1<<50) + 0.125), -(float64(1<<50) + 0.375), -(float64(1<<50) + 0.625), -(float64(1<<50) + 0.875),
		-(float64(1<<51) + 0.25), -(float64(1<<51) + 0.5), -(float64(1<<51) + 0.75),
		-(float64(1<<52) - 0.5), -(float64(1<<52) - 1), -float64(1 << 52),
		-float64(1 << 53), -(float64(1<<53) + 2),
		float64(1<<58) - 64, float64(1 << 58), float64(1<<58) + 64,
		math.Inf(1), math.Inf(-1), math.NaN(), math.Copysign(math.NaN(), -1),
	}

	mod, err := Compile(makeUnaryMathProgram(phase3UnaryNames...), Options{All: true})
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	defer mod.Close()
	ctx := context.Background()
	for _, name := range phase3UnaryNames {
		t.Run(name, func(t *testing.T) {
			fn, ref := mod.Funcs["m.f_"+name], refs[name]
			if fn == nil {
				t.Fatalf("m.f_%s not compiled: %v", name, mod.Refused)
			}
			xs := phase3SweepInputs(name)
			outs := make([]float64, len(xs))
			var args [1]bytecode.Value
			for i, x := range xs {
				args[0] = bytecode.NewFloat(x)
				res, out, err := fn.Call(ctx, args[:], 1, 100)
				if err != nil || out != Done {
					t.Fatalf("%s(%g / %016x): outcome=%v err=%v", name, x, math.Float64bits(x), out, err)
				}
				outs[i] = res.Float()
				if !checkFloatBits(t, name, outs[i], ref(x), false) {
					t.FailNow()
				}
			}
			if got := mathxDigest(outs); got != goldenDigests[name] {
				t.Errorf("%s sweep SHA-256 = %s, want %s", name, got, goldenDigests[name])
			}
			for _, x := range extra {
				args[0] = bytecode.NewFloat(x)
				res, out, err := fn.Call(ctx, args[:], 1, 100)
				if err != nil || out != Done {
					t.Fatalf("%s extra(%g / %016x): outcome=%v err=%v", name, x, math.Float64bits(x), out, err)
				}
				checkFloatBits(t, name+" extra", res.Float(), ref(x), false)
			}
		})
	}
}
