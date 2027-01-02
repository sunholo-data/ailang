package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/config"
	"github.com/sunholo-data/ailang/internal/smt"
	"github.com/sunholo-data/ailang/pkg/statedir"
)

type verifyVacuousJSONReport struct {
	Outcome  string `json:"outcome"`
	Verified int    `json:"verified"`
	Cached   int    `json:"cached"`
	Results  []struct {
		Function string              `json:"function"`
		Status   string              `json:"status"`
		Cached   bool                `json:"cached"`
		Caveats  []smt.Caveat        `json:"caveats"`
		Exercise *smt.ExerciseResult `json:"exercise"`
	} `json:"results"`
}

func vacuousCaveats(cs []smt.Caveat) []smt.Caveat {
	var out []smt.Caveat
	for _, c := range cs {
		if c.Kind == smt.CaveatVacuous {
			out = append(out, c)
		}
	}
	return out
}

// TestVerifyVacuous_WithAndWithoutExercise_TST_INTENT_12 verifies that
// `ailang verify` and `ailang verify --exercise` report the exact same vacuous
// caveat in both human text and JSON, with exit codes unchanged (including
// under --strict while D-71 is open).
func TestVerifyVacuous_WithAndWithoutExercise_TST_INTENT_12(t *testing.T) {
	requireZ3(t)
	bin := buildAilang(t)

	dir := t.TempDir()
	vacFile := filepath.Join(dir, "vac.ail")
	vacSrc := `module vac

export pure func pay(amount: int) -> int ! {}
  requires { amount > 100, amount < 50 }
  ensures { result == 7 }
{
  0
}
`
	if err := os.WriteFile(vacFile, []byte(vacSrc), 0o600); err != nil {
		t.Fatal(err)
	}

	var baseDetail string

	t.Run("plain_json_exits_0_with_vacuous_caveat", func(t *testing.T) {
		stdout, stderr, code := runAilangBin(t, bin, "verify", "--json", "--relax-modules", vacFile)
		if code != 0 {
			t.Fatalf("exit %d, want 0\nstdout:\n%s\nstderr:\n%s", code, stdout, stderr)
		}
		var rep verifyVacuousJSONReport
		if err := json.Unmarshal([]byte(stdout), &rep); err != nil {
			t.Fatalf("invalid JSON: %v\nstdout:\n%s", err, stdout)
		}
		if rep.Verified != 1 || len(rep.Results) != 1 {
			t.Fatalf("unexpected report: %+v", rep)
		}
		r := rep.Results[0]
		if r.Status != "verified" {
			t.Fatalf("status = %q, want verified", r.Status)
		}
		vacs := vacuousCaveats(r.Caveats)
		if len(vacs) != 1 {
			t.Fatalf("vacuous caveats = %+v, want exactly 1", vacs)
		}
		baseDetail = vacs[0].Detail
		if !strings.Contains(strings.ToLower(baseDetail), "covers no inputs") {
			t.Errorf("detail %q must state that the proof covers no inputs", baseDetail)
		}
	})

	t.Run("plain_human_shows_vacuous_note", func(t *testing.T) {
		stdout, stderr, code := runAilangBin(t, bin, "verify", "--relax-modules", vacFile)
		if code != 0 {
			t.Fatalf("exit %d, want 0\nstdout:\n%s\nstderr:\n%s", code, stdout, stderr)
		}
		for _, want := range []string{"VERIFIED", "pay", "vacuous", "covers no inputs"} {
			if !strings.Contains(stdout, want) {
				t.Errorf("stdout missing %q:\n%s", want, stdout)
			}
		}
	})

	t.Run("exercise_json_matches_plain_vacuous_caveat", func(t *testing.T) {
		stdout, stderr, code := runAilangBin(t, bin, "verify", "--exercise", "--json", "--relax-modules", vacFile)
		if code != 0 {
			t.Fatalf("exit %d, want 0\nstdout:\n%s\nstderr:\n%s", code, stdout, stderr)
		}
		var rep verifyVacuousJSONReport
		if err := json.Unmarshal([]byte(stdout), &rep); err != nil {
			t.Fatalf("invalid JSON: %v\nstdout:\n%s", err, stdout)
		}
		if rep.Verified != 1 || len(rep.Results) != 1 {
			t.Fatalf("unexpected report: %+v", rep)
		}
		r := rep.Results[0]
		if r.Status != "verified" {
			t.Fatalf("status = %q, want verified", r.Status)
		}
		if r.Exercise == nil || r.Exercise.Status != "not_exercised" || !strings.Contains(r.Exercise.Reason, "unsatisfiable") {
			t.Fatalf("exercise = %+v, want not_exercised/unsatisfiable", r.Exercise)
		}
		vacs := vacuousCaveats(r.Caveats)
		if len(vacs) != 1 {
			t.Fatalf("vacuous caveats = %+v, want exactly 1 (no duplicate)", vacs)
		}
		if vacs[0].Detail != baseDetail {
			t.Errorf("exercise vacuous detail %q != plain detail %q", vacs[0].Detail, baseDetail)
		}
	})

	t.Run("exercise_human_preserves_exercise_row_and_shows_vacuous_note", func(t *testing.T) {
		stdout, stderr, code := runAilangBin(t, bin, "verify", "--exercise", "--relax-modules", vacFile)
		if code != 0 {
			t.Fatalf("exit %d, want 0\nstdout:\n%s\nstderr:\n%s", code, stdout, stderr)
		}
		for _, want := range []string{"VERIFIED (not exercised: requires is unsatisfiable)", "vacuous", "covers no inputs"} {
			if !strings.Contains(stdout, want) {
				t.Errorf("stdout missing %q:\n%s", want, stdout)
			}
		}
	})

	t.Run("strict_exit_code_unchanged_before_D71", func(t *testing.T) {
		stdout, stderr, code := runAilangBin(t, bin, "verify", "--strict", "--json", "--relax-modules", vacFile)
		if code != 0 {
			t.Fatalf("--strict exit %d, want 0 (exit-code change waits for D-71)\nstdout:\n%s\nstderr:\n%s", code, stdout, stderr)
		}
	})
}

