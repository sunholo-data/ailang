package smt_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sunholo-data/ailang/internal/ast"
	"github.com/sunholo-data/ailang/internal/pipeline"
	"github.com/sunholo-data/ailang/internal/smt"
	"github.com/sunholo-data/ailang/internal/types"
)

func compileForExercise(t *testing.T, code string) (pipeline.Result, map[string]smt.VerifyModule) {
	t.Helper()
	filename := filepath.Join(t.TempDir(), "exercise_narrow.ail")
	if err := os.WriteFile(filename, []byte(code), 0o600); err != nil {
		t.Fatal(err)
	}
	res, err := pipeline.Run(pipeline.Config{DryLink: true, RelaxModules: true}, pipeline.Source{
		Code:     code,
		Filename: filename,
	})
	if err != nil {
		t.Fatalf("pipeline.Run: %v", err)
	}
	if len(res.Errors) > 0 {
		t.Fatalf("compile errors: %v", res.Errors)
	}
	mods := make(map[string]smt.VerifyModule, len(res.Modules))
	for k, m := range res.Modules {
		if m == nil {
			continue
		}
		coreTI, _ := m.CoreTI.(types.CoreTypeInfo)
		mods[k] = smt.VerifyModule{File: m.File, Core: m.Core, CoreTI: coreTI}
	}
	return res, mods
}

// TestSatisfyingInputs_NarrowRequires verifies that Z3 synthesizes distinct
// concrete inputs for a requires clause that random generators cannot hit.
func TestSatisfyingInputs_NarrowRequires(t *testing.T) {
	if !smt.Z3Available() {
		t.Skip("Z3 not available")
	}
	src := `module exercise_narrow

export pure func onlyBig(x: int) -> int
  requires { x >= 10000 && x <= 10005 }
  ensures { result >= 10000 }
{
  x
}

export pure func impossible(x: int) -> int
  requires { x > 0 && x < 0 }
  ensures { result == 999 }
{
  x
}

export pure func pairRel(x: int, y: int) -> int
  requires { x >= 5000 && x <= 5010 && y == x + 7 }
  ensures { result == 7 }
{
  y - x
}
`
	res, mods := compileForExercise(t, src)
	opts := smt.VerifyOptions{
		CoreTI:  res.Artifacts.CoreTI,
		Timeout: 5 * time.Second,
	}

	t.Run("finite_narrow_range", func(t *testing.T) {
		inputs, reason := smt.SatisfyingInputs(res.Artifacts.Core, res.Artifacts.AST, mods, opts, "onlyBig", 10)
		if len(inputs) != 6 {
			t.Fatalf("got %d inputs (reason=%q), want all 6 values in [10000,10005]", len(inputs), reason)
		}
		seen := map[int]bool{}
		for _, args := range inputs {
			if len(args) != 1 || args[0].Name != "x" {
				t.Fatalf("unexpected args: %+v", args)
			}
			lit, ok := args[0].Literal.(*ast.Literal)
			if !ok {
				t.Fatalf("expected *ast.Literal, got %T", args[0].Literal)
			}
			v, ok := lit.Value.(int)
			if !ok {
				t.Fatalf("expected int value, got %T (%v)", lit.Value, lit.Value)
			}
			if v < 10000 || v > 10005 {
				t.Errorf("value %d outside [10000, 10005]", v)
			}
			if seen[v] {
				t.Errorf("duplicate value %d", v)
			}
			seen[v] = true
		}
	})

	t.Run("unsatisfiable_requires", func(t *testing.T) {
		inputs, reason := smt.SatisfyingInputs(res.Artifacts.Core, res.Artifacts.AST, mods, opts, "impossible", 10)
		if len(inputs) != 0 {
			t.Fatalf("got %d inputs for unsatisfiable requires, want 0", len(inputs))
		}
		if !strings.Contains(reason, "unsatisfiable") {
			t.Fatalf("reason = %q, want mention of unsatisfiable", reason)
		}
	})

	t.Run("multi_param_relation", func(t *testing.T) {
		inputs, reason := smt.SatisfyingInputs(res.Artifacts.Core, res.Artifacts.AST, mods, opts, "pairRel", 5)
		if len(inputs) != 5 {
			t.Fatalf("got %d inputs (reason=%q), want 5", len(inputs), reason)
		}
		for _, args := range inputs {
			if len(args) != 2 {
				t.Fatalf("expected 2 args, got %d", len(args))
			}
			x := args[0].Literal.(*ast.Literal).Value.(int)
			y := args[1].Literal.(*ast.Literal).Value.(int)
			if x < 5000 || x > 5010 || y != x+7 {
				t.Errorf("pair (%d, %d) violates requires", x, y)
			}
		}
	})
}
