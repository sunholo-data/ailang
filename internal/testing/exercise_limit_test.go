package testing

import (
	"fmt"
	"runtime"
	"strings"
	"testing"
	"time"
)

// exerciseOrFatal fails instead of hanging when a run ignores its time limit.
func exerciseOrFatal(t *testing.T, run func() ExerciseRun) ExerciseRun {
	t.Helper()
	done := make(chan ExerciseRun, 1)
	go func() { done <- run() }()
	select {
	case r := <-done:
		return r
	case <-time.After(30 * time.Second):
		t.Fatal("the run ignored its time limit")
		return ExerciseRun{}
	}
}

// TestContractExerciser_TimeLimit (TST-INTENT-17): a function that does not
// return is stopped at the limit on both engines, whichever way it loops, and
// the functions after it are still exercised.
func TestContractExerciser_TimeLimit(t *testing.T) {
	// Calls with more than 255 arguments have an instruction of their own.
	var params, args strings.Builder
	for i := range 300 {
		fmt.Fprintf(&params, ", a%d: int", i)
		fmt.Fprintf(&args, ", a%d", i)
	}
	src := `module ex_mod

pure func wide(n: int` + params.String() + `) -> int = if n == 0 - 1 then a299 else wide(n + 0` + args.String() + `)

export pure func manyArguments(x: int) -> bool
  ensures { result || not result }
{
  wide(x` + strings.Repeat(", 0", 300) + `) >= 0
}

pure func spin(n: int) -> int = if n == 0 - 1 then 0 else spin(n + 0)

pure func tree(n: int) -> int = if n <= 0 then 0 else tree(n - 1) + tree(n - 1)

export pure func tailCall(x: int) -> bool
  ensures { result || not result }
{
  spin(x) >= 0
}

export pure func localFunction(x: int) -> bool
  ensures { result || not result }
{
  letrec loop = \n. if n == 0 - 1 then 0 else loop(n + 0) in loop(x) >= 0
}

export pure func manyCalls(x: int) -> bool
  ensures { result || not result }
{
  tree(200) >= x
}

export pure func inRequires(x: int) -> int
  requires { spin(x) >= 0 }
  ensures { result == x }
{
  x
}

export pure func fine(x: int) -> int
  ensures { result == x + 1 }
{
  x + 1
}
`
	for _, engine := range []string{"vm", "evaluator"} {
		t.Run(engine, func(t *testing.T) {
			path, file := parseTempModule(t, src)
			ex, err := NewContractExerciser(path, file, time.Minute)
			if err != nil {
				t.Fatal(err)
			}
			ex.runner.executor.evaluator = engine == "evaluator"
			// First a function that ends, with time to spare: a slow machine may
			// need more than the short limit below to load the module.
			fine := func(when string) {
				t.Helper()
				ex.timeout = time.Minute
				if r := ex.ExerciseRandom("fine"); r.Violated || r.Accepted != 100 {
					t.Fatalf("fine, %s: got %+v, want 100 accepted inputs", when, r)
				}
			}
			fine("before the functions that are stopped")
			before := runtime.NumGoroutine()

			ex.timeout = 300 * time.Millisecond
			for _, name := range []string{"tailCall", "localFunction", "manyCalls", "manyArguments", "inRequires"} {
				r := exerciseOrFatal(t, func() ExerciseRun { return ex.ExerciseRandom(name) })
				if r.Violated || r.SkipKind != SkipKindTimeLimit || !strings.Contains(r.Reason, "time limit of 300ms reached") {
					t.Errorf("%s: got %+v, want SkipKind %q and a reason that names the limit", name, r, SkipKindTimeLimit)
				}
				// Only the VM and its fallback are counted, so the evaluator is "".
				if onVM := r.Engine == "vm"; onVM != (engine == "vm") {
					t.Errorf("%s ran on %q, want the %s", name, r.Engine, engine)
				}
			}

			fine("after the functions that were stopped")

			// Nothing may go on in the background.
			for deadline := time.Now().Add(5 * time.Second); runtime.NumGoroutine() > before; time.Sleep(10 * time.Millisecond) {
				if time.Now().After(deadline) {
					t.Fatalf("%d goroutines, %d before: an evaluation is still running", runtime.NumGoroutine(), before)
				}
			}
		})
	}
}

// Loading the module computes its top-level values, which may not end either.
func TestContractExerciser_TimeLimitTopLevelValue(t *testing.T) {
	path, file := parseTempModule(t, `module ex_mod

pure func spin(n: int) -> int = if n == 0 - 1 then 0 else spin(n + 0)

let stuck = spin(0)

export pure func first(x: int) -> int
  ensures { result == x }
{
  x
}

export pure func second(x: int) -> int
  ensures { result == x }
{
  x
}
`)
	ex, err := NewContractExerciser(path, file, 300*time.Millisecond)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"first", "second"} {
		r := exerciseOrFatal(t, func() ExerciseRun { return ex.ExerciseRandom(name) })
		if r.SkipKind != SkipKindTimeLimit || !strings.Contains(r.Reason, "top-level values") {
			t.Errorf("%s: got %+v, want SkipKind %q while loading", name, r, SkipKindTimeLimit)
		}
	}
}
