package pipeline

import (
	"fmt"
	"strings"
	"testing"

	ailerrors "github.com/sunholo-data/ailang/internal/errors"
)

// #2297 review: a clause is checked exactly as a `pure func` body, so a
// callback parameter whose type writes an effect row — `! {IO}` or an
// effect variable `! {e}` — may not be called or handed on in it, in any
// form. Inference carries the row (types.InferClause; the #1091 defaulting
// and the letrec ownership rule no longer drop a row the environment owns),
// so every alias, tuple, record and match shape is the same check. The
// message names the source variable `e`.
func TestExplicitRowCallbacksAreRejectedInClauses(t *testing.T) {
	bad := map[string]string{
		// An `! {e}` on a RETURNED arrow: the ANF temporary for g(x) is a
		// let whose row the #1091 rule closed (round-3 review's known limit).
		"returned_arrow_called": `module m
export pure func f[e](g: (int) -> ((int) -> int ! {e}), x: int) -> int
requires { g(x)(1) > 0 }
{ x }
`,
		// The annotation's row meets g's `e` and both become a fresh ρu: the
		// message still names e (contract_row_names.go).
		"annotated_let_alias": `module m
export pure func f[e](g: (int) -> int ! {e}, x: int) -> int
requires { let h: (int) -> int = g in h(x) > 0 }
{ x }
`,
		"returned_arrow_let": `module m
export pure func f[e](g: (int) -> ((int) -> int ! {e}), x: int) -> int
requires { let k = g(x) in k(1) > 0 }
{ x }
`,
		"direct_call_pure_func": `module m
export pure func f[e](g: (int) -> int ! {e}, x: int) -> int
requires { g(x) > 0 }
{ x }
`,
		"direct_call_poly_func": `module m
export func f[e](g: (int) -> int ! {e}, x: int) -> int ! {e}
requires { g(x) > 0 }
{ x }
`,
		"let_alias": `module m
export pure func f[e](g: (int) -> int ! {e}, x: int) -> int
requires { let h = g in h(x) > 0 }
{ 1 }
`,
		"let_alias_handed_on": `module m
import std/list (all)
export pure func f[e](p: (int) -> bool ! {e}, xs: [int]) -> int
requires { let h = p in all(h, xs) }
{ 1 }
`,
		// Round-2 review: a letrec generalises like a let.
		"letrec_alias": `module m
import std/io (println)
func noisy(x: int) -> int ! {IO} { println("LETREC ALIAS: CONTRACT DID IO"); x }
export func f[e](g: (int) -> int ! {e}, x: int) -> int ! {e}
requires { letrec h = g in h(x) > 0 }
{ x }
export func main() -> () ! {IO} = println(show(f(noisy, 3)))
`,
		"letrec_handoff": `module m
import std/list (all)
export pure func f[e](p: (int) -> bool ! {e}, xs: [int]) -> int
requires { letrec q = p in all(q, xs) }
{ 1 }
`,
		// A match on a let alias inherits the alias's fresh row.
		"match_on_let_alias": `module m
export pure func f[e](g: (int) -> int ! {e}, x: int) -> int
requires { let t = g in match t { h => h(x) > 0 } }
{ x }
`,
		// A value built from an alias carries its fresh row on.
		"alias_inside_tuple": `module m
export pure func f[e](g: (int) -> int ! {e}, x: int) -> int
requires { let h = g in let t = (h, 1) in match t { (k, _) => k(x) > 0 } }
{ x }
`,
		"inside_lambda": `module m
import std/list (all)
export pure func f[e](g: (int) -> int ! {e}, xs: [int]) -> int
requires { all(\y. g(y) > 0, xs) }
{ 1 }
`,
		"record_field": `module m
export func f[e](r: {g: (int) -> int ! {e}}, x: int) -> int ! {e}
requires { r.g(x) > 0 }
{ x }
`,
		"handed_on": `module m
import std/list (all)
export func f[e](p: (int) -> bool ! {e}, xs: [int]) -> bool ! {e}
requires { all(p, xs) }
{ true }
`,
		"match_binding": `module m
export pure func f[e](g: (int) -> int ! {e}, x: int) -> int
requires { match g { h => h(x) > 0 } }
{ x }
`,
		// The reviewer's run-time program: under `run --verify-contracts` the
		// precondition printed "CONTRACT PRINTED".
		"printed_at_run_time": `module m
import std/io (println)
func noisy(x: int) -> int ! {IO} { println("CONTRACT PRINTED"); x }
export func f[e](g: (int) -> int ! {e}, x: int) -> int ! {e}
requires { g(x) > 0 }
{ x }
export func main() -> () ! {IO} = println(show(f(noisy, 3)))
`,
	}
	for name, src := range bad {
		t.Run(name, func(t *testing.T) {
			err := checkBodySource(t, "m", src)
			wantReport(t, err, CodeContractEffect, "! {e}")
			if strings.Contains(err.Error(), "ρ") || strings.Contains(err.Error(), "@{") {
				t.Fatalf("the message must name the written variable e: %v", err)
			}
		})
	}
	good := map[string]string{
		// Charged to the caller at the hand-off, as in a body.
		"implicit_let_alias": `module m
export pure func f(g: (int) -> int, x: int) -> int
requires { let h = g in h(x) > 0 }
{ x }
`,
		// An implicit row is not a written one: the #1091 rule may still close
		// it on an annotated alias (the caller pays at the hand-off).
		"implicit_annotated_let_alias": `module m
export pure func f(g: (int) -> int, x: int) -> int
requires { let h: (int) -> int = g in h(x) > 0 }
{ x }
`,
		"closed_let_alias": `module m
export pure func f(g: (int) -> int ! {}, x: int) -> int
requires { let h = g in h(x) > 0 }
{ x }
`,
		// A local rebinding of the parameter's name is not the parameter.
		"parameter_name_rebound": `module m
export pure func f[e](g: (int) -> int ! {e}, x: int) -> int
requires { let g = \y. y + 1 in g(x) > 0 }
{ x }
`,
		"letrec_unrelated": `module m
export pure func f[e](g: (int) -> int ! {e}, x: int) -> int
requires { letrec h = \y. if y > 0 then h(y - 1) else true in h(x) }
{ x }
`,
		// Bound, not called or handed on.
		"explicit_not_called": `module m
export pure func f[e](g: (int) -> int ! {e}, x: int) -> int
requires { let h = g in x > 0 }
{ x }
`,
		// Round-3 review (a)-(d): a binder whose value merely READS g is not g.
		"a_tuple_sibling": `module m
pure func inc(y: int) -> int = y + 1
export pure func f[e](g: (int) -> int ! {e}, x: int) -> int
requires { match (g, inc) { (_, k) => k(x) > 0 } }
{ x }
`,
		"a_let_tuple_sibling": `module m
pure func inc(y: int) -> int = y + 1
export pure func f[e](g: (int) -> int ! {e}, x: int) -> int
requires { let p = (g, inc) in match p { (_, k) => k(x) > 0 } }
{ x }
`,
		"b_implicit_sibling": `module m
export pure func f[e](g: (int) -> int ! {e}, h: (int) -> int, x: int) -> int
requires { match (g, h) { (_, k) => k(x) > 0 } }
{ x }
`,
		"b_implicit_sibling_io": `module m
export func f(g: (int) -> int ! {IO}, h: (int) -> int, x: int) -> int ! {IO}
requires { match (g, h) { (_, k) => k(x) > 0 } }
{ x }
`,
		"c_record_sibling_handed_on": `module m
import std/list (all)
pure func pos(y: int) -> bool = y > 0
export pure func f[e](g: (int) -> int ! {e}, xs: [int]) -> int
requires { let r = {cb: g, p: pos} in all(r.p, xs) }
{ 1 }
`,
		"d_lambda_reads_g": `module m
export pure func f[e](g: (int) -> int ! {e}, x: int) -> int
requires { let k = \y. { let unused = g; y + 1 } in k(x) > 0 }
{ x }
`,
		"d_letrec_reads_g": `module m
export pure func f[e](g: (int) -> int ! {e}, x: int) -> int
requires { letrec go = \n. if n <= 0 then true else { let unused = g; go(n - 1) } in go(x) }
{ x }
`,
	}
	for name, src := range good {
		t.Run(name, func(t *testing.T) {
			if err := checkBodySource(t, "m", src); err != nil {
				t.Fatalf("must check: %v", err)
			}
		})
	}
}

