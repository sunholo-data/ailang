package pkg

import (
	"strings"
	"testing"
)

func TestSummarizeKernelRefusals_GroupsAndSortsDeterministically(t *testing.T) {
	refused := map[string]string{
		"pkg/m.rk4Solve":   "line 12: stmt.Lambda",
		"pkg/m.rk4Step":    "line 24: a local recursive function",
		"pkg/m.integrate":  "line 30: a function argument with 2 parameters",
		"pkg/m.updateRec":  "line 41: an update of {x: int}",
		"pkg/m.emptyRec":   "line 52: an empty record",
		"pkg/m.effectFn":   "it declares a budget or an effect mode",
		"pkg/m.wrapper":    "line 60: calls pkg/m.rk4Solve",
		"pkg/m.topValue":   "it is a value, not a function",
		"pkg/m.evalStub":   "it does not lower to bytecode",
		"pkg/m.recTypeUse": "parameter t is a recursive type",
	}

	got := SummarizeKernelRefusals(refused)
	if len(got) == 0 {
		t.Fatalf("expected grouped refusal reasons, got empty")
	}
	// CLOSURE has 3 entries (rk4Solve, rk4Step, integrate) so it must come first.
	if !strings.HasPrefix(got[0], "CLOSURE (3):") {
		t.Fatalf("first refusal group = %q, want prefix %q (all=%v)", got[0], "CLOSURE (3):", got)
	}
	if !strings.Contains(got[0], "integrate") || !strings.Contains(got[0], "rk4Solve") || !strings.Contains(got[0], "rk4Step") {
		t.Fatalf("CLOSURE group missing expected functions: %q", got[0])
	}
	// RECORD has 2 entries (emptyRec, updateRec) so it must come second.
	if !strings.HasPrefix(got[1], "RECORD (2):") {
		t.Fatalf("second refusal group = %q, want prefix %q (all=%v)", got[1], "RECORD (2):", got)
	}

	// Deterministic across repeated calls.
	got2 := SummarizeKernelRefusals(refused)
	if strings.Join(got, "|") != strings.Join(got2, "|") {
		t.Fatalf("SummarizeKernelRefusals is non-deterministic:\n%v\nvs\n%v", got, got2)
	}
}

func TestBuildQualityReport_PUB032_SurfacesTopRefusals(t *testing.T) {
	m := qualityManifest("experimental", []string{})
	in := cleanInputs()
	in.KernelEligibility = &KernelEligibility{
		Eligible: 11,
		Total:    19,
		Reasons: []string{
			"CLOSURE (3): integrate, rk4Solve, rk4Step",
			"RECORD (2): butterfly, fftStage",
		},
	}

	r := BuildQualityReport(m, ModePublisher, in, false)
	msg := findingMsg(r.Badges, "PUB032")
	if !strings.Contains(msg, "11/19") || !strings.Contains(msg, "CLOSURE=3") || !strings.Contains(msg, "RECORD=2") {
		t.Fatalf("PUB032 msg = %q, want 11/19 and top refusals CLOSURE=3, RECORD=2", msg)
	}
	if strict := BuildQualityReport(m, ModePublisher, in, true); hasCode(strict.Gates, "PUB032") {
		t.Fatalf("PUB032 must stay advisory info under --strict: %+v", strict.Gates)
	}
}

func TestAuditPerfSource_PUB041_QuadraticLoopAccumulator(t *testing.T) {
	src := []byte(`module test/perf

import std/string (concat)

export pure func badAppend(xs: [int], acc: [int]) -> [int] =
  match xs {
    [] => acc,
    x :: rest => badAppend(rest, acc ++ [x])
  }

export pure func badLetAppend(xs: [int], acc: [int]) -> [int] =
  match xs {
    [] => acc,
    x :: rest => {
      let next = acc ++ [x]
      badLetAppend(rest, next)
    }
  }

export pure func badStrConcat(xs: [string], acc: string) -> string =
  match xs {
    [] => acc,
    x :: rest => badStrConcat(rest, concat(acc, x))
  }

export pure func goodCons(xs: [int], acc: [int]) -> [int] =
  match xs {
    [] => acc,
    x :: rest => goodCons(rest, x :: acc)
  }
`)

	quad, unbounded := AuditPerfSource("perf.ail", src)
	if len(unbounded) != 0 {
		t.Fatalf("pure functions must not trigger PUB042, got %+v", unbounded)
	}
	gotFuncs := map[string]bool{}
	for _, f := range quad {
		if f.Code != "PUB041" {
			t.Errorf("unexpected code %q in quadratic findings", f.Code)
		}
		gotFuncs[f.Function] = true
	}
	for _, want := range []string{"badAppend", "badLetAppend", "badStrConcat"} {
		if !gotFuncs[want] {
			t.Errorf("expected PUB041 finding for %s, got %+v", want, quad)
		}
	}
	if gotFuncs["goodCons"] {
		t.Errorf("goodCons uses O(1) cons and must not trigger PUB041: %+v", quad)
	}
}

