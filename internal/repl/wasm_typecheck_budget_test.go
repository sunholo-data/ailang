package repl

import (
	"errors"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/types"
)

func TestModuleRegistry_StepBudgetDeterministicAndEnforced(t *testing.T) {
	origSteps := types.WasmTypeCheckStepBudget()
	origWall := types.WasmTypeCheckBudget()
	t.Cleanup(func() {
		types.SetWasmTypeCheckStepBudget(origSteps)
		_ = types.SetWasmTypeCheckBudget(origWall)
	})

	if origWall != 0 {
		t.Fatalf("DefaultWasmTypeCheckBudget = %s; want 0 (wall-clock disabled by default)", origWall)
	}

	const src = `module demo/calc
type Expr = Num(int) | Add(Expr, Expr)
export pure func evalExpr(e: Expr) -> int {
  match e {
    Num(n) => n,
    Add(a, b) => evalExpr(a) + evalExpr(b)
  }
}
export pure func sample() -> int = evalExpr(Add(Num(20), Num(22)))
`

	// Normal module succeeds well within the default deterministic step budget,
	// and two runs produce the exact same step count.
	var steps1, steps2 uint64
	var loadErr1, loadErr2 error
	steps1, _ = types.WithWasmTypeCheckGuard("demo/calc", func() {
		reg := NewModuleRegistry()
		_, loadErr1 = reg.LoadModule("demo/calc", src)
	})
	if loadErr1 != nil {
		t.Fatalf("normal module failed under default step budget (%d): %v", types.DefaultWasmTypeCheckStepBudget, loadErr1)
	}
	steps2, _ = types.WithWasmTypeCheckGuard("demo/calc", func() {
		reg := NewModuleRegistry()
		_, loadErr2 = reg.LoadModule("demo/calc", src)
	})
	if loadErr2 != nil {
		t.Fatalf("second load failed under default step budget: %v", loadErr2)
	}
	if steps1 == 0 {
		t.Fatal("expected non-zero deterministic type-check step count")
	}
	if steps1 != steps2 {
		t.Fatalf("type-check step count is non-deterministic: run1=%d run2=%d", steps1, steps2)
	}
	if steps1 >= types.DefaultWasmTypeCheckStepBudget {
		t.Fatalf("normal module consumed %d steps, expected well under %d", steps1, types.DefaultWasmTypeCheckStepBudget)
	}

	// Exceeding a tiny configured step budget fails cleanly with
	// WasmTypeCheckerBudgetExceededError and does not register the module.
	types.SetWasmTypeCheckStepBudget(5)
	reg := NewModuleRegistry()
	var tinyErr error
	types.WithWasmTypeCheckGuard("demo/calc", func() {
		_, tinyErr = reg.LoadModule("demo/calc", src)
	})
	if tinyErr == nil {
		t.Fatal("expected step budget exceeded error for 5-step budget, got nil")
	}
	var budgetErr types.WasmTypeCheckerBudgetExceededError
	if !errors.As(tinyErr, &budgetErr) {
		t.Fatalf("expected WasmTypeCheckerBudgetExceededError, got %T: %v", tinyErr, tinyErr)
	}
	if !budgetErr.ByStep {
		t.Fatalf("expected ByStep=true, got %+v", budgetErr)
	}
	if !strings.Contains(tinyErr.Error(), "step budget exceeded") {
		t.Fatalf("expected step budget message, got: %v", tinyErr)
	}
	if _, ok := reg.GetModule("demo/calc"); ok {
		t.Fatal("module whose type-check exceeded step budget must not be registered")
	}
}
