package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/pkg"
)

func writeFloorFixturePkg(t *testing.T, ailangFloor, src string) string {
	t.Helper()
	dir := t.TempDir()
	toml := `[package]
name = "test/floorpkg"
version = "0.1.0"
edition = "1"
`
	if ailangFloor != "" {
		toml += `ailang = "` + ailangFloor + `"` + "\n"
	}
	toml += `
[exports]
modules = ["test/floorpkg/core"]

[effects]
max = []

[release]
kind = "fix"
`
	if err := os.WriteFile(filepath.Join(dir, "ailang.toml"), []byte(toml), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "CHANGELOG.md"), []byte("## 0.1.0\n\nInitial release.\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "core.ail"), []byte(src), 0644); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestFloorMeasurePackageQualityRejectsStaleFloor(t *testing.T) {
	src := `module test/floorpkg/core
import std/list (nthOr)

export pure func pick(xs: [int]) -> int = nthOr(xs, 0, 0)
`
	dir := writeFloorFixturePkg(t, ">=0.54.18", src)
	manifest, inputs, err := measurePackageQuality(dir, qualityMeasureOptions{RunAttested: false})
	if err != nil {
		t.Fatalf("measurePackageQuality: %v", err)
	}
	report := pkg.BuildQualityReport(manifest, pkg.ModePublisher, inputs, false)
	if !report.HasGates() {
		t.Fatalf("expected PUB027 gate for stale floor, got no gates")
	}
	foundPUB027 := false
	for _, g := range report.Gates {
		if g.Code == "PUB027" && strings.Contains(g.Msg, "v0.60.3") {
			foundPUB027 = true
		}
	}
	if !foundPUB027 {
		t.Fatalf("expected PUB027 naming v0.60.3, got gates: %+v", report.Gates)
	}
}

func TestFloorMeasurePackageQualityAcceptsValidFloor(t *testing.T) {
	src := `module test/floorpkg/core
import std/list (nthOr)

export pure func pick(xs: [int]) -> int = nthOr(xs, 0, 0)
`
	dir := writeFloorFixturePkg(t, ">=0.60.3", src)
	manifest, inputs, err := measurePackageQuality(dir, qualityMeasureOptions{RunAttested: false})
	if err != nil {
		t.Fatalf("measurePackageQuality: %v", err)
	}
	report := pkg.BuildQualityReport(manifest, pkg.ModePublisher, inputs, false)
	for _, g := range report.Gates {
		if g.Code == "PUB027" {
			t.Fatalf("unexpected PUB027 gate for valid floor: %+v", g)
		}
	}
}

func TestFloorMeasurePackageQualityRejectsRemovedName(t *testing.T) {
	src := `module test/floorpkg/core
import std/list (nth_or)

export pure func pick(xs: [int]) -> int = nth_or(xs, 0, 0)
`
	dir := writeFloorFixturePkg(t, ">=0.45.0", src)
	manifest, inputs, err := measurePackageQuality(dir, qualityMeasureOptions{RunAttested: false})
	if err != nil {
		t.Fatalf("measurePackageQuality: %v", err)
	}
	report := pkg.BuildQualityReport(manifest, pkg.ModePublisher, inputs, false)
	foundPUB027 := false
	for _, g := range report.Gates {
		if g.Code == "PUB027" && strings.Contains(g.Msg, "v0.64.0") && strings.Contains(g.Msg, "nthOr") {
			foundPUB027 = true
		}
	}
	if !foundPUB027 {
		t.Fatalf("expected PUB027 naming v0.64.0 and nthOr even when compile fails, got gates: %+v", report.Gates)
	}
}

func TestFloorPublishDryRunRejectsStaleFloor(t *testing.T) {
	src := `module test/floorpkg/core
import std/list (nthOr)

export pure func pick(xs: [int]) -> int = nthOr(xs, 0, 0)
`
	dir := writeFloorFixturePkg(t, ">=0.54.18", src)
	origWD, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(origWD) })

	err = pkgPublishCommand([]string{"--dry-run"})
	if err == nil {
		t.Fatal("expected publish --dry-run to fail on stale ailang floor")
	}
	if !strings.Contains(err.Error(), "publish blocked by") {
		t.Errorf("expected quality gate refusal, got: %v", err)
	}
}

