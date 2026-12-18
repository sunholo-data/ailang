package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sunholo-data/ailang/internal/pkg"
)

func TestPkgLockPreservesMetadata(t *testing.T) {
	for _, withDep := range []bool{false, true} {
		t.Run(map[bool]string{false: "empty", true: "path"}[withDep], func(t *testing.T) {
			root := lockPreserveFixture(t, withDep)
			t.Chdir(root)
			if err := pkgLockCommand(nil); err != nil {
				t.Fatal(err)
			}
			old, err := pkg.LoadLockFile(root)
			if err != nil {
				t.Fatal(err)
			}
			old.GeneratedAt = time.Date(2001, 2, 3, 4, 5, 6, 0, time.UTC)
			old.Generator = "ailang lock old-version"
			old.AILANGVersion = "old-version"
			if err := old.Save(root); err != nil {
				t.Fatal(err)
			}
			before := readPreserveLock(t, root)
			for i := 0; i < 2; i++ {
				if err := pkgLockCommand(nil); err != nil {
					t.Fatal(err)
				}
				if !bytes.Equal(before, readPreserveLock(t, root)) {
					t.Fatal("unchanged resolution rewrote lock metadata")
				}
			}
			if err := pkgLockCommand([]string{"--check"}); err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(before, readPreserveLock(t, root)) {
				t.Fatal("--check wrote lock")
			}
			if withDep {
				depManifest := filepath.Join(root, "dep", pkg.ManifestFile)
				data, err := os.ReadFile(depManifest)
				if err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(depManifest, []byte(strings.ReplaceAll(string(data), "0.1.0", "0.2.0")), 0644); err != nil {
					t.Fatal(err)
				}
				if err := pkgLockCommand([]string{"--check"}); err == nil {
					t.Fatal("--check accepted drift")
				}
				if !bytes.Equal(before, readPreserveLock(t, root)) {
					t.Fatal("drift check wrote lock")
				}
				if err := pkgLockCommand(nil); err != nil {
					t.Fatal(err)
				}
				fresh, err := pkg.LoadLockFile(root)
				if err != nil {
					t.Fatal(err)
				}
				if fresh.GeneratedAt.Equal(old.GeneratedAt) || fresh.Generator == old.Generator || fresh.AILANGVersion != Version {
					t.Fatal("changed resolution retained stale metadata")
				}
				if fresh.Packages[0].Path != "dep" {
					t.Fatalf("relative path lost: %q", fresh.Packages[0].Path)
				}
			}
		})
	}
}

func TestPkgLockInvalidPreviousLock(t *testing.T) {
	for _, kind := range []string{"malformed", "invalid-schema", "unreadable"} {
		t.Run(kind, func(t *testing.T) {
			root := lockPreserveFixture(t, false)
			t.Chdir(root)
			path := filepath.Join(root, pkg.LockFileName)
			if kind == "unreadable" {
				// A directory is an unreadable lock on every platform, including root CI.
				if err := os.Mkdir(path, 0755); err != nil {
					t.Fatal(err)
				}
			} else {
				data := []byte("{")
				if kind == "invalid-schema" {
					data = []byte(`{"schema":"unknown"}`)
				}
				if err := os.WriteFile(path, data, 0644); err != nil {
					t.Fatal(err)
				}
			}
			err := pkgLockCommand(nil)
			if err == nil || !strings.Contains(err.Error(), "cannot update existing "+pkg.LockFileName) {
				t.Fatalf("expected actionable existing lock error, got %v", err)
			}
			if kind != "unreadable" {
				want := "{"
				if kind == "invalid-schema" {
					want = `{"schema":"unknown"}`
				}
				if string(readPreserveLock(t, root)) != want {
					t.Fatal("invalid lock overwritten")
				}
			}
		})
	}
}

func lockPreserveFixture(t *testing.T, withDep bool) string {
	t.Helper()
	root := t.TempDir()
	manifest := "[package]\nname = \"test/app\"\nversion = \"0.1.0\"\nedition = \"1\"\n"
	if withDep {
		dep := filepath.Join(root, "dep")
		if err := os.Mkdir(dep, 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dep, pkg.ManifestFile), []byte("[package]\nname = \"test/dep\"\nversion = \"0.1.0\"\nedition = \"1\"\n"), 0644); err != nil {
			t.Fatal(err)
		}
		manifest += "[dependencies]\n\"test/dep\" = { path = \"dep\" }\n"
	}
	if err := os.WriteFile(filepath.Join(root, pkg.ManifestFile), []byte(manifest), 0644); err != nil {
		t.Fatal(err)
	}
	return root
}

