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

var (
	phase2UnaryNames = []string{
		"log", "log10", "log2", "log1p", "expm1",
		"sinh", "cosh", "tanh", "asinh", "acosh", "atanh",
		"asin", "acos", "atan", "cbrt", "round",
	}
	phase2BinaryNames = []string{"pow", "atan2", "hypot", "copysign"}
	phase2PredNames   = []string{"isInf", "isFinite"}
)

func makeBinaryMathProgram(names ...string) *stmt.Program {
	flt := stmt.PrimitiveType{Kind: stmt.PrimFloat}
	p := &stmt.Program{}
	for _, name := range names {
		p.FuncDecls = append(p.FuncDecls, stmt.FuncDecl{
			Module: "m", Name: "f_" + name,
			Params:     []stmt.Param{{Name: "a", Type: flt}, {Name: "b", Type: flt}},
			ReturnType: flt,
			Return: stmt.Call{
				Func: stmt.GlobalRef{Module: "std/math", Name: name},
				Args: []stmt.Expr{stmt.VarRef{Name: "a"}, stmt.VarRef{Name: "b"}},
			},
		})
	}
	return p
}

func makePredMathProgram(names ...string) *stmt.Program {
	flt, bl := stmt.PrimitiveType{Kind: stmt.PrimFloat}, stmt.PrimitiveType{Kind: stmt.PrimBool}
	p := &stmt.Program{}
	for _, name := range names {
		p.FuncDecls = append(p.FuncDecls, stmt.FuncDecl{
			Module: "m", Name: "f_" + name,
			Params:     []stmt.Param{{Name: "x", Type: flt}},
			ReturnType: bl,
			Return: stmt.Call{
				Func: stmt.GlobalRef{Module: "std/math", Name: name},
				Args: []stmt.Expr{stmt.VarRef{Name: "x"}},
			},
		})
	}
	return p
}

func phase2SweepInputs(name string) []float64 {
	const sweepN = 20000
	gen := func(seed uint64, draw func(r *mathxSplitmix) float64) []float64 {
		r := &mathxSplitmix{s: seed}
		xs := append([]float64(nil), mathxSpecials...)
		for range sweepN {
			xs = append(xs, draw(r))
		}
		return xs
	}
	pick := func(fns ...func(*mathxSplitmix) float64) func(*mathxSplitmix) float64 {
		return func(r *mathxSplitmix) float64 { return fns[r.next()%uint64(len(fns))](r) }
	}
	span := func(lo, hi float64) func(*mathxSplitmix) float64 {
		return func(r *mathxSplitmix) float64 { return r.span(lo, hi) }
	}
	anyF := func(r *mathxSplitmix) float64 { return r.anyFinite() }
	absAnyF := func(r *mathxSplitmix) float64 { return math.Abs(r.anyFinite()) }
	logDraw := pick(absAnyF, span(0, 10), span(0.5, 2))
	hypDraw := pick(span(-1, 1), span(-25, 25), span(-720, 720), span(-1e-8, 1e-8))
	rndDraw := pick(span(-10, 10), span(-1e16, 1e16), span(-1, 1), anyF)
	switch name {
	case "log":
		return gen(2, logDraw)
	case "log10":
		return gen(3, logDraw)
	case "log2":
		return gen(12, logDraw)
	case "cbrt":
		return gen(13, pick(anyF, span(-1000, 1000), span(-1e-300, 1e-300)))
	case "asin":
		return gen(7, span(-1, 1))
	case "acos":
		return gen(8, span(-1, 1))
	case "atan":
		return gen(9, pick(span(-5, 5), anyF))
	case "log1p":
		return gen(101, pick(span(-1, 1), span(-1e-8, 1e-8), span(-2, 100), absAnyF))
	case "expm1":
		return gen(102, pick(span(-710, 710), span(-2, 2), span(-1e-8, 1e-8), span(-50, 50)))
	case "sinh":
		return gen(103, hypDraw)
	case "cosh":
		return gen(104, hypDraw)
	case "tanh":
		return gen(105, hypDraw)
	case "asinh":
		return gen(106, pick(span(-3, 3), span(-1e-8, 1e-8), span(-1e10, 1e10), anyF))
	case "acosh":
		return gen(107, pick(span(1, 3), span(1, 1+1e-6), span(0, 1e10), absAnyF))
	case "atanh":
		return gen(108, pick(span(-1, 1), span(-1e-8, 1e-8), span(-2, 2)))
	case "round":
		return gen(109, rndDraw)
	case "isInf":
		return gen(110, rndDraw)
	case "isFinite":
		return gen(111, rndDraw)
	default:
		panic("unexpected phase2 sweep name: " + name)
	}
}

