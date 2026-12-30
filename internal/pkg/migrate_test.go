package pkg

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRewriteSourceImports(t *testing.T) {
	src := `-- Comment mentioning import pkg/sunholo/relativity/core (gamma) must stay untouched!
-- UTF-8 comment: café → import pkg/sunholo/relativity/core
module consumer/app

import pkg/sunholo/relativity/core (gamma, lorentz)
import pkg/sunholo/relativity/time (dilate as timeDilate, ProperTime as PT)
import pkg/sunholo/relativity/vec as Vec -- keep inline comment
import pkg/sunholo/relativity (rootFn)
import "pkg/sunholo/relativity/quoted" (qFn)
import pkg/sunholo/relativity_extra/core (other)
import std/io (println)

export func main() -> () ! {IO} {
  let doc = "import pkg/sunholo/relativity/core (gamma)"
  let interp = "prefix ${doc} import pkg/sunholo/relativity/core"
  println(interp)
}
`

	got, count, err := RewriteSourceImports(src, "app.ail", "sunholo/relativity", "stapledon/relativity")
	if err != nil {
		t.Fatalf("RewriteSourceImports: %v", err)
	}
	if count != 5 {
		t.Fatalf("rewrote %d imports, want 5\ngot:\n%s", count, got)
	}

	wantSubstrings := []string{
		`-- Comment mentioning import pkg/sunholo/relativity/core (gamma) must stay untouched!`,
		`-- UTF-8 comment: café → import pkg/sunholo/relativity/core`,
		`import pkg/stapledon/relativity/core (gamma, lorentz)`,
		`import pkg/stapledon/relativity/time (dilate as timeDilate, ProperTime as PT)`,
		`import pkg/stapledon/relativity/vec as Vec -- keep inline comment`,
		`import pkg/stapledon/relativity (rootFn)`,
		`import "pkg/stapledon/relativity/quoted" (qFn)`,
		`import pkg/sunholo/relativity_extra/core (other)`,
		`let doc = "import pkg/sunholo/relativity/core (gamma)"`,
		`let interp = "prefix ${doc} import pkg/sunholo/relativity/core"`,
	}
	for _, want := range wantSubstrings {
		if !strings.Contains(got, want) {
			t.Errorf("rewritten source missing expected line:\n  want: %s\ngot:\n%s", want, got)
		}
	}
}

func TestRewriteManifestDependency_RegistryDevAndOverrides(t *testing.T) {
	tomlSrc := `[package]
name = "acme/app"
version = "0.1.0"
edition = "1"

# Dependencies comment
[dependencies]
"sunholo/relativity" = "0.15.0"
"sunholo/auth" = "0.2.0"

[dependencies_dev]
"sunholo/relativity" = { version = "0.15.0" }

[overrides]
"sunholo/relativity" = { version = "0.15.1" }
`

	res, err := RewriteManifestDependency(tomlSrc, "sunholo/relativity", "stapledon/relativity", "0.16.0")
	if err != nil {
		t.Fatalf("RewriteManifestDependency: %v", err)
	}
	if !res.Changed {
		t.Fatalf("expected Changed=true")
	}
	if res.PathPreserved {
		t.Errorf("expected PathPreserved=false for registry dep")
	}
	if !strings.Contains(res.Content, `"stapledon/relativity" = "0.16.0"`) {
		t.Errorf("expected renamed string version dep:\n%s", res.Content)
	}
	if !strings.Contains(res.Content, `"stapledon/relativity" = { version = "0.16.0" }`) {
		t.Errorf("expected renamed inline table version dep:\n%s", res.Content)
	}
	if !strings.Contains(res.Content, `"sunholo/auth" = "0.2.0"`) {
		t.Errorf("unrelated dep should be untouched:\n%s", res.Content)
	}
	if strings.Contains(res.Content, `"sunholo/relativity"`) {
		t.Errorf("old package key should be completely replaced:\n%s", res.Content)
	}
	if !strings.Contains(res.Content, "# Dependencies comment") {
		t.Errorf("comments should be preserved:\n%s", res.Content)
	}

	// Rewritten manifest must parse and validate cleanly.
	tmp := filepath.Join(t.TempDir(), ManifestFile)
	if err := os.WriteFile(tmp, []byte(res.Content), 0644); err != nil {
		t.Fatal(err)
	}
	m, err := LoadManifestFile(tmp)
	if err != nil {
		t.Fatalf("rewritten manifest invalid: %v\n%s", err, res.Content)
	}
	if m.Dependencies["stapledon/relativity"].Version != "0.16.0" {
		t.Errorf("parsed dep version = %q, want 0.16.0", m.Dependencies["stapledon/relativity"].Version)
	}
}

