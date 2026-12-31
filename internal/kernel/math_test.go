package kernel

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"math"
	"testing"

	"github.com/sunholo-data/ailang/internal/bytecode"
	"github.com/sunholo-data/ailang/internal/gen/stmt"
	"github.com/sunholo-data/ailang/internal/mathx"
)

// mathxSplitmix mirrors internal/mathx/corpus_test.go so the kernel parity gate
// sweeps the exact same deterministic corpus and checks the exact same SHA-256
// golden digests pinned in internal/mathx/golden_test.go.
type mathxSplitmix struct{ s uint64 }

func (r *mathxSplitmix) next() uint64 {
	r.s += 0x9e3779b97f4a7c15
	z := r.s
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mathxSplitmix) unit() float64 { return float64(float64(r.next()>>11) / (1 << 53)) }

func (r *mathxSplitmix) span(lo, hi float64) float64 { return lo + float64(r.unit()*(hi-lo)) }

func (r *mathxSplitmix) anyFinite() float64 {
	for {
		f := math.Float64frombits(r.next())
		if !math.IsNaN(f) && !math.IsInf(f, 0) {
			return f
		}
	}
}

var mathxSpecials = []float64{
	0, math.Copysign(0, -1), 1, -1, 0.5, -0.5, 2, -2, 0.7, -0.7, 0.66, 0.6600000000000001,
	math.Pi, -math.Pi, math.Pi / 2, -math.Pi / 2, math.Pi / 4, 3 * math.Pi / 4,
	math.E, math.Ln2, 1e-300, -1e-300, 1e300, -1e300,
	math.SmallestNonzeroFloat64, -math.SmallestNonzeroFloat64, 2.2250738585072014e-308,
	math.MaxFloat64, -math.MaxFloat64, 1.0 / (1 << 28), -1.0 / (1 << 28),
	709.782712893384, 709.78, 7.09782712893383973096e+02, -745.1332191019411, -745.13,
	-7.45133219101941108420e+02, 1 << 29, (1 << 29) - 1, 1<<29 + 1, 1e22, 1 << 60,
	2.41421356237309504880, 1 - 1e-16, 1 + 2.220446049250313e-16,
	0.2064590551107192, 1.229317398921793, 1.2293173989217931,
	math.Inf(1), math.Inf(-1), math.NaN(),
}

// mathxSweepInputs reproduces internal/mathx/corpus_test.go's sweepInputs for
// the Phase 1 functions.
func mathxSweepInputs(name string) []float64 {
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
	case "exp":
		return gen(1, func(r *mathxSplitmix) float64 {
			switch r.next() % 3 {
			case 0:
				return r.span(-746, 710)
			case 1:
				return r.span(-2, 2)
			default:
				return r.span(-1e-6, 1e-6)
			}
		})
	case "sin", "cos", "tan":
		seed := map[string]uint64{"sin": 4, "cos": 5, "tan": 6}[name]
		return gen(seed, func(r *mathxSplitmix) float64 {
			switch r.next() % 4 {
			case 0:
				return r.span(-7, 7)
			case 1:
				return r.span(-1e4, 1e4)
			case 2:
				return r.span(5e8, 6e8)
			default:
				return r.anyFinite()
			}
		})
	default:
		panic("unexpected mathx sweep name: " + name)
	}
}

func mathxDigest(vals []float64) string {
	h := sha256.New()
	var b [8]byte
	for _, v := range vals {
		bits := math.Float64bits(v)
		if math.IsNaN(v) {
			bits = 0x7ff8000000000001
		}
		binary.LittleEndian.PutUint64(b[:], bits)
		h.Write(b[:])
	}
	return hex.EncodeToString(h.Sum(nil))
}

func makeUnaryMathProgram(names ...string) *stmt.Program {
	flt := stmt.PrimitiveType{Kind: stmt.PrimFloat}
	p := &stmt.Program{}
	for _, name := range names {
		p.FuncDecls = append(p.FuncDecls, stmt.FuncDecl{
			Module:     "m",
			Name:       "f_" + name,
			Params:     []stmt.Param{{Name: "x", Type: flt}},
			ReturnType: flt,
			Return: stmt.Call{
				Func: stmt.GlobalRef{Module: "std/math", Name: name},
				Args: []stmt.Expr{stmt.VarRef{Name: "x"}},
			},
		})
	}
	return p
}

