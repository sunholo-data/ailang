package testing

import (
	"strings"
	"testing"
)

// effectfulClusterSource covers the three shapes the live purity gate must
// tell apart:
//   - work -> logIt, both ! {IO}: an effectful function with an effectful
//     dependency (rejected);
//   - selfEff, ! {IO}, no dependencies (rejected);
//   - answer, pure, whose dependency closure holds the effectful render only as
//     a stored record field it never calls (accepted: the shape of
//     examples/runnable/explicit_empty_callback_contracts.ail);
//   - anyEffect, whose row variable is not a demand (accepted);
//   - usesHelper -> helper, both pure (accepted, the plain positive control).
const effectfulClusterSource = `module effectful_cluster

import std/io (println)

func logIt(x: int) -> int ! {IO} {
  println("logging");
  x
}

func work(x: int) -> int ! {IO}
  tests [ (1, 1) ] {
  logIt(x)
}

func selfEff(x: int) -> int ! {IO}
  tests [ (3, 3) ] {
  println("self");
  x
}

type Hooks = { probe: (int) -> int ! {}, render: (int) -> int ! {IO} }

pure func inc(x: int) -> int = x + 1
func render(x: int) -> int ! {IO} = { println("stored callback invoked"); x }
pure func build() -> Hooks = {probe: inc, render: render}

pure func answer() -> int
  tests [ ((), 42) ] {
  let h = build();
  h.probe(41)
}

func anyEffect(x: int) -> int ! {e}
  tests [ (4, 4) ] { x }

pure func helper(x: int) -> int { x + 1 }

pure func usesHelper(x: int) -> int
  tests [ (1, 2) ] {
  helper(x)
}
`

// TestRunner_EffectfulInlineTestReportsPurityError checks the caller side:
// the runner reports the purity rejection as the test's failure instead of
// swallowing it and falling back to a harness that dies on a missing
// capability, and pure functions still pass.
func TestRunner_EffectfulInlineTestReportsPurityError(t *testing.T) {
	result := runInlineTestsOnSource(t, effectfulClusterSource)

	byName := map[string]TestResult{}
	for _, tr := range result.Tests {
		byName[tr.Name] = tr
	}
	for _, fn := range []string{"work", "selfEff"} {
		tr, ok := byName[fn+"_test_1"]
		if !ok {
			t.Fatalf("missing result for %s_test_1; have %v", fn, byName)
		}
		if tr.Status != StatusFail || !strings.Contains(tr.Error, "cannot test '"+fn+"': it has effects [IO]") {
			t.Errorf("%s_test_1: status=%v error=%q, want FAIL naming the purity rejection", fn, tr.Status, tr.Error)
		}
		if strings.Contains(tr.Error, "requires capability") {
			t.Errorf("%s_test_1: error still comes from the capability-less harness: %q", fn, tr.Error)
		}
	}
	for _, name := range []string{"usesHelper_test_1", "answer_test_1", "anyEffect_test_1"} {
		if tr := byName[name]; tr.Status != StatusPass {
			t.Errorf("%s: status=%v error=%q, want PASS", name, tr.Status, tr.Error)
		}
	}
}

// #3028: this input avoids IO, but the runner checks the declaration first.
func TestInlineTestUnusedEffectExplainsMigration(t *testing.T) {
	result := runInlineTestsOnSource(t, `module unused_effect
import std/io (println)

func maybeLog(loud: bool) -> bool ! {IO}
  tests [(false, true)] {
  if loud then { println("hello"); true } else true
}
`)
	if len(result.Tests) != 1 || result.Tests[0].Status != StatusFail {
		t.Fatalf("expected one rejected inline test, got %+v", result.Tests)
	}
	msg := result.Tests[0].Error
	for _, want := range []string{"effects [IO]", "before running", "pure helper"} {
		if !strings.Contains(msg, want) {
			t.Errorf("missing %q in %q", want, msg)
		}
	}
}
