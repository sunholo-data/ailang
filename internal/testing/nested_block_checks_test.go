package testing

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestNestedBlockChecks_FailOnTheVM is #614 on the bytecode engine. The
// evaluator verdicts are pinned by TestNamedTest_AssertFixtures; a nested
// check halts through `unreachable`, which must stop the test on the VM too —
// under --strict-bytecode, so a silent fallback to the evaluator cannot make
// this pass.
func TestNestedBlockChecks_FailOnTheVM(t *testing.T) {
	failing := []string{
		"nested_block_if_arm.ail",
		"nested_block_bare.ail",
		"nested_block_depth2_match.ail",
		"nested_block_depth3_let.ail",
		"nested_block_lambda.ail",
	}
	run := func(t *testing.T, fixture string) *SuiteResult {
		t.Helper()
		src, err := os.ReadFile(filepath.Join("testdata", "assert", fixture))
		if err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(t.TempDir(), fixture)
		if err := os.WriteFile(path, src, 0o644); err != nil {
			t.Fatal(err)
		}
		return runEngine(t, path, true, true, 0)
	}
	for _, fixture := range failing {
		t.Run(fixture, func(t *testing.T) {
			res := run(t, fixture)
			if res.FailedTests != 1 || res.PassedTests != 0 {
				t.Fatalf("want 0 passed / 1 failed on the VM, got %d/%d", res.PassedTests, res.FailedTests)
			}
			if errText := firstFailureError(res); !strings.Contains(errText, "test check failed:") {
				t.Fatalf("failed for the wrong reason: %s", errText)
			}
		})
	}
	t.Run("nested_block_all_pass.ail", func(t *testing.T) {
		res := run(t, "nested_block_all_pass.ail")
		if res.PassedTests != 1 || res.FailedTests != 0 {
			t.Fatalf("want 1 passed on the VM, got %d/%d: %s", res.PassedTests, res.FailedTests, firstFailureError(res))
		}
	})
}