// TestMathWasmNoHostImports verifies that ported Phase 1 math functions
// (exp, sin, cos, tan) are no longer imported from the host module.
func TestMathWasmNoHostImports(t *testing.T) {
	ported := map[string]bool{"exp": true, "sin": true, "cos": true, "tan": true}
	for _, h := range hostFuncs {
		if ported[h.name] {
			t.Errorf("%q is still in hostFuncs; Phase 1 must emit it in-module", h.name)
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

// TestMathWasmLazyEmission verifies that math-free modules emit zero math
// helpers, exp-only modules do not emit trig helpers, and mixed ported +
// unported modules compile and execute both paths cleanly.
func TestMathWasmLazyEmission(t *testing.T) {
	flt := stmt.PrimitiveType{Kind: stmt.PrimFloat}
	x := stmt.VarRef{Name: "x"}

	// 1. Math-free module: zero helpers emitted.
	plainProg := &stmt.Program{FuncDecls: []stmt.FuncDecl{{
		Module:     "m",
		Name:       "plain",
		Params:     []stmt.Param{{Name: "x", Type: flt}},
		ReturnType: flt,
		Return: stmt.BinOp{
			Op:    stmt.OpAdd,
			Left:  stmt.BinOp{Op: stmt.OpMul, Left: x, Right: stmt.LitFloat{Value: 0.5}},
			Right: stmt.LitFloat{Value: 0.3},
		},
	}}}
	a := analyse(plainProg, Options{All: true})
	fs := a.choose([]string{"m.plain"})
	hs := a.write(fs, false)
	if len(hs.list) != 0 {
		t.Fatalf("math-free module emitted %d helpers, want 0", len(hs.list))
	}

	// 2. Exp-only module: emits exp helper, no trig helpers.
	expProg := makeUnaryMathProgram("exp")
	ae := analyse(expProg, Options{All: true})
	fse := ae.choose([]string{"m.f_exp"})
	hse := ae.write(fse, false)
	if _, ok := hse.index["math:exp"]; !ok {
		t.Fatalf("exp-only module did not emit math:exp helper (keys: %v)", hse.index)
	}
	for _, forbidden := range []string{"math:sin", "math:cos", "math:tan", "math:trigReduce"} {
		if _, ok := hse.index[forbidden]; ok {
			t.Errorf("exp-only module unexpectedly emitted %s", forbidden)
		}
	}

	// 3. Combined Phase-1 (sin) + Phase-3 (lgamma) module executes both in-module paths bit-identically.
	mixedProg := &stmt.Program{FuncDecls: []stmt.FuncDecl{{
		Module:     "m",
		Name:       "mixed",
		Params:     []stmt.Param{{Name: "x", Type: flt}},
		ReturnType: flt,
		Return: stmt.BinOp{
			Op: stmt.OpAdd,
			Left: stmt.Call{
				Func: stmt.GlobalRef{Module: "std/math", Name: "sin"},
				Args: []stmt.Expr{x},
			},
			Right: stmt.Call{
				Func: stmt.GlobalRef{Module: "std/math", Name: "lgamma"},
				Args: []stmt.Expr{x},
			},
		},
	}}}
	mod, err := Compile(mixedProg, Options{All: true})
	if err != nil {
		t.Fatalf("Compile mixed: %v", err)
	}
	defer mod.Close()
	fn := mod.Funcs["m.mixed"]
	if fn == nil {
		t.Fatalf("m.mixed not compiled: %v", mod.Refused)
	}
	for _, v := range []float64{0.5, 1.5, 3.25, 10.0} {
		got, out, err := fn.Call(context.Background(), []bytecode.Value{bytecode.NewFloat(v)}, 1, 100)
		if err != nil || out != Done {
			t.Fatalf("mixed(%g) outcome = %v, err = %v, want Done", v, out, err)
		}
		want := mathx.Sin(v) + mathx.Lgamma(v)
		if math.Float64bits(got.Float()) != math.Float64bits(want) {
			t.Errorf("mixed(%g) = %016x, want %016x", v, math.Float64bits(got.Float()), math.Float64bits(want))
		}
	}
}

// TestMathWasmWrongArityRefused pins that wrong-arity calls to ported math
// functions are still refused cleanly.
func TestMathWasmWrongArityRefused(t *testing.T) {
	flt := stmt.PrimitiveType{Kind: stmt.PrimFloat}
	x := stmt.VarRef{Name: "x"}
	p := &stmt.Program{FuncDecls: []stmt.FuncDecl{
		{
			Module: "m", Name: "bad0", Params: []stmt.Param{{Name: "x", Type: flt}}, ReturnType: flt,
			Return: stmt.Call{Func: stmt.GlobalRef{Module: "std/math", Name: "sin"}, Args: nil},
		},
		{
			Module: "m", Name: "bad2", Params: []stmt.Param{{Name: "x", Type: flt}}, ReturnType: flt,
			Return: stmt.Call{Func: stmt.GlobalRef{Module: "std/math", Name: "exp"}, Args: []stmt.Expr{x, x}},
		},
	}}
	why := Explain(p)
	for _, name := range []string{"m.bad0", "m.bad2"} {
		if why[name] == "" {
			t.Errorf("%s was not refused", name)
		}
	}
}

// TestMathWasmBitParity is the hard gate for M-KERNEL-MATH-IN-MODULE Phase 1:
// every ported function executed in wazero must match internal/mathx bit for
// bit over the full mathx sweep corpus (specials + 20,000 seeded inputs) plus
// adversarial boundary values, and reproduce the exact SHA-256 golden digests
// from internal/mathx/golden_test.go.
func TestMathWasmBitParity(t *testing.T) {
	// Pinned SHA-256 digests copied verbatim from internal/mathx/golden_test.go.
	goldenDigests := map[string]string{
		"exp": "fe89300bd21c9818291e5beef7ac50586cff2eae4a30d6f18a30aaa167a79867",
		"sin": "ce65dd5b965f8fa155822e6e6005a2e8e9a78c16f00fe17a4ee04c41d4c88984",
		"cos": "46688f1534a6f7230ab74805e8f9b6eb98232ad77123e168ca22566074c0b2e0",
		"tan": "ff49b06bf803d5b51a2ef231aea3e62eba0829d27b2ee9ff189226e781fd50a9",
	}
	refs := map[string]func(float64) float64{
		"exp": mathx.Exp,
		"sin": mathx.Sin,
		"cos": mathx.Cos,
		"tan": mathx.Tan,
	}

	// Extra adversarial inputs targeting Wasm shift-by-64, Payne-Hanek boundaries,
	// ldexp subnormal transitions, and tan small-z / sign-bit corners.
	extra := []float64{
		math.Ldexp(1.2345678901234567, 55),   // Payne-Hanek bitshift == 0 (exp=3, exp+61=64)
		math.Ldexp(1.5, 119),                 // bitshift == 0 (exp=67, exp+61=128)
		math.Ldexp(1.9999999999999998, 183),  // bitshift == 0 (exp=131, exp+61=192)
		-math.Ldexp(1.2345678901234567, 247), // negative bitshift == 0
		math.Ldexp(1.0, 1023),                // largest power of 2
		math.Ldexp(1.0, 54),                  // bitshift == 63
		math.Ldexp(1.0, 56),                  // bitshift == 1
		math.Nextafter(1<<29, 0),
		1 << 29,
		math.Nextafter(1<<29, 1<<30),
		-708.3964185322641,
		-709.0,
		-744.4400719213812,
		math.Nextafter(-7.45133219101941108420e+02, 0),
		math.Nextafter(-7.45133219101941108420e+02, -1000),
		math.Nextafter(7.09782712893383973096e+02, 0),
		math.Nextafter(7.09782712893383973096e+02, 1000),
		math.Nextafter(1.0/(1<<28), 0),
		math.Nextafter(1.0/(1<<28), 1),
		-math.Nextafter(1.0/(1<<28), 0),
		-math.Nextafter(1.0/(1<<28), 1),
		1e-8, -1e-8, 1e-7, -1e-7, // straddles tan's zz > 1e-14 threshold
	}

	names := []string{"exp", "sin", "cos", "tan"}
	mod, err := Compile(makeUnaryMathProgram(names...), Options{All: true})
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	defer mod.Close()

	ctx := context.Background()
	for _, name := range names {
		t.Run(name, func(t *testing.T) {
			fn := mod.Funcs["m.f_"+name]
			if fn == nil {
				t.Fatalf("m.f_%s not compiled: %v", name, mod.Refused)
			}
			ref := refs[name]
			xs := mathxSweepInputs(name)
			outs := make([]float64, len(xs))
			var args [1]bytecode.Value
			mismatches := 0
			for i, x := range xs {
				args[0] = bytecode.NewFloat(x)
				res, out, err := fn.Call(ctx, args[:], 1, 100)
				if err != nil || out != Done {
					t.Fatalf("%s(%g / %016x): outcome = %v, err = %v, want Done", name, x, math.Float64bits(x), out, err)
				}
				got := res.Float()
				outs[i] = got
				want := ref(x)
				if math.IsNaN(want) {
					if !math.IsNaN(got) {
						t.Errorf("%s(%g / %016x) = %016x, want NaN", name, x, math.Float64bits(x), math.Float64bits(got))
						mismatches++
					}
				} else if math.Float64bits(got) != math.Float64bits(want) {
					t.Errorf("%s(%g / %016x) = %g (%016x), want %g (%016x)",
						name, x, math.Float64bits(x), got, math.Float64bits(got), want, math.Float64bits(want))
					mismatches++
					if mismatches >= 10 {
						t.Fatalf("too many mismatches for %s; stopping", name)
					}
				}
			}
			if gotDigest := mathxDigest(outs); gotDigest != goldenDigests[name] {
				t.Errorf("%s sweep SHA-256 = %s, want %s", name, gotDigest, goldenDigests[name])
			}

			for _, x := range extra {
				args[0] = bytecode.NewFloat(x)
				res, out, err := fn.Call(ctx, args[:], 1, 100)
				if err != nil || out != Done {
					t.Fatalf("%s extra(%g / %016x): outcome = %v, err = %v, want Done", name, x, math.Float64bits(x), out, err)
				}
				got, want := res.Float(), ref(x)
				if math.IsNaN(want) {
					if !math.IsNaN(got) {
						t.Errorf("%s extra(%g / %016x) = %016x, want NaN", name, x, math.Float64bits(x), math.Float64bits(got))
					}
				} else if math.Float64bits(got) != math.Float64bits(want) {
					t.Errorf("%s extra(%g / %016x) = %g (%016x), want %g (%016x)",
						name, x, math.Float64bits(x), got, math.Float64bits(got), want, math.Float64bits(want))
				}
			}
		})
	}
}

// BenchmarkMathWasmLoops mirrors the M-KERNEL-MATH-IN-MODULE Appendix repro
// (1,000,000 loop turns per op) for before/after timing verification.
func BenchmarkMathWasmLoops(b *testing.B) {
	num := stmt.PrimitiveType{Kind: stmt.PrimInt}
	flt := stmt.PrimitiveType{Kind: stmt.PrimFloat}
	iv := stmt.VarRef{Name: "i"}
	xv := stmt.VarRef{Name: "x"}
	loopDecl := func(name string, step stmt.Expr) stmt.FuncDecl {
		return stmt.FuncDecl{
			Module:     "m",
			Name:       name,
			Params:     []stmt.Param{{Name: "i", Type: num}, {Name: "x", Type: flt}},
			ReturnType: flt,
			Return: stmt.IfExpr{
				Cond: stmt.BinOp{Op: stmt.OpLte, Left: iv, Right: stmt.LitInt{Value: 0}},
				Then: xv,
				Else: stmt.Call{
					Func: stmt.GlobalRef{Module: "m", Name: name},
					Args: []stmt.Expr{
						stmt.BinOp{Op: stmt.OpSub, Left: iv, Right: stmt.LitInt{Value: 1}},
						stmt.BinOp{
							Op:    stmt.OpAdd,
							Left:  stmt.BinOp{Op: stmt.OpMul, Left: step, Right: stmt.LitFloat{Value: 0.5}},
							Right: stmt.LitFloat{Value: 0.3},
						},
					},
				},
			},
		}
	}
	mathCall := func(fn string, arg stmt.Expr) stmt.Expr {
		return stmt.Call{Func: stmt.GlobalRef{Module: "std/math", Name: fn}, Args: []stmt.Expr{arg}}
	}
	p := &stmt.Program{FuncDecls: []stmt.FuncDecl{
		loopDecl("plain", xv),
		loopDecl("sqrt", mathCall("sqrt", xv)),
		loopDecl("cos", mathCall("cos", xv)),
		loopDecl("sin", mathCall("sin", xv)),
		loopDecl("tan", mathCall("tan", xv)),
		loopDecl("exp", mathCall("exp", stmt.BinOp{Op: stmt.OpSub, Left: stmt.LitFloat{Value: 0}, Right: xv})),
	}}
	mod, err := Compile(p, Options{})
	if err != nil {
		b.Fatalf("Compile: %v", err)
	}
	defer mod.Close()
	ctx := context.Background()
	args := []bytecode.Value{bytecode.NewInt(1_000_000), bytecode.NewFloat(1.0)}
	for _, name := range []string{"plain", "sqrt", "cos", "sin", "tan", "exp"} {
		fn := mod.Funcs["m."+name]
		if fn == nil {
			b.Fatalf("m.%s not compiled: %v", name, mod.Refused)
		}
		b.Run(name, func(b *testing.B) {
			for range b.N {
				if _, out, err := fn.Call(ctx, args, 1, 100); err != nil || out != Done {
					b.Fatalf("%s outcome = %v, err = %v", name, out, err)
				}
			}
		})
	}
}
