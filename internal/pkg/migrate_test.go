package pkg

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRewriteAILImports_AllFormsAndCommentSafety(t *testing.T) {
	src := `module consumer/app

-- import pkg/sunholo/relativity/core (gamma)  <-- comment must stay untouched
import pkg/sunholo/relativity/core (gamma, lorentz)
import pkg/sunholo/relativity/physics (
  c as speedOfLight, -- inline comment preserved
  mass
)
import pkg/sunholo/relativity/frames as Frames
export import pkg/sunholo/relativity/core (gamma)
import pkg/sunholo/relativity (topFn)
import pkg/sunholo/relativity_extra/core (other)
import std/io (println)

export pure func doc() -> string =
  "import pkg/sunholo/relativity/core (gamma)"
`

	got, count, err := RewriteAILImports("app.ail", src, "sunholo/relativity", "stapledon/relativity")
	if err != nil {
		t.Fatalf("RewriteAILImports: %v", err)
	}
	if count != 5 {
		t.Errorf("rewrite count = %d, want 5\ngot:\n%s", count, got)
	}

	want := `module consumer/app

-- import pkg/sunholo/relativity/core (gamma)  <-- comment must stay untouched
import pkg/stapledon/relativity/core (gamma, lorentz)
import pkg/stapledon/relativity/physics (
  c as speedOfLight, -- inline comment preserved
  mass
)
import pkg/stapledon/relativity/frames as Frames
export import pkg/stapledon/relativity/core (gamma)
import pkg/stapledon/relativity (topFn)
import pkg/sunholo/relativity_extra/core (other)
import std/io (println)

export pure func doc() -> string =
  "import pkg/sunholo/relativity/core (gamma)"
`
	if got != want {
		t.Fatalf("rewritten source mismatch:\n--- got ---\n%s\n--- want ---\n%s", got, want)
	}
}

func TestRewriteManifestForMigration_RegistryDevAndOverrides(t *testing.T) {
	tomlSrc := `[package]
name = "consumer/app"
version = "0.1.0"
edition = "1"

# keep this comment
[dependencies]
"sunholo/relativity" = "0.15.0"
"sunholo/json" = "0.3.0"

[dependencies_dev]
"sunholo/relativity" = "0.15.0"

[overrides]
"sunholo/relativity" = { version = "0.15.1", reason = "pinned patch" }
`

	res, err := RewriteManifestForMigration(tomlSrc, "sunholo/relativity", "stapledon/relativity", "0.16.0")
	if err != nil {
		t.Fatalf("RewriteManifestForMigration: %v", err)
	}
	if !res.Changed {
		t.Fatal("expected Changed=true")
	}
	if res.PathDepPreserved {
		t.Error("expected PathDepPreserved=false")
	}
	if !strings.Contains(res.Content, "# keep this comment") {
		t.Errorf("comment lost:\n%s", res.Content)
	}
	if strings.Contains(res.Content, "sunholo/relativity") {
		t.Errorf("old package name still present:\n%s", res.Content)
	}
	if !strings.Contains(res.Content, `"stapledon/relativity" = "0.16.0"`) {
		t.Errorf("registry version not updated:\n%s", res.Content)
	}
	if !strings.Contains(res.Content, `"stapledon/relativity" = { version = "0.16.0", reason = "pinned patch" }`) {
		t.Errorf("override entry not updated:\n%s", res.Content)
	}
	// Verify rewritten manifest parses and validates cleanly.
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, ManifestFile), []byte(res.Content), 0644); err != nil {
		t.Fatal(err)
	}
	m, err := LoadManifest(dir)
	if err != nil {
		t.Fatalf("rewritten manifest invalid: %v\n%s", err, res.Content)
	}
	if dep, ok := m.Dependencies["stapledon/relativity"]; !ok || dep.Version != "0.16.0" {
		t.Fatalf("Dependencies[stapledon/relativity] = %+v (ok=%v)", dep, ok)
	}
	if dep, ok := m.DevDeps["stapledon/relativity"]; !ok || dep.Version != "0.16.0" {
		t.Fatalf("DevDeps[stapledon/relativity] = %+v (ok=%v)", dep, ok)
	}
	if ov, ok := m.Overrides["stapledon/relativity"]; !ok || ov.Version != "0.16.0" {
		t.Fatalf("Overrides[stapledon/relativity] = %+v (ok=%v)", ov, ok)
	}
}

