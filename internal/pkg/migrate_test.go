package pkg

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRewriteAILImports_AllImportFormsAndPreservation(t *testing.T) {
	src := strings.Join([]string{
		"-- Header comment mentioning import pkg/sunholo/relativity/core (gamma)",
		"module app/main",
		"",
		"import pkg/sunholo/relativity/core (gamma, lorentz as lor) -- trailing comment",
		"import pkg/sunholo/relativity/units as Units",
		"import pkg/sunholo/relativity/vec as Vec (add, scale as sc)",
		"export import pkg/sunholo/relativity/core (gamma)",
		"import pkg/sunholo/relativity/multiline (",
		"  alpha,",
		"  beta",
		")",
		"import pkg/sunholo/relativity_extra/core (keepMe)",
		"import std/io (println)",
		"",
		"export pure func example() -> string =",
		`  "import pkg/sunholo/relativity/core (gamma) — inside string literal"`,
		"",
	}, "\n")

	got, count, err := RewriteAILImports("main.ail", []byte(src), "sunholo/relativity", "stapledon/relativity")
	if err != nil {
		t.Fatalf("RewriteAILImports: %v", err)
	}
	if count != 5 {
		t.Fatalf("rewrote %d imports, want 5\nresult:\n%s", count, got)
	}
	out := string(got)

	// All 5 real imports rewritten cleanly.
	for _, want := range []string{
		"import pkg/stapledon/relativity/core (gamma, lorentz as lor) -- trailing comment",
		"import pkg/stapledon/relativity/units as Units",
		"import pkg/stapledon/relativity/vec as Vec (add, scale as sc)",
		"export import pkg/stapledon/relativity/core (gamma)",
		"import pkg/stapledon/relativity/multiline (\n  alpha,\n  beta\n)",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing rewritten line %q in:\n%s", want, out)
		}
	}

	// Comments, strings, and prefix-similar packages untouched.
	for _, preserved := range []string{
		"-- Header comment mentioning import pkg/sunholo/relativity/core (gamma)",
		"import pkg/sunholo/relativity_extra/core (keepMe)",
		`"import pkg/sunholo/relativity/core (gamma) — inside string literal"`,
	} {
		if !strings.Contains(out, preserved) {
			t.Errorf("corrupted preserved content %q in:\n%s", preserved, out)
		}
	}
}

func TestRewriteAILImports_UTF8AndCRLF(t *testing.T) {
	src := "-- café 🚀 comment\r\nmodule app/main\r\nimport pkg/sunholo/relativity/core (gamma)\r\n"
	got, count, err := RewriteAILImports("main.ail", []byte(src), "sunholo/relativity", "stapledon/relativity")
	if err != nil {
		t.Fatalf("RewriteAILImports: %v", err)
	}
	if count != 1 {
		t.Fatalf("count = %d, want 1", count)
	}
	want := "-- café 🚀 comment\r\nmodule app/main\r\nimport pkg/stapledon/relativity/core (gamma)\r\n"
	if string(got) != want {
		t.Errorf("got:\n%q\nwant:\n%q", string(got), want)
	}
}

func TestRewriteAILImports_RejectsInvalidArgs(t *testing.T) {
	if _, _, err := RewriteAILImports("a.ail", []byte(""), "bad", "good/pkg"); err == nil {
		t.Error("expected error for invalid oldPkg")
	}
	if _, _, err := RewriteAILImports("a.ail", []byte(""), "good/pkg", "bad"); err == nil {
		t.Error("expected error for invalid newPkg")
	}
	if _, _, err := RewriteAILImports("a.ail", []byte(""), "same/pkg", "same/pkg"); err == nil {
		t.Error("expected error for identical oldPkg and newPkg")
	}
}

