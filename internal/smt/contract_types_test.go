package smt_test

import (
	"os"
	"path/filepath"
	"strings"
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

// A callee's requires and ensures were encoded with the CALLER's node types, so
// `xs != []` over [string] compared a (Seq String) with a (Seq Int) and every
// caller ended in a Z3 sort error, including one that really breaks the requires.
func TestImportedContractUsesItsOwnModulesTypes(t *testing.T) {
	got := verifyFixtureFile(t, "contract_types", "ct/calls.ail")
	requireStatuses(t, got, map[string]string{
		"viaSpec": "verified", "viaSpecEmpty": "counterexample",
		"viaBody": "verified", "viaBodyEmpty": "counterexample",
		"viaEnsures": "verified",
	})
}

// A module constant is not declared in the script: say so, and still use the
// contract of a helper whose body reads one.
func TestModuleConstantIsASkipNotASolverError(t *testing.T) {
	got := verifyFixtureFile(t, "contract_types", "ct/consts.ail")
	requireStatuses(t, got, map[string]string{
		"readsOwn": "skipped", "viaContract": "verified", "shadows": "verified", "letShadows": "verified",
	})
	if r := got["readsOwn"]; !strings.Contains(r.Reason, `module constant "own"`) {
		t.Errorf("readsOwn: the reason does not name the constant: %s", r.Reason)
	}
	for name, r := range got {
		if strings.Contains(r.Reason, "unknown constant limit") || strings.Contains(r.Reason, "unknown constant own") {
			t.Errorf("%s: a constant reached Z3: %s", name, r.Reason)
		}
	}
	// top's body is a constant this module does not see: nothing is known of it.
	if s := got["viaHelper"].Status; s == "verified" || s == "error" {
		t.Errorf("viaHelper: got %s (%s)", s, got["viaHelper"].Reason)
	}
	if s := got["constantNamedResult"].Status; s == "verified" {
		t.Errorf("constantNamedResult: proved result == 5 for a function returning 7")
	}
}

// `(_ is None)` names no datatype; Z3 refuses it when the query has Option at
// two element types.
func TestOptionTestsAtTwoElementTypes(t *testing.T) {
	got := verifyFixtureFile(t, "contract_types", "ct/two_options.ail")
	requireStatuses(t, got, map[string]string{"helpers": "verified", "patterns": "verified", "wrong": "counterexample"})
}
