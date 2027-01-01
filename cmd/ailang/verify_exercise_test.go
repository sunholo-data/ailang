package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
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

// TestVerifyExercise_TimeLimit_TST_INTENT_17 (M-INTENT-ASSURANCE S1 / TST-INTENT-17):
// Given hang.ail, `ailang verify --exercise --timeout 2s` ends soon after the
// limit, reports the function as not exercised because the time limit was hit,
// and stops the evaluation cleanly with no background goroutines left running.
func TestVerifyExercise_TimeLimit_TST_INTENT_17(t *testing.T) {
	requireZ3(t)
	bin := buildAilang(t)

	fixture, err := filepath.Abs(filepath.Join("..", "..", "design_docs", "planned", "v1_11_0", "evidence", "m-intent-assurance", "hang.ail"))
	if err != nil {
		t.Fatalf("resolve fixture path: %v", err)
	}
	if _, err := os.Stat(fixture); err != nil {
		t.Fatalf("evidence fixture missing at %s: %v", fixture, err)
	}

	t.Run("cli_human_ends_promptly", func(t *testing.T) {
		start := time.Now()
		stdout, stderr, code := runAilangBin(t, bin, "verify", "--exercise", "--timeout", "2s", "--relax-modules", fixture)
		elapsed := time.Since(start)
		if elapsed > 10*time.Second {
			t.Fatalf("verify --exercise --timeout 2s hang.ail took %v, expected soon after 2s", elapsed)
		}
		if code != 0 {
			t.Fatalf("exit %d, want 0\nstdout:\n%s\nstderr:\n%s", code, stdout, stderr)
		}
		for _, want := range []string{
			"VERIFIED",
			"not exercised:",
			"timed out",
		} {
			if !strings.Contains(stdout, want) {
				t.Errorf("stdout missing %q:\n%s", want, stdout)
			}
		}
	})

	t.Run("cli_json_reports_not_exercised_timeout", func(t *testing.T) {
		start := time.Now()
		stdout, stderr, code := runAilangBin(t, bin, "verify", "--exercise", "--timeout", "1s", "--json", "--relax-modules", fixture)
		elapsed := time.Since(start)
		if elapsed > 8*time.Second {
			t.Fatalf("verify --exercise --timeout 1s --json hang.ail took %v, expected soon after 1s", elapsed)
		}
		if code != 0 {
			t.Fatalf("exit %d, want 0\nstdout:\n%s\nstderr:\n%s", code, stdout, stderr)
		}
		var rep struct {
			Results []struct {
				Function string              `json:"function"`
				Status   string              `json:"status"`
				Exercise *smt.ExerciseResult `json:"exercise"`
			} `json:"results"`
		}
		if err := json.Unmarshal([]byte(stdout), &rep); err != nil {
			t.Fatalf("invalid JSON: %v\nstdout:\n%s\nstderr:\n%s", err, stdout, stderr)
		}
		found := false
		for _, r := range rep.Results {
			if r.Function == "f" {
				found = true
				if r.Status != "verified" || r.Exercise == nil || r.Exercise.Status != "not_exercised" || !strings.Contains(r.Exercise.Reason, "timed out") {
					t.Errorf("f JSON row = %+v (ex=%+v), want verified/not_exercised with 'timed out'", r, r.Exercise)
				}
			}
		}
		if !found {
			t.Fatalf("function f not found in JSON results: %s", stdout)
		}
	})

	t.Run("in_process_does_not_leak_and_exercises_siblings", func(t *testing.T) {
		src := `module hang_and_ok

pure func spin(n: int) -> int ! {} = if n == 0 - 1 then 0 else spin(n + 0)

export pure func f(x: int) -> bool ! {}
  ensures { result || !result }
{
  spin(x) >= 0
}

export pure func okDouble(x: int) -> int ! {}
  requires { x >= 0 }
  ensures { result == x + x }
{
  x * 2
}
`
		dir := t.TempDir()
		filename := filepath.Join(dir, "hang_and_ok.ail")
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
		report := &smt.VerifyReport{
			Evidence: verification.EncodedEvidence(),
			Verified: 2,
			Results: []smt.VerifyResult{
				{Function: "f", Status: "verified"},
				{Function: "okDouble", Status: "verified"},
			},
		}
		opts := smt.VerifyOptions{
			CoreTI:  res.Artifacts.CoreTI,
			Timeout: 200 * time.Millisecond,
		}
		beforeGoroutines := runtime.NumGoroutine()
		start := time.Now()
		exerciseVerifiedReport(report, filename, res, opts)
		if elapsed := time.Since(start); elapsed > 3*time.Second {
			t.Fatalf("exerciseVerifiedReport took %v, expected close to 200ms", elapsed)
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
			t.Errorf("goroutine leak after timed-out exerciseVerifiedReport: before=%d after=%d", beforeGoroutines, runtime.NumGoroutine())
		}
		byFunc := map[string]smt.VerifyResult{}
		for _, r := range report.Results {
			byFunc[r.Function] = r
		}
		if r := byFunc["f"]; r.Status != "verified" || r.Exercise == nil || r.Exercise.Status != "not_exercised" || !strings.Contains(r.Exercise.Reason, "timed out") {
			t.Errorf("f: got %+v (ex=%+v), want verified/not_exercised/timed out", r, r.Exercise)
		}
		if r := byFunc["okDouble"]; r.Status != "verified" || r.Exercise == nil || r.Exercise.Status != "exercised" || r.Exercise.Inputs != 100 {
			t.Errorf("okDouble: got %+v (ex=%+v), want verified/exercised/100", r, r.Exercise)
		}
	})
}