func phase2SweepPairs(name string) [][2]float64 {
	const sweepN = 20000
	var out [][2]float64
	for _, a := range mathxSpecials {
		for _, b := range []float64{0, 1, -1, 0.5, -0.5, 2, 3, -3, 2.5, math.Inf(1), math.Inf(-1), math.NaN()} {
			out = append(out, [2]float64{a, b}, [2]float64{b, a})
		}
	}
	pair := func(seed uint64, n int, draw func(*mathxSplitmix) [2]float64) [][2]float64 {
		r := &mathxSplitmix{s: seed}
		for range n {
			out = append(out, draw(r))
		}
		return out
	}
	switch name {
	case "atan2":
		return pair(10, sweepN, func(r *mathxSplitmix) [2]float64 {
			if r.next()%2 == 0 {
				return [2]float64{r.span(-10, 10), r.span(-10, 10)}
			}
			return [2]float64{r.anyFinite(), r.anyFinite()}
		})
	case "pow":
		return pair(11, sweepN, func(r *mathxSplitmix) [2]float64 {
			switch r.next() % 4 {
			case 0:
				return [2]float64{r.span(0, 10), r.span(-20, 20)}
			case 1:
				return [2]float64{r.span(-10, 10), float64(int64(r.next()%61) - 30)}
			case 2:
				return [2]float64{r.span(0.9, 1.1), r.span(-2000, 2000)}
			default:
				return [2]float64{math.Abs(r.anyFinite()), r.span(-3, 3)}
			}
		})
	case "hypot":
		return pair(17, sweepN, func(r *mathxSplitmix) [2]float64 {
			switch r.next() % 3 {
			case 0:
				return [2]float64{r.span(-100, 100), r.span(-100, 100)}
			case 1:
				return [2]float64{r.span(-1e200, 1e200), r.span(-1e200, 1e200)}
			default:
				return [2]float64{r.anyFinite(), r.anyFinite()}
			}
		})
	case "copysign":
		return pair(112, 4000, func(r *mathxSplitmix) [2]float64 { return [2]float64{r.anyFinite(), r.anyFinite()} })
	default:
		panic("unexpected phase2 pair sweep name: " + name)
	}
}

func checkFloatBits(t *testing.T, label string, got, want float64, checkNaNSign bool) bool {
	t.Helper()
	if math.IsNaN(want) {
		if !math.IsNaN(got) || (checkNaNSign && math.Signbit(got) != math.Signbit(want)) {
			t.Errorf("%s = %016x, want %016x (NaN)", label, math.Float64bits(got), math.Float64bits(want))
			return false
		}
		return true
	}
	if math.Float64bits(got) != math.Float64bits(want) {
		t.Errorf("%s = %g (%016x), want %g (%016x)", label, got, math.Float64bits(got), want, math.Float64bits(want))
		return false
	}
	return true
}

