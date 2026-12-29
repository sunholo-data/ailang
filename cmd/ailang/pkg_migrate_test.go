package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/pkg"
)

func TestFormatSearchEntry_DeprecatedMarker(t *testing.T) {
	active := pkg.IndexEntry{
		Name:      "stapledon/relativity",
		Latest:    "0.16.0",
		AISummary: "Special relativity physics",
		Stability: "stable",
	}
	if line := formatSearchEntry(active); strings.Contains(line, "deprecated") {
		t.Errorf("active entry should not show deprecated tag: %q", line)
	}

	moved := pkg.IndexEntry{
		Name:      "sunholo/relativity",
		Latest:    "0.15.1",
		AISummary: "Special relativity physics",
		Stability: "deprecated",
		MovedTo:   "stapledon/relativity",
	}
	lineMoved := formatSearchEntry(moved)
	if !strings.Contains(lineMoved, "[deprecated → stapledon/relativity]") {
		t.Errorf("moved entry missing redirect tag: %q", lineMoved)
	}

	plainDep := pkg.IndexEntry{
		Name:      "sunholo/old_util",
		Latest:    "0.2.0",
		AISummary: "Legacy helper",
		Stability: "deprecated",
	}
	lineDep := formatSearchEntry(plainDep)
	if !strings.Contains(lineDep, "[deprecated]") {
		t.Errorf("plain deprecated entry missing tag: %q", lineDep)
	}
}

func TestFormatDeprecationBanner_PkgInfo(t *testing.T) {
	banner := formatDeprecationBanner("sunholo/relativity", "stapledon/relativity", "Moved to stapledon/ namespace.")
	for _, want := range []string{
		"DEPRECATED:",
		"moved to",
		"stapledon/relativity",
		"ailang pkg migrate sunholo/relativity stapledon/relativity",
		"Moved to stapledon/ namespace.",
	} {
		if !strings.Contains(banner, want) {
			t.Errorf("banner missing %q:\n%s", want, banner)
		}
	}
}

func TestDeprecatedDepsWarning_LocalPathDep(t *testing.T) {
	ws := t.TempDir()
	depDir := filepath.Join(ws, "relativity")
	appDir := filepath.Join(ws, "app")
	if err := os.MkdirAll(depDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(appDir, 0755); err != nil {
		t.Fatal(err)
	}

	depManifest := `[package]
name = "sunholo/relativity"
version = "0.15.1"
edition = "1"

[exports]
modules = ["sunholo/relativity/core"]

[stability]
level = "deprecated"
moved_to = "stapledon/relativity"
deprecation_note = "Moved to stapledon/."
`
	if err := os.WriteFile(filepath.Join(depDir, pkg.ManifestFile), []byte(depManifest), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(depDir, "core.ail"), []byte("module sunholo/relativity/core\nexport pure func gamma(x: int) -> int = x\n"), 0644); err != nil {
		t.Fatal(err)
	}

	appManifest := `[package]
name = "consumer/app"
version = "0.1.0"
edition = "1"

[dependencies]
"sunholo/relativity" = { path = "../relativity" }
`
	if err := os.WriteFile(filepath.Join(appDir, pkg.ManifestFile), []byte(appManifest), 0644); err != nil {
		t.Fatal(err)
	}
	m, err := pkg.LoadManifest(appDir)
	if err != nil {
		t.Fatal(err)
	}
	lf, err := pkg.ResolveLock(m, appDir, "test")
	if err != nil {
		t.Fatal(err)
	}
	if err := lf.Save(appDir); err != nil {
		t.Fatal(err)
	}

	msg := deprecatedDepsWarning(appDir)
	for _, want := range []string{
		"WARNING DEP001: dependency sunholo/relativity@0.15.1 is deprecated — moved to stapledon/relativity",
		"Run: ailang pkg migrate sunholo/relativity stapledon/relativity",
		"Moved to stapledon/.",
	} {
		if !strings.Contains(msg, want) {
			t.Errorf("deprecatedDepsWarning missing %q:\n%s", want, msg)
		}
	}
}

func TestPkgMigrateCommand_EndToEndPathDep(t *testing.T) {
	ws := t.TempDir()
	newDepDir := filepath.Join(ws, "relativity")
	appDir := filepath.Join(ws, "app")
	if err := os.MkdirAll(newDepDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(appDir, 0755); err != nil {
		t.Fatal(err)
	}

	// Target package already migrated to stapledon/relativity at ../relativity.
	depManifest := `[package]
name = "stapledon/relativity"
version = "0.16.0"
edition = "1"

[exports]
modules = ["stapledon/relativity/core"]

[effects]
max = []
`
	if err := os.WriteFile(filepath.Join(newDepDir, pkg.ManifestFile), []byte(depManifest), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(newDepDir, "core.ail"), []byte("module stapledon/relativity/core\nexport pure func gamma(x: int) -> int = x + 1\n"), 0644); err != nil {
		t.Fatal(err)
	}

	// Consumer still points to sunholo/relativity.
	appManifest := `[package]
name = "consumer/app"
version = "0.1.0"
edition = "1"

[exports]
modules = ["consumer/app/main"]

[dependencies]
"sunholo/relativity" = { path = "../relativity" }
`
	appAIL := `module consumer/app/main

-- comment referencing pkg/sunholo/relativity/core stays intact
import pkg/sunholo/relativity/core (gamma as g)

export pure func compute(x: int) -> int = g(x)
`
	if err := os.WriteFile(filepath.Join(appDir, pkg.ManifestFile), []byte(appManifest), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(appDir, "main.ail"), []byte(appAIL), 0644); err != nil {
		t.Fatal(err)
	}

	origWD, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(appDir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(origWD) })

	// 1. --dry-run must not modify files.
	if err := pkgMigrateCommand([]string{"sunholo/relativity", "stapledon/relativity", "--dry-run"}); err != nil {
		t.Fatalf("dry-run migrate failed: %v", err)
	}
	afterDry, _ := os.ReadFile(filepath.Join(appDir, "main.ail"))
	if string(afterDry) != appAIL {
		t.Fatal("dry-run modified main.ail")
	}

	// 2. Real migration rewrites manifest + imports, runs lock + package check.
	if err := pkgMigrateCommand([]string{"sunholo/relativity", "stapledon/relativity"}); err != nil {
		t.Fatalf("pkgMigrateCommand failed: %v", err)
	}

	gotAIL, _ := os.ReadFile(filepath.Join(appDir, "main.ail"))
	if !strings.Contains(string(gotAIL), "import pkg/stapledon/relativity/core (gamma as g)") {
		t.Fatalf("import not rewritten:\n%s", gotAIL)
	}
	if !strings.Contains(string(gotAIL), "-- comment referencing pkg/sunholo/relativity/core stays intact") {
		t.Fatalf("comment corrupted:\n%s", gotAIL)
	}

	lf, err := pkg.LoadLockFile(appDir)
	if err != nil {
		t.Fatalf("post-migration lock missing: %v", err)
	}
	if _, ok := lf.FindPackage("stapledon/relativity"); !ok {
		t.Fatalf("lockfile missing stapledon/relativity: %+v", lf.Packages)
	}
}