func TestRewriteManifestDependencies_RegistryPathDevAndOverrides(t *testing.T) {
	content := strings.Join([]string{
		`[package]`,
		`name = "app/consumer"`,
		`version = "0.1.0"`,
		`edition = "1"`,
		``,
		`[dependencies] # main deps`,
		`"sunholo/relativity" = "0.15.0" # physics`,
		`"sunholo/json" = "0.3.1"`,
		``,
		`[dependencies_dev]`,
		`"sunholo/relativity" = { path = "../relativity" }`,
		``,
		`[overrides]`,
		`"sunholo/relativity" = "0.15.1"`,
		``,
	}, "\n")

	updated, res, err := RewriteManifestDependencies(content, "sunholo/relativity", "stapledon/relativity", "0.16.0")
	if err != nil {
		t.Fatalf("RewriteManifestDependencies: %v", err)
	}
	if !res.Changed {
		t.Fatal("expected Changed = true")
	}
	if !res.HasPathDep {
		t.Error("expected HasPathDep = true for dev path dependency")
	}
	if res.RegistryDepsUpdated != 2 {
		t.Errorf("RegistryDepsUpdated = %d, want 2 (dependencies + overrides)", res.RegistryDepsUpdated)
	}
	for _, want := range []string{
		`"stapledon/relativity" = "0.16.0" # physics`,
		`"sunholo/json" = "0.3.1"`,
		`"stapledon/relativity" = { path = "../relativity" }`,
		`[overrides]` + "\n" + `"stapledon/relativity" = "0.16.0"`,
	} {
		if !strings.Contains(updated, want) {
			t.Errorf("missing %q in:\n%s", want, updated)
		}
	}
	if strings.Contains(updated, `"sunholo/relativity"`) {
		t.Errorf("old package key still present:\n%s", updated)
	}
}

func TestRewriteManifestDependencies_RejectsDuplicateTargetKey(t *testing.T) {
	content := `
[package]
name = "app/consumer"
version = "0.1.0"
edition = "1"

[dependencies]
"sunholo/relativity" = "0.15.0"
"stapledon/relativity" = "0.16.0"
`
	if _, _, err := RewriteManifestDependencies(content, "sunholo/relativity", "stapledon/relativity", "0.16.0"); err == nil {
		t.Fatal("expected error when target package is already declared in the same section")
	}
}

func TestMigratePackageWorkspace_DryRunAndApply(t *testing.T) {
	dir := t.TempDir()
	manifestPath := filepath.Join(dir, ManifestFile)
	origManifest := `[package]
name = "app/consumer"
version = "0.1.0"
edition = "1"

[dependencies]
"sunholo/relativity" = { path = "../relativity" }
`
	origAIL := `module app/main
import pkg/sunholo/relativity/core (gamma)
export pure func run() -> float = gamma(0.5)
`
	if err := os.WriteFile(manifestPath, []byte(origManifest), 0644); err != nil {
		t.Fatal(err)
	}
	ailPath := filepath.Join(dir, "main.ail")
	if err := os.WriteFile(ailPath, []byte(origAIL), 0644); err != nil {
		t.Fatal(err)
	}

	// Dry run must report changes without modifying disk.
	dry, err := MigratePackageWorkspace(dir, "sunholo/relativity", "stapledon/relativity", "", true)
	if err != nil {
		t.Fatalf("dry run failed: %v", err)
	}
	if !dry.ManifestChanged || dry.ImportsRewritten != 1 || len(dry.FilesChanged) != 1 || !dry.HasPathDep {
		t.Fatalf("unexpected dry report: %+v", dry)
	}
	diskAIL, _ := os.ReadFile(ailPath)
	if string(diskAIL) != origAIL {
		t.Fatal("dry run modified main.ail on disk")
	}

	// Real apply rewrites both ailang.toml and main.ail.
	applied, err := MigratePackageWorkspace(dir, "sunholo/relativity", "stapledon/relativity", "", false)
	if err != nil {
		t.Fatalf("apply failed: %v", err)
	}
	if !applied.ManifestChanged || applied.ImportsRewritten != 1 {
		t.Fatalf("unexpected apply report: %+v", applied)
	}
	gotManifest, _ := os.ReadFile(manifestPath)
	if !strings.Contains(string(gotManifest), `"stapledon/relativity" = { path = "../relativity" }`) {
		t.Errorf("manifest not updated:\n%s", gotManifest)
	}
	gotAIL, _ := os.ReadFile(ailPath)
	if !strings.Contains(string(gotAIL), "import pkg/stapledon/relativity/core (gamma)") {
		t.Errorf("main.ail not updated:\n%s", gotAIL)
	}
}