func TestMathWasmPhase2NoHostImports(t *testing.T) {
	ported := map[string]bool{}
	for _, list := range [][]string{phase2UnaryNames, phase2BinaryNames, phase2PredNames} {
		for _, n := range list {
			ported[n] = true
		}
	}
	for _, h := range hostFuncs {
		if ported[h.name] {
			t.Errorf("%q is still in hostFuncs; Phase 2 must emit it in-module", h.name)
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

func TestMathWasmPhase2LazyEmission(t *testing.T) {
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
	check(makeUnaryMathProgram("log"), "m.f_log",
		[]string{"math:log", "math:frexp"},
		[]string{"math:exp", "math:pow", "math:sin", "math:atan", "math:expm1", "math:log1p"})
	check(makeBinaryMathProgram("atan2"), "m.f_atan2",
		[]string{"math:atan2", "math:atan", "math:satan", "math:xatan"},
		[]string{"math:log", "math:exp", "math:sin", "math:pow"})

	// Mixed Phase-2 (pow + log1p) + Phase-3 unported (erf) executes bit-identically.
	flt, x := stmt.PrimitiveType{Kind: stmt.PrimFloat}, stmt.VarRef{Name: "x"}
	mixed := &stmt.Program{FuncDecls: []stmt.FuncDecl{{
		Module: "m", Name: "mixed2", Params: []stmt.Param{{Name: "x", Type: flt}}, ReturnType: flt,
		Return: stmt.BinOp{
			Op: stmt.OpAdd,
			Left: stmt.Call{
				Func: stmt.GlobalRef{Module: "std/math", Name: "pow"},
				Args: []stmt.Expr{
					stmt.Call{Func: stmt.GlobalRef{Module: "std/math", Name: "log1p"}, Args: []stmt.Expr{x}},
					stmt.LitFloat{Value: 2.5},
				},
			},
			Right: stmt.Call{Func: stmt.GlobalRef{Module: "std/math", Name: "erf"}, Args: []stmt.Expr{x}},
		},
	}}}
	mod, err := Compile(mixed, Options{All: true})
	if err != nil {
		t.Fatalf("Compile mixed2: %v", err)
	}
	defer mod.Close()
	fn := mod.Funcs["m.mixed2"]
	for _, v := range []float64{0.25, 1.5, 4.0, 12.75} {
		got, out, err := fn.Call(context.Background(), []bytecode.Value{bytecode.NewFloat(v)}, 1, 100)
		if err != nil || out != Done {
			t.Fatalf("mixed2(%g) outcome=%v err=%v", v, out, err)
		}
		checkFloatBits(t, "mixed2", got.Float(), mathx.Pow(mathx.Log1p(v), 2.5)+mathx.Erf(v), false)
	}
}

func TestMathWasmPhase2WrongArityRefused(t *testing.T) {
	flt, bl, x := stmt.PrimitiveType{Kind: stmt.PrimFloat}, stmt.PrimitiveType{Kind: stmt.PrimBool}, stmt.VarRef{Name: "x"}
	p := &stmt.Program{FuncDecls: []stmt.FuncDecl{
		{Module: "m", Name: "log2args", Params: []stmt.Param{{Name: "x", Type: flt}}, ReturnType: flt,
			Return: stmt.Call{Func: stmt.GlobalRef{Module: "std/math", Name: "log"}, Args: []stmt.Expr{x, x}}},
		{Module: "m", Name: "pow1arg", Params: []stmt.Param{{Name: "x", Type: flt}}, ReturnType: flt,
			Return: stmt.Call{Func: stmt.GlobalRef{Module: "std/math", Name: "pow"}, Args: []stmt.Expr{x}}},
		{Module: "m", Name: "atan2_3args", Params: []stmt.Param{{Name: "x", Type: flt}}, ReturnType: flt,
			Return: stmt.Call{Func: stmt.GlobalRef{Module: "std/math", Name: "atan2"}, Args: []stmt.Expr{x, x, x}}},
		{Module: "m", Name: "isInf0args", Params: []stmt.Param{{Name: "x", Type: flt}}, ReturnType: bl,
			Return: stmt.Call{Func: stmt.GlobalRef{Module: "std/math", Name: "isInf"}, Args: nil}},
	}}
	why := Explain(p)
	for _, name := range []string{"m.log2args", "m.pow1arg", "m.atan2_3args", "m.isInf0args"} {
		if why[name] == "" {
			t.Errorf("%s was not refused", name)
		}
	}
}

func TestMathWasmPhase2UnaryBitParity(t *testing.T) {
	// Pinned SHA-256 digests copied verbatim from internal/mathx/golden_test.go.
	goldenDigests := map[string]string{
		"log":   "45a0e2430c5d6352e5e18ad8c71b61f1a94817dad9cff5544c4bd4380ab02c39",
		"log10": "d4aa2561766d1bde9f4fe0fcd197fc0d5a70b873c6e17af3dc2db0aa332e1296",
		"log2":  "5d43c590bbb3cab45199066a0860a508643e80d71c60d1479792c2abb96d2953",
		"cbrt":  "6fa617f7520dd1d379d3bd6193a064643c94b8664fa5d9550a60ac852cc5f1e6",
		"asin":  "80610a3648d0ba1cd9e117aa7c3ba1005f1b7f7aa8e1fa5d205f10d5470c5d3e",
		"acos":  "f4980fd75145baccdcf9455557c29b2de4d4e996f4332c63c1b5825be5627c63",
		"atan":  "30bbfff640f43681066efafbb92622bd258624ac2e8967acc82f59ad058f7284",
	}
	refs := map[string]func(float64) float64{
		"log": mathx.Log, "log10": mathx.Log10, "log2": mathx.Log2, "log1p": mathx.Log1p,
		"expm1": mathx.Expm1, "sinh": mathx.Sinh, "cosh": mathx.Cosh, "tanh": mathx.Tanh,
		"asinh": mathx.Asinh, "acosh": mathx.Acosh, "atanh": mathx.Atanh,
		"asin": mathx.Asin, "acos": mathx.Acos, "atan": mathx.Atan, "cbrt": mathx.Cbrt, "round": math.Round,
	}
	extra := []float64{
		math.Nextafter(0.5, 0), 0.5, math.Nextafter(0.5, 1), math.Nextafter(-0.5, 0), -0.5, math.Nextafter(-0.5, -1),
		1.5, -1.5, 2.5, -2.5, 3.5, -3.5, float64(1<<51) + 0.5, -(float64(1<<51) + 0.5),
		float64(1<<52) - 0.5, float64(1 << 52), float64(1<<52) + 1, math.Nextafter(1.0, 0), math.Nextafter(1.0, 2),
		math.Nextafter(-1.0, 0), math.Nextafter(-1.0, -2), math.Nextafter(2.2250738585072014e-308, 0),
		math.Nextafter(2.2250738585072014e-308, 1), math.Ldexp(1, -1074), -math.Ldexp(1, -1074), math.Ldexp(1, -54),
		-math.Ldexp(1, -54), math.Ldexp(1, -29), math.Ldexp(1, -28), math.Ldexp(1, 28), math.Ldexp(1, 53),
		3.0, 7.0, 15.0, math.Float64frombits(0x400fffffffffffff) - 1, 0.346573590279972654709,
		-0.346573590279972654709, 1.03972077083991796413, 13.5, 14.0, 38.8162421113569373274,
		-38.8162421113569373274, 21.0, -21.0, 0.625, -0.625, 44.014845965556527, -44.014845965556527,
	}

	mod, err := Compile(makeUnaryMathProgram(phase2UnaryNames...), Options{All: true})
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	defer mod.Close()
	ctx := context.Background()
	for _, name := range phase2UnaryNames {
		t.Run(name, func(t *testing.T) {
			fn, ref := mod.Funcs["m.f_"+name], refs[name]
			xs := phase2SweepInputs(name)
			outs := make([]float64, len(xs))
			var args [1]bytecode.Value
			for i, x := range xs {
				args[0] = bytecode.NewFloat(x)
				res, out, err := fn.Call(ctx, args[:], 1, 100)
				if err != nil || out != Done {
					t.Fatalf("%s(%g): outcome=%v err=%v", name, x, out, err)
				}
				outs[i] = res.Float()
				if !checkFloatBits(t, name, outs[i], ref(x), false) {
					t.FailNow()
				}
			}
			if want, ok := goldenDigests[name]; ok {
				if got := mathxDigest(outs); got != want {
					t.Errorf("%s sweep SHA-256 = %s, want %s", name, got, want)
				}
			}
			for _, x := range extra {
				args[0] = bytecode.NewFloat(x)
				res, out, err := fn.Call(ctx, args[:], 1, 100)
				if err != nil || out != Done {
					t.Fatalf("%s extra(%g): outcome=%v err=%v", name, x, out, err)
				}
				checkFloatBits(t, name+" extra", res.Float(), ref(x), false)
			}
		})
	}
}

func TestMathWasmPhase2BinaryBitParity(t *testing.T) {
	goldenDigests := map[string]string{
		"atan2": "20640c4fa01b9696541ad876076311c7a7e465bcbf7bde60cffcf371657a8020",
		"pow":   "2842390f09049f9f78159e877fe1954f16c9b5cbb3a81ab683dee0abab55b77d",
		"hypot": "0893ac8cd49476e8f4d7e4d033e3d56be7b217b872c4454d7222b9a72561973d",
	}
	refs := map[string]func(float64, float64) float64{
		"pow": mathx.Pow, "atan2": mathx.Atan2, "hypot": mathx.Hypot, "copysign": math.Copysign,
	}
	negZero, negNaN := math.Copysign(0, -1), math.Copysign(math.NaN(), -1)
	extraPairs := [][2]float64{
		{negZero, -3}, {negZero, -2}, {negZero, 3}, {negZero, 2}, {negZero, -float64(1 << 53)}, {negZero, float64(1 << 53)},
		{math.Inf(-1), -3}, {math.Inf(-1), -2}, {math.Inf(-1), 3}, {math.Inf(-1), 2}, {math.Inf(-1), 0}, {math.Inf(-1), 1},
		{math.Inf(-1), math.Inf(1)}, {math.Inf(-1), math.Inf(-1)}, {-1, math.Inf(1)}, {-1, math.Inf(-1)},
		{-1, float64(1 << 63)}, {-1, -float64(1 << 63)}, {0.5, float64(1 << 63)}, {2.0, float64(1 << 63)},
		{0.5, -float64(1 << 63)}, {2.0, -float64(1 << 63)}, {-2, 0.5}, {-2, -0.5}, {4, 0.5}, {4, -0.5},
		{0, negZero}, {negZero, negZero}, {negZero, 0}, {0, 0}, {math.Inf(1), math.NaN()}, {math.NaN(), math.Inf(-1)},
		{math.NaN(), -1}, {negNaN, 1}, {1, negNaN}, {-1, math.NaN()}, {math.SmallestNonzeroFloat64, 2},
		{math.SmallestNonzeroFloat64, 0.5}, {math.SmallestNonzeroFloat64, -1}, {math.MaxFloat64, 0.5},
	}

	mod, err := Compile(makeBinaryMathProgram(phase2BinaryNames...), Options{All: true})
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	defer mod.Close()
	ctx := context.Background()
	for _, name := range phase2BinaryNames {
		t.Run(name, func(t *testing.T) {
			fn, ref := mod.Funcs["m.f_"+name], refs[name]
			pairs := phase2SweepPairs(name)
			outs := make([]float64, len(pairs))
			var args [2]bytecode.Value
			for i, pair := range pairs {
				args[0], args[1] = bytecode.NewFloat(pair[0]), bytecode.NewFloat(pair[1])
				res, out, err := fn.Call(ctx, args[:], 1, 100)
				if err != nil || out != Done {
					t.Fatalf("%s(%g, %g): outcome=%v err=%v", name, pair[0], pair[1], out, err)
				}
				outs[i] = res.Float()
				if !checkFloatBits(t, name, outs[i], ref(pair[0], pair[1]), name == "copysign") {
					t.FailNow()
				}
			}
			if want, ok := goldenDigests[name]; ok {
				if got := mathxDigest(outs); got != want {
					t.Errorf("%s sweep SHA-256 = %s, want %s", name, got, want)
				}
			}
			for _, pair := range extraPairs {
				args[0], args[1] = bytecode.NewFloat(pair[0]), bytecode.NewFloat(pair[1])
				res, out, err := fn.Call(ctx, args[:], 1, 100)
				if err != nil || out != Done {
					t.Fatalf("%s extra(%g, %g): outcome=%v err=%v", name, pair[0], pair[1], out, err)
				}
				checkFloatBits(t, name+" extra", res.Float(), ref(pair[0], pair[1]), name == "copysign")
			}
		})
	}
}

func TestMathWasmPhase2PredicatesBitParity(t *testing.T) {
	refs := map[string]func(float64) bool{
		"isInf":    func(x float64) bool { return math.IsInf(x, 0) },
		"isFinite": func(x float64) bool { return !math.IsNaN(x) && !math.IsInf(x, 0) },
	}
	extra := []float64{
		0, math.Copysign(0, -1), math.SmallestNonzeroFloat64, -math.SmallestNonzeroFloat64,
		math.MaxFloat64, -math.MaxFloat64, math.Inf(1), math.Inf(-1),
		math.NaN(), math.Copysign(math.NaN(), -1),
		math.Float64frombits(0x7ff0000000000001), math.Float64frombits(0xfff0000000000001),
		math.Float64frombits(0x7fffffffffffffff),
	}
	mod, err := Compile(makePredMathProgram(phase2PredNames...), Options{All: true})
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	defer mod.Close()
	ctx := context.Background()
	for _, name := range phase2PredNames {
		t.Run(name, func(t *testing.T) {
			fn, ref := mod.Funcs["m.f_"+name], refs[name]
			var args [1]bytecode.Value
			for _, x := range append(phase2SweepInputs(name), extra...) {
				args[0] = bytecode.NewFloat(x)
				res, out, err := fn.Call(ctx, args[:], 1, 100)
				if err != nil || out != Done {
					t.Fatalf("%s(%016x): outcome=%v err=%v", name, math.Float64bits(x), out, err)
				}
				if res.Bool != ref(x) {
					t.Fatalf("%s(%016x) = %v, want %v", name, math.Float64bits(x), res.Bool, ref(x))
				}
			}
		})
	}
}
