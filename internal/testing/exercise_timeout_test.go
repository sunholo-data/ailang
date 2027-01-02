package testing

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/sunholo-data/ailang/internal/ast"
)

// hangingModule has one function for each way a call is made, each of which
// never returns, and ok, which does.
func hangingModule() string {
	params, args, xs := make([]string, 300), make([]string, 300), make([]string, 300)
	for i := range params {
		params[i], args[i], xs[i] = fmt.Sprintf("p%d: int", i), fmt.Sprintf("p%d", i), "x"
	}
	return `module ex_mod

import std/list (map, length)

pure func spin(n: int) -> int = if n == 0 - 1 then 0 else spin(n + 0)

pure func grow(n: int) -> int = if n <= 0 then 0 else grow(n - 1) + grow(n - 1)

pure func wide(` + strings.Join(params, ", ") + `) -> int = wide(` + strings.Join(args, ", ") + `)

export pure func tailCall(x: int) -> bool
  ensures { result || !result }
{
  spin(if x < 0 then 0 else x) >= 0
}

export pure func nestedCalls(x: int) -> bool
  ensures { result || !result }
{
  grow(80) >= x
}

export pure func localFunction(x: int) -> bool
  ensures { result || !result }
{
  letrec go = \n. go(n + 0) in go(x) >= 0
}

export pure func inCallback(x: int) -> bool
  ensures { result || !result }
{
  length(map(\y. spin(y), [1, 2, 3])) >= x
}

export pure func manyParameters(x: int) -> bool
  ensures { result || !result }
{
  wide(` + strings.Join(xs, ", ") + `) >= 0
}

export pure func inRequires(x: int) -> bool
  requires { spin(if x < 0 then 0 else x) >= 0 }
  ensures { result || !result }
{
  true
}

export pure func sometimes(x: int) -> bool
  ensures { result || !result }
{
  if x > 90 then spin(x) >= 0 else true
}

export pure func ok(x: int) -> int
  ensures { result == x + 1 }
{
  x + 1
}
`
}

// returns fails the test if f is still running after a time no limit below is
// near, so that a hang is a failure and not the end of the test binary.
func returns[T any](t *testing.T, f func() T) T {
	t.Helper()
	res, ok := withTimeout(30*time.Second, f)
	if !ok {
		t.Fatal("still running long after the time limit")
	}
	return res
}

// TestContractExerciser_StopsAtTimeLimit (TST-INTENT-17): a function that never
// returns is stopped at the limit, on both engines and however it loops. The
// calls below return on the goroutine that evaluates, so nothing runs on.
func TestContractExerciser_StopsAtTimeLimit(t *testing.T) {
	path, file := parseTempModule(t, hangingModule())
	for _, evaluator := range []bool{false, true} {
		engine := map[bool]string{false: "vm", true: "evaluator"}[evaluator]
		t.Run(engine, func(t *testing.T) {
			ex, err := NewContractExerciser(path, file, 300*time.Millisecond)
			if err != nil {
				t.Fatal(err)
			}
			ex.runner.executor.evaluator = evaluator

			for _, name := range []string{"tailCall", "nestedCalls", "localFunction", "inCallback", "manyParameters", "inRequires"} {
				t.Run(name, func(t *testing.T) {
					r := returns(t, func() ExerciseRun { return ex.ExerciseRandom(name) })
					if !r.TimedOut || r.Violated || r.Accepted != 0 {
						t.Errorf("got %+v, want TimedOut, nothing accepted", r)
					}
					// A run told to use the evaluator counts no engine.
					if !evaluator && r.Engine != "vm" {
						t.Errorf("ran on %q, want the VM", r.Engine)
					}
					if !strings.Contains(r.Reason, "time limit of 300ms") || !strings.Contains(r.Reason, "x=") {
						t.Errorf("reason = %q, want the limit and the input", r.Reason)
					}
				})
			}

			t.Run("after_some_inputs", func(t *testing.T) {
				r := returns(t, func() ExerciseRun { return ex.ExerciseRandom("sometimes") })
				if !r.TimedOut || r.Accepted == 0 {
					t.Fatalf("got %+v, want TimedOut after some accepted inputs", r)
				}
				if want := fmt.Sprintf("%d passed before", r.Accepted); !strings.Contains(r.Reason, want) {
					t.Errorf("reason = %q, want %q", r.Reason, want)
				}
			})

			t.Run("concrete_input", func(t *testing.T) {
				r := returns(t, func() ExerciseRun {
					return ex.ExerciseConcrete("tailCall", [][]ReplayArg{
						{{Name: "x", Literal: &ast.Literal{Kind: ast.IntLit, Value: 7}}},
					})
				})
				if !r.TimedOut || r.Accepted != 0 || !strings.Contains(r.Reason, "x = 7") {
					t.Errorf("got %+v, want TimedOut on x = 7", r)
				}
			})

			t.Run("next_function_still_runs", func(t *testing.T) {
				ex.timeout = time.Minute // not a test of how fast this machine is
				r := returns(t, func() ExerciseRun { return ex.ExerciseRandom("ok") })
				if r.TimedOut || r.Violated || r.Accepted != 100 {
					t.Errorf("got %+v, want 100 accepted inputs", r)
				}
			})
		})
	}
}

// A top-level value is computed before any function runs, so one that never ends
// must not hang the command either. It stops every function of the module.
func TestContractExerciser_TopLevelValueStopsAtTimeLimit(t *testing.T) {
	path, file := parseTempModule(t, `module ex_mod

pure func spin(n: int) -> int = if n == 0 - 1 then 0 else spin(n + 0)

let never = spin(1)

export pure func f(x: int) -> int
  ensures { result == x }
{
  x
}

export pure func g(x: int) -> int
  ensures { result == x }
{
  x
}
`)
	for _, evaluator := range []bool{false, true} {
		t.Run(map[bool]string{false: "vm", true: "evaluator"}[evaluator], func(t *testing.T) {
			ex, err := NewContractExerciser(path, file, 300*time.Millisecond)
			if err != nil {
				t.Fatal(err)
			}
			ex.runner.executor.evaluator = evaluator
			for _, name := range []string{"f", "g"} {
				r := returns(t, func() ExerciseRun { return ex.ExerciseRandom(name) })
				if !r.TimedOut || r.Accepted != 0 || !strings.Contains(r.Reason, "time limit of 300ms") {
					t.Errorf("%s: got %+v, want TimedOut", name, r)
				}
			}
		})
	}
}

// No limit is no limit: the exerciser must not stop at once.
func TestContractExerciser_ZeroTimeoutIsNoLimit(t *testing.T) {
	path, file := parseTempModule(t, hangingModule())
	ex, err := NewContractExerciser(path, file, 0)
	if err != nil {
		t.Fatal(err)
	}
	if r := ex.ExerciseRandom("ok"); r.TimedOut || r.Accepted != 100 {
		t.Errorf("got %+v, want 100 accepted inputs", r)
	}
}
