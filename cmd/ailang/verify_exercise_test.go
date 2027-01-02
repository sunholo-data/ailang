package main

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sunholo-data/ailang/internal/pipeline"
	"github.com/sunholo-data/ailang/internal/smt"
	"github.com/sunholo-data/ailang/internal/verification"
)

// TestExerciseVerifiedReport_AllThreeRows (TST-VRA-06 / TST-VRA-07 unit level):
// Exercises a verified function, a Z3-fed narrow-requires function, an
// unexercisable function, and a planted contradiction (a report row marked
// "verified" whose ensures is false at runtime), checking human rendering,
// JSON schema, engine reporting, and exit status 1.
func TestExerciseVerifiedReport_AllThreeRows(t *testing.T) {
	requireZ3(t)

	src := `module ex_join

import std/audio (Pcm16Quantization, RejectOutOfRange, ClipOutOfRange)

export pure func okDouble(x: int) -> int
  requires { x >= 0 }
  ensures { result == x + x }
{
  x * 2
}

export pure func narrowRange(x: int) -> int
  requires { x >= 10000 && x <= 10003 }
  ensures { result >= 10000 }
{
  x
}

export pure func unreachableGen(q: Pcm16Quantization) -> int
  ensures { result >= 0 || result < 0 }
{
  match q { RejectOutOfRange => 0, ClipOutOfRange => 1 }
}

export pure func impossibleReq(x: int) -> int
  requires { x > 0 && x < 0 }
  ensures { result == 999 }
{
  x
}

export pure func plantedBad(x: int) -> int
  ensures { result > 0 }
{
  0 - 1
}
`
	dir := t.TempDir()
	filename := filepath.Join(dir, "ex_join.ail")
	if err := os.WriteFile(filename, []byte(src), 0o600); err != nil {
		t.Fatal(err)
	}
	res, err := pipeline.Run(pipeline.Config{DryLink: true, RelaxModules: true}, pipeline.Source{
		Code:     src,
		Filename: filename,
	})
	if err != nil || len(res.Errors) > 0 {
		t.Fatalf("compile failed: err=%v errors=%v", err, res.Errors)
	}

	// Simulate a verifier report where all 5 functions came back VERIFIED,
	// including plantedBad whose contract is actually false at runtime.
	report := &smt.VerifyReport{
		Evidence: verification.EncodedEvidence(),
		Verified: 5,
		Results: []smt.VerifyResult{
			{Function: "okDouble", Status: "verified"},
			{Function: "narrowRange", Status: "verified"},
			{Function: "unreachableGen", Status: "verified"},
			{Function: "impossibleReq", Status: "verified"},
			{Function: "plantedBad", Status: "verified"},
		},
	}

	opts := smt.VerifyOptions{
		CoreTI:  res.Artifacts.CoreTI,
		Timeout: 5 * time.Second,
	}
	exerciseVerifiedReport(report, filename, res, opts)

	byFunc := map[string]smt.VerifyResult{}
	for _, r := range report.Results {
		byFunc[r.Function] = r
	}

	if r := byFunc["okDouble"]; r.Status != "verified" || r.Exercise == nil || r.Exercise.Status != "exercised" || r.Exercise.Inputs != 100 {
		t.Errorf("okDouble: got %+v (ex=%+v), want verified/exercised/100", r, r.Exercise)
	}
	if r := byFunc["narrowRange"]; r.Status != "verified" || r.Exercise == nil || r.Exercise.Status != "exercised" || r.Exercise.Inputs != 4 || r.Exercise.Source != "z3" {
		t.Errorf("narrowRange: got %+v (ex=%+v), want verified/exercised/4/z3", r, r.Exercise)
	}
	if r := byFunc["unreachableGen"]; r.Status != "verified" || r.Exercise == nil || r.Exercise.Status != "not_exercised" {
		t.Errorf("unreachableGen: got %+v (ex=%+v), want verified/not_exercised", r, r.Exercise)
	}
	if r := byFunc["impossibleReq"]; r.Status != "verified" || r.Exercise == nil || r.Exercise.Status != "not_exercised" || !strings.Contains(r.Exercise.Reason, "unsatisfiable") {
		t.Errorf("impossibleReq: got %+v (ex=%+v), want verified/not_exercised/unsatisfiable", r, r.Exercise)
	}
	if r := byFunc["plantedBad"]; r.Status != "contradicted" || r.Exercise == nil || r.Exercise.Status != "contradicted" || r.Exercise.Input == "" {
		t.Errorf("plantedBad: got %+v (ex=%+v), want contradicted with failing input", r, r.Exercise)
	}
	if report.Contradicted != 1 || report.Verified != 4 {
		t.Errorf("counters: verified=%d contradicted=%d, want 4/1", report.Verified, report.Contradicted)
	}
	if report.ExerciseEngine == "" {
		t.Errorf("expected report.ExerciseEngine to be populated")
	}

	tally := report.Tally()
	if got := verification.Classify(tally); got != verification.OutcomeContradicted {
		t.Errorf("Classify(tally) = %q, want %q", got, verification.OutcomeContradicted)
	}
	if code := verification.ExitCode(tally, verification.ExitPolicy{}); code != 1 {
		t.Errorf("ExitCode = %d, want 1", code)
	}

	var notice bytes.Buffer
	writeVerificationNotice(&notice, tally, verification.ExitPolicy{}, report.Results)
	if !strings.Contains(notice.String(), "contradicted") || !strings.Contains(notice.String(), "plantedBad") {
		t.Errorf("stderr notice = %q, want mention of contradicted and plantedBad", notice.String())
	}
}

