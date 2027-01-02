package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sunholo-data/ailang/internal/pipeline"
	"github.com/sunholo-data/ailang/internal/smt"
)

// hangSrc has f, which Z3 proves and which never returns at runtime, and next,
// which must still be exercised after it. f is the function of hang.ail in
// design_docs/planned/v1_11_0/evidence/m-intent-assurance.
const hangSrc = `module hang

pure func spin(n: int) -> int ! {} = if n == 0 - 1 then 0 else spin(n + 0)

export pure func f(x: int) -> bool ! {}
  ensures { result || !result }
{
  spin(x) >= 0
}

export pure func next(x: int) -> int ! {}
  ensures { result == x }
{
  x
}
`

// TestExerciseVerifiedReport_TimeLimit needs no Z3: the report is given.
func TestExerciseVerifiedReport_TimeLimit(t *testing.T) {
	filename := filepath.Join(t.TempDir(), "hang.ail")
	if err := os.WriteFile(filename, []byte(hangSrc), 0o600); err != nil {
		t.Fatal(err)
	}
	res, err := pipeline.Run(pipeline.Config{DryLink: true, RelaxModules: true}, pipeline.Source{
		Code:     hangSrc,
		Filename: filename,
	})
	if err != nil || len(res.Errors) > 0 {
		t.Fatalf("compile failed: err=%v errors=%v", err, res.Errors)
	}
	report := &smt.VerifyReport{
		Verified: 2,
		Results: []smt.VerifyResult{
			{Function: "f", Status: "verified"},
			{Function: "next", Status: "verified"},
		},
	}
	exerciseVerifiedReport(report, filename, res, smt.VerifyOptions{CoreTI: res.Artifacts.CoreTI, Timeout: time.Second})

	f, next := report.Results[0], report.Results[1]
	if f.Status != "verified" || f.Exercise == nil || f.Exercise.Status != "not_exercised" ||
		!strings.Contains(f.Exercise.Reason, "time limit of 1s reached") {
		t.Errorf("f: got %+v (ex=%+v), want verified/not_exercised at the time limit", f, f.Exercise)
	}
	if next.Exercise == nil || next.Exercise.Status != "exercised" || next.Exercise.Inputs != 100 {
		t.Errorf("next: got %+v (ex=%+v), want exercised/100", next, next.Exercise)
	}
	if report.Verified != 2 || report.Contradicted != 0 {
		t.Errorf("verified=%d contradicted=%d, want 2/0", report.Verified, report.Contradicted)
	}
}

// TestVerifyExercise_E2E_TST_INTENT_17 runs the command on a function that never
// returns. That it exits at all shows that it did not wait for the function.
func TestVerifyExercise_E2E_TST_INTENT_17(t *testing.T) {
	requireZ3(t)
	bin := buildAilang(t)
	file := filepath.Join(t.TempDir(), "hang.ail")
	if err := os.WriteFile(file, []byte(hangSrc), 0o600); err != nil {
		t.Fatal(err)
	}

	t.Run("human", func(t *testing.T) {
		stdout, stderr, code := runAilangBin(t, bin, "verify", "--exercise", "--timeout", "2s", "--relax-modules", file)
		if code != 0 {
			t.Fatalf("exit %d, want 0\nstdout:\n%s\nstderr:\n%s", code, stdout, stderr)
		}
		for _, want := range []string{
			"VERIFIED (not exercised: time limit of 2s reached on x=",
			"VERIFIED (exercised: 100 inputs)",
		} {
			if !strings.Contains(stdout, want) {
				t.Errorf("stdout missing %q:\n%s", want, stdout)
			}
		}
	})

	t.Run("json", func(t *testing.T) {
		stdout, stderr, code := runAilangBin(t, bin, "verify", "--exercise", "--json", "--timeout", "2s", "--relax-modules", file)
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
			t.Fatalf("invalid JSON: %v\nstdout:\n%s", err, stdout)
		}
		for _, r := range rep.Results {
			if r.Function != "f" {
				continue
			}
			if r.Status != "verified" || r.Exercise == nil || r.Exercise.Status != "not_exercised" ||
				!strings.Contains(r.Exercise.Reason, "time limit of 2s reached") {
				t.Errorf("f = %+v (ex=%+v), want verified/not_exercised at the time limit", r, r.Exercise)
			}
			return
		}
		t.Errorf("no row for f:\n%s", stdout)
	})
}
