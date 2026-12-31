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

// #3072: commands loading a manifest must preserve validation errors.
func TestPackageCommandsInvalidManifest(t *testing.T) {
	for _, command := range []string{"lock", "notify", "notify-path", "add-git"} {
		t.Run(command, func(t *testing.T) {
			dir := t.TempDir()
			t.Chdir(dir)
			t.Setenv("AILANG_HOME", t.TempDir())
			broken := "[package]\nname = \"t/lib\"\nversion = \"0.1.0\"\n"
			if err := os.WriteFile("ailang.toml", []byte(broken), 0600); err != nil {
				t.Fatal(err)
			}
			var err error
			switch command {
			case "lock":
				err = pkgLockCommand(nil)
			case "add-git":
				for _, args := range [][]string{
					{"init", "-q"}, {"add", "ailang.toml"},
					{"-c", "user.name=Test", "-c", "user.email=test@example.com", "commit", "-qm", "fixture"},
					{"tag", "v0.1.0"},
				} {
					if _, err := pkg.Git(dir, args...); err != nil {
						t.Fatal(err)
					}
				}
				err = addGitDep(t.TempDir(), &pkg.PackageManifest{}, dir, "v0.1.0", "", "")
			default:
				if command == "notify-path" {
					t.Chdir(t.TempDir())
					consumer := "[package]\nname = \"t/app\"\nversion = \"0.1.0\"\nedition = \"1\"\n[dependencies]\n\"t/lib\" = { path = \"" + filepath.ToSlash(dir) + "\" }\n"
					if err := os.WriteFile("ailang.toml", []byte(consumer), 0600); err != nil {
						t.Fatal(err)
					}
				}
				out := captureStdout(t, func() {
					err = pkgNotifyUpgradeCommand([]string{"--dry-run", "t/lib@0.1.0"})
				})
				if out != "" {
					t.Error("unexpected upgrade notice for invalid package")
				}
			}
			if err == nil || !strings.Contains(err.Error(), "edition is required") ||
				strings.Contains(err.Error(), "no ailang.toml") || strings.Contains(err.Error(), "init package") {
				t.Fatalf("want manifest validation error, got %v", err)
			}
		})
	}
}
