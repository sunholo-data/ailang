package pipeline

import (
	"fmt"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/types"
)

// M-TYPECHECK-ANNOTATED-SCC-BUDGET deterministic step-budget regression tests.
// Uses types.CountTypeCheckSteps (no wall-clock sleeps) so step bounds are
// hardware-independent and reproducible on every machine.

func measureTypeCheckSteps(t *testing.T, name, src string) uint64 {
	t.Helper()
	var checkErr error
	steps := types.CountTypeCheckSteps(name, func() {
		checkErr = checkModules(t, map[string]string{"main.ail": src})
	})
	if checkErr != nil {
		t.Fatalf("%s failed to type-check: %v", name, checkErr)
	}
	return steps
}

// buildAnnotatedCycleSource constructs a 6-function module where every function
// has a full explicit signature and a realistic body with several local lets.
// When cyclic is true, f0 -> f1 -> f2 -> f3 -> f4 -> f5 -> f0 forms a single
// 6-member SCC; when cyclic is false, f5 returns a base value (6 separate lets).
func buildAnnotatedCycleSource(cyclic bool) string {
	var b strings.Builder
	b.WriteString("module main\n\n")
	for i := 0; i < 6; i++ {
		next := (i + 1) % 6
		var callExpr string
		if i == 5 && !cyclic {
			callExpr = "acc"
		} else {
			callExpr = fmt.Sprintf("f%d(n - 1, s5)", next)
		}
		fmt.Fprintf(&b, `export pure func f%d(n: int, acc: string) -> string {
  if n <= 0 then acc else {
    let s1 = "${acc}:${show(n)}";
    let s2 = "${s1}-a";
    let s3 = "${s2}-b";
    let s4 = "${s3}-c";
    let s5 = "${s4}-d";
    %s
  }
}

`, i, callExpr)
	}
	b.WriteString("export func main() -> string { f0(3, \"start\") }\n")
	return b.String()
}

// buildEffectfulAnnotatedCycleSource constructs a 6-function mutually-recursive
// cycle where every function carries an explicit `! {IO}` effect annotation.
func buildEffectfulAnnotatedCycleSource(cyclic bool) string {
	var b strings.Builder
	b.WriteString("module main\nimport std/io (println)\n\n")
	for i := 0; i < 6; i++ {
		next := (i + 1) % 6
		var callExpr string
		if i == 5 && !cyclic {
			callExpr = "acc"
		} else {
			callExpr = fmt.Sprintf("f%d(n - 1, s3)", next)
		}
		fmt.Fprintf(&b, `export func f%d(n: int, acc: string) -> string ! {IO} {
  if n <= 0 then acc else {
    let s1 = "${acc}:${show(n)}";
    let s2 = "${s1}-x";
    let s3 = "${s2}-y";
    println(s3);
    %s
  }
}

`, i, callExpr)
	}
	b.WriteString("export func main() -> string ! {IO} { f0(3, \"start\") }\n")
	return b.String()
}

// buildLetChainSource constructs a function with n sequential let bindings.
func buildLetChainSource(n int) string {
	var b strings.Builder
	b.WriteString("module main\n\nexport pure func chain(x: int) -> int {\n")
	b.WriteString("  let v0 = x + 1;\n")
	for i := 1; i < n; i++ {
		fmt.Fprintf(&b, "  let v%d = v%d + %d;\n", i, i-1, i)
	}
	fmt.Fprintf(&b, "  v%d\n}\n", n-1)
	return b.String()
}

// buildInterpSource constructs a fmtNum-shaped function with 4 multi-part
// string interpolations.
func buildInterpSource() string {
	return `module main

export pure func fmtNum(sign: string, whole: int, frac: int) -> string {
  let a = "${sign}${show(whole)}.${show(frac)}";
  let b = "${sign}${show(whole)}.${show(frac)}";
  let c = "${sign}${show(whole)}.${show(frac)}";
  let d = "${sign}${show(whole)}.${show(frac)}";
  "${a},${b},${c},${d}"
}
`
}