// hangSrc is the evidence file hang.ail of M-INTENT-ASSURANCE: f never returns.
const hangSrc = `module hang

pure func spin(n: int) -> int ! {} = if n == 0 - 1 then 0 else spin(n + 0)

export pure func f(x: int) -> bool ! {}
  ensures { result || !result }
{
  spin(x) >= 0
}
`

// TST-INTENT-17: random inputs meet the time limit in f; in g only Z3 finds inputs.
func TestExerciseVerifiedReport_TimeLimit(t *testing.T) {
	requireZ3(t)

	src := hangSrc + `
export pure func g(x: int) -> bool ! {}
  requires { x >= 10000 && x <= 10003 }
  ensures { result || !result }
{
  spin(x) >= 0
}
`
	filename := filepath.Join(t.TempDir(), "hang.ail")
	if err := os.WriteFile(filename, []byte(src), 0o600); err != nil {
		t.Fatal(err)
	}
	res, err := pipeline.Run(pipeline.Config{DryLink: true, RelaxModules: true}, pipeline.Source{Code: src, Filename: filename})
	if err != nil || len(res.Errors) > 0 {
		t.Fatalf("compile failed: err=%v errors=%v", err, res.Errors)
	}
	report := &smt.VerifyReport{
		Evidence: verification.EncodedEvidence(),
		Verified: 2,
		Results:  []smt.VerifyResult{{Function: "f", Status: "verified"}, {Function: "g", Status: "verified"}},
	}

	done := make(chan struct{})
	go func() {
		defer close(done)
		exerciseVerifiedReport(report, filename, res, smt.VerifyOptions{CoreTI: res.Artifacts.CoreTI, Timeout: 2 * time.Second})
	}()
	select {
	case <-done:
	case <-time.After(60 * time.Second):
		t.Fatal("--exercise is still running long after its 2s limit")
	}

	for _, r := range report.Results {
		if r.Status != "verified" || r.Exercise == nil || r.Exercise.Status != "not_exercised" ||
			!strings.Contains(r.Exercise.Reason, "2s time limit") {
			t.Errorf("%s: got %+v (ex=%+v), want verified/not_exercised with the time limit as the reason", r.Function, r, r.Exercise)
			continue
		}
		if label := verifiedRowLabel(r); !strings.Contains(label, "not exercised") || !strings.Contains(label, "2s time limit") {
			t.Errorf("%s: row label = %q, want it to name the time limit", r.Function, label)
		}
	}
	if code := verification.ExitCode(report.Tally(), verification.ExitPolicy{}); code != 0 {
		t.Errorf("ExitCode = %d, want 0: the proof stands", code)
	}
}

