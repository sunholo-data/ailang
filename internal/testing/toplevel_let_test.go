package testing

// Regression tests for top-level value bindings under `ailang test`
// (fixtures: testdata/toplevel_let).
//
// The harness evaluated every module's value `let`s in the shared environment,
// where only the module under test's bare names live, and dropped the error.
// In an imported module `let alias = plain` (or a std/array + std/list chain)
// was left unbound, so the test failed later with "undefined variable: table"
// while `ailang run` printed the right answer. A binding that genuinely
// failed was hidden the same way. The harness also compiled in ModeEval, which
// evaluated the root's first declaration a second time on a throwaway
// evaluator: a root value `let` built from an imported one never finished.

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/lexer"
	"github.com/sunholo-data/ailang/internal/parser"
)

// runToplevelLetFixture copies the fixture package to a temp dir, runs `file`
// from there by relative path (as the CLI is used) and returns the result.
func runToplevelLetFixture(t *testing.T, file string, cfg TestConfig) *SuiteResult {
	t.Helper()
	dir := t.TempDir()
	src := filepath.Join("testdata", "toplevel_let")
	entries, err := os.ReadDir(src)
	if err != nil {
		t.Fatal(err)
	}
	for _, ent := range entries {
		if ent.IsDir() || !strings.HasSuffix(ent.Name(), ".ail") {
			continue
		}
		b, err := os.ReadFile(filepath.Join(src, ent.Name()))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, ent.Name()), b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	t.Chdir(dir)
	source, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	p := parser.New(lexer.New(string(source), file))
	parsed := p.ParseFile()
	if errs := p.Errors(); len(errs) != 0 {
		t.Fatalf("parse errors: %v", errs)
	}
	cfg.WorkspaceRoot, cfg.SeedMode = dir, SeedModeDerived
	result, err := RunTestsFromFileWithConfig(file, parsed, cfg)
	if err != nil {
		t.Fatalf("RunTestsFromFileWithConfig: %v", err)
	}
	return result
}

func requireAllPass(t *testing.T, r *SuiteResult, want int) {
	t.Helper()
	if r.FailedTests > 0 {
		t.Fatalf("expected 0 failures, got %d; first error: %s", r.FailedTests, firstFailureError(r))
	}
	if r.PassedTests != want {
		t.Fatalf("expected %d passing tests, got %d", want, r.PassedTests)
	}
}

// An imported module's value lets reference each other by bare name, through
// std/array and std/list callbacks; the module under test (which sorts BEFORE
// the import) builds its own value let from them. Named and inline tests, on
// both engines.
func TestImportedTopLevelLetChain(t *testing.T) {
	for _, tc := range []struct {
		name string
		cfg  TestConfig
	}{
		{"evaluator", TestConfig{Evaluator: true}},
		{"vm", TestConfig{StrictBytecode: true}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := runToplevelLetFixture(t, "a_test.ail", tc.cfg)
			requireAllPass(t, r, 4) // 3 named + 1 inline row
		})
	}
}

// The same chain in the module under test itself.
func TestRootTopLevelLetChain(t *testing.T) {
	r := runToplevelLetFixture(t, "root_test.ail", TestConfig{})
	requireAllPass(t, r, 2)
}

// A top-level binding that fails when evaluated fails the test with the
// binding's own error — the message `ailang run` prints — not a later
// "undefined variable".
func TestTopLevelLetErrorSurfaces(t *testing.T) {
	for _, evaluator := range []bool{true, false} {
		t.Run(fmt.Sprintf("evaluator=%t", evaluator), func(t *testing.T) {
			r := runToplevelLetFixture(t, "broken_test.ail", TestConfig{Evaluator: evaluator})
			if r.FailedTests != 1 {
				t.Fatalf("expected the test to fail, got %d failures / %d passes", r.FailedTests, r.PassedTests)
			}
			const want = "evaluation error: failed to evaluate let bad in module broken: RT001: integer division by zero"
			if msg := firstFailureError(r); !strings.HasPrefix(msg, want) {
				t.Errorf("error %q, want %q", msg, want)
			}
		})
	}
}
