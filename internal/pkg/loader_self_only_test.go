package pkg

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// writeSelfOnlyPackage writes a minimal package layout (ailang.toml + a few
// .ail files) into a fresh tempdir and returns the package root. Unlike
// setupTestPackage, no lock file is involved — this mirrors the state a
// human author is in *before* running `ailang lock`.
func writeSelfOnlyPackage(t *testing.T, name string, exports []string, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()

	quoted := make([]string, len(exports))
	for i, e := range exports {
		quoted[i] = `"` + e + `"`
	}
	manifest := `[package]
name = "` + name + `"
version = "0.1.0"
edition = "1"

[exports]
modules = [` + strings.Join(quoted, ", ") + `]
`
	if err := os.WriteFile(filepath.Join(dir, ManifestFile), []byte(manifest), 0644); err != nil {
		t.Fatalf("write manifest: %v", err)
	}

	for path, content := range files {
		fullPath := filepath.Join(dir, path)
		if err := os.MkdirAll(filepath.Dir(fullPath), 0755); err != nil {
			t.Fatalf("mkdir: %v", err)
		}
		if err := os.WriteFile(fullPath, []byte(content), 0644); err != nil {
			t.Fatalf("write file: %v", err)
		}
	}
	return dir
}

func TestSelfOnlyPackageLoader_ResolvesSibling(t *testing.T) {
	dir := writeSelfOnlyPackage(t, "sunholo/linkedin",
		[]string{"sunholo/linkedin/types", "sunholo/linkedin/auth"},
		map[string]string{
			"types.ail": "module sunholo/linkedin/types\n",
			"auth.ail":  "module sunholo/linkedin/auth\n",
		})

	loader, err := NewSelfOnlyPackageLoader(dir)
	if err != nil {
		t.Fatalf("NewSelfOnlyPackageLoader: %v", err)
	}

	got, err := loader.ResolveImport("sunholo/linkedin/types")
	if err != nil {
		t.Fatalf("self-reference should resolve without lock file: %v", err)
	}
	if !strings.HasSuffix(got, "types.ail") {
		t.Errorf("resolved = %q, want suffix types.ail", got)
	}
}

func TestSelfOnlyPackageLoader_ExternalImportHasClearError(t *testing.T) {
	dir := writeSelfOnlyPackage(t, "sunholo/linkedin", nil, map[string]string{
		"types.ail": "module sunholo/linkedin/types\n",
	})

	loader, err := NewSelfOnlyPackageLoader(dir)
	if err != nil {
		t.Fatalf("NewSelfOnlyPackageLoader: %v", err)
	}

	_, err = loader.ResolveImport("sunholo/firestore/client")
	if err == nil {
		t.Fatal("external import must error when no lock file exists")
	}
	if !strings.Contains(err.Error(), "ailang.lock") {
		t.Errorf("error %q must mention ailang.lock so authors know what to run", err.Error())
	}
}

func TestSelfOnlyPackageLoader_NotAPackage(t *testing.T) {
	dir := t.TempDir() // no ailang.toml

	_, err := NewSelfOnlyPackageLoader(dir)
	if err == nil {
		t.Fatal("constructor must fail for a directory without ailang.toml")
	}
	if !errors.Is(err, os.ErrNotExist) || !strings.Contains(err.Error(), "no ailang.toml") {
		t.Errorf("want a missing ailang.toml error wrapping os.ErrNotExist, got %q", err.Error())
	}
}

