package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/pkg"
)

// A broken ailang.toml used to be reported as a missing one, with advice to run init.
func TestManifestLoadErrorNamesTheRealProblem(t *testing.T) {
	dir := t.TempDir()
	_, missing := pkg.LoadManifest(dir)
	if msg := manifestLoadError(dir, missing).Error(); !strings.Contains(msg, "no ailang.toml found") || !strings.Contains(msg, "init package") {
		t.Errorf("missing manifest: %s", msg)
	}
	if err := os.WriteFile(filepath.Join(dir, "ailang.toml"), []byte("[package]\nname = \"t/p\"\nversion = \"0.1.0\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, broken := pkg.LoadManifest(dir)
	if msg := manifestLoadError(dir, broken).Error(); strings.Contains(msg, "no ailang.toml") || !strings.Contains(msg, "edition is required") {
		t.Errorf("broken manifest: %s", msg)
	}
}

func TestAddWithoutVersionNamesWorkingCommands(t *testing.T) {
	err := addVersionDep(t.TempDir(), &pkg.PackageManifest{}, "sunholo/csv")
	if err == nil || !strings.Contains(err.Error(), "ailang pkg install sunholo/csv@latest") {
		t.Errorf("err = %v", err)
	}
}
