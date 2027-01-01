package testing

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/sunholo-data/ailang/internal/ast"
)

// TestContractExerciser_TimeLimit_TST_INTENT_17 verifies that ContractExerciser
// honors its timeout on both the bytecode VM and the tree-walking evaluator,
// actually stops the evaluation (leaving no background goroutine running), and
// keeps the exerciser usable for subsequent functions in the same module.
func TestContractExerciser_TimeLimit_TST_INTENT_17(t *testing.T) {
	hangSrc := `module hang

pure func spin(n: int) -> int ! {} = if n == 0 - 1 then 0 else spin(n + 0)

export pure func f(x: int) -> bool ! {}
  ensures { result || !result }
{
  spin(x) >= 0
}

export pure func narrowHang(x: int) -> bool ! {}
  requires { x >= 10000 }
  ensures { result || !result }
{
  spin(x) >= 0
}

export pure func ok(x: int) -> int ! {}
  ensures { result == x + 1 }
{
  x + 1
}
`
	for _, tc := range []struct {
		name      string
		evaluator bool
	}{
		{name: "vm", evaluator: false},
		{name: "evaluator", evaluator: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path, file := parseTempModule(t, hangSrc)
			limit := 150 * time.Millisecond
			ex, err := NewContractExerciser(path, file, limit)
			if err != nil {
				t.Fatalf("NewContractExerciser: %v", err)
			}
			ex.runner.executor.evaluator = tc.evaluator

			beforeGoroutines := runtime.NumGoroutine()

			start := time.Now()
			run := ex.ExerciseRandom("f")
			elapsed := time.Since(start)

			if elapsed > 2*time.Second {
				t.Fatalf("ExerciseRandom(f) took %v, expected close to %v", elapsed, limit)
			}
			if !run.TimedOut {
				t.Fatalf("ExerciseRandom(f): TimedOut=false, want true (run=%+v)", run)
			}
			if run.SkipKind != SkipKindTimeout {
				t.Errorf("ExerciseRandom(f): SkipKind=%q, want %q", run.SkipKind, SkipKindTimeout)
			}
			if !strings.Contains(run.Reason, "timed out") {
				t.Errorf("ExerciseRandom(f): Reason=%q, want 'timed out'", run.Reason)
			}
			if run.Violated {
				t.Errorf("ExerciseRandom(f): Violated=true, want false")
			}

			// ExerciseConcrete must also stop within the time limit.
			start = time.Now()
			cRun := ex.ExerciseConcrete("narrowHang", [][]ReplayArg{
				{{Name: "x", Literal: &ast.Literal{Kind: ast.IntLit, Value: int64(10000)}}},
			})
			elapsed = time.Since(start)
			if elapsed > 2*time.Second {
				t.Fatalf("ExerciseConcrete(narrowHang) took %v, expected close to %v", elapsed, limit)
			}
			if !cRun.TimedOut || cRun.SkipKind != SkipKindTimeout || !strings.Contains(cRun.Reason, "timed out") {
				t.Errorf("ExerciseConcrete(narrowHang): got %+v, want TimedOut/timeout", cRun)
			}

			// A healthy function in the same module must still exercise cleanly.
			okRun := ex.ExerciseRandom("ok")
			if okRun.TimedOut || okRun.Violated || okRun.Accepted != 100 {
				t.Errorf("ExerciseRandom(ok) after timeout: got %+v, want Accepted=100", okRun)
			}

			// Verify no background evaluation goroutines were leaked.
			leaked := true
			for range 20 {
				runtime.GC()
				runtime.Gosched()
				if runtime.NumGoroutine() <= beforeGoroutines {
					leaked = false
					break
				}
				time.Sleep(10 * time.Millisecond)
			}
			if leaked {
				t.Errorf("goroutine leak after timed-out exercise: before=%d after=%d", beforeGoroutines, runtime.NumGoroutine())
			}
		})
	}
}

// TestContractExerciser_HangEvidenceFixture verifies the committed evidence
// fixture from M-INTENT-ASSURANCE directly.
func TestContractExerciser_HangEvidenceFixture(t *testing.T) {
	fixture := filepath.Join("..", "..", "design_docs", "planned", "v1_11_0", "evidence", "m-intent-assurance", "hang.ail")
	src, err := os.ReadFile(fixture)
	if err != nil {
		t.Fatalf("read fixture %s: %v", fixture, err)
	}
	path, file := parseTempModule(t, string(src))
	limit := 150 * time.Millisecond
	ex, err := NewContractExerciser(path, file, limit)
	if err != nil {
		t.Fatalf("NewContractExerciser: %v", err)
	}
	start := time.Now()
	run := ex.ExerciseRandom("f")
	elapsed := time.Since(start)
	if elapsed > 2*time.Second {
		t.Fatalf("hang.ail took %v, expected close to %v", elapsed, limit)
	}
	if !run.TimedOut || run.SkipKind != SkipKindTimeout {
		t.Fatalf("hang.ail: got %+v, want TimedOut=true SkipKind=%q", run, SkipKindTimeout)
	}
}

// TestWitnessReplayer_TimeLimitStopsEvaluation verifies that WitnessReplayer
// stops a non-terminating evaluation cleanly without leaking a goroutine.
func TestWitnessReplayer_TimeLimitStopsEvaluation(t *testing.T) {
	src := `module replay_hang

pure func spin(n: int) -> int ! {} = if n == 0 - 1 then 0 else spin(n + 0)

export pure func f(x: int) -> bool ! {}
  ensures { result || !result }
{
  spin(x) >= 0
}
`
	path, file := parseTempModule(t, src)
	limit := 150 * time.Millisecond
	w := NewWitnessReplayer(path, file, limit)

	beforeGoroutines := runtime.NumGoroutine()
	start := time.Now()
	violated, held, detail := w.ReplayStatus("f", []ReplayArg{
		{Name: "x", Literal: &ast.Literal{Kind: ast.IntLit, Value: int64(5)}},
	})
	elapsed := time.Since(start)
	if elapsed > 2*time.Second {
		t.Fatalf("ReplayStatus took %v, expected close to %v", elapsed, limit)
	}
	if violated || held {
		t.Fatalf("ReplayStatus = (violated=%v, held=%v, %q), want (false, false)", violated, held, detail)
	}
	if !strings.Contains(detail, "did not finish within") {
		t.Errorf("detail = %q, want 'did not finish within'", detail)
	}

	leaked := true
	for range 20 {
		runtime.GC()
		runtime.Gosched()
		if runtime.NumGoroutine() <= beforeGoroutines {
			leaked = false
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if leaked {
		t.Errorf("goroutine leak after timed-out ReplayStatus: before=%d after=%d", beforeGoroutines, runtime.NumGoroutine())
	}
}