func TestAuditPerfSource_PUB042_UnboundedEffectfulRecursion(t *testing.T) {
	src := []byte(`module test/eff

import std/io (println)

export func unboundedLoop(n: int) -> () ! {IO} =
  if n <= 0 then () else {
    println("step")
    unboundedLoop(n - 1)
  }

export func boundedLoop(n: int) -> () ! {IO @limit=10} =
  if n <= 0 then () else {
    println("step")
    boundedLoop(n - 1)
  }

func privateLoop(n: int) -> () ! {IO} =
  if n <= 0 then () else {
    println("step")
    privateLoop(n - 1)
  }

export func nonRecursive(s: string) -> () ! {IO} =
  println(s)

export pure func pureLoop(n: int) -> int =
  if n <= 0 then 0 else pureLoop(n - 1)
`)

	quad, unbounded := AuditPerfSource("eff.ail", src)
	if len(quad) != 0 {
		t.Fatalf("expected 0 PUB041 findings, got %+v", quad)
	}
	if len(unbounded) != 1 {
		t.Fatalf("expected exactly 1 PUB042 finding (unboundedLoop), got %+v", unbounded)
	}
	if unbounded[0].Code != "PUB042" || unbounded[0].Function != "unboundedLoop" {
		t.Fatalf("unexpected PUB042 finding: %+v", unbounded[0])
	}
	if !strings.Contains(unbounded[0].Reason, "IO") {
		t.Fatalf("PUB042 reason should name unbounded effect IO: %q", unbounded[0].Reason)
	}
}

func TestBuildQualityReport_PUB040_PUB041_PUB042_Severities(t *testing.T) {
	m := qualityManifest("experimental", []string{})
	in := cleanInputs()
	in.Perf = &PerfInputs{
		NonTailLinear: []PerfFinding{
			{Code: "PUB040", File: "a.ail", Line: 5, Function: "sumList", Reason: "linear non-tail self-recursion"},
		},
		QuadraticLoops: []PerfFinding{
			{Code: "PUB041", File: "a.ail", Line: 12, Function: "badAppend", Reason: "quadratic accumulator append"},
		},
		PipelineWarns: []PerfFinding{
			{Code: "PUB041", File: "a.ail", Line: 20, Reason: "LIST_TAKE_AFTER_FLATMAP"},
		},
		UnboundedEffect: []PerfFinding{
			{Code: "PUB042", File: "a.ail", Line: 30, Function: "pollLoop", Reason: "unbounded IO recursion without @limit"},
		},
	}

	loose := BuildQualityReport(m, ModePublisher, in, false)
	if loose.Perf == nil {
		t.Fatalf("expected Perf section to be populated")
	}
	for _, code := range []string{"PUB040", "PUB041", "PUB042"} {
		if !hasCode(loose.Badges, code) {
			t.Errorf("expected %s badge in loose mode: badges=%+v", code, loose.Badges)
		}
		if hasCode(loose.Gates, code) {
			t.Errorf("%s must not be a hard gate in loose mode: gates=%+v", code, loose.Gates)
		}
	}

	strict := BuildQualityReport(m, ModePublisher, in, true)
	if hasCode(strict.Gates, "PUB040") {
		t.Errorf("PUB040 is advisory info and must not gate under --strict: %+v", strict.Gates)
	}
	if !hasCode(strict.Gates, "PUB041") {
		t.Errorf("PUB041 is warn and must promote to gate under --strict: gates=%+v badges=%+v", strict.Gates, strict.Badges)
	}
	if hasCode(strict.Gates, "PUB042") {
		t.Errorf("PUB042 is advisory info and must not gate under --strict: %+v", strict.Gates)
	}
}
