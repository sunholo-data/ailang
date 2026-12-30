package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/sunholo-data/ailang/internal/pkg"
	"github.com/sunholo-data/ailang/internal/smt"
	"github.com/sunholo-data/ailang/internal/testutil"
)

// M-PKG-QUALITY-LADDER M3 — the publisher-side command and the publish gate.
// runAilangBin executes from the project root; publish reads its cwd, so the
// dry-run arms use RunBounded with the fixture as working directory.

func fixtureDir(t *testing.T, name string) string {
	t.Helper()
	abs, err := filepath.Abs(filepath.Join("..", "..", "internal", "pkg", "testdata", "quality", name))
	if err != nil {
		t.Fatal(err)
	}
	return abs
}

func TestPkgQuality_JSONReportOnFlatFixture(t *testing.T) {
	if !smt.Z3Available() {
		t.Skip("z3 not available (Windows CI has no z3)")
	}
	bin := buildAilang(t)
	out, stderr, exit := runAilangBin(t, bin, "pkg", "quality", "--json", "--no-run", filepath.Join("internal", "pkg", "testdata", "quality", "flat_self_import"))
	if exit != 0 {
		t.Fatalf("pkg quality exited %d\nstderr:\n%s\nstdout:\n%s", exit, stderr, out)
	}
	var r pkg.QualityReport
	if err := json.Unmarshal([]byte(out), &r); err != nil {
		t.Fatalf("decode: %v\n%s", err, out)
	}
	if r.Schema != pkg.QualitySchema || r.Mode != "publisher" {
		t.Errorf("schema/mode = %q/%q", r.Schema, r.Mode)
	}
	if !r.Compile.OK || r.Compile.Source != pkg.SourceServer {
		t.Errorf("compile = %+v", r.Compile)
	}
	if r.Contracts.Verified != 2 || r.Contracts.Total != 2 || r.Contracts.Counterexample != 0 {
		t.Errorf("contracts = %+v", r.Contracts)
	}
	if !strings.HasPrefix(r.Interface.HashV2, "sha256:ifacev2:") || r.Interface.Signatures == 0 {
		t.Errorf("interface = %+v", r.Interface)
	}
	if r.Style.ExportedFuncs != 4 || r.Style.PureExports != 4 {
		t.Errorf("style = %+v (fixture exports 4 pure funcs)", r.Style)
	}
	if len(r.Gates) != 0 {
		t.Errorf("unexpected gates: %v", r.Gates)
	}
	// --no-run discovers but never executes: no pass/fail counts, an explicit note.
	if r.Tests == nil || r.Tests.Passed+r.Tests.Failed != 0 || !strings.Contains(r.Tests.Notes, "not run") {
		t.Errorf("--no-run must discover without executing: %+v", r.Tests)
	}
}

// --strict: the fixture has 2 uncontracted exports → PUB011 becomes a gate (exit 2).
func TestPkgQuality_StrictGatesUncontractedExports(t *testing.T) {
	if !smt.Z3Available() {
		t.Skip("z3 not available (Windows CI has no z3)")
	}
	bin := buildAilang(t)
	out, _, exit := runAilangBin(t, bin, "pkg", "quality", "--json", "--no-run", "--strict", filepath.Join("internal", "pkg", "testdata", "quality", "flat_self_import"))
	if exit != 2 {
		t.Fatalf("exit = %d, want 2\n%s", exit, out)
	}
	if !strings.Contains(out, `"code": "PUB011"`) {
		t.Errorf("expected PUB011 gate:\n%s", out)
	}
}

// publish --dry-run refuses a refuted contract with the same code the
// validator would return (PUB006), before any tarball is built.
func TestPublishDryRun_RefusesRefutedContract(t *testing.T) {
	if !smt.Z3Available() {
		t.Skip("z3 not available (Windows CI has no z3)")
	}
	bin := buildAilang(t)
	out, stderr, exit := testutil.RunBounded(t, fixtureDir(t, "refuted"), 90*time.Second, bin, "publish", "--dry-run")
	if exit == 0 {
		t.Fatalf("dry-run must fail on a refuted contract\n%s", out)
	}
	combined := out + stderr
	if !strings.Contains(combined, "PUB006") || !strings.Contains(combined, "quality gate") {
		t.Errorf("expected a PUB006 quality-gate refusal:\n%s", combined)
	}
}

func TestPublishDryRun_CleanFixturePasses(t *testing.T) {
	if !smt.Z3Available() {
		t.Skip("z3 not available (Windows CI has no z3)")
	}
	bin := buildAilang(t)
	out, stderr, exit := testutil.RunBounded(t, fixtureDir(t, "flat_self_import"), 90*time.Second, bin, "publish", "--dry-run")
	if exit != 0 {
		t.Fatalf("dry-run exited %d\n%s\n%s", exit, out, stderr)
	}
	if !strings.Contains(out, "Dry run complete") || !strings.Contains(out, "2/2 verified") {
		t.Errorf("dry-run output must carry the quality report and complete:\n%s", out)
	}
	// #636: tarball, content and interface digests are printed in full.
	for _, label := range []string{"Tarball hash", "Content hash", "Interface hash"} {
		if !regexp.MustCompile(label + `: sha256:[0-9a-f]{64}\n`).MatchString(out) {
			t.Errorf("dry-run must print the full %s:\n%s", label, out)
		}
	}
}

