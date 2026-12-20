package main

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
)

type packageTestJSON struct {
	TotalTests  int `json:"total_tests"`
	PassedTests int `json:"passed_tests"`
	FailedTests int `json:"failed_tests"`
	Tests       []struct {
		Name   string `json:"name"`
		Status string `json:"status"`
	} `json:"tests"`
}

// #959: `ailang test --package` must discover and run inline `test "..." { ... }`
// and `tests [...]` blocks even when a package has no `*_test.ail` files.
func TestPackageTest_InlineOnly(t *testing.T) {
	bin := buildAilang(t)
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "ailang.toml"), `[package]
name = "probe/inlineonly"
version = "0.1.0"
edition = "1"

[exports]
modules = ["probe/inlineonly/math"]
`)
	writeFile(t, filepath.Join(dir, "math.ail"), `module probe/inlineonly/math

export pure func double(x: int) -> int
  tests [(0, 0), (3, 6)]
{
  x * 2
}

test "double negative" { double(-4) == -8 }
`)

	stdout, stderr, exit := runAilangBin(t, bin, "test", "--package", "--format", "json", dir)
	if exit != 0 {
		t.Fatalf("expected exit 0, got %d\nstdout:\n%s\nstderr:\n%s", exit, stdout, stderr)
	}
	var out packageTestJSON
	if err := json.Unmarshal([]byte(stdout), &out); err != nil {
		t.Fatalf("stdout is not valid JSON: %v\nstdout:\n%s", err, stdout)
	}
	if out.TotalTests != 3 || out.PassedTests != 3 || out.FailedTests != 0 {
		t.Fatalf("unexpected counts: total=%d passed=%d failed=%d tests=%+v\nstderr:\n%s",
			out.TotalTests, out.PassedTests, out.FailedTests, out.Tests, stderr)
	}
}

// #959: `ailang test --package` with both `*_test.ail` and inline tests must
// run both sets exactly once (zero duplicates).
func TestPackageTest_BothInlineAndTestFilesNoDuplicates(t *testing.T) {
	bin := buildAilang(t)
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "ailang.toml"), `[package]
name = "probe/both"
version = "0.1.0"
edition = "1"

[exports]
modules = ["probe/both/math"]
`)
	writeFile(t, filepath.Join(dir, "math.ail"), `module probe/both/math

export pure func inc(x: int) -> int
  tests [(1, 2)]
{
  x + 1
}

test "inline inc zero" { inc(0) == 1 }
`)
	writeFile(t, filepath.Join(dir, "math_test.ail"), `module probe/both/math_test
import probe/both/math (inc)

test "external inc five" { inc(5) == 6 }
`)

	stdout, stderr, exit := runAilangBin(t, bin, "test", "--package", "--format", "json", dir)
	if exit != 0 {
		t.Fatalf("expected exit 0, got %d\nstdout:\n%s\nstderr:\n%s", exit, stdout, stderr)
	}
	var out packageTestJSON
	if err := json.Unmarshal([]byte(stdout), &out); err != nil {
		t.Fatalf("stdout is not valid JSON: %v\nstdout:\n%s", err, stdout)
	}
	if out.TotalTests != 3 || out.PassedTests != 3 || out.FailedTests != 0 {
		t.Fatalf("unexpected counts: total=%d passed=%d failed=%d tests=%+v\nstderr:\n%s",
			out.TotalTests, out.PassedTests, out.FailedTests, out.Tests, stderr)
	}
	seen := map[string]int{}
	for _, tc := range out.Tests {
		seen[tc.Name]++
		if seen[tc.Name] > 1 {
			t.Fatalf("duplicate test executed: %q (all=%+v)", tc.Name, out.Tests)
		}
	}
}

// #959: When a package has neither `*_test.ail` nor inline tests, report both.
func TestPackageTest_NoTestsMessage(t *testing.T) {
	bin := buildAilang(t)
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "ailang.toml"), `[package]
name = "probe/empty"
version = "0.1.0"
edition = "1"

[exports]
modules = ["probe/empty/lib"]
`)
	writeFile(t, filepath.Join(dir, "lib.ail"), "module probe/empty/lib\nexport pure func one() -> int = 1\n")

	stdout, stderr, exit := runAilangBin(t, bin, "test", "--package", dir)
	if exit != 0 {
		t.Fatalf("expected exit 0, got %d\nstdout:\n%s\nstderr:\n%s", exit, stdout, stderr)
	}
	if !strings.Contains(stdout, "No *_test.ail files or inline tests found") {
		t.Fatalf("expected clear empty message mentioning inline tests, got stdout=%q stderr=%q", stdout, stderr)
	}
}

// #1955: `ailang run --verify-contracts` and `ailang test` must evaluate
// bounded `forall` quantifiers in `ensures` clauses at runtime.
func TestForallContractRuntime(t *testing.T) {
	bin := buildAilang(t)
	dir := t.TempDir()

	passFile := filepath.Join(dir, "forall_pass.ail")
	writeFile(t, passFile, `module forall_pass
import std/list (length)

export pure func two(n: int) -> [int]
  ensures { forall i: 0..length(result) => _list_nth(result, i) >= 0 }
{ [1, 2] }

export func main() -> int ! {} {
  let _ = two(0);
  0
}
`)
	if stdout, stderr, exit := runAilangBin(t, bin, "run", "--verify-contracts", "--entry", "main", passFile); exit != 0 {
		t.Fatalf("run --verify-contracts pass: exit=%d\nstdout=%s\nstderr=%s", exit, stdout, stderr)
	}
	if stdout, stderr, exit := runAilangBin(t, bin, "test", passFile); exit != 0 {
		t.Fatalf("test pass: exit=%d\nstdout=%s\nstderr=%s", exit, stdout, stderr)
	}

	failFile := filepath.Join(dir, "forall_fail.ail")
	writeFile(t, failFile, `module forall_fail
import std/list (length)

export pure func bad(n: int) -> [int]
  ensures { forall i: 0..length(result) => _list_nth(result, i) >= 0 }
{ [1, -1] }

export func main() -> int ! {} {
  let _ = bad(0);
  0
}
`)
	stdout, stderr, exit := runAilangBin(t, bin, "run", "--verify-contracts", "--entry", "main", failFile)
	combined := stdout + stderr
	if exit == 0 || !strings.Contains(combined, "ensures") {
		t.Fatalf("run --verify-contracts fail: expected non-zero exit with ensures violation, got exit=%d\nstdout=%s\nstderr=%s", exit, stdout, stderr)
	}
	if strings.Contains(combined, "core evaluation not implemented") {
		t.Fatalf("unexpected unimplemented forall error:\n%s", combined)
	}
}
