package testing

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sunholo-data/ailang/internal/ast"
	"github.com/sunholo-data/ailang/internal/lexer"
	"github.com/sunholo-data/ailang/internal/parser"
)

func parseTempModule(t *testing.T, code string) (string, *ast.File) {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "ex_mod.ail")
	if err := os.WriteFile(path, []byte(code), 0o600); err != nil {
		t.Fatal(err)
	}
	l := lexer.New(code, path)
	p := parser.New(l)
	file := p.ParseFile()
	if len(p.Errors()) > 0 {
		t.Fatalf("parse errors: %v", p.Errors())
	}
	return path, file
}

func TestContractExerciser_RandomAndConcrete(t *testing.T) {
	src := `module ex_mod

import std/option (Option, Some, None)
import std/audio (Pcm16Quantization, RejectOutOfRange, ClipOutOfRange)

export pure func double(x: int) -> int
  requires { x >= 0 }
  ensures { result == x + x }
{
  x * 2
}

export pure func constTwo() -> int
  ensures { result == 2 }
{
  1 + 1
}

export pure func onlyBig(x: int) -> int
  requires { x >= 10000 }
  ensures { result >= 10000 }
{
  x
}

export pure func optUnwrap(o: Option[int]) -> int
  ensures { result >= 0 || result < 0 }
{
  match o { Some(v) => v, None => 0 }
}

export pure func importedAdt(q: Pcm16Quantization) -> int
  ensures { result >= 0 }
{
  match q { RejectOutOfRange => 0, ClipOutOfRange => 1 }
}

export pure func brokenEnsures(x: int) -> int
  ensures { result > 0 }
{
  0 - 1
}
`
	path, file := parseTempModule(t, src)
	ex, err := NewContractExerciser(path, file, 5*time.Second)
	if err != nil {
		t.Fatalf("NewContractExerciser: %v", err)
	}

	t.Run("random_passes_100", func(t *testing.T) {
		r := ex.ExerciseRandom("double")
		if r.Violated {
			t.Fatalf("unexpected violation: %+v", r)
		}
		if r.Accepted != 100 {
			t.Fatalf("accepted = %d, want 100 (reason=%q)", r.Accepted, r.Reason)
		}
		if r.Engine == "" {
			t.Errorf("expected Engine to be named, got empty")
		}
	})

	t.Run("zero_arg_runs_once", func(t *testing.T) {
		r := ex.ExerciseRandom("constTwo")
		if r.Violated || r.Accepted != 1 {
			t.Fatalf("constTwo: got %+v, want Accepted=1 Violated=false", r)
		}
	})

	t.Run("narrow_requires_skips_out_of_contract", func(t *testing.T) {
		r := ex.ExerciseRandom("onlyBig")
		if r.Violated || r.Accepted != 0 || r.SkipKind != SkipKindOutOfContract {
			t.Fatalf("onlyBig: got %+v, want Accepted=0 SkipKind=%q", r, SkipKindOutOfContract)
		}
	})

	t.Run("imported_type_no_generator", func(t *testing.T) {
		r := ex.ExerciseRandom("importedAdt")
		if r.Violated || r.Accepted != 0 || r.SkipKind != SkipKindNoGenerator {
			t.Fatalf("importedAdt: got %+v, want Accepted=0 SkipKind=%q", r, SkipKindNoGenerator)
		}
	})

	t.Run("option_is_generated", func(t *testing.T) {
		if r := ex.ExerciseRandom("optUnwrap"); r.Violated || r.Accepted != 100 {
			t.Fatalf("optUnwrap: got %+v, want Accepted=100", r)
		}
	})

	t.Run("concrete_input_passes", func(t *testing.T) {
		r := ex.ExerciseConcrete("onlyBig", [][]ReplayArg{
			{{Name: "x", Literal: &ast.Literal{Kind: ast.IntLit, Value: 10001}}},
			{{Name: "x", Literal: &ast.Literal{Kind: ast.IntLit, Value: 10002}}},
		})
		if r.Violated || r.Accepted != 2 {
			t.Fatalf("concrete onlyBig: got %+v, want Accepted=2 Violated=false", r)
		}
	})

	t.Run("broken_ensures_contradicted", func(t *testing.T) {
		r := ex.ExerciseRandom("brokenEnsures")
		if !r.Violated {
			t.Fatalf("expected violation, got %+v", r)
		}
		if r.Input == "" || !strings.Contains(r.Input, "x=") {
			t.Errorf("expected failing input with parameter x, got %q", r.Input)
		}
	})
}

