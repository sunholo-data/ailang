package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sunholo-data/ailang/internal/smt"
)

// TestVerifyExercise_E2E_TST_INTENT_17 runs the real CLI on a function that Z3
// verifies and that never returns. The command used to hang on it.
func TestVerifyExercise_E2E_TST_INTENT_17(t *testing.T) {
	requireZ3(t)
	bin := buildAilang(t)

	// spin and f are hang.ail of the design (m-intent-assurance); after shows that
	// the command goes on.
	src := `module hang

pure func spin(n: int) -> int ! {} = if n == 0 - 1 then 0 else spin(n + 0)

export pure func f(x: int) -> bool ! {}
  ensures { result || !result }
{ spin(x) >= 0 }

export pure func after(x: int) -> int ! {}
  ensures { result == x }
{ x }
`
	file := filepath.Join(t.TempDir(), "hang.ail")
	if err := os.WriteFile(file, []byte(src), 0o600); err != nil {
		t.Fatal(err)
	}

	verify := func(t *testing.T, flags ...string) string {
		t.Helper()
		start := time.Now()
		args := append([]string{"verify", "--exercise", "--timeout", "2s", "--relax-modules"}, flags...)
		stdout, stderr, code := runAilangBin(t, bin, append(args, file)...)
		if code != 0 {
			t.Fatalf("exit %d, want 0\nstdout:\n%s\nstderr:\n%s", code, stdout, stderr)
		}
		if took := time.Since(start); took > 30*time.Second {
			t.Errorf("took %s with a limit of 2s", took)
		}
		return stdout
	}

	t.Run("text", func(t *testing.T) {
		stdout := verify(t)
		for _, want := range []string{
			"not exercised: time limit of 2s reached on input x=",
			"VERIFIED (exercised: 100 inputs)",
		} {
			if !strings.Contains(stdout, want) {
				t.Errorf("stdout missing %q:\n%s", want, stdout)
			}
		}
	})

	t.Run("json", func(t *testing.T) {
		stdout := verify(t, "--json")
		var rep struct {
			Results []struct {
				Function string              `json:"function"`
				Status   string              `json:"status"`
				Exercise *smt.ExerciseResult `json:"exercise"`
			} `json:"results"`
		}
		if err := json.Unmarshal([]byte(stdout), &rep); err != nil {
			t.Fatalf("invalid JSON: %v\n%s", err, stdout)
		}
		want := map[string]string{"f": "not_exercised", "after": "exercised"}
		for _, r := range rep.Results {
			status, ok := want[r.Function]
			if !ok {
				continue
			}
			delete(want, r.Function)
			if r.Status != "verified" || r.Exercise == nil || r.Exercise.Status != status {
				t.Errorf("%s: %+v (exercise %+v), want verified and %s", r.Function, r, r.Exercise, status)
			} else if r.Function == "f" && !strings.Contains(r.Exercise.Reason, "time limit of 2s") {
				t.Errorf("f: reason %q does not name the limit", r.Exercise.Reason)
			}
		}
		if len(want) > 0 {
			t.Errorf("no rows for %v:\n%s", want, stdout)
		}
	})
}