func TestRewriteManifestDependency_PathPreserved(t *testing.T) {
	tomlSrc := `[package]
name = "acme/app"
version = "0.1.0"
edition = "1"

[dependencies]
"sunholo/relativity" = { path = "../relativity" }
`

	res, err := RewriteManifestDependency(tomlSrc, "sunholo/relativity", "stapledon/relativity", "0.16.0")
	if err != nil {
		t.Fatalf("RewriteManifestDependency: %v", err)
	}
	if !res.Changed || !res.PathPreserved {
		t.Fatalf("expected Changed=true and PathPreserved=true, got %+v", res)
	}
	if !strings.Contains(res.Content, `"stapledon/relativity" = { path = "../relativity" }`) {
		t.Errorf("expected path preserved with new key:\n%s", res.Content)
	}
}

func TestRewriteManifestDependency_ErrorsFailLoudly(t *testing.T) {
	// Missing old dependency in manifest fails loudly.
	noDep := `[package]
name = "acme/app"
version = "0.1.0"
edition = "1"

[dependencies]
"sunholo/auth" = "0.2.0"
`
	if _, err := RewriteManifestDependency(noDep, "sunholo/relativity", "stapledon/relativity", "0.16.0"); err == nil {
		t.Fatal("expected error when old dependency is not present")
	}

	// Target dependency already present fails loudly.
	alreadyHasNew := `[package]
name = "acme/app"
version = "0.1.0"
edition = "1"

[dependencies]
"sunholo/relativity" = "0.15.0"
"stapledon/relativity" = "0.16.0"
`
	if _, err := RewriteManifestDependency(alreadyHasNew, "sunholo/relativity", "stapledon/relativity", "0.16.0"); err == nil {
		t.Fatal("expected error when new dependency already exists in manifest")
	}
}

func TestMigratePackageDir_DryRunAndApply(t *testing.T) {
	dir := t.TempDir()
	manifestPath := filepath.Join(dir, ManifestFile)
	origToml := `[package]
name = "acme/app"
version = "0.1.0"
edition = "1"

[dependencies]
"sunholo/relativity" = "0.15.0"
`
	srcDir := filepath.Join(dir, "src")
	if err := os.MkdirAll(srcDir, 0755); err != nil {
		t.Fatal(err)
	}
	ailPath := filepath.Join(srcDir, "main.ail")
	origAil := `module acme/app/main
import pkg/sunholo/relativity/core (gamma)
export pure func run(v: float) -> float = gamma(v)
`
	if err := os.WriteFile(manifestPath, []byte(origToml), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(ailPath, []byte(origAil), 0644); err != nil {
		t.Fatal(err)
	}

	// Dry run leaves files untouched.
	drySummary, err := MigratePackageDir(dir, MigrateOptions{
		OldPkg:  "sunholo/relativity",
		NewPkg:  "stapledon/relativity",
		Version: "0.16.0",
		DryRun:  true,
	})
	if err != nil {
		t.Fatalf("dry-run MigratePackageDir: %v", err)
	}
	if !drySummary.ManifestChanged || len(drySummary.FilesChanged) != 1 || drySummary.ImportsRewritten != 1 {
		t.Fatalf("unexpected dry-run summary: %+v", drySummary)
	}
	gotTomlAfterDry, _ := os.ReadFile(manifestPath)
	gotAilAfterDry, _ := os.ReadFile(ailPath)
	if string(gotTomlAfterDry) != origToml || string(gotAilAfterDry) != origAil {
		t.Fatal("dry-run must not modify files on disk")
	}

	// Real apply updates manifest and .ail files.
	summary, err := MigratePackageDir(dir, MigrateOptions{
		OldPkg:  "sunholo/relativity",
		NewPkg:  "stapledon/relativity",
		Version: "0.16.0",
		DryRun:  false,
	})
	if err != nil {
		t.Fatalf("MigratePackageDir: %v", err)
	}
	if !summary.ManifestChanged || len(summary.FilesChanged) != 1 || summary.ImportsRewritten != 1 {
		t.Fatalf("unexpected apply summary: %+v", summary)
	}
	gotAil, _ := os.ReadFile(ailPath)
	if !strings.Contains(string(gotAil), "import pkg/stapledon/relativity/core (gamma)") {
		t.Errorf("rewritten .ail = %s", string(gotAil))
	}
	m, err := LoadManifest(dir)
	if err != nil {
		t.Fatalf("LoadManifest after migrate: %v", err)
	}
	if m.Dependencies["stapledon/relativity"].Version != "0.16.0" {
		t.Errorf("manifest dep = %+v", m.Dependencies)
	}
}