// The text and `check --json` name one position: the effectful call's
// callee, not the clause or an operator (#2297 review).
func TestContractEffectErrorPointsAtTheCall(t *testing.T) {
	src := `module m
import std/io (println)
func noisy(x: int) -> bool ! {IO} { println("N"); x > 0 }
pure func pos(x: int) -> bool = x > 0
export pure func f(x: int) -> int
requires { pos(x), x > 1 && noisy(x) }
{ x + 1 }
`
	err := checkBodySource(t, "m", src)
	wantReport(t, err, CodeContractEffect, "! {IO}")
	rep, _ := ailerrors.AsReport(err)
	col := strings.Index("requires { pos(x), x > 1 && noisy(x) }", "noisy") + 1
	if rep.Span.Start.Line != 6 || rep.Span.Start.Column != col {
		t.Fatalf("span = %d:%d, want 6:%d (noisy): %s", rep.Span.Start.Line, rep.Span.Start.Column, col, rep.Message)
	}
	if want := fmt.Sprintf("m.ail:6:%d", col); !strings.Contains(rep.Message, want) {
		t.Fatalf("message lacks %s: %s", want, rep.Message)
	}
}

// Through an alias, too, the report points at the alias's call, not at the
// binder: the location walk aliases as the check does.
func TestContractEffectErrorPointsAtTheAliasCall(t *testing.T) {
	clauses := map[string]string{
		"let":    "requires { let h = g in h(x) > 0 }",
		"letrec": "requires { letrec h = g in h(x) > 0 }",
		"match":  "requires { let t = g in match t { h => h(x) > 0 } }",
	}
	for name, clause := range clauses {
		t.Run(name, func(t *testing.T) {
			src := "module m\nexport pure func f[e](g: (int) -> int ! {e}, x: int) -> int\n" + clause + "\n{ x }\n"
			err := checkBodySource(t, "m", src)
			wantReport(t, err, CodeContractEffect, "! {e}")
			rep, _ := ailerrors.AsReport(err)
			col := strings.Index(clause, "h(x)") + 1
			if rep.Span.Start.Line != 3 || rep.Span.Start.Column != col {
				t.Fatalf("span = %d:%d, want 3:%d (the call h(x)): %s", rep.Span.Start.Line, rep.Span.Start.Column, col, rep.Message)
			}
		})
	}
}

