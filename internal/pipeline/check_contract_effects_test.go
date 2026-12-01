package pipeline

import (
	"strings"
	"testing"
)

// #2297: a contract clause is a predicate and must be pure. It was
// type-checked (#2248) but never effect-checked, so a `pure func`'s
// precondition could call an `! {IO}` helper and print under
// `run --verify-contracts`. Now TC_CONTRACT_002, with a location.
func TestContractClausesAreEffectChecked(t *testing.T) {
	bad := map[string]string{
		// The issue's reproducer.
		"requires_calls_io_helper": `module m
import std/io (println)
func noisy(x: int) -> int ! {IO} { println("CONTRACT SIDE EFFECT"); x }
export pure func f(x: int) -> int
  requires { noisy(x) > 0 }
{ x + 1 }
export func main() -> () ! {IO} = println(show(f(3)))
`,
		// An effectful function's contract is still a predicate.
		"ensures_calls_io_helper": `module m
import std/io (println)
func noisy(x: int) -> int ! {IO} { println("E"); x }
export func f(x: int) -> int ! {IO}
ensures { noisy(result) > 0 }
{ x + 1 }
`,
		"inside_forall": `module m
import std/io (println)
func noisy(x: int) -> int ! {IO} { println("F"); x }
export pure func f(n: int) -> int
requires { forall i: 0..n => noisy(i) >= 0 }
{ n }
`,
		"inside_lambda": `module m
import std/io (println)
import std/list (all)
export pure func f(xs: [int]) -> int
requires { all(\x. { println("L"); x > 0 }, xs) }
{ 1 }
`,
		"inside_match_guard": `module m
import std/io (println)
func noisy(x: int) -> int ! {IO} { println("G"); x }
export pure func f(x: int) -> int
requires { match x { n if noisy(n) > 0 => true, _ => false } }
{ x }
`,
		"inline_block": `module m
import std/io (println)
export pure func f(x: int) -> int
requires { { println("pre"); x > 0 } }
{ x + 1 }
`,
		// A callback whose contract is concrete IO performs IO when called.
		"io_callback_parameter": `module m
export func app(g: (int) -> int ! {IO}, x: int) -> int ! {IO}
requires { g(x) > 0 }
{ x }
`,
	}
	for name, src := range bad {
		t.Run(name, func(t *testing.T) {
			err := checkBodySource(t, "m", src)
			wantReport(t, err, CodeContractEffect, "! {IO}")
		})
	}

	good := map[string]string{
		"pure_helper": `module m
pure func pos(x: int) -> bool = x > 0
export pure func f(x: int) -> int
requires { pos(x) }
ensures { pos(result) }
{ x + 1 }
`,
		"pure_quantifier": `module m
pure func sq(x: int) -> int = x * x
export pure func f(n: int) -> int
requires { forall i: 0..n => sq(i) >= 0 }
{ n }
`,
		// Debug is a ghost effect (ast.GhostEffectNames, internal/ast/effects_ghost.go): erased
		// from a contract as from a body.
		"debug_is_ghost": `module m
import std/debug (log)
func traced(x: int) -> bool { log("checking"); x > 0 }
export pure func f(x: int) -> int
requires { traced(x) }
{ x + 1 }
`,
		// Directly in the clause, too.
		"debug_is_ghost_inline": `module m
import std/debug (log)
export pure func f(x: int) -> int
requires { { log("checking"); x > 0 } }
{ x + 1 }
`,
		// A parameter shadows the module function of the same name: the
		// call is of the pure parameter, not the IO function.
		"parameter_shadows_io_function": `module m
import std/io (println)
func noisy(x: int) -> int ! {IO} { println("S"); x }
export pure func f(noisy: (int) -> int ! {}, x: int) -> int
requires { noisy(x) > 0 }
{ x }
`,
		// An unannotated callback's effects are its caller's (charged at the
		// hand-off), in a clause as in the body; this used to be an internal
		// invariant (no ownership for the clause's parameters).
		"implicit_callback_parameter": `module m
export func app(g: (int) -> int, x: int) -> int
requires { g(x) > 0 }
{ x }
`,
		"implicit_callback_handed_off": `module m
import std/list (all)
export func allPos(p: (int) -> bool, xs: [int]) -> bool
requires { all(p, xs) }
{ true }
`,
		"closed_pure_callback": `module m
export func app(g: (int) -> int ! {}, x: int) -> int
requires { g(x) > 0 }
{ g(x) }
`,
	}
	for name, src := range good {
		t.Run(name, func(t *testing.T) {
			if err := checkBodySource(t, "m", src); err != nil {
				t.Fatalf("a pure contract must check: %v", err)
			}
		})
	}
}

// The first contract effect error does not depend on map order.
func TestContractEffectErrorsAreDeterministic(t *testing.T) {
	src := `module m
import std/io (println)
func noisy(x: int) -> int ! {IO} { println("x"); x }
export pure func zeta(n: int) -> int
requires { noisy(n) > 0 }
{ 1 }
export pure func alpha(n: int) -> int
requires { noisy(n) > 1 }
{ 1 }
`
	for i := 0; i < 5; i++ {
		err := checkBodySource(t, "m", src)
		if err == nil || !strings.Contains(err.Error(), "clause of alpha") {
			t.Fatalf("run %d: want TC_CONTRACT_002 on alpha first, got %v", i, err)
		}
	}
}

// A match guard runs when its arm is tried, so its effects are the
// function's (#2297: the collector skipped guards, in bodies too).
func TestMatchGuardEffectsAreChecked(t *testing.T) {
	src := `module m
import std/io (println)
func noisy(x: int) -> int ! {IO} { println("G"); x }
export pure func f(x: int) -> int = match x {
  n if noisy(n) > 0 => 1,
  _ => 0
}
`
	err := checkBodySource(t, "m", src)
	if err == nil || !strings.Contains(err.Error(), "Effect checking failed for function 'f'") || !strings.Contains(err.Error(), "IO") {
		t.Fatalf("want f rejected for the IO in its guard, got %v", err)
	}
	ok := `module m
import std/io (println)
func noisy(x: int) -> int ! {IO} { println("G"); x }
export func f(x: int) -> int ! {IO} = match x {
  n if noisy(n) > 0 => 1,
  _ => 0
}
`
	if err := checkBodySource(t, "m", ok); err != nil {
		t.Fatalf("a guard's IO declared by its function must check: %v", err)
	}
}

// An inline lambda's closed `! {}` annotation is checked in a match guard
// too (validateLambdaAnnotations walks guards since #2297).
func TestLambdaAnnotationInGuardIsChecked(t *testing.T) {
	src := `module m
import std/io (println)
func apply(g: (int) -> bool, x: int) -> bool = g(x)
export func f(x: int) -> int ! {IO} = match x {
  n if apply(func(y: int) -> bool ! {} { println("x"); y > 0 }, n) => 1,
  _ => 0
}
`
	err := checkBodySource(t, "m", src)
	if err == nil || !strings.Contains(err.Error(), "uses effects not declared in its ! {} annotation") {
		t.Fatalf("want the guard's ! {} lambda rejected, got %v", err)
	}
}
