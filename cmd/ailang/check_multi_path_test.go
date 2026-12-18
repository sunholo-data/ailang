package main

// Tests for M-CHECK-MULTI-FILE: `ailang check` checks every path given instead
// of silently dropping positional arguments after Arg(0), honors `--fix` in
// directory and multi-path mode, and refuses unsupported combinations with
// exit code 2.

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func writeCheckFixture(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestCollectCheckFiles_OrderDedupeDebrisAndMissing(t *testing.T) {
	root := t.TempDir()
	a := filepath.Join(root, "sub", "a.ail")
	b := filepath.Join(root, "sub", "b.ail")
	c := filepath.Join(root, "c.ail")
	debris := filepath.Join(root, "sub", "_namedtest_body_12345.ail")
	for _, p := range []string{a, b, c, debris} {
		writeCheckFixture(t, p, "module m\nexport pure func f(x: int) -> int = x\n")
	}

	// Explicit file inside sub, then sub itself, then c.ail:
	// argument order preserved, b.ail checked once, debris skipped and reported.
	subDir := filepath.Join(root, "sub")
	files, gotDebris, err := collectCheckFiles([]string{b, subDir, c})
	if err != nil {
		t.Fatalf("collectCheckFiles unexpected error: %v", err)
	}
	wantFiles := []string{b, a, c}
	if !reflect.DeepEqual(files, wantFiles) {
		t.Errorf("files = %q, want %q", files, wantFiles)
	}
	if len(gotDebris) != 1 || filepath.Clean(gotDebris[0]) != filepath.Clean(debris) {
		t.Errorf("debris = %q, want [%q]", gotDebris, debris)
	}

	// Missing root returns a loud "cannot access" error.
	missing := filepath.Join(root, "does_not_exist.ail")
	_, _, err = collectCheckFiles([]string{c, missing})
	if err == nil || !strings.Contains(err.Error(), "cannot access") || !strings.Contains(err.Error(), missing) {
		t.Errorf("missing root err = %v, want error containing 'cannot access' and %q", err, missing)
	}
}

func TestCheckCommandChecksEveryFileGiven(t *testing.T) {
	bin := buildAilang(t)
	dir := t.TempDir()
	good1 := filepath.Join(dir, "a.ail")
	good2 := filepath.Join(dir, "good.ail")
	bad := filepath.Join(dir, "b.ail")

	writeCheckFixture(t, good1, "module a\nexport pure func f(x: int) -> int = x + 1\n")
	writeCheckFixture(t, good2, "module good\nexport pure func h(x: int) -> int = x + 2\n")
	writeCheckFixture(t, bad, "module b\nexport pure func g(x: int) -> int = x + \"oops\"\n")

	// Two good files -> exit 0, aggregate summary.
	stdout, stderr, exit := runAilangBin(t, bin, "check", "--relax-modules", good1, good2)
	if exit != 0 {
		t.Fatalf("two good files: exit %d, want 0\nstdout:\n%s\nstderr:\n%s", exit, stdout, stderr)
	}
	if !strings.Contains(stdout, "2 files checked, all passed!") {
		t.Errorf("two good files: stdout missing aggregate pass summary:\n%s", stdout)
	}

	// Good + bad -> exit 1, error names bad file.
	stdout, stderr, exit = runAilangBin(t, bin, "check", "--relax-modules", good1, bad)
	if exit != 1 {
		t.Fatalf("good+bad: exit %d, want 1\nstdout:\n%s\nstderr:\n%s", exit, stdout, stderr)
	}
	combined := stdout + stderr
	if !strings.Contains(combined, bad) {
		t.Errorf("good+bad: output does not name failing file %q:\n%s", bad, combined)
	}
	if !strings.Contains(stdout, "2 files checked: 1 passed, 1 failed") {
		t.Errorf("good+bad: stdout missing failure summary:\n%s", stdout)
	}

	// Bad + good -> exit 1, error names bad file, good file still checked.
	stdout, stderr, exit = runAilangBin(t, bin, "check", "--relax-modules", bad, good1)
	if exit != 1 {
		t.Fatalf("bad+good: exit %d, want 1\nstdout:\n%s\nstderr:\n%s", exit, stdout, stderr)
	}
	if !strings.Contains(stdout+stderr, bad) {
		t.Errorf("bad+good: output does not name failing file %q:\n%s", bad, stdout+stderr)
	}
	if !strings.Contains(stdout, "2 files checked: 1 passed, 1 failed") {
		t.Errorf("bad+good: stdout missing failure summary:\n%s", stdout)
	}

	// Quiet mode with failing second file prints error to stderr and exits 1.
	stdout, stderr, exit = runAilangBin(t, bin, "check", "--quiet", "--relax-modules", good1, bad)
	if exit != 1 {
		t.Fatalf("quiet good+bad: exit %d, want 1\nstdout:\n%s\nstderr:\n%s", exit, stdout, stderr)
	}
	if !strings.Contains(stderr, bad) {
		t.Errorf("quiet good+bad: stderr does not name failing file %q:\n%s", bad, stderr)
	}
}

func TestCheck_MultiPathFlagsAfterPaths(t *testing.T) {
	bin := buildAilang(t)
	dir := t.TempDir()
	good := filepath.Join(dir, "a.ail")
	bad1 := filepath.Join(dir, "b.ail")
	bad2 := filepath.Join(dir, "c.ail")

	writeCheckFixture(t, good, "module a\nexport pure func f(x: int) -> int = x + 1\n")
	writeCheckFixture(t, bad1, "module b\nexport pure func g(x: int) -> int = x + \"oops\"\n")
	writeCheckFixture(t, bad2, "module c\nexport pure func h(x: int) -> int = x + true\n")

	// Flags after paths: --json and --relax-modules after both files.
	stdout, stderr, exit := runAilangBin(t, bin, "check", bad1, bad2, "--json", "--relax-modules")
	if exit != 1 {
		t.Fatalf("two bad files --json: exit %d, want 1\nstdout:\n%s\nstderr:\n%s", exit, stdout, stderr)
	}
	var got checkJSONOutput
	if err := json.Unmarshal([]byte(stdout), &got); err != nil {
		t.Fatalf("decode JSON output: %v\nstdout:\n%s\nstderr:\n%s", err, stdout, stderr)
	}
	if got.Passed {
		t.Errorf("passed = true, want false")
	}
	if got.ErrorCount != 2 || len(got.Errors) != 2 {
		t.Errorf("error_count = %d (len %d), want 2; errors = %+v", got.ErrorCount, len(got.Errors), got.Errors)
	}
	if !strings.Contains(got.Errors[0].Message, bad1) || !strings.Contains(got.Errors[1].Message, bad2) {
		t.Errorf("errors do not name both failing files:\n  [0]: %+v\n  [1]: %+v", got.Errors[0], got.Errors[1])
	}

	// Passing multi-file with --json after paths.
	stdout, stderr, exit = runAilangBin(t, bin, "check", good, good, "--json", "--relax-modules")
	if exit != 0 {
		t.Fatalf("passing --json: exit %d, want 0\nstdout:\n%s\nstderr:\n%s", exit, stdout, stderr)
	}
	var okOut checkJSONOutput
	if err := json.Unmarshal([]byte(stdout), &okOut); err != nil {
		t.Fatalf("decode passing JSON: %v\nstdout:\n%s", err, stdout)
	}
	if !okOut.Passed || okOut.ErrorCount != 0 {
		t.Errorf("passing JSON = %+v, want passed=true error_count=0", okOut)
	}
}

func TestCheck_MultiPathMixedFileAndDir(t *testing.T) {
	bin := buildAilang(t)
	root := t.TempDir()
	dir1 := filepath.Join(root, "dir1")
	dir2 := filepath.Join(root, "dir2")

	f1 := filepath.Join(dir1, "a.ail")
	f2 := filepath.Join(dir1, "b.ail")
	f3 := filepath.Join(dir2, "c.ail")
	writeCheckFixture(t, f1, "module a\nexport pure func f(x: int) -> int = x + 1\n")
	writeCheckFixture(t, f2, "module b\nexport pure func g(x: int) -> int = x + 2\n")
	writeCheckFixture(t, f3, "module c\nexport pure func h(x: int) -> int = x + 3\n")

	// Pass f2 explicitly alongside dir1 (which contains f1 and f2) and dir2:
	// f2 must be deduplicated (3 files total, not 4) and checked first.
	stdout, stderr, exit := runAilangBin(t, bin, "check", "--relax-modules", f2, dir1, dir2)
	if exit != 0 {
		t.Fatalf("mixed file+dir: exit %d, want 0\nstdout:\n%s\nstderr:\n%s", exit, stdout, stderr)
	}
	if !strings.Contains(stdout, "3 files checked, all passed!") {
		t.Errorf("expected 3 deduplicated files checked, got:\n%s", stdout)
	}
	idxF2 := strings.Index(stdout, f2)
	idxF1 := strings.Index(stdout, f1)
	idxF3 := strings.Index(stdout, f3)
	if idxF2 < 0 || idxF1 < 0 || idxF3 < 0 || !(idxF2 < idxF1 && idxF1 < idxF3) {
		t.Errorf("argument order not preserved (want f2 < f1 < f3): indices %d, %d, %d\nstdout:\n%s", idxF2, idxF1, idxF3, stdout)
	}
}

func TestCheck_MultiPathMissingRoot(t *testing.T) {
	bin := buildAilang(t)
	dir := t.TempDir()
	good := filepath.Join(dir, "a.ail")
	missing := filepath.Join(dir, "nosuch.ail")
	writeCheckFixture(t, good, "module a\nexport pure func f(x: int) -> int = x + 1\n")

	_, stderr, exit := runAilangBin(t, bin, "check", "--relax-modules", good, missing)
	if exit != 1 {
		t.Fatalf("missing root: exit %d, want 1\nstderr:\n%s", exit, stderr)
	}
	if !strings.Contains(stderr, "cannot access") || !strings.Contains(stderr, missing) {
		t.Errorf("missing root stderr = %q, want 'cannot access' naming %q", stderr, missing)
	}
}

func TestCheck_MultiPathStrictBytecodeRefused(t *testing.T) {
	bin := buildAilang(t)
	dir := t.TempDir()
	a := filepath.Join(dir, "a.ail")
	b := filepath.Join(dir, "b.ail")
	writeCheckFixture(t, a, "module a\nexport pure func f(x: int) -> int = x + 1\n")
	writeCheckFixture(t, b, "module b\nexport pure func g(x: int) -> int = x + 2\n")

	_, stderr, exit := runAilangBin(t, bin, "check", "--strict-bytecode", a, b)
	if exit != 2 {
		t.Fatalf("--strict-bytecode multi-path: exit %d, want 2\nstderr:\n%s", exit, stderr)
	}
	if !strings.Contains(stderr, "--strict-bytecode") || !strings.Contains(stderr, filepath.Base(b)) {
		t.Errorf("--strict-bytecode multi-path stderr = %q, want refusal naming --strict-bytecode and %q", stderr, b)
	}
}

func TestCheck_PackageExtraArgRefused(t *testing.T) {
	bin := buildAilang(t)
	dir := t.TempDir()
	extra := filepath.Join(dir, "extra.ail")
	writeCheckFixture(t, extra, "module extra\nexport pure func f(x: int) -> int = x\n")

	_, stderr, exit := runAilangBin(t, bin, "check", "--package", dir, extra)
	if exit != 2 {
		t.Fatalf("--package extra arg: exit %d, want 2\nstderr:\n%s", exit, stderr)
	}
	if !strings.Contains(stderr, "--package") || !strings.Contains(stderr, filepath.Base(extra)) {
		t.Errorf("--package extra arg stderr = %q, want refusal naming --package and %q", stderr, extra)
	}
}

func TestCheck_FixPackageRefused(t *testing.T) {
	bin := buildAilang(t)
	dir := t.TempDir()

	_, stderr, exit := runAilangBin(t, bin, "check", "--fix", "--package", dir)
	if exit != 2 {
		t.Fatalf("--fix --package: exit %d, want 2\nstderr:\n%s", exit, stderr)
	}
	if !strings.Contains(stderr, "--fix") || !strings.Contains(stderr, "--package") {
		t.Errorf("--fix --package stderr = %q, want refusal naming --fix and --package", stderr)
	}
}

func TestCheck_FixDirectoryAppliesFixes(t *testing.T) {
	bin := buildAilang(t)
	dir := t.TempDir()
	fixable := filepath.Join(dir, "fixable.ail")
	okFile := filepath.Join(dir, "ok.ail")

	writeCheckFixture(t, fixable, "module fixable\n# python-style comment\nexport pure func f(x: int) -> int = x + 1\n")
	writeCheckFixture(t, okFile, "module ok\nexport pure func g(x: int) -> int = x + 2\n")

	stdout, stderr, exit := runAilangBin(t, bin, "check", "--relax-modules", "--fix", dir)
	if exit != 0 {
		t.Fatalf("check --fix <dir>: exit %d, want 0\nstdout:\n%s\nstderr:\n%s", exit, stdout, stderr)
	}
	gotBytes, err := os.ReadFile(fixable)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(gotBytes), "-- python-style comment") {
		t.Errorf("check --fix <dir> did not rewrite '#' comment:\n%s", string(gotBytes))
	}

	// Also verify multi-file --fix rewrites files across multiple roots.
	fixable2 := filepath.Join(dir, "fixable2.ail")
	writeCheckFixture(t, fixable2, "module fixable2\n# another comment\nexport pure func h(x: int) -> int = x + 3\n")
	stdout, stderr, exit = runAilangBin(t, bin, "check", "--relax-modules", "--fix", okFile, fixable2)
	if exit != 0 {
		t.Fatalf("check --fix multi-file: exit %d, want 0\nstdout:\n%s\nstderr:\n%s", exit, stdout, stderr)
	}
	gotBytes2, err := os.ReadFile(fixable2)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(gotBytes2), "-- another comment") {
		t.Errorf("check --fix multi-file did not rewrite '#' comment:\n%s", string(gotBytes2))
	}
}