// The time limit of `ailang verify --exercise` (M-INTENT-ASSURANCE S1,
// TST-INTENT-17). The exerciser runs the program on the goroutine that called
// it, so a call that returns has also stopped the evaluation.

const hangSrc = `module ex_mod

pure func spin(n: int) -> int ! {} = if n == 0 - 1 then 0 else spin(n + 0)

-- Two calls per level: the recursion limit does not end this in any useful time.
pure func tree(n: int) -> int ! {} = if n <= 0 then 1 else tree(n - 1) + tree(n - 1)

export pure func tailLoop(x: int) -> bool ! {}
  ensures { result || !result }
{
  spin(x * 0) >= 0
}

export pure func wideTree(x: int) -> bool ! {}
  ensures { result || !result }
{
  tree(200 + x * 0) >= 0
}

export pure func closureLoop(x: int) -> bool ! {}
  ensures { result || !result }
{
  letrec go = \n. if n == 0 - 1 then 0 else go(n + 0) in go(x * 0) >= 0
}

export pure func hangingRequires(x: int) -> int ! {}
  requires { spin(x * 0) >= 0 }
  ensures { result == x }
{
  x
}

export pure func fine(x: int) -> int ! {}
  ensures { result == x + 1 }
{
  x + 1
}
`

// within fails the test, instead of hanging it, if f does not return.
func within(t *testing.T, f func() ExerciseRun) ExerciseRun {
	t.Helper()
	done := make(chan ExerciseRun, 1)
	go func() { done <- f() }()
	select {
	case r := <-done:
		return r
	case <-time.After(60 * time.Second):
		t.Fatal("the exerciser did not stop at its time limit")
		return ExerciseRun{}
	}
}

func wantTimeLimit(t *testing.T, r ExerciseRun) {
	t.Helper()
	if r.Violated || r.Accepted != 0 || !strings.Contains(r.Reason, "time limit") {
		t.Errorf("got %+v, want no accepted input and the time limit as the reason", r)
	}
}

func TestContractExerciser_StopsAtItsTimeLimit(t *testing.T) {
	path, file := parseTempModule(t, hangSrc)
	for name, evaluator := range map[string]bool{"vm": false, "evaluator": true} {
		t.Run(name, func(t *testing.T) {
			ex, err := NewContractExerciser(path, file, time.Second)
			if err != nil {
				t.Fatal(err)
			}
			ex.runner.executor.evaluator = evaluator

			for _, fn := range []string{"tailLoop", "wideTree", "closureLoop", "hangingRequires"} {
				r := within(t, func() ExerciseRun { return ex.ExerciseRandom(fn) })
				wantTimeLimit(t, r)
				if !strings.HasPrefix(r.Input, "x=") {
					t.Errorf("%s: input = %q, want the input it was stopped on", fn, r.Input)
				}
			}
			seven := [][]ReplayArg{{{Name: "x", Literal: &ast.Literal{Kind: ast.IntLit, Value: 7}}}}
			wantTimeLimit(t, within(t, func() ExerciseRun { return ex.ExerciseConcrete("tailLoop", seven) }))

			// The limit is per function: the next one starts afresh.
			r := within(t, func() ExerciseRun { return ex.ExerciseConcrete("fine", seven) })
			if r.Accepted != 1 || r.Reason != "" {
				t.Errorf("fine, after functions that hung: %+v, want 1 accepted input", r)
			}
		})
	}
}

// A top-level value is computed when the program is loaded, before any call.
func TestContractExerciser_StopsLoadingAtItsTimeLimit(t *testing.T) {
	path, file := parseTempModule(t, `module ex_mod

pure func spin(n: int) -> int ! {} = if n == 0 - 1 then 0 else spin(n + 0)

let stuck = spin(0)

export pure func one(x: int) -> int ! {}
  ensures { result == x + stuck - stuck }
{
  x
}

export pure func two(x: int) -> int ! {}
  ensures { result == x + stuck - stuck }
{
  x
}
`)
	ex, err := NewContractExerciser(path, file, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	// The second function gets the same answer from the failed load.
	for _, fn := range []string{"one", "two"} {
		r := within(t, func() ExerciseRun { return ex.ExerciseRandom(fn) })
		wantTimeLimit(t, r)
		if !strings.Contains(r.Reason, "top-level values") {
			t.Errorf("%s: reason = %q, want it to name the top-level values", fn, r.Reason)
		}
	}
}