func readPreserveLock(t *testing.T, root string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(root, pkg.LockFileName))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestPkgLockRefreshesSkewedHeader(t *testing.T) {
	cases := []struct {
		name       string
		withDep    bool
		oldVersion string
		oldGen     string
		newVersion string
	}{
		{
			name:       "zero_deps_stale_header",
			withDep:    false,
			oldVersion: "v0.54.16",
			oldGen:     "ailang install v0.54.16",
			newVersion: "v1.0.0",
		},
		{
			name:       "unchanged_dep_stale_header",
			withDep:    true,
			oldVersion: "v0.54.8",
			oldGen:     "ailang lock v0.54.8",
			newVersion: "v1.0.0",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			origVersion := Version
			Version = tc.newVersion
			t.Cleanup(func() { Version = origVersion })

			root := lockPreserveFixture(t, tc.withDep)
			t.Chdir(root)

			// Seed initial lock, then backdate its toolchain header to simulate an older release.
			if err := pkgLockCommand(nil); err != nil {
				t.Fatal(err)
			}
			old, err := pkg.LoadLockFile(root)
			if err != nil {
				t.Fatal(err)
			}
			old.GeneratedAt = time.Date(2025, 1, 2, 3, 4, 5, 0, time.UTC)
			old.Generator = tc.oldGen
			old.AILANGVersion = tc.oldVersion
			if err := old.Save(root); err != nil {
				t.Fatal(err)
			}

			// Precondition: VER001 fires before re-lock.
			if msg := skewWarning(root, Version); !strings.Contains(msg, "VER001") {
				t.Fatalf("expected VER001 before re-lock, got %q", msg)
			}

			// Running `ailang lock` must refresh the stale toolchain header.
			if err := pkgLockCommand(nil); err != nil {
				t.Fatal(err)
			}
			fresh, err := pkg.LoadLockFile(root)
			if err != nil {
				t.Fatal(err)
			}
			if fresh.AILANGVersion != tc.newVersion {
				t.Fatalf("AILANGVersion = %q, want %q", fresh.AILANGVersion, tc.newVersion)
			}
			if fresh.Generator != "ailang lock "+tc.newVersion {
				t.Fatalf("Generator = %q, want %q", fresh.Generator, "ailang lock "+tc.newVersion)
			}
			if fresh.GeneratedAt.Equal(old.GeneratedAt) {
				t.Fatalf("GeneratedAt was not refreshed: still %v", fresh.GeneratedAt)
			}

			// VER001 must now be cleared.
			if msg := skewWarning(root, Version); msg != "" {
				t.Fatalf("VER001 persisted after ailang lock: %q", msg)
			}

			// A second `ailang lock` under the same release core must remain byte-identical.
			afterFirst := readPreserveLock(t, root)
			if err := pkgLockCommand(nil); err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(afterFirst, readPreserveLock(t, root)) {
				t.Fatal("second ailang lock under same release core rewrote lock metadata")
			}

			// `ailang lock --check` must stay green and write nothing.
			if err := pkgLockCommand([]string{"--check"}); err != nil {
				t.Fatalf("--check failed after refresh: %v", err)
			}
		})
	}
}

func TestPreserveLockGenerationSkewInvariant(t *testing.T) {
	matrix := []struct {
		lockVer     string
		binVer      string
		wantRefresh bool
	}{
		{"v0.54.18", "v0.56.1", true},
		{"v0.54.16", "v1.0.0", true},
		{"v0.56.1", "v0.56.1", false},
		{"v0.56.1-197-g05c860a", "v0.56.1", false},
		{"old-version", "v0.56.1", false},
		{"v0.54.18", "dev", false},
		{"", "v1.0.0", false},
	}

	for _, tc := range matrix {
		name := tc.lockVer + "_vs_" + tc.binVer
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			writeLock(t, dir, tc.lockVer)
			warns := skewWarning(dir, tc.binVer) != ""

			prev := pkg.NewLockFile(nil, "ailang lock "+tc.lockVer)
			prev.AILANGVersion = tc.lockVer
			prev.GeneratedAt = time.Date(2024, 6, 1, 0, 0, 0, 0, time.UTC)

			freshTime := time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC)
			next := pkg.NewLockFile(nil, "ailang lock "+tc.binVer)
			next.AILANGVersion = tc.binVer
			next.GeneratedAt = freshTime

			refreshed := preserveLockGeneration(prev, next, tc.binVer)
			if refreshed != tc.wantRefresh {
				t.Errorf("preserveLockGeneration(%q, %q) refreshed=%v, want %v", tc.lockVer, tc.binVer, refreshed, tc.wantRefresh)
			}
			if warns != refreshed {
				t.Errorf("VER001 invariant violated for (%q, %q): skewWarning=%v, refreshed=%v", tc.lockVer, tc.binVer, warns, refreshed)
			}
			if tc.wantRefresh {
				if next.AILANGVersion != tc.binVer || !next.GeneratedAt.Equal(freshTime) {
					t.Errorf("expected fresh metadata to be kept, got version=%q time=%v", next.AILANGVersion, next.GeneratedAt)
				}
			} else {
				if next.AILANGVersion != prev.AILANGVersion || !next.GeneratedAt.Equal(prev.GeneratedAt) {
					t.Errorf("expected previous metadata to be preserved, got version=%q time=%v", next.AILANGVersion, next.GeneratedAt)
				}
			}
		})
	}
}
