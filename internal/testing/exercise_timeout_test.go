package testing

import (
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/sunholo-data/ailang/internal/ast"
)

// hangSrc has a function that never returns (design_docs/planned/v1_11_0/
// evidence/m-intent-assurance/hang.ail), next to one that does.
const hangSrc = `module ex_mod

pure func spin(n: int) -> int ! {} = if n == 0 - 1 then 0 else spin(n + 0)

export pure func hangs(x: int) -> bool ! {}
  requires { x >= 0 }
  ensures { result || !result }
{
  spin(x) >= 0
}

export pure func hangsInRequires(x: int) -> int ! {}
  requires { spin(x * x) >= 0 }
  ensures { result == x }
{
  x
}

export pure func returns(x: int) -> int ! {}
  ensures { result == x }
{
  x
}
`

const exerciseTestLimit = 300 * time.Millisecond

// inTime fails the test, instead of hanging it, if f does not return.
func inTime(t *testing.T, f func() ExerciseRun) ExerciseRun {
	t.Helper()
	done := make(chan ExerciseRun, 1)
	go func() { done <- f() }()
	select {
	case r := <-done:
		return r
	case <-time.After(30 * time.Second):
		t.Fatalf("still running long after the %v limit", exerciseTestLimit)
		return ExerciseRun{}
	}
}

func wantTimedOut(t *testing.T, r ExerciseRun) {
	t.Helper()
	if r.Violated || r.Accepted != 0 {
		t.Errorf("got %+v, want nothing accepted and no violation", r)
	}
	if !strings.Contains(r.Reason, "time limit") || !strings.Contains(r.Reason, exerciseTestLimit.String()) {
		t.Errorf("reason = %q, want it to name the %v time limit", r.Reason, exerciseTestLimit)
	}
}

// TST-INTENT-17: a function that never returns ends at the limit, on either
// engine, and its evaluation ends too.
func TestContractExerciser_TimeLimit(t *testing.T) {
	for _, engine := range []string{"vm", "evaluator"} {
		t.Run(engine, func(t *testing.T) {
			path, file := parseTempModule(t, hangSrc)
			ex, err := NewContractExerciser(path, file, exerciseTestLimit)
			if err != nil {
				t.Fatal(err)
			}
			ex.runner.executor.evaluator = engine == "evaluator"
			before := runtime.NumGoroutine()

			for _, name := range []string{"hangs", "hangsInRequires"} {
				r := inTime(t, func() ExerciseRun { return ex.ExerciseRandom(name) })
				wantTimedOut(t, r)
				// The evaluator is only counted when the VM could not run something.
				if (r.Engine == "vm") != (engine == "vm") {
					t.Errorf("%s ran on %q, want %q", name, r.Engine, engine)
				}
			}
			wantTimedOut(t, inTime(t, func() ExerciseRun {
				return ex.ExerciseConcrete("hangs", [][]ReplayArg{
					{{Name: "x", Literal: &ast.Literal{Kind: ast.IntLit, Value: 7}}},
				})
			}))

			// An evaluation left behind would still have its goroutine.
			for end := time.Now().Add(5 * time.Second); runtime.NumGoroutine() > before; time.Sleep(time.Millisecond) {
				if time.Now().After(end) {
					t.Fatalf("%d goroutines, %d before: an evaluation is still running", runtime.NumGoroutine(), before)
				}
			}

			// The limit is for one function, so the next one is not affected.
			if r := ex.ExerciseRandom("returns"); r.Violated || r.Accepted == 0 {
				t.Errorf("returns: got %+v, want accepted inputs", r)
			}
		})
	}
}

// A top-level value is computed before any input runs, and may not return either.
func TestContractExerciser_TimeLimitInTopLevelValue(t *testing.T) {
	src := strings.Replace(hangSrc, "export pure func hangs(", "let forever = spin(1)\n\nexport pure func hangs(", 1)
	for _, engine := range []string{"vm", "evaluator"} {
		t.Run(engine, func(t *testing.T) {
			path, file := parseTempModule(t, src)
			ex, err := NewContractExerciser(path, file, exerciseTestLimit)
			if err != nil {
				t.Fatal(err)
			}
			ex.runner.executor.evaluator = engine == "evaluator"
			wantTimedOut(t, inTime(t, func() ExerciseRun { return ex.ExerciseRandom("returns") }))
		})
	}
}