func TestFloorCheckWarningVER002(t *testing.T) {
	src := `module test/floorpkg/core
import std/list (nthOr)

export pure func pick(xs: [int]) -> int = nthOr(xs, 0, 0)
`
	staleDir := writeFloorFixturePkg(t, ">=0.54.18", src)
	msg := floorWarning(filepath.Join(staleDir, "core.ail"))
	if !strings.Contains(msg, "VER002") || !strings.Contains(msg, "v0.60.3") || !strings.Contains(msg, ">=0.60.3") {
		t.Errorf("expected VER002 warning naming v0.60.3 and >=0.60.3, got: %q", msg)
	}

	okDir := writeFloorFixturePkg(t, ">=0.60.3", src)
	if okMsg := floorWarning(filepath.Join(okDir, "core.ail")); okMsg != "" {
		t.Errorf("expected empty warning for satisfied floor, got: %q", okMsg)
	}
}

func TestFloorInstallEnforcesTarballManifest(t *testing.T) {
	t.Run("missing metadata floor refuses when tarball floor exceeds binary", func(t *testing.T) {
		var out, errOut bytes.Buffer
		err := enforceInstallFloor(&out, &errOut, "sunholo/parse", "0.59.0", "", ">=0.61.0", "0.60.4")
		if err == nil {
			t.Fatal("expected refusal when tarball floor >=0.61.0 exceeds binary 0.60.4")
		}
		if !strings.Contains(err.Error(), "requires AILANG >=0.61.0 (you have 0.60.4)") {
			t.Errorf("unexpected error message: %v", err)
		}
	})

	t.Run("disagreement between metadata and tarball warns and enforces tarball", func(t *testing.T) {
		var out, errOut bytes.Buffer
		err := enforceInstallFloor(&out, &errOut, "sunholo/parse", "0.59.0", ">=0.50.0", ">=0.61.0", "0.60.4")
		if err == nil {
			t.Fatal("expected refusal enforcing tarball floor >=0.61.0")
		}
		if !strings.Contains(errOut.String(), "disagrees with package ailang.toml") {
			t.Errorf("expected disagreement warning on stderr, got: %q", errOut.String())
		}
	})

	t.Run("satisfied tarball floor succeeds", func(t *testing.T) {
		var out, errOut bytes.Buffer
		err := enforceInstallFloor(&out, &errOut, "sunholo/parse", "0.59.0", "", ">=0.60.3", "1.0.2")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !strings.Contains(out.String(), "AILANG compatibility: >=0.60.3 (you have 1.0.2)") {
			t.Errorf("expected compatibility line, got: %q", out.String())
		}
	})
}

func TestFloorPackageDirRunVER003(t *testing.T) {
	dir := writeFloorFixturePkg(t, ">=0.60.3", "module test/floorpkg/core\n")

	err := checkPackageDirFloor(dir, "0.56.1")
	if err == nil {
		t.Fatal("expected VER003 refusal for binary 0.56.1 < >=0.60.3")
	}
	if !strings.Contains(err.Error(), "VER003 (package-floor)") || !strings.Contains(err.Error(), ">=0.60.3") || !strings.Contains(err.Error(), "0.56.1") {
		t.Errorf("unexpected VER003 message: %v", err)
	}

	if err := checkPackageDirFloor(dir, "1.0.2"); err != nil {
		t.Errorf("expected nil for satisfied binary 1.0.2, got: %v", err)
	}
	if err := checkPackageDirFloor(dir, "dev"); err != nil {
		t.Errorf("expected nil for dev binary, got: %v", err)
	}
}