func TestRewriteManifestForMigration_PreservesPathDep(t *testing.T) {
	tomlSrc := `[package]
name = "consumer/app"
version = "0.1.0"
edition = "1"

[dependencies]
"sunholo/relativity" = { path = "../relativity" }
`
	res, err := RewriteManifestForMigration(tomlSrc, "sunholo/relativity", "stapledon/relativity", "")
	if err != nil {
		t.Fatalf("RewriteManifestForMigration: %v", err)
	}
	if !res.Changed || !res.PathDepPreserved || res.PreservedPath != "../relativity" {
		t.Fatalf("unexpected result: %+v", res)
	}
	if !strings.Contains(res.Content, `"stapledon/relativity" = { path = "../relativity" }`) {
		t.Fatalf("path dep not preserved:\n%s", res.Content)
	}
}

func TestMigratePackageDir_DryRunAndApply(t *testing.T) {
	dir := t.TempDir()
	manifestContent := `[package]
name = "consumer/app"
version = "0.1.0"
edition = "1"

[dependencies]
"sunholo/relativity" = "0.15.0"
`
	ailContent := `module consumer/app/main

import pkg/sunholo/relativity/core (gamma)

export pure func run() -> int = 1
`
	if err := os.WriteFile(filepath.Join(dir, ManifestFile), []byte(manifestContent), 0644); err != nil {
		t.Fatal(err)
	}
	subDir := filepath.Join(dir, "src")
	if err := os.MkdirAll(subDir, 0755); err != nil {
		t.Fatal(err)
	}
	ailPath := filepath.Join(subDir, "main.ail")
	if err := os.WriteFile(ailPath, []byte(ailContent), 0644); err != nil {
		t.Fatal(err)
	}

	// Dry run leaves files untouched on disk.
	dryReport, err := MigratePackageDir(dir, MigrateOptions{
		OldPkg:     "sunholo/relativity",
		NewPkg:     "stapledon/relativity",
		NewVersion: "0.16.0",
		DryRun:     true,
	})
	if err != nil {
		t.Fatalf("DryRun failed: %v", err)
	}
	if !dryReport.ManifestChanged || len(dryReport.RewrittenFiles) != 1 || dryReport.TotalImportRewrites != 1 {
		t.Fatalf("unexpected dryReport: %+v", dryReport)
	}
	afterDryTOML, _ := os.ReadFile(filepath.Join(dir, ManifestFile))
	if string(afterDryTOML) != manifestContent {
		t.Fatal("dry run modified ailang.toml")
	}
	afterDryAIL, _ := os.ReadFile(ailPath)
	if string(afterDryAIL) != ailContent {
		t.Fatal("dry run modified main.ail")
	}

	// Real apply updates both files.
	report, err := MigratePackageDir(dir, MigrateOptions{
		OldPkg:     "sunholo/relativity",
		NewPkg:     "stapledon/relativity",
		NewVersion: "0.16.0",
		DryRun:     false,
	})
	if err != nil {
		t.Fatalf("MigratePackageDir failed: %v", err)
	}
	if !report.ManifestChanged || len(report.RewrittenFiles) != 1 {
		t.Fatalf("unexpected report: %+v", report)
	}
	gotTOML, _ := os.ReadFile(filepath.Join(dir, ManifestFile))
	if !strings.Contains(string(gotTOML), `"stapledon/relativity" = "0.16.0"`) {
		t.Fatalf("ailang.toml not updated:\n%s", gotTOML)
	}
	gotAIL, _ := os.ReadFile(ailPath)
	if !strings.Contains(string(gotAIL), `import pkg/stapledon/relativity/core (gamma)`) {
		t.Fatalf("main.ail not updated:\n%s", gotAIL)
	}

	// Running again when oldPkg is absent fails loudly.
	if _, err := MigratePackageDir(dir, MigrateOptions{
		OldPkg:     "sunholo/relativity",
		NewPkg:     "stapledon/relativity",
		NewVersion: "0.16.0",
	}); err == nil {
		t.Fatal("expected error when oldPkg is not referenced in workspace")
	}
}