func TestSelfOnlyPackageLoader_RespectsExportsList(t *testing.T) {
	// types is exported; internal_helper is not.
	dir := writeSelfOnlyPackage(t, "sunholo/linkedin",
		[]string{"sunholo/linkedin/types"},
		map[string]string{
			"types.ail":           "module sunholo/linkedin/types\n",
			"internal_helper.ail": "module sunholo/linkedin/internal_helper\n",
		})

	loader, err := NewSelfOnlyPackageLoader(dir)
	if err != nil {
		t.Fatalf("NewSelfOnlyPackageLoader: %v", err)
	}

	// Exported sibling resolves
	if _, err := loader.ResolveImport("sunholo/linkedin/types"); err != nil {
		t.Errorf("exported self-import should succeed: %v", err)
	}

	// Non-exported sibling: the package loader checks export visibility even
	// for self-references. This matches the behavior consumers see, so an
	// author can't accidentally rely on importing an internal-only module
	// from a sibling and have it break only after publishing.
	if _, err := loader.ResolveImport("sunholo/linkedin/internal_helper"); err == nil {
		t.Error("non-exported self-import should error to match consumer-side behavior")
	}

	// Internal relative imports (./...) resolve without requiring [exports].
	got, err := loader.ResolveInternalImport("sunholo/linkedin/internal_helper")
	if err != nil {
		t.Fatalf("ResolveInternalImport should resolve unexported sibling: %v", err)
	}
	if !strings.HasSuffix(got, "internal_helper.ail") {
		t.Errorf("ResolveInternalImport = %q, want suffix internal_helper.ail", got)
	}
}

// TST-STARTUP-02: a loader reads its own ailang.toml once, not once per import.
func TestSelfReferenceReadsTheManifestOnce(t *testing.T) {
	dir := writeSelfOnlyPackage(t, "sunholo/linkedin", []string{"sunholo/linkedin/types"},
		map[string]string{"types.ail": "module sunholo/linkedin/types\n"})
	loader, err := NewSelfOnlyPackageLoader(dir)
	if err != nil {
		t.Fatal(err)
	}
	isSelf := func(pl *PackageLoader, name string) bool {
		t.Helper()
		self, err := pl.isSelfReference(name)
		if err != nil {
			t.Fatal(err)
		}
		return self
	}
	if !isSelf(loader, "sunholo/linkedin") || isSelf(loader, "sunholo/other") {
		t.Fatal("wrong self reference")
	}
	if err := os.Remove(filepath.Join(dir, ManifestFile)); err != nil {
		t.Fatal(err)
	}
	if !isSelf(loader, "sunholo/linkedin") {
		t.Error("ailang.toml was read a second time")
	}

	// A directory without one is not a package, whatever the name asked for.
	bare := &PackageLoader{rootDir: t.TempDir()}
	if isSelf(bare, "") || isSelf(bare, "sunholo/linkedin") {
		t.Error("a directory without ailang.toml is a self reference")
	}
}

func TestPackageLoaderInvalidManifest(t *testing.T) {
	const name = "test/lib"
	const sibling = name + "/types"
	dir := t.TempDir()
	path := filepath.Join(dir, ManifestFile)
	if err := os.WriteFile(path, []byte(`[package]
name = "test/lib"
version = "0.1.0"
`), 0600); err != nil {
		t.Fatal(err)
	}
	// A file at the default path must not mask a manifest error.
	if err := os.WriteFile(filepath.Join(dir, "types.ail"), nil, 0600); err != nil {
		t.Fatal(err)
	}

	check := func(t *testing.T, err error) {
		t.Helper()
		if err == nil || !strings.Contains(err.Error(), path) || !strings.Contains(err.Error(), "edition is required") ||
			strings.Contains(err.Error(), "no ailang.toml") {
			t.Fatalf("want the edition error for %s, got %v", path, err)
		}
	}
	t.Run("authoring", func(t *testing.T) {
		_, err := NewSelfOnlyPackageLoader(dir)
		check(t, err)
	})
	t.Run("root", func(t *testing.T) {
		loader := NewPackageLoader(&LockFile{}, dir)
		for range 2 {
			_, err := loader.ResolveImport(sibling)
			check(t, err)
		}
	})
	t.Run("relative import in locked dependency", func(t *testing.T) {
		lf := &LockFile{Packages: []LockedPackage{{Name: name, Source: "path", Path: dir}}}
		loader := NewPackageLoader(lf, t.TempDir())
		_, err := loader.ResolveInternalImport(sibling)
		check(t, err)
	})
}