func TestFloorLockPackageWarnings(t *testing.T) {
	var buf bytes.Buffer
	warnLockPackageFloors(&buf, []pkg.LockedPackage{
		{Name: "sunholo/observe", Version: "0.2.0", AILANG: ">=0.60.3"},
		{Name: "sunholo/old", Version: "0.1.0", AILANG: ">=0.40.0"},
	}, "0.56.1")
	got := buf.String()
	if !strings.Contains(got, "VER002") || !strings.Contains(got, "sunholo/observe@0.2.0") {
		t.Errorf("expected VER002 warning for sunholo/observe, got: %q", got)
	}
	if strings.Contains(got, "sunholo/old") {
		t.Errorf("did not expect warning for satisfied package sunholo/old: %q", got)
	}
}

func TestFloorRunFile(t *testing.T) {
	dir := writeFloorFixturePkg(t, ">=2.5.0", "module test/floorpkg/core\n")
	file := filepath.Join(dir, "core.ail")
	if err := checkRunFloor("", file, "1.9.0"); err == nil || !strings.Contains(err.Error(), "VER003") {
		t.Fatalf("expected VER003 for package source, got %v", err)
	}
}

func writeMultiFileFloorFixturePkg(t *testing.T, pkgName, ailangFloor string, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	var mods []string
	for rel := range files {
		if !strings.HasSuffix(rel, ".ail") {
			continue
		}
		mod := pkgName + "/" + strings.TrimSuffix(filepath.ToSlash(rel), ".ail")
		mods = append(mods, `"`+mod+`"`)
	}
	toml := `# fixture manifest comment
[package]
name = "` + pkgName + `"
version = "0.1.0"
edition = "1"
`
	if ailangFloor != "" {
		toml += `ailang = "` + ailangFloor + `"` + "\n"
	}
	toml += `
[exports]
modules = [` + strings.Join(mods, ", ") + `]

[effects]
max = ["IO"]
`
	if err := os.WriteFile(filepath.Join(dir, "ailang.toml"), []byte(toml), 0o644); err != nil {
		t.Fatal(err)
	}
	for rel, src := range files {
		full := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestFloorWarnings_TwoModulePackageScope(t *testing.T) {
	// Reporter's Example 1 fixture: cli.ail needs >=0.27.0 (eprintln),
	// types.ail needs >=0.31.0 (jint), clean.ail needs >=0.3.20 (println).
	dir := writeMultiFileFloorFixturePkg(t, "sunholo/auth_server", ">=0.9.5", map[string]string{
		"cli.ail": `module sunholo/auth_server/cli
import std/io (eprintln)

export func logErr(s: string) -> () ! {IO} = eprintln(s)
`,
		"types.ail": `module sunholo/auth_server/types
import std/json (Json, jint)

export pure func num(n: int) -> Json = jint(n)
`,
		"clean.ail": `module sunholo/auth_server/clean
import std/io (println)

export func ok(s: string) -> () ! {IO} = println(s)
`,
	})
	cliFile := filepath.Join(dir, "cli.ail")
	typesFile := filepath.Join(dir, "types.ail")
	cleanFile := filepath.Join(dir, "clean.ail")

	t.Run("single file lists own violation but suggests package-wide floor", func(t *testing.T) {
		msgs := floorWarningsForTargets([]string{cliFile})
		if len(msgs) != 1 {
			t.Fatalf("got %d warnings, want 1: %v", len(msgs), msgs)
		}
		msg := msgs[0]
		if !strings.Contains(msg, "1 stdlib import(s) in the checked target(s) exceed that floor (2 package-wide)") {
			t.Errorf("expected both checked-target and package-wide counts, got:\n%s", msg)
		}
		if !strings.Contains(msg, "std/io.eprintln") {
			t.Errorf("expected checked file's violation std/io.eprintln, got:\n%s", msg)
		}
		if strings.Contains(msg, "std/json.jint") {
			t.Errorf("did not expect unchecked sibling std/json.jint in listing, got:\n%s", msg)
		}
		if !strings.Contains(msg, `Fix: raise [package] ailang to ">=0.31.0"`) {
			t.Errorf("expected package-wide Fix floor >=0.31.0, got:\n%s", msg)
		}
		if !strings.Contains(msg, "ailang check --fix") {
			t.Errorf("expected --fix hint, got:\n%s", msg)
		}
	})

	t.Run("multi-target in same package emits one warning with union listing", func(t *testing.T) {
		msgs := floorWarningsForTargets([]string{cliFile, typesFile})
		if len(msgs) != 1 {
			t.Fatalf("got %d warnings, want 1: %v", len(msgs), msgs)
		}
		msg := msgs[0]
		if !strings.Contains(msg, "std/io.eprintln") || !strings.Contains(msg, "std/json.jint") {
			t.Errorf("expected both violations in union listing, got:\n%s", msg)
		}
		if strings.Contains(msg, "package-wide):") {
			t.Errorf("expected no redundant package-wide parenthetical when k == n, got:\n%s", msg)
		}
		if !strings.Contains(msg, `">=0.31.0"`) {
			t.Errorf("expected Fix floor >=0.31.0, got:\n%s", msg)
		}
	})

	t.Run("clean file in violating package stays silent (D1 fire-gate)", func(t *testing.T) {
		msgs := floorWarningsForTargets([]string{cleanFile})
		if len(msgs) != 0 {
			t.Errorf("expected no warning for clean file, got:\n%v", msgs)
		}
	})

	t.Run("directory target emits package-wide warning without parenthetical", func(t *testing.T) {
		msgs := floorWarningsForTargets([]string{dir})
		if len(msgs) != 1 {
			t.Fatalf("got %d warnings, want 1", len(msgs))
		}
		if strings.Contains(msgs[0], "package-wide):") {
			t.Errorf("expected no package-wide parenthetical for whole-dir check, got:\n%s", msgs[0])
		}
		if !strings.Contains(msgs[0], `">=0.31.0"`) {
			t.Errorf("expected Fix floor >=0.31.0, got:\n%s", msgs[0])
		}
	})
}

func TestFloorWarnings_MultipleDistinctPackagesAndSubdir(t *testing.T) {
	dirA := writeMultiFileFloorFixturePkg(t, "test/pkga", ">=0.9.5", map[string]string{
		"a.ail": `module test/pkga/a
import std/io (eprintln)
export func f(s: string) -> () ! {IO} = eprintln(s)
`,
	})
	dirB := writeMultiFileFloorFixturePkg(t, "test/pkgb", ">=0.9.5", map[string]string{
		"sub/b.ail": `module test/pkgb/sub/b
import std/io (eprintln)
export func f(s: string) -> () ! {IO} = eprintln(s)
`,
		"other.ail": `module test/pkgb/other
import std/json (Json, jint)
export pure func g(n: int) -> Json = jint(n)
`,
	})

	msgs := floorWarningsForTargets([]string{
		filepath.Join(dirA, "a.ail"),
		filepath.Join(dirB, "sub"),
	})
	if len(msgs) != 2 {
		t.Fatalf("got %d warnings, want 2 (one per distinct package): %v", len(msgs), msgs)
	}
	if !strings.Contains(msgs[0], "test/pkga") || !strings.Contains(msgs[0], `">=0.27.0"`) {
		t.Errorf("unexpected warning[0]:\n%s", msgs[0])
	}
	if !strings.Contains(msgs[1], "test/pkgb") || !strings.Contains(msgs[1], `">=0.31.0"`) || !strings.Contains(msgs[1], "(2 package-wide)") {
		t.Errorf("unexpected warning[1]:\n%s", msgs[1])
	}
}

func TestFloorWarnings_DegenerateTargets(t *testing.T) {
	noPkgDir := t.TempDir()
	looseFile := filepath.Join(noPkgDir, "loose.ail")
	if err := os.WriteFile(looseFile, []byte("module loose\nimport std/json (jint)\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	txtFile := filepath.Join(noPkgDir, "notes.txt")
	if err := os.WriteFile(txtFile, []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	devDir := writeFloorFixturePkg(t, "dev", "module test/floorpkg/core\nimport std/json (jint)\n")

	msgs := floorWarningsForTargets([]string{
		looseFile,
		txtFile,
		filepath.Join(noPkgDir, "does-not-exist.ail"),
		filepath.Join(devDir, "core.ail"),
	})
	if len(msgs) != 0 {
		t.Errorf("expected no warnings for degenerate targets, got: %v", msgs)
	}
}

func TestFloorCheckFix_EndToEndTwoModule(t *testing.T) {
	dir := writeMultiFileFloorFixturePkg(t, "sunholo/auth_server", ">=0.9.5", map[string]string{
		"cli.ail": `module sunholo/auth_server/cli
import std/io (eprintln)
export func logErr(s: string) -> () ! {IO} = eprintln(s)
`,
		"types.ail": `module sunholo/auth_server/types
import std/json (Json, jint)
export pure func num(n: int) -> Json = jint(n)
`,
	})
	cliFile := filepath.Join(dir, "cli.ail")
	origBytes, err := os.ReadFile(filepath.Join(dir, "ailang.toml"))
	if err != nil {
		t.Fatal(err)
	}

	outcomes := applyStdlibFloorFixes([]string{cliFile})
	if len(outcomes) != 1 {
		t.Fatalf("got %d outcomes, want 1", len(outcomes))
	}
	o := outcomes[0]
	if !o.Raised || o.OldFloor != ">=0.9.5" || o.NewFloor != ">=0.31.0" || o.Err != nil || len(o.Residual) != 0 {
		t.Fatalf("unexpected outcome: %+v", o)
	}

	var out, errOut bytes.Buffer
	renderStdlibFloorFixes(&out, &errOut, outcomes, true)
	if !strings.Contains(out.String(), `Raised [package] ailang ">=0.9.5" → ">=0.31.0" in ailang.toml`) {
		t.Errorf("unexpected stdout: %q", out.String())
	}
	if errOut.Len() != 0 {
		t.Errorf("unexpected stderr: %q", errOut.String())
	}

	gotBytes, err := os.ReadFile(filepath.Join(dir, "ailang.toml"))
	if err != nil {
		t.Fatal(err)
	}
	wantBytes := strings.Replace(string(origBytes), `">=0.9.5"`, `">=0.31.0"`, 1)
	if string(gotBytes) != wantBytes {
		t.Errorf("manifest bytes outside key changed:\ngot:\n%s\nwant:\n%s", string(gotBytes), wantBytes)
	}

	// Next check is VER002-clean on every surface.
	if msgs := floorWarningsForTargets([]string{cliFile}); len(msgs) != 0 {
		t.Errorf("expected VER002-clean after --fix, got: %v", msgs)
	}
	if msgs := floorWarningsForTargets([]string{dir}); len(msgs) != 0 {
		t.Errorf("expected dir VER002-clean after --fix, got: %v", msgs)
	}

	// Second --fix on satisfied floor writes nothing.
	if again := applyStdlibFloorFixes([]string{cliFile}); len(again) != 0 {
		t.Errorf("expected no-op on already satisfied floor, got: %+v", again)
	}
}

func TestFloorCheckFix_MixedResidualViolation(t *testing.T) {
	// D6: old.ail uses removed std/list.nth_or (replacement nthOr, v0.60.3);
	// new.ail uses std/json.jint (v0.31.0). Floor raises to >=0.60.3 and
	// residual rename is still reported.
	dir := writeMultiFileFloorFixturePkg(t, "test/mixedpkg", ">=0.9.5", map[string]string{
		"old.ail": `module test/mixedpkg/old
import std/list (nth_or)
export pure func pick(xs: [int]) -> int = nth_or(xs, 0, 0)
`,
		"new.ail": `module test/mixedpkg/new
import std/json (Json, jint)
export pure func num(n: int) -> Json = jint(n)
`,
	})

	outcomes := applyStdlibFloorFixes([]string{dir})
	if len(outcomes) != 1 {
		t.Fatalf("got %d outcomes, want 1", len(outcomes))
	}
	o := outcomes[0]
	if !o.Raised || o.NewFloor != ">=0.60.3" || o.Err != nil {
		t.Fatalf("expected floor raise to >=0.60.3, got: %+v", o)
	}
	if len(o.Residual) != 1 || o.Residual[0].Name != "nth_or" || o.Residual[0].Replacement != "nthOr" {
		t.Fatalf("expected 1 residual violation for nth_or -> nthOr, got: %+v", o.Residual)
	}

	var out, errOut bytes.Buffer
	renderStdlibFloorFixes(&out, &errOut, outcomes, true)
	if !strings.Contains(out.String(), `">=0.60.3"`) {
		t.Errorf("expected raised message in stdout, got: %q", out.String())
	}
	if !strings.Contains(errOut.String(), "1 remaining violation a floor raise cannot fix") || !strings.Contains(errOut.String(), "nthOr") {
		t.Errorf("expected residual rename warning in stderr, got: %q", errOut.String())
	}
}

func TestFloorCheckFix_UnknownSymbolAndUnsupportedConstraint(t *testing.T) {
	t.Run("unknown symbol only writes nothing and reports residual", func(t *testing.T) {
		dir := writeMultiFileFloorFixturePkg(t, "test/unkpkg", ">=0.9.5", map[string]string{
			"a.ail": "module test/unkpkg/a\nimport std/json (totallyBogusFn)\n",
		})
		orig, _ := os.ReadFile(filepath.Join(dir, "ailang.toml"))
		outcomes := applyStdlibFloorFixes([]string{dir})
		if len(outcomes) != 1 || outcomes[0].Raised || len(outcomes[0].Residual) != 1 {
			t.Fatalf("unexpected outcomes: %+v", outcomes)
		}
		got, _ := os.ReadFile(filepath.Join(dir, "ailang.toml"))
		if string(got) != string(orig) {
			t.Error("manifest must not be rewritten when no SuggestedFloor exists")
		}
	})

	t.Run("unsupported current constraint surfaces error without rewriting", func(t *testing.T) {
		dir := writeMultiFileFloorFixturePkg(t, "test/badfloor", "^0.9.5", map[string]string{
			"a.ail": "module test/badfloor/a\nimport std/json (jint)\n",
		})
		orig, _ := os.ReadFile(filepath.Join(dir, "ailang.toml"))
		outcomes := applyStdlibFloorFixes([]string{dir})
		if len(outcomes) != 1 || outcomes[0].Err == nil || outcomes[0].Raised {
			t.Fatalf("expected loud error for unsupported floor ^0.9.5, got: %+v", outcomes)
		}
		got, _ := os.ReadFile(filepath.Join(dir, "ailang.toml"))
		if string(got) != string(orig) {
			t.Error("manifest must not be rewritten on error")
		}
	})
}

func TestFloorLockEmitsRootAdvisoryWithoutMutatingManifest(t *testing.T) {
	dir := writeMultiFileFloorFixturePkg(t, "test/lockfloor", ">=0.9.5", map[string]string{
		"cli.ail":   "module test/lockfloor/cli\nimport std/io (eprintln)\n",
		"types.ail": "module test/lockfloor/types\nimport std/json (jint)\n",
	})
	origManifest, err := os.ReadFile(filepath.Join(dir, "ailang.toml"))
	if err != nil {
		t.Fatal(err)
	}
	origWD, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(origWD) })

	// Capture stderr to verify lock emits the root package VER002 advisory.
	origStderr := os.Stderr
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stderr = w
	lockErr := pkgLockCommand(nil)
	_ = w.Close()
	os.Stderr = origStderr

	var stderrBuf bytes.Buffer
	_, _ = stderrBuf.ReadFrom(r)
	_ = r.Close()

	if lockErr != nil {
		t.Fatalf("pkgLockCommand: %v", lockErr)
	}
	if !strings.Contains(stderrBuf.String(), "VER002") || !strings.Contains(stderrBuf.String(), `">=0.31.0"`) || !strings.Contains(stderrBuf.String(), "ailang check --fix") {
		t.Errorf("expected VER002 package-wide advisory on lock stderr, got:\n%s", stderrBuf.String())
	}
	// D2: lock writes ailang.lock only and never mutates ailang.toml.
	afterManifest, err := os.ReadFile(filepath.Join(dir, "ailang.toml"))
	if err != nil {
		t.Fatal(err)
	}
	if string(afterManifest) != string(origManifest) {
		t.Error("ailang lock must not mutate ailang.toml (D2)")
	}
	if _, err := os.Stat(filepath.Join(dir, pkg.LockFileName)); err != nil {
		t.Errorf("expected ailang.lock to be written: %v", err)
	}
}

func TestFloorCheckPackageModeEmitsVER002(t *testing.T) {
	dir := writeMultiFileFloorFixturePkg(t, "test/pkgmode", ">=0.9.5", map[string]string{
		"cli.ail": `module test/pkgmode/cli
import std/io (eprintln)
export func logErr(s: string) -> () ! {IO} = eprintln(s)
`,
		"types.ail": `module test/pkgmode/types
import std/json (Json, jint)
export pure func num(n: int) -> Json = jint(n)
`,
	})

	origStderr := os.Stderr
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stderr = w
	checkPackageWithContext(dir, false, false, "", false, false, false)
	_ = w.Close()
	os.Stderr = origStderr

	var stderrBuf bytes.Buffer
	_, _ = stderrBuf.ReadFrom(r)
	_ = r.Close()

	if !strings.Contains(stderrBuf.String(), "VER002") || !strings.Contains(stderrBuf.String(), `">=0.31.0"`) {
		t.Errorf("expected VER002 package-wide advisory in --package-dir mode, got:\n%s", stderrBuf.String())
	}
}

func TestFloorCheckPathsWithFixUpdatesManifestAndClearsVER002(t *testing.T) {
	dir := writeMultiFileFloorFixturePkg(t, "test/fixcli", ">=0.9.5", map[string]string{
		"cli.ail": `module test/fixcli/cli
import std/io (eprintln)
export func logErr(s: string) -> () ! {IO} = eprintln(s)
`,
		"types.ail": `module test/fixcli/types
import std/json (Json, jint)
export pure func num(n: int) -> Json = jint(n)
`,
	})
	cliFile := filepath.Join(dir, "cli.ail")

	prevFix := checkFixMode
	checkFixMode = true
	t.Cleanup(func() { checkFixMode = prevFix })

	checkFile(cliFile, false, false, "", false, false, false)

	m, err := pkg.LoadManifest(dir)
	if err != nil {
		t.Fatalf("LoadManifest after check --fix: %v", err)
	}
	if m.Package.AILANG != ">=0.31.0" {
		t.Errorf("Package.AILANG = %q, want >=0.31.0", m.Package.AILANG)
	}
	if msgs := floorWarningsForTargets([]string{cliFile}); len(msgs) != 0 {
		t.Errorf("expected VER002-clean after checkFile --fix, got: %v", msgs)
	}

	// Also verify aggregate checkPathsWithContext --fix on a second fixture.
	dir2 := writeMultiFileFloorFixturePkg(t, "test/fixdir", ">=0.9.5", map[string]string{
		"cli.ail": `module test/fixdir/cli
import std/io (eprintln)
export func logErr(s: string) -> () ! {IO} = eprintln(s)
`,
		"types.ail": `module test/fixdir/types
import std/json (Json, jint)
export pure func num(n: int) -> Json = jint(n)
`,
	})
	checkPathsWithContext(t.Context(), []string{dir2}, false, false, "", false, false, false)
	m2, err := pkg.LoadManifest(dir2)
	if err != nil {
		t.Fatalf("LoadManifest after dir check --fix: %v", err)
	}
	if m2.Package.AILANG != ">=0.31.0" {
		t.Errorf("dir check --fix Package.AILANG = %q, want >=0.31.0", m2.Package.AILANG)
	}
}