// TestVerifyExercise_E2E_TST_VRA_06_07 runs the real `ailang verify --exercise`
// and `ailang verify --exercise --json` CLI end-to-end.
func TestVerifyExercise_E2E_TST_VRA_06_07(t *testing.T) {
	requireZ3(t)
	bin := buildAilang(t)

	dir := t.TempDir()
	cleanFile := filepath.Join(dir, "clean.ail")
	cleanSrc := `module ex_clean

import std/audio (Pcm16Quantization, RejectOutOfRange, ClipOutOfRange)

export pure func addOne(x: int) -> int
  requires { x >= 0 && x < 1000 }
  ensures { result == x + 1 }
{
  x + 1
}

export pure func narrow(x: int) -> int
  requires { x >= 10000 && x <= 10002 }
  ensures { result >= 10000 }
{
  x
}

export pure func noGen(q: Pcm16Quantization) -> int
  ensures { result >= 0 || result < 0 }
{
  match q { RejectOutOfRange => 0, ClipOutOfRange => 1 }
}
`
	if err := os.WriteFile(cleanFile, []byte(cleanSrc), 0o600); err != nil {
		t.Fatal(err)
	}

	t.Run("clean_human_exits_0", func(t *testing.T) {
		stdout, stderr, code := runAilangBin(t, bin, "verify", "--exercise", "--relax-modules", cleanFile)
		if code != 0 {
			t.Fatalf("exit %d, want 0\nstdout:\n%s\nstderr:\n%s", code, stdout, stderr)
		}
		for _, want := range []string{
			"VERIFIED (exercised: 100 inputs)",
			"VERIFIED (exercised: 3 inputs)",
			"VERIFIED (not exercised:",
			"Exercise engine:",
		} {
			if !strings.Contains(stdout, want) {
				t.Errorf("stdout missing %q:\n%s", want, stdout)
			}
		}
	})

	// Real contradiction: Z3 models float as mathematical Real (so 0.1 + 0.2 == 0.3
	// verifies), while IEEE-754 float64 at runtime gives 0.30000000000000004 != 0.3.
	contraFile := filepath.Join(dir, "contra.ail")
	contraSrc := cleanSrc + `
export pure func tenth() -> float
  ensures { result == 0.3 }
{
  0.1 + 0.2
}
`
	if err := os.WriteFile(contraFile, []byte(contraSrc), 0o600); err != nil {
		t.Fatal(err)
	}

	t.Run("TST_VRA_06_human_all_three_rows", func(t *testing.T) {
		stdout, stderr, code := runAilangBin(t, bin, "verify", "--exercise", "--relax-modules", contraFile)
		if code != 1 {
			t.Fatalf("exit %d, want 1\nstdout:\n%s\nstderr:\n%s", code, stdout, stderr)
		}
		for _, want := range []string{
			"VERIFIED (exercised: 100 inputs)",
			"VERIFIED (not exercised:",
			"CONTRADICTED",
			"tenth",
			"bug in AILANG",
			"Input:",
		} {
			if !strings.Contains(stdout, want) {
				t.Errorf("stdout missing %q:\n%s", want, stdout)
			}
		}
	})

	t.Run("TST_VRA_07_json_exits_1_with_input", func(t *testing.T) {
		stdout, stderr, code := runAilangBin(t, bin, "verify", "--exercise", "--json", "--relax-modules", contraFile)
		if code != 1 {
			t.Fatalf("exit %d, want 1\nstdout:\n%s\nstderr:\n%s", code, stdout, stderr)
		}
		var rep struct {
			Outcome        string `json:"outcome"`
			Contradicted   int    `json:"contradicted"`
			ExerciseEngine string `json:"exercise_engine"`
			Results        []struct {
				Function string              `json:"function"`
				Status   string              `json:"status"`
				Exercise *smt.ExerciseResult `json:"exercise"`
			} `json:"results"`
		}
		if err := json.Unmarshal([]byte(stdout), &rep); err != nil {
			t.Fatalf("invalid JSON: %v\nstdout:\n%s\nstderr:\n%s", err, stdout, stderr)
		}
		if rep.Outcome != "contradicted" || rep.Contradicted != 1 {
			t.Errorf("outcome=%q contradicted=%d, want contradicted/1", rep.Outcome, rep.Contradicted)
		}
		if rep.ExerciseEngine == "" {
			t.Errorf("expected exercise_engine in JSON report")
		}
		foundTenth := false
		for _, r := range rep.Results {
			if r.Function == "tenth" {
				foundTenth = true
				if r.Status != "contradicted" || r.Exercise == nil || r.Exercise.Status != "contradicted" || r.Exercise.Input == "" {
					t.Errorf("tenth JSON row = %+v (ex=%+v), want contradicted with non-empty input", r, r.Exercise)
				}
			}
		}
		if !foundTenth {
			t.Errorf("tenth not found in JSON results")
		}
	})

	t.Run("TST_INTENT_17_hang_ends_at_the_limit", func(t *testing.T) {
		hang := filepath.Join(dir, "hang.ail")
		if err := os.WriteFile(hang, []byte(hangSrc), 0o600); err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		out, err := exec.CommandContext(ctx, bin, "verify", "--exercise", "--timeout", "2s", "--relax-modules", hang).CombinedOutput()
		if err != nil {
			t.Fatalf("%v, want exit 0 soon after the limit\n%s", err, out)
		}
		for _, want := range []string{"✓ VERIFIED (", "not exercised: running it reached the 2s time limit"} {
			if !strings.Contains(string(out), want) {
				t.Errorf("output missing %q:\n%s", want, out)
			}
		}
	})

	t.Run("package_flag_refused_loudly", func(t *testing.T) {
		_, stderr, code := runAilangBin(t, bin, "verify", "--exercise", "--package", dir)
		if code != 2 {
			t.Fatalf("exit %d, want 2 (usage error)\nstderr:\n%s", code, stderr)
		}
		if !strings.Contains(stderr, "--exercise") {
			t.Errorf("stderr = %q, want mention of --exercise", stderr)
		}
	})
}
