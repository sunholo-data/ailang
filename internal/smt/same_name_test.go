package smt_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/sunholo-data/ailang/internal/smt"
)

// verifyFixtureFile verifies testdata/dir/file with testdata/dir as the module root.
func verifyFixtureFile(t *testing.T, dir, file string) map[string]smt.VerifyResult {
	t.Helper()
	t.Chdir(filepath.Join("testdata", dir))
	source, err := os.ReadFile(filepath.FromSlash(file))
	if err != nil {
		t.Fatal(err)
	}
	report, _ := verifySource(t, filepath.FromSlash(file), string(source))
	out := make(map[string]smt.VerifyResult, len(report.Results))
	for _, r := range report.Results {
		out[r.Function] = r
	}
	return out
}

func requireStatuses(t *testing.T, got map[string]smt.VerifyResult, want map[string]string) {
	t.Helper()
	for name, status := range want {
		if r, ok := got[name]; !ok || r.Status != status {
			t.Errorf("%s: got %q (%s), want %q", name, r.Status, r.Reason, status)
		}
	}
}

// A function that calls a library operation of its own name is not recursive.
// Under the default unrolling, absInt was VERIFIED for `result == 7` although
// absInt(5) is 0 (v1.8.0 and earlier, no collision needed).
func TestLibraryCallOfTheSameNameIsNotRecursion(t *testing.T) {
	got := verifyFixtureFile(t, "same_names", "q/selfname.ail")
	requireStatuses(t, got, map[string]string{
		"absInt": "counterexample", "length": "counterexample", "floorDiv": "verified",
		"paramWrong": "counterexample", "paramRight": "verified",
	})
}

// A helper's body and contract see none of the caller's names. `limit` is the
// constant 10 in the helper's module and a parameter equal to 1 in the caller;
// taken for the parameter it "proved" that a helper returning 10 returns 1
// (v1.8.0 and earlier, no collision needed). Renaming the parameter, as the
// control does, must not change a verdict.
func TestCallersNamesDoNotReachAHelper(t *testing.T) {
	for _, file := range []string{"q/capture_plain.ail", "q/capture_control.ail"} {
		t.Run(file, func(t *testing.T) {
			requireStatuses(t, verifyFixtureFile(t, "same_names", file), map[string]string{
				// This release has no encoding for a module constant, so Z3 rejects the
				// script. What matters is that none is "verified", and that renaming the
				// caller's parameter, as the control does, changes nothing.
				"viaConst": "error", "viaRec": "error", "viaLet": "error",
				"viaBody": "error", "viaRequires": "error",
			})
		})
	}
}

// The same for the helper's own parameter inside a lambda in its contract.
func TestCallersNamesDoNotReachALambdaInAContract(t *testing.T) {
	got := verifyFixtureFile(t, "same_names", "q/capture_lambda.ail")
	if s := got["f"].Status; s == "" || s == "verified" {
		t.Errorf("f: got %q for a contract that is false", s)
	}
}