// TestVerifyVacuous_FloatAndWrap_TST_INTENT_14_E2E runs the real CLI on the
// fl.ail fixture (exact-Real float rounding and exact-Int wraparound).
func TestVerifyVacuous_FloatAndWrap_TST_INTENT_14_E2E(t *testing.T) {
	requireZ3(t)
	bin := buildAilang(t)

	dir := t.TempDir()
	flFile := filepath.Join(dir, "fl.ail")
	flSrc := `module fl

export pure func big(x: float) -> int ! {}
  requires { x + 1.0 == x }
  ensures { result == 7 }
{
  0
}

export pure func wrap(x: int) -> int ! {}
  requires { x + 1 < x }
  ensures { result == 7 }
{
  0
}
`
	if err := os.WriteFile(flFile, []byte(flSrc), 0o600); err != nil {
		t.Fatal(err)
	}

	stdout, stderr, code := runAilangBin(t, bin, "verify", "--strict", "--int-model=int64", "--json", "--relax-modules", flFile)
	if code != 0 {
		t.Fatalf("exit %d, want 0\nstdout:\n%s\nstderr:\n%s", code, stdout, stderr)
	}
	var rep verifyVacuousJSONReport
	if err := json.Unmarshal([]byte(stdout), &rep); err != nil {
		t.Fatalf("invalid JSON: %v\nstdout:\n%s", err, stdout)
	}
	if rep.Verified != 2 {
		t.Fatalf("verified = %d, want 2", rep.Verified)
	}
	for _, r := range rep.Results {
		vacs := vacuousCaveats(r.Caveats)
		if len(vacs) != 1 {
			t.Errorf("%s: vacuous caveats = %+v, want 1", r.Function, vacs)
			continue
		}
		lower := strings.ToLower(vacs[0].Detail)
		if !strings.Contains(lower, "covers no inputs") {
			t.Errorf("%s: detail %q must say proof covers no inputs", r.Function, vacs[0].Detail)
		}
		if strings.Contains(lower, "no such input exists") || strings.Contains(lower, "none exist") {
			t.Errorf("%s: detail %q must not claim no runtime input exists", r.Function, vacs[0].Detail)
		}
	}
}

