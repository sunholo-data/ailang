package testing

import (
	"strings"
	"testing"
	"time"

	"github.com/sunholo-data/ailang/internal/ast"
)

// exerciseLimit is long enough for the functions below that do end, also on a
// slow machine, and short enough to wait for.
const exerciseLimit = 2 * time.Second

func limitedExerciser(t *testing.T, src string, evaluator bool) *ContractExerciser {
	t.Helper()
	path, file := parseTempModule(t, src)
	ex, err := NewContractExerciser(path, file, exerciseLimit)
	if err != nil {
		t.Fatalf("NewContractExerciser: %v", err)
	}
	ex.runner.executor.evaluator = evaluator
	return ex
}

// ends waits for the exerciser. A run that does not stop fails the test here, and
// not after the timeout of the whole package. The exerciser runs the program on
// the goroutine that called it, so when it has returned nothing of the program is
// running any more.
func ends(t *testing.T, run func() ExerciseRun) ExerciseRun {
	t.Helper()
	done := make(chan ExerciseRun, 1)
	go func() { done <- run() }()
	select {
	case r := <-done:
		return r
	case <-time.After(30 * time.Second):
		t.Fatalf("still running long after the limit of %s", exerciseLimit)
		return ExerciseRun{}
	}
}

func wantTimeLimit(t *testing.T, r ExerciseRun) {
	t.Helper()
	if r.SkipKind != "time_limit" || r.Violated || !strings.Contains(r.Reason, "time limit of 2s") {
		t.Errorf("got %+v, want a skip that names the time limit of 2s", r)
	}
}

func intArg(name string, n int) []ReplayArg {
	return []ReplayArg{{Name: name, Literal: &ast.Literal{Kind: ast.IntLit, Value: n}}}
}

var exerciseEngines = map[string]bool{"vm": false, "evaluator": true}

// TST-INTENT-17: the exerciser stored its time limit and never read it, so a
// function that does not end hung `ailang verify --exercise`.
func TestContractExerciser_StopsAtTimeLimit(t *testing.T) {
	for _, tc := range []struct{ name, src string }{
		// hang.ail of the design (m-intent-assurance).
		{"a loop of tail calls", `module ex_mod
pure func spin(n: int) -> int ! {} = if n == 0 - 1 then 0 else spin(n + 0)
export pure func f(x: int) -> bool ! {}
  ensures { result || !result }
{ spin(x) >= 0 }
`},
		{"calls that are not tail calls", `module ex_mod
pure func slow(n: int) -> int ! {} = if n < 2 then n else slow(n - 1) + slow(n - 2)
export pure func f(x: int) -> bool ! {}
  ensures { result || !result }
{ slow(90) > x }
`},
		{"a local function", `module ex_mod
export pure func f(x: int) -> bool ! {}
  ensures { result || !result }
{ letrec spin = \n. if n == 0 - 1 then true else spin(n + 0) in spin(5) }
`},
		{"a callback of a library function", `module ex_mod
import std/list (map, length)
pure func spin(n: int) -> int ! {} = if n == 0 - 1 then 0 else spin(n + 0)
export pure func f(x: int) -> bool ! {}
  ensures { result || !result }
{ length(map(spin, [5, 6])) > x }
`},
		{"a requires clause", `module ex_mod
pure func spin(n: int) -> bool ! {} = if n == 0 - 1 then true else spin(n + 0)
export pure func f(x: int) -> int ! {}
  requires { spin(5) }
  ensures { result == x }
{ x }
`},
	} {
		for engine, evaluator := range exerciseEngines {
			t.Run(tc.name+"/"+engine, func(t *testing.T) {
				t.Parallel() // they wait for the limit
				ex := limitedExerciser(t, tc.src, evaluator)
				wantTimeLimit(t, ends(t, func() ExerciseRun { return ex.ExerciseRandom("f") }))
				wantTimeLimit(t, ends(t, func() ExerciseRun {
					return ex.ExerciseConcrete("f", [][]ReplayArg{intArg("x", 5)})
				}))
			})
		}
	}
}

// The limit is for one function: the ones after it are exercised as usual, and a
// contract that is false before the limit is still a contradiction.
func TestContractExerciser_TimeLimitIsPerFunction(t *testing.T) {
	src := `module ex_mod

pure func spin(n: int) -> int ! {} = if n == 0 - 1 then 0 else spin(n + 0)

export pure func hangs(x: int) -> int ! {}
  ensures { result == result }
{ spin(5) }

export pure func ends(x: int) -> int ! {}
  ensures { result == x }
{ x }

export pure func wrongThenHangs(x: int) -> int ! {}
  ensures { result == 1 }
{ if x == 7 then spin(5) else x }
`
	for engine, evaluator := range exerciseEngines {
		t.Run(engine, func(t *testing.T) {
			ex := limitedExerciser(t, src, evaluator)
			wantTimeLimit(t, ends(t, func() ExerciseRun { return ex.ExerciseRandom("hangs") }))
			if r := ends(t, func() ExerciseRun { return ex.ExerciseRandom("ends") }); r.Accepted != 100 || r.SkipKind != "" {
				t.Errorf("after a function that hangs: %+v, want 100 accepted", r)
			}
			r := ends(t, func() ExerciseRun {
				return ex.ExerciseConcrete("wrongThenHangs", [][]ReplayArg{intArg("x", 2), intArg("x", 7)})
			})
			if !r.Violated {
				t.Errorf("false before the hang: %+v, want a violation", r)
			}
			r = ends(t, func() ExerciseRun {
				return ex.ExerciseConcrete("wrongThenHangs", [][]ReplayArg{intArg("x", 1), intArg("x", 7)})
			})
			wantTimeLimit(t, r)
			if r.Accepted != 1 || !strings.Contains(r.Reason, "x = 7") {
				t.Errorf("got %+v, want 1 accepted input and a reason that names x = 7", r)
			}
		})
	}
}

// A top-level value is computed when the module is loaded, before any function
// runs. It is under the limit too.
func TestContractExerciser_TimeLimitOnTopLevelValue(t *testing.T) {
	src := `module ex_mod

pure func spin(n: int) -> int ! {} = if n == 0 - 1 then 0 else spin(n + 0)

let table = spin(5)

export pure func f(x: int) -> int ! {}
  ensures { result == x }
{ if x == table then x else x }
`
	for engine, evaluator := range exerciseEngines {
		t.Run(engine, func(t *testing.T) {
			t.Parallel()
			ex := limitedExerciser(t, src, evaluator)
			wantTimeLimit(t, ends(t, func() ExerciseRun { return ex.ExerciseRandom("f") }))
		})
	}
}