// #1305: `--no-run` on a package that ships a _smoke.ail discovers the smoke
// without executing it and must not report it as a PUB015 failure (exit 2).
func TestPkgQuality_NoRunSmokeIsNotRunNotFailed(t *testing.T) {
	bin := buildAilang(t)
	dir := copyFlatFixture(t)
	// Pure: the fixture's [effects] max = [] and the smoke compiles with the package.
	smoke := "module _smoke\n\nexport func main() -> () = ()\n"
	if err := os.WriteFile(filepath.Join(dir, pkg.SmokeFile), []byte(smoke), 0o644); err != nil {
		t.Fatal(err)
	}
	out, stderr, exit := runAilangBin(t, bin, "pkg", "quality", "--json", "--no-run", dir)
	var r pkg.QualityReport
	if err := json.Unmarshal([]byte(out), &r); err != nil {
		t.Fatalf("decode: %v\nstdout:\n%s\nstderr:\n%s", err, out, stderr)
	}
	for _, g := range r.Gates {
		if g.Code == "PUB015" {
			t.Errorf("un-run smoke reported as a PUB015 gate: %v", r.Gates)
		}
	}
	if r.Smoke == nil || !r.Smoke.Present || !r.Smoke.NotRun || !strings.Contains(r.Smoke.Notes, "not run") {
		t.Errorf("--no-run must report the smoke as present but not run: %+v", r.Smoke)
	}
	if exit != 0 {
		t.Errorf("exit = %d, want 0 (the smoke was never evaluated)\ngates: %v", exit, r.Gates)
	}
}

// #3030: an installed shim must be able to start its declared entry.
// Two commands share the file but require different grants.
func TestPkgQuality_BinEntryCaps(t *testing.T) {
	dir := copyFlatFixture(t)
	path := filepath.Join(dir, "ailang.toml")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	manifest := strings.Replace(string(raw), "max = []", `max = ["IO", "FS"]`, 1) + `
[bin]
hello = { module = "test/flatself/cli", caps = "IO" }
save = { module = "test/flatself/cli", entry = "saveFile", caps = "IO" }
`
	const source = `module test/flatself/cli
import std/io (println)
import std/fs (writeFile)
export func main() -> () ! {IO} = println("hello")
export func saveFile() -> () ! {FS} = writeFile("output", "hello")
`
	if err := os.WriteFile(filepath.Join(dir, "cli.ail"), []byte(source), 0644); err != nil {
		t.Fatal(err)
	}
	bin := buildAilang(t)
	check := func(manifest string, wantError string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(manifest), 0644); err != nil {
			t.Fatal(err)
		}
		out, stderr, exit := runAilangBin(t, bin, "pkg", "quality", "--json", "--no-run", dir)
		var report pkg.QualityReport
		if err := json.Unmarshal([]byte(out), &report); err != nil || !report.Compile.OK {
			t.Fatalf("quality: %v\n%s\n%s", err, out, stderr)
		}
		var failures []string
		for _, g := range report.Gates {
			if g.Code == "PUB043" {
				failures = append(failures, g.Msg)
			}
		}
		if wantError != "" {
			if exit != 2 || len(failures) != 1 || !strings.Contains(failures[0], "[bin].save") ||
				!strings.Contains(failures[0], wantError) {
				t.Errorf("quality exit %d, want one %q gate for save, got %v", exit, wantError, report.Gates)
			}
		} else if len(failures) != 0 {
			t.Errorf("unexpected bin gates: %v", failures)
		}
	}
	check(manifest, "missing FS")
	out, stderr, exit := testutil.RunBounded(t, dir, 90*time.Second, bin, "publish", "--dry-run")
	if exit == 0 || !strings.Contains(out+stderr, "E_CAPS_MISSING") || !strings.Contains(out+stderr, "PUB043") || !strings.Contains(out+stderr, "[bin].save") {
		t.Errorf("publish exit %d, want bin gate\n%s%s", exit, out, stderr)
	}
	saveCaps := func(caps string) string {
		return strings.Replace(manifest, `entry = "saveFile", caps = "IO"`, `entry = "saveFile", caps = "`+caps+`"`, 1)
	}
	check(saveCaps("none"), "missing FS")
	check(saveCaps("IO,FSS"), "unknown capability")
	check(saveCaps("IO,FS[mode=write]"), "")
	check(strings.ReplaceAll(manifest, `, caps = "IO"`, ""), "")
}