func TestTypeCheckSteps_AnnotatedSCCAndIncrementalBudget(t *testing.T) {
	t.Run("annotated_6func_scc", func(t *testing.T) {
		nonCyclic := measureTypeCheckSteps(t, "non_cyclic_6", buildAnnotatedCycleSource(false))
		cyclic := measureTypeCheckSteps(t, "cyclic_6", buildAnnotatedCycleSource(true))
		ratio := float64(cyclic) / float64(nonCyclic)
		t.Logf("6-func annotated pure SCC: nonCyclic=%d cyclic=%d ratio=%.2fx", nonCyclic, cyclic, ratio)
		if ratio > 1.25 {
			t.Fatalf("annotated 6-func SCC ratio = %.2fx (cyclic=%d, nonCyclic=%d); want <= 1.25x", ratio, cyclic, nonCyclic)
		}
		// Pre-fix baseline was 29,642 steps; keep a firm regression ceiling.
		if cyclic > 6000 {
			t.Fatalf("annotated 6-func SCC steps = %d; want <= 6000 (pre-fix baseline was 29642)", cyclic)
		}
	})

	t.Run("annotated_6func_effectful_scc", func(t *testing.T) {
		nonCyclic := measureTypeCheckSteps(t, "non_cyclic_io_6", buildEffectfulAnnotatedCycleSource(false))
		cyclic := measureTypeCheckSteps(t, "cyclic_io_6", buildEffectfulAnnotatedCycleSource(true))
		ratio := float64(cyclic) / float64(nonCyclic)
		t.Logf("6-func annotated IO SCC: nonCyclic=%d cyclic=%d ratio=%.2fx", nonCyclic, cyclic, ratio)
		if ratio > 1.25 {
			t.Fatalf("annotated 6-func IO SCC ratio = %.2fx (cyclic=%d, nonCyclic=%d); want <= 1.25x", ratio, cyclic, nonCyclic)
		}
	})

	t.Run("pure_annotated_scc_undeclared_effect_still_rejected", func(t *testing.T) {
		// Soundness guard: if a member of an optimistically-pure annotated SCC
		// performs an undeclared IO effect, the checker MUST fall back and
		// reject the module rather than silently trusting the pure assumption.
		src := `module main
import std/io (println)

export pure func a(n: int) -> int {
  if n <= 0 then 0 else b(n - 1)
}

export pure func b(n: int) -> int {
  println("leak");
  if n <= 0 then 0 else a(n - 1)
}
`
		err := checkModules(t, map[string]string{"main.ail": src})
		if err == nil {
			t.Fatal("expected undeclared IO effect in pure annotated mutual cycle to be rejected, got nil")
		}
	})

	t.Run("let_chain_linearity", func(t *testing.T) {
		s10 := measureTypeCheckSteps(t, "let_10", buildLetChainSource(10))
		s40 := measureTypeCheckSteps(t, "let_40", buildLetChainSource(40))
		ratio := float64(s40) / float64(s10)
		t.Logf("let chain: 10-let=%d 40-let=%d ratio=%.2fx", s10, s40, ratio)
		if ratio >= 5.5 {
			t.Fatalf("40-let / 10-let step ratio = %.2fx (s40=%d, s10=%d); want < 5.5x (linear)", ratio, s40, s10)
		}
		// Pre-fix baseline was 1,966 steps.
		if s40 > 500 {
			t.Fatalf("40-let steps = %d; want <= 500 (pre-fix baseline was 1966)", s40)
		}
	})

	t.Run("string_interpolation_chain", func(t *testing.T) {
		steps := measureTypeCheckSteps(t, "fmtNum_interp", buildInterpSource())
		t.Logf("fmtNum 4-interp: steps=%d", steps)
		// Pre-fix baseline was 5,723 steps.
		if steps > 1500 {
			t.Fatalf("fmtNum 4-interp steps = %d; want <= 1500 (pre-fix baseline was 5723)", steps)
		}
	})
}
