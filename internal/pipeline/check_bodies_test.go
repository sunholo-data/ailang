package pipeline

import (
	"os"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/elaborate"
	ailerrors "github.com/sunholo-data/ailang/internal/errors"
)

// checkBodySource compiles one module from source in a fresh directory,
// cold (no compile cache), as `check` does.
func checkBodySource(t *testing.T, name, src string) error {
	t.Helper()
	t.Chdir(t.TempDir())
	if err := os.WriteFile(name+".ail", []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := Run(Config{Mode: ModeCheck, NoCache: true}, Source{Filename: name + ".ail"})
	return err
}

// #2248: every contract clause type-checks as a bool predicate; an inference
// error is TC_CONTRACT_001 (it used to be printed only under --debug-compile).
func TestContractsAreTypeChecked(t *testing.T) {
	bad := map[string]struct{ src, want string }{
		// The issue's repro: a quantifier made inference fail, hiding i + "x".
		"forall_body_type_error": {`module m
export func total(n: int) -> int ! {}
requires { forall i: 0..2 => i + "x" }
{ 1 }
`, "cannot unify"},
		"plain_type_error": {`module m
export func total(n: int) -> int ! {}
requires { n + "x" }
{ 1 }
`, "cannot unify"},
		"not_a_bool": {`module m
export func total(n: int) -> int ! {}
requires { n + 1 }
{ 1 }
`, "int vs bool"},
		"undefined_variable": {`module m
export func total(n: int) -> int ! {}
requires { nope > 0 }
{ 1 }
`, "undefined variable: nope"},
		"result_in_requires": {`module m
export func total(n: int) -> int ! {}
requires { result > 0 }
{ 1 }
`, "undefined variable: result"},
		"forall_bound_not_int": {`module m
export func total(n: int) -> int ! {}
requires { forall i: "a".."b" => i >= 0 }
{ 1 }
`, "forall lower bound"},
		"forall_body_not_bool": {`module m
export func total(n: int) -> int ! {}
requires { forall i: 0..n => i + 1 }
{ 1 }
`, "forall body"},
		"ensures_result_type": {`module m
export func total(n: int) -> int ! {}
ensures { result == "one" }
{ 1 }
`, "cannot unify"},
		"no_eq_instance": {`module m
type C = R | G
export func pick(n: int) -> C ! {}
ensures { result == R }
{ R }
`, "No instance for Eq"},
		"open_record_wrong_field_type": {`module m
export func apr(p: {n: int | r}) -> int
requires { p.n == "x" }
{ p.n }
`, "cannot unify"},
		"closed_record_missing_field": {`module m
export func closed(p: {n: int}) -> int
requires { p.z >= 0 }
{ p.n }
`, "TC_REC_001"},
	}
	for name, tc := range bad {
		t.Run(name, func(t *testing.T) {
			err := checkBodySource(t, "m", tc.src)
			wantReport(t, err, CodeContract, tc.want)
		})
	}

	good := map[string]string{
		"forall_well_typed": `module m
export func total(n: int) -> int ! {}
requires { n >= 0, forall i: 0..n => i >= 0 && i < n }
ensures { result >= 0 }
{ n }
`,
		"forall_nested": `module m
export func total(n: int) -> int ! {}
requires { forall i: 0..n => forall j: i..n => i <= j }
{ n }
`,
		"record_and_result": `module m
export func net(inv: {subtotal: int, tax: int}) -> int ! {}
requires { inv.subtotal >= 0, inv.tax >= 0 }
ensures { result == inv.subtotal + inv.tax }
{ inv.subtotal + inv.tax }
`,
		"derived_eq_adt": `module m
type C = R | G deriving (Eq)
export func pick(n: int) -> C ! {}
ensures { result == R || result == G }
{ R }
`,
		// #2334: open-record parameter contracts must not collide with ρ_empty_N
		// minted while checking the function's own body.
		"open_record_contract_2334": `module k7
export func apr(p: {n: int | r}, f: (int) -> int ! {e}) -> int ! {e}
  requires { p.n >= 0 }
  ensures { result >= 0 || true }
{ f(p.n) }
export func main() -> () ! {IO} = println(show(apr({n: 3, z: "q"}, \k. k + 1)))
`,
		"open_record_both_clauses": `module m
export func apr(p: {n: int | r}) -> int
  requires { p.n >= 0 }
  ensures { p.n >= 0 && result >= p.n }
{ p.n + 1 }
`,
		"two_open_records_contract": `module m
export func both(p: {n: int | r}, q: {m: int | s}) -> int
  requires { p.n >= 0 && q.m >= 0 }
  ensures { result == p.n + q.m }
{ p.n + q.m }
`,
	}
	for name, src := range good {
		t.Run(name, func(t *testing.T) {
			if err := checkBodySource(t, "m", src); err != nil {
				t.Fatalf("a well-typed contract must check: %v", err)
			}
		})
	}
}

// #2232: named test blocks, property blocks, inline properties and inline
// rows type-check against the module (TC_TEST_001), as `ailang test` would
// compile them; test and property bodies are checked pure.
func TestTestBodiesAreTypeChecked(t *testing.T) {
	bad := map[string]struct{ src, want string }{
		// The issue's repro (with a local function in place of std/math).
		"named_test_type_error": {`module m
export pure func k(x: int) -> int = x
test "good" { assert k(3) == 3 }
test "illtyped" { assert k("x") == 3 }
`, `test "illtyped"`},
		"named_test_undefined": {`module m
export pure func k(x: int) -> int = x
test "t" { assert length([1]) == 1 }
`, "undefined variable: length"},
		"bare_nonbool_nonfinal": {`module m
export pure func k(x: int) -> int = x
test "t" { k(1); true }
`, "non-final expression in test body"},
		// #614: the same rule inside a nested block, at any depth.
		"nested_nonbool_discarded": {`module m
export pure func k(x: int) -> int = x
test "t" { if true then { k(1); true } else false }
`, "non-final expression in test body"},
		// #2562 item 1: discarded Debug.log in a ! {Debug} literal gives a
		// unit-discard hint instead of mentioning an `if` the user never wrote.
		"discarded_debug_log_hint": {`module m
import std/debug (log)
test "t" {
  let f = func(n: int) -> bool ! {Debug} {
    log("hi");
    true
  }
  f(1)
}
`, "let _ = ..."},
		// #614 review: a local binder would capture the nested check once
		// `ailang test` re-parses the body, so check refuses it too.
		"nested_check_under_local_unreachable": {`module m
export pure func k(x: int) -> int = x
test "t" { let unreachable = \s. (); if true then { k(1) == 2; true } else false }
`, "may not bind `unreachable`"},
		// #2562 item 2: check agrees with test on refusing unreadable
		// interpolation holes when `show` or `concat_String` is in scope.
		"unreadable_interp_under_local_show": {`module m
test "t" {
  let show = \x. "1";
  let r = "abc";
  "x${show("a${concat_String(r, "\x7d")}b")}y" == "xaabc}by"
}
`, "`show` (bound at"},
		"unreadable_interp_under_local_concat": {`module m
test "t" {
  let concat_String = func(a: string, b: string) -> string { "X" };
  let r = "abc";
  "x${show("a${concat_String(r, "\x7d")}b")}y" == "xaabc}by"
}
`, "`concat_String` (bound at"},
		"unreadable_interp_under_match_arm_show": {`module m
test "t" {
  let r = "abc";
  let s = match Some("1") {
    Some(show) => "x${show("a${concat_String(r, "\x7d")}b")}y",
    None => ""
  };
  s == "xaabc}by"
}
`, "`show` (bound at"},
		"unreadable_interp_under_letrec_show": {`module m
test "t" {
  let r = "abc";
  letrec show = func(s: string) -> string {
    if false then "x${show("a${concat_String(r, "\x7d")}b")}y" else s
  };
  show("ok") == "ok"
}
`, "`show` (bound at"},
		// An effectful function literal is not lowered: its discarded
		// expressions are effects, and invoking it produces the purity error
		// (under #2322 building a closure alone is pure; calling it charges IO).
		"effectful_lambda_keeps_purity_error": {`module m
import std/io (println)
export pure func k(x: int) -> int = x
test "t" { let f = func(x: int) -> int ! {IO} { println("x"); x }; f(1) == 1 }
`, "checked pure"},
		"nested_nonbool_discarded_depth2": {`module m
export pure func k(x: int) -> int = x
test "t" { if true then { k(1) == 1; match Some(1) { Some(n) => { k(n); true }, None => false } } else false }
`, "non-final expression in test body"},
		"effectful_test": {`module m
import std/io (println)
export func say() -> () ! {IO} = println("hi")
test "t" { let u = say(); true }
`, "checked pure"},
		"property_block": {`module m
export pure func f(x: int) -> int = x
property "p" { forall(x: int) => f(x) + "a" == 1 }
`, `property "p"`},
		"inline_property": {`module m
export pure func f(x: int) -> int
  properties [ forall(y: int) => f(y) == "s" ]
{ x }
`, `property "f property 1"`},
		"inline_row_expected": {`module m
export pure func f(x: int) -> int tests [(1, "x")] { x }
`, `test row "f row 1"`},
		// The runner fails a non-bool final value ("expected bool result");
		// check says so first (review round 2).
		"single_nonbool_final": {`module m
export pure func k(x: int) -> int = x
test "t" { k(1) }
`, "return type annotation"},
		"property_not_bool": {`module m
export pure func k(x: int) -> int = x
property "p" { forall(x: int) => k(x) }
`, `property "p"`},
		"inline_row_arity": {`module m
export pure func f(x: int) -> int tests [((1, 2), 3)] { x }
`, `test row "f row 1"`},
	}
	for name, tc := range bad {
		t.Run(name, func(t *testing.T) {
			err := checkBodySource(t, "m", tc.src)
			wantReport(t, err, elaborate.CodeTestBody, tc.want)
		})
	}

	good := map[string]string{
		"asserts_lets_private_helper": `module m
pure func helper(x: int) -> int = x * 2
export pure func k(x: int) -> int = helper(x)
test "t" {
  let a = k(2);
  assert a == 4;
  a > 0
}
`,
		// The legacy path's single final expression is the check: a bool.
		"single_bool_final": `module m
export pure func k(x: int) -> int = x
test "t" { k(1) == 1 }
`,
		// #614: bool checks discarded in nested blocks type-check.
		"nested_bool_checks": `module m
export pure func k(x: int) -> int = x
test "t" { if true then { k(1) == 1; match Some(1) { Some(n) => { let j = { k(n) == 1; n }; j == 1 }, None => false } } else false }
`,
		"property_with_binders": `module m
export pure func f(x: int, y: int) -> int = x + y
property "comm" { forall(x: int, y: int) => f(x, y) == f(y, x) }
`,
		"inline_rows_multi_arg": `module m
export pure func add(a: int, b: int) -> int tests [((1, 2), 3), ((0, 0), 0)] { a + b }
`,
		"inline_row_polymorphic": `module m
export pure func same[a](x: a, y: a) -> bool tests [((5, 3), true)] { true }
`,
		"debug_is_ghost": `module m
import std/debug (log)
export pure func k(x: int) -> int = x
test "t" { let u = log("x"); k(1) == 1 }
`,
		// #2562 item 3: unrelated binders named show / concat_String must not
		// be refused when they are not in scope at an unreadable interpolation.
		"unreadable_interp_unrelated_show_lambda": `module m
test "t" {
  let g = \show. 1;
  let r = "abc";
  "x${show("a${concat_String(r, "\x7d")}b")}y" == "xaabc}by"
}
`,
		"unreadable_interp_unrelated_concat_lambda": `module m
test "t" {
  let g = \concat_String. 1;
  let r = "abc";
  "x${show("a${concat_String(r, "\x7d")}b")}y" == "xaabc}by"
}
`,
		"unreadable_interp_show_bound_after": `module m
test "t" {
  let r = "abc";
  let ok = "x${show("a${concat_String(r, "\x7d")}b")}y" == "xaabc}by";
  let show = \x. "1";
  ok
}
`,
		"unreadable_interp_show_in_other_match_arm": `module m
test "t" {
  let r = "abc";
  let _unused = match Some(1) { Some(show) => show, None => 0 };
  "x${show("a${concat_String(r, "\x7d")}b")}y" == "xaabc}by"
}
`,
	}
	for name, src := range good {
		t.Run(name, func(t *testing.T) {
			if err := checkBodySource(t, "m", src); err != nil {
				t.Fatalf("a well-typed test body must check: %v", err)
			}
		})
	}
}

// #2562 item 1: a discarded Debug.log in a ! {Debug} literal must report
// TC_TEST_001 with a unit-discard hint and must NOT mention an `if` the user
// never wrote.
func TestDiscardedDebugLogHintHasNoIf(t *testing.T) {
	cases := map[string]string{
		"in_debug_lambda": `module m
import std/debug (log)
test "t" {
  let f = func(n: int) -> bool ! {Debug} {
    log("hi");
    true
  }
  f(1)
}
`,
		"at_top_level": `module m
import std/debug (log)
test "t" {
  log("hi");
  true
}
`,
	}
	for name, src := range cases {
		t.Run(name, func(t *testing.T) {
			err := checkBodySource(t, "m", src)
			wantReport(t, err, elaborate.CodeTestBody, "let _ = ...")
			rep, _ := ailerrors.AsReport(err)
			if strings.Contains(rep.Message, "if condition") || strings.Contains(rep.Message, "if ") {
				t.Fatalf("diagnostic must not mention an `if` the user never wrote: %s", rep.Message)
			}
		})
	}
}

func wantReport(t *testing.T, err error, code, substr string) {
	t.Helper()
	if err == nil {
		t.Fatalf("want %s (%q), got no error", code, substr)
	}
	rep, ok := ailerrors.AsReport(err)
	if !ok || rep.Code != code {
		t.Fatalf("want a %s report, got %v", code, err)
	}
	if !strings.Contains(rep.Message, substr) {
		t.Fatalf("%s message lacks %q: %s", code, substr, rep.Message)
	}
	if rep.Span == nil || rep.Span.Start.Line == 0 {
		t.Fatalf("%s carries no source position: %v", code, err)
	}
}

// Once a body is type-checked, its matches fall under TC_MATCH_002 (#2246):
// a match inside a quantifier was out of reach while `forall` made the
// contract's inference fail, and a test body's match was never inferred.
func TestNewlyCheckedBodiesFallUnderMatchExhaustiveness(t *testing.T) {
	cases := map[string]string{
		"match_in_forall": `module m
export func total(n: int) -> int ! {}
requires { forall i: 0..n => match i { 0 => true } }
{ 1 }
`,
		"match_in_test": `module m
type C = R | G
export pure func k(c: C) -> int = 1
test "t" { match R { R => true } }
`,
		"match_in_property": `module m
export pure func k(x: int) -> int = x
property "p" { forall(x: int) => match x { 0 => true } }
`,
	}
	for name, src := range cases {
		t.Run(name, func(t *testing.T) {
			err := checkBodySource(t, "m", src)
			if err == nil || !strings.Contains(err.Error(), "TC_MATCH_002") {
				t.Fatalf("want TC_MATCH_002, got %v", err)
			}
		})
	}
}

// The first contract error reported does not depend on map order: the
// clauses are checked in function-name order (review round 2, M8).
func TestContractErrorsAreDeterministic(t *testing.T) {
	src := `module m
export func zeta(n: int) -> int ! {}
requires { n + "z" }
{ 1 }
export func alpha(n: int) -> int ! {}
requires { n + "a" }
{ 1 }
export func mid(n: int) -> int ! {}
requires { n + "m" }
{ 1 }
`
	var first string
	for i := 0; i < 10; i++ {
		err := checkBodySource(t, "m", src)
		if err == nil {
			t.Fatal("want TC_CONTRACT_001")
		}
		if i == 0 {
			first = err.Error()
			if !strings.Contains(first, "clause of alpha") {
				t.Fatalf("want the alphabetically first function, got %v", err)
			}
		} else if err.Error() != first {
			t.Fatalf("run %d reported %q, run 0 %q", i, err.Error(), first)
		}
	}
}

// forall is a contract-only form: TC_FORALL_001 anywhere else (it has no
// evaluator, VM, lowering or validator case), never a panic.
func TestForallOutsideAContract(t *testing.T) {
	cases := map[string]string{
		"function_body": `module m
export pure func allPos(n: int) -> bool = forall i: 0..n => i >= 0
`,
		"let": `module m
export pure func f(n: int) -> bool {
  let ok = forall i: 0..n => i >= 0;
  ok
}
`,
		"test_body": `module m
export pure func k(x: int) -> int = x
test "q" { forall i: 0..3 => k(i) >= 0 }
`,
	}
	for name, src := range cases {
		t.Run(name, func(t *testing.T) {
			err := checkBodySource(t, "m", src)
			if err == nil || !strings.Contains(err.Error(), "TC_FORALL_001") {
				t.Fatalf("want TC_FORALL_001, got %v", err)
			}
			if rep, ok := ailerrors.AsReport(err); !ok || rep.Span == nil || rep.Span.Start.Line == 0 {
				t.Fatalf("want a located report, got %v", err)
			}
		})
	}
}