// TestVerifyVacuous_MustStillWork_TST_INTENT_10 checks the four regression
// contract examples listed in the M-INTENT-ASSURANCE design doc.
func TestVerifyVacuous_MustStillWork_TST_INTENT_10(t *testing.T) {
	requireZ3(t)
	bin := buildAilang(t)
	root := repoRoot(t)

	cases := []struct {
		rel      string
		wantCode int
		wantVer  int
	}{
		{"examples/runnable/contracts/basic.ail", 0, 4},
		{"examples/runnable/contracts/cross_function.ail", 0, 4},
		{"examples/runnable/contracts/empty_list_sort_verify.ail", 0, 7},
		{"examples/runnable/contracts/inbox_injection_v2.ail", 1, 3},
	}
	for _, tc := range cases {
		t.Run(filepath.Base(tc.rel), func(t *testing.T) {
			path := filepath.Join(root, tc.rel)
			stdout, stderr, code := runAilangBin(t, bin, "verify", "--json", path)
			if code != tc.wantCode {
				t.Fatalf("exit %d, want %d\nstdout:\n%s\nstderr:\n%s", code, tc.wantCode, stdout, stderr)
			}
			var rep verifyVacuousJSONReport
			if err := json.Unmarshal([]byte(stdout), &rep); err != nil {
				t.Fatalf("invalid JSON: %v\nstdout:\n%s", err, stdout)
			}
			if rep.Verified != tc.wantVer {
				t.Errorf("verified = %d, want %d", rep.Verified, tc.wantVer)
			}
			for _, r := range rep.Results {
				if vacs := vacuousCaveats(r.Caveats); len(vacs) != 0 {
					t.Errorf("%s unexpectedly flagged vacuous: %+v", r.Function, vacs)
				}
			}
		})
	}
}

// TestVerifyVacuous_WarmCacheZeroZ3 verifies that vacuity queries participate
// in the content-addressed verify cache and spawn zero Z3 processes on warm
// re-runs while preserving the vacuous caveat.
func TestVerifyVacuous_WarmCacheZeroZ3(t *testing.T) {
	realZ3, err := smt.FindZ3()
	if err != nil {
		t.Skip("Z3 not installed")
	}
	bin := buildAilang(t)
	shimPath, countFile := makeCountingZ3Shim(t, realZ3)
	stateDir := t.TempDir()

	fixturePath := filepath.Join(t.TempDir(), "vac_cache.ail")
	src := `module vac_cache

export pure func pay(amount: int) -> int ! {}
  requires { amount > 100, amount < 50 }
  ensures { result == 7 }
{
  0
}

export pure func okPos(x: int) -> int ! {}
  requires { x > 0 }
  ensures { result > 0 }
{
  x
}
`
	if err := os.WriteFile(fixturePath, []byte(src), 0o600); err != nil {
		t.Fatal(err)
	}
	env := []string{
		statedir.EnvVar + "=" + stateDir,
		config.EnvZ3Path + "=" + shimPath,
		config.EnvVerifyCache + "=on",
	}

	coldOut, coldErr, coldCode := runAilangWithEnv(t, bin, env, "verify", "--json", "--relax-modules", fixturePath)
	if coldCode != 0 {
		t.Fatalf("cold exit %d\nstdout:\n%s\nstderr:\n%s", coldCode, coldOut, coldErr)
	}
	if readShimSolveCount(t, countFile) < 4 {
		t.Fatalf("cold solves = %d, want >= 4 (proof + vacuity for 2 functions)", readShimSolveCount(t, countFile))
	}

	resetShimSolveCount(t, countFile)
	warmOut, warmErr, warmCode := runAilangWithEnv(t, bin, env, "verify", "--json", "--relax-modules", fixturePath)
	if warmCode != 0 {
		t.Fatalf("warm exit %d\nstdout:\n%s\nstderr:\n%s", warmCode, warmOut, warmErr)
	}
	if got := readShimSolveCount(t, countFile); got != 0 {
		t.Fatalf("warm solves = %d, want 0", got)
	}
	var warmRep verifyVacuousJSONReport
	if err := json.Unmarshal([]byte(warmOut), &warmRep); err != nil {
		t.Fatalf("invalid warm JSON: %v\nstdout:\n%s", err, warmOut)
	}
	if warmRep.Cached != 2 {
		t.Errorf("warm cached = %d, want 2", warmRep.Cached)
	}
	for _, r := range warmRep.Results {
		if !r.Cached {
			t.Errorf("%s expected cached=true on warm run", r.Function)
		}
		if r.Function == "pay" && len(vacuousCaveats(r.Caveats)) != 1 {
			t.Errorf("pay lost vacuous caveat on warm run: %+v", r.Caveats)
		}
	}
}
