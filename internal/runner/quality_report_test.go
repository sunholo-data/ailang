package runner

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/pipeline"
)

func TestAnalyzeBytecodeQuality_PUB032_PUB040_And_TakeAfterFlatMap(t *testing.T) {
	src := `module perf_probe

import std/list (flatMap, take)
import std/io (println)

-- Linear non-tail self-recursion: must be flagged by PUB040.
export pure func sumNonTail(xs: [int]) -> int =
  match xs {
    [] => 0,
    x :: rest => x + sumNonTail(rest)
  }

-- Tail-recursive accumulator: must NOT be flagged by PUB040.
export pure func sumTail(xs: [int], acc: int) -> int =
  match xs {
    [] => acc,
    x :: rest => sumTail(rest, acc + x)
  }

-- Branching recursion (2 self-calls): must NOT be flagged by PUB040 (D3 guard).
export pure func fibBranching(n: int) -> int =
  if n <= 1 then n else fibBranching(n - 1) + fibBranching(n - 2)

-- Effectful recursion with @limit: non-replaceable frame cannot use OpTailCall,
-- so PUB040 must NOT falsely flag it.
export func boundedEffectLoop(n: int) -> () ! {IO @limit=5} =
  if n <= 0 then () else {
    println("step")
    boundedEffectLoop(n - 1)
  }

-- Pipeline perf warning: take after flatMap must surface as LIST_TAKE_AFTER_FLATMAP.
export pure func eagerTake(xs: [int]) -> [int] =
  take(3, flatMap(\x. [x, x + 1], xs))
`

	dir := t.TempDir()
	path := filepath.Join(dir, "perf_probe.ail")
	if err := os.WriteFile(path, []byte(src), 0644); err != nil {
		t.Fatal(err)
	}

	res, err := pipeline.Run(pipeline.Config{
		DryLink:      true,
		RelaxModules: true,
	}, pipeline.Source{
		Code:     src,
		Filename: path,
	})
	if err != nil {
		t.Fatalf("pipeline.Run: %v", err)
	}
	if len(res.Errors) > 0 {
		t.Fatalf("pipeline errors: %v", res.Errors)
	}

	q, err := AnalyzeBytecodeQuality(res)
	if err != nil {
		t.Fatalf("AnalyzeBytecodeQuality: %v", err)
	}

	// PUB032: pure numeric functions should be classified for kernel eligibility.
	totalKernels := len(q.KernelEligible) + len(q.KernelRefused)
	if totalKernels == 0 {
		t.Fatalf("expected non-zero kernel eligibility total, got 0")
	}
	if len(q.KernelEligible) == 0 {
		t.Errorf("expected at least 1 kernel-eligible function (e.g. sumTail/fibBranching), refused=%v", q.KernelRefused)
	}
	if len(q.KernelRefused) == 0 {
		t.Errorf("expected at least 1 kernel-refused function (e.g. boundedEffectLoop), eligible=%v", q.KernelEligible)
	}

	// PUB040: only sumNonTail should be flagged as linear non-tail self-recursion.
	nonTailFuncs := map[string]bool{}
	for _, f := range q.NonTailLinear {
		nonTailFuncs[f.Function] = true
	}
	if !nonTailFuncs["sumNonTail"] {
		t.Errorf("expected PUB040 finding for sumNonTail, got %+v", q.NonTailLinear)
	}
	if nonTailFuncs["sumTail"] {
		t.Errorf("sumTail is tail-recursive and must not be flagged: %+v", q.NonTailLinear)
	}
	if nonTailFuncs["fibBranching"] {
		t.Errorf("fibBranching has 2 self-call sites (branching) and must not be flagged: %+v", q.NonTailLinear)
	}
	if nonTailFuncs["boundedEffectLoop"] {
		t.Errorf("boundedEffectLoop holds a non-replaceable @limit frame and must not be flagged: %+v", q.NonTailLinear)
	}

	// PUB041: pipeline LIST_TAKE_AFTER_FLATMAP warning must be forwarded.
	foundFlatMap := false
	for _, w := range q.PipelinePerfWarnings {
		if strings.Contains(w.Reason, "LIST_TAKE_AFTER_FLATMAP") {
			foundFlatMap = true
		}
	}
	if !foundFlatMap {
		t.Errorf("expected LIST_TAKE_AFTER_FLATMAP in PipelinePerfWarnings, got %+v", q.PipelinePerfWarnings)
	}
}
