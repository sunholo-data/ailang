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
// form. Before, a clause's parameters were bound in its base environment and
// an `{e}` row was closed to empty as a "return-only" row, so `g(x)` required
// nothing; a `let` alias still does (its instance's row is fresh), so the
// written row is charged too. The message names the source variable `e`.
func TestExplicitRowCallbacksAreRejectedInClauses(t *testing.T) {
	bad := map[string]string{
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