// The message names effects the author can act on: an inference-made tail
// (`ε_annot2`) is dropped next to a named effect (round-2 review).
func TestContractEffectMessageOmitsInternalTails(t *testing.T) {
	src := `module m
export pure func f(o: Option[(int) -> int ! {IO}], x: int) -> int
requires { match o { Some(g) => g(x) > 0, None => true } }
{ x }
`
	err := checkBodySource(t, "m", src)
	wantReport(t, err, CodeContractEffect, "requires effects ! {IO} at")
	if strings.Contains(err.Error(), "ε") || strings.Contains(err.Error(), "ρ") {
		t.Fatalf("an internal row variable reached the message: %v", err)
	}
}

// The clause-only inference rules (#2297 round 4) leave bodies as they were:
// these effect-polymorphic bodies declare `! {e}` and are valid, and the
// rules applied to bodies rejected them ("Unresolved effect tail: ρu1",
// "distinct unresolved effect tails"). Extending the rules to bodies is
// #2521, for 1.1.
func TestEffectPolymorphicBodiesAreUnchanged(t *testing.T) {
	valid := map[string]string{
		"annotated_alias":             "export func f[e](g: (int) -> int ! {e}, x: int) -> int ! {e} { let h: (int) -> int = g; h(x) }",
		"annotated_lambda_alias":      "export func f[e](g: (int) -> int ! {e}, x: int) -> int ! {e} { let h: (int) -> int = \\y. g(y); h(x) }",
		"returned_closure_over_alias": "export func mk[e](g: (int) -> int ! {e}) -> (int) -> int ! {e} { let h = g; \\x. h(x) + 1 }",
		"let_alias":                   "export func f[e](g: (int) -> int ! {e}, x: int) -> int ! {e} { let h = g; h(x) }",
		"letrec_alias":                "export func f[e](g: (int) -> int ! {e}, x: int) -> int ! {e} { letrec h = g in h(x) }",
	}
	for name, decl := range valid {
		t.Run(name, func(t *testing.T) {
			if err := checkBodySource(t, "m", "module m\n"+decl+"\n"); err != nil {
				t.Fatalf("a valid effect-polymorphic body must check: %v", err)
			}
		})
	}
	// PINNED 1.0 behaviour, not a desired one (#2521, open for 1.1): a pure
	// body may still call an `! {e}` callback through a let or letrec alias.
	// The 1.1 fix flips these to rejections — update this test with it.
	pinned := map[string]string{
		"pure_let_alias":    "export pure func f[e](g: (int) -> int ! {e}, x: int) -> int { let h = g; h(x) }",
		"pure_letrec_alias": "export pure func f[e](g: (int) -> int ! {e}, x: int) -> int { letrec h = g in h(x) }",
		// h's row also occurs in its parameter, so #1091 leaves it open and
		// only the letrec ownership rule decides (the clause-only rule).
		"pure_letrec_alias_shared_row": "export pure func f[e](g: ((int) -> int ! {e}) -> int ! {e}, k: (int) -> int ! {e}) -> int { letrec h = g in h(k) }",
	}
	for name, decl := range pinned {
		t.Run(name, func(t *testing.T) {
			if err := checkBodySource(t, "m", "module m\n"+decl+"\n"); err != nil {
				t.Fatalf("bodies keep their 1.0 behaviour until #2521: %v", err)
			}
		})
	}
}
