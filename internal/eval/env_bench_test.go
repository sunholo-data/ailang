package eval

import (
	"testing"

	"github.com/sunholo-data/ailang/internal/core"
)

// BenchmarkEvalEnvAndPatternChurn exercises the hot AST-evaluator allocation
// paths identified by DocParse pprof:
//   - recursive let / letrec bindings (NewChildEnvironment + Set)
//   - 1-3 arg function calls (NewChildEnvironment + Set + Get)
//   - ADT/list matchPattern loops (pattern binding map + child env)
//   - closure creation via buildClosure
func BenchmarkEvalEnvAndPatternChurn(b *testing.B) {
	b.Run("LetAndCalls1to3", func(b *testing.B) {
		e := newTestEvaluator()
		// let f = \a b c -> let x = a + b in let y = x + c in y + a
		// Loop calling f(i, i+1, i+2) recursively n times via LetRec.
		body := &core.Let{
			Name:  "x",
			Value: bin("+", v("a"), v("b")),
			Body: &core.Let{
				Name:  "y",
				Value: bin("+", v("x"), v("c")),
				Body:  bin("+", v("y"), v("a")),
			},
		}
		fLam := &core.Lambda{Params: []string{"a", "b", "c"}, Body: body}
		gLam := &core.Lambda{Params: []string{"x"}, Body: bin("+", v("x"), ilit(1))}
		loopLam := &core.Lambda{
			Params: []string{"i", "acc"},
			Body: &core.If{
				Cond: bin("<=", v("i"), ilit(0)),
				Then: v("acc"),
				Else: &core.Let{
					Name:  "step",
					Value: call("f", v("i"), call("g", v("i")), ilit(3)),
					Body: &core.Let{
						Name:  "next",
						Value: bin("-", v("i"), ilit(1)),
						Body:  call("loop", v("next"), bin("+", v("acc"), v("step"))),
					},
				},
			},
		}
		prog := &core.LetRec{
			Bindings: []core.RecBinding{
				{Name: "f", Value: fLam},
				{Name: "g", Value: gLam},
				{Name: "loop", Value: loopLam},
			},
			Body: call("loop", ilit(200), ilit(0)),
		}
		b.ReportAllocs()
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			res, err := e.evalCore(prog)
			if err != nil {
				b.Fatalf("eval failed: %v", err)
			}
			if _, ok := res.(*IntValue); !ok {
				b.Fatalf("unexpected result: %T", res)
			}
		}
	})

	b.Run("ADTAndListMatch", func(b *testing.B) {
		e := newTestEvaluator()
		// Build a 100-element list of TaggedValue("Pair", a, b)
		var listElems []Value
		for i := 0; i < 100; i++ {
			listElems = append(listElems, &TaggedValue{
				TypeName: "Pair",
				CtorName: "Pair",
				Fields:   []Value{&IntValue{Value: i}, &IntValue{Value: i + 1}},
			})
		}
		env := NewEnvironment()
		env.Set("xs0", &ListValue{Elements: listElems})
		tailPat := core.CorePattern(&core.VarPattern{Name: "rest"})
		matchExpr := &core.Match{
			Scrutinee: v("xs"),
			Arms: []core.MatchArm{
				{
					Pattern: &core.ListPattern{Elements: nil},
					Body:    v("acc"),
				},
				{
					Pattern: &core.ListPattern{
						Elements: []core.CorePattern{
							&core.ConstructorPattern{
								Name: "Pair",
								Args: []core.CorePattern{
									&core.VarPattern{Name: "a"},
									&core.VarPattern{Name: "b"},
								},
							},
						},
						Tail: &tailPat,
					},
					Body: call("sumPairs", v("rest"), bin("+", v("acc"), bin("+", v("a"), v("b")))),
				},
			},
		}
		newRecFn(env, "sumPairs", []string{"xs", "acc"}, matchExpr)
		e.SetEnv(env)
		root := call("sumPairs", v("xs0"), ilit(0))
		b.ReportAllocs()
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			res, err := e.evalCore(root)
			if err != nil {
				b.Fatalf("eval failed: %v", err)
			}
			if iv, ok := res.(*IntValue); !ok || iv.Value != 10000 {
				b.Fatalf("unexpected result: %v", res)
			}
		}
	})

	b.Run("NestedClosureAndLetRec", func(b *testing.B) {
		e := newTestEvaluator()
		// Creates a fresh closure capturing a 1-binding child env inside a loop.
		makeAdder := &core.Lambda{
			Params: []string{"n"},
			Body: &core.Lambda{
				Params: []string{"x"},
				Body:   bin("+", v("x"), v("n")),
			},
		}
		loopLam := &core.Lambda{
			Params: []string{"i", "acc"},
			Body: &core.If{
				Cond: bin("<=", v("i"), ilit(0)),
				Then: v("acc"),
				Else: &core.Let{
					Name:  "add",
					Value: call("makeAdder", v("i")),
					Body:  call("loop", bin("-", v("i"), ilit(1)), call("add", v("acc"))),
				},
			},
		}
		prog := &core.LetRec{
			Bindings: []core.RecBinding{
				{Name: "makeAdder", Value: makeAdder},
				{Name: "loop", Value: loopLam},
			},
			Body: call("loop", ilit(200), ilit(0)),
		}
		b.ReportAllocs()
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			res, err := e.evalCore(prog)
			if err != nil {
				b.Fatalf("eval failed: %v", err)
			}
			if iv, ok := res.(*IntValue); !ok || iv.Value != 20100 {
				b.Fatalf("unexpected result: %v", res)
			}
		}
	})
}
