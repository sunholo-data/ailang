package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestResolvePackageDirFlag(t *testing.T) {
	cases := []struct {
		name       string
		cmd        string
		packageDir string
		pkgBool    bool
		pkgDirSet  bool
		paths      []string
		wantDir    string
		wantMode   bool
		wantErrSub string
	}{
		{
			name:     "neither flag set",
			cmd:      "check",
			paths:    []string{"a.ail"},
			wantDir:  "",
			wantMode: false,
		},
		{
			name:       "package-dir only",
			cmd:        "check",
			packageDir: "../lib",
			pkgDirSet:  true,
			wantDir:    "../lib",
			wantMode:   true,
		},
		{
			name:       "package-dir empty rejected",
			cmd:        "test",
			packageDir: "",
			pkgDirSet:  true,
			wantErrSub: "--package-dir requires a non-empty directory path",
		},
		{
			name:       "package-dir with positional rejected",
			cmd:        "check",
			packageDir: "../lib",
			pkgDirSet:  true,
			paths:      []string{"src/main.ail"},
			wantErrSub: "cannot be combined with positional path",
		},
		{
			name:     "legacy package bare defaults to dot",
			cmd:      "test",
			pkgBool:  true,
			wantDir:  ".",
			wantMode: true,
		},
		{
			name:     "legacy package with single dir",
			cmd:      "check",
			pkgBool:  true,
			paths:    []string{"../lib"},
			wantDir:  "../lib",
			wantMode: true,
		},
		{
			name:       "legacy package with two dirs rejected naming --package",
			cmd:        "test",
			pkgBool:    true,
			paths:      []string{"a", "b"},
			wantErrSub: "--package takes one package directory",
		},
		{
			name:       "both set with no positional uses package-dir",
			cmd:        "check",
			packageDir: "../lib",
			pkgBool:    true,
			pkgDirSet:  true,
			wantDir:    "../lib",
			wantMode:   true,
		},
		{
			name:       "both set with matching positional",
			cmd:        "test",
			packageDir: "./lib",
			pkgBool:    true,
			pkgDirSet:  true,
			paths:      []string{"lib"},
			wantDir:    "./lib",
			wantMode:   true,
		},
		{
			name:       "both set with conflicting positional rejected",
			cmd:        "test",
			packageDir: "../lib",
			pkgBool:    true,
			pkgDirSet:  true,
			paths:      []string{"../other"},
			wantErrSub: "conflicts with positional path",
		},
		{
			name:       "both set with multiple positionals rejected",
			cmd:        "check",
			packageDir: "../lib",
			pkgBool:    true,
			pkgDirSet:  true,
			paths:      []string{"../lib", "../extra"},
			wantErrSub: "extra paths",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			gotDir, gotMode, err := resolvePackageDirFlag(tc.cmd, tc.packageDir, tc.pkgBool, tc.pkgDirSet, tc.paths)
			if tc.wantErrSub != "" {
				if err == nil {
					t.Fatalf("expected error containing %q, got nil", tc.wantErrSub)
				}
				if !strings.Contains(err.Error(), tc.wantErrSub) {
					t.Fatalf("error = %q, want substring %q", err.Error(), tc.wantErrSub)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if gotDir != tc.wantDir || gotMode != tc.wantMode {
				t.Fatalf("got (%q, %v), want (%q, %v)", gotDir, gotMode, tc.wantDir, tc.wantMode)
			}
		})
	}
}

func TestResolveVerifyPackageDirFlag(t *testing.T) {
	cases := []struct {
		name       string
		pkgDir     string
		pkgDirSet  bool
		legacy     string
		legacySet  bool
		wantDir    string
		wantErrSub string
	}{
		{"neither set", "", false, "", false, "", ""},
		{"package-dir only", "../lib", true, "", false, "../lib", ""},
		{"legacy package only", "", false, "../lib", true, "../lib", ""},
		{"both matching clean paths", "./lib", true, "lib", true, "./lib", ""},
		{"both conflicting rejected", "../a", true, "../b", true, "", "conflicts with --package"},
		{"empty package-dir rejected", "", true, "", false, "", "--package-dir requires a non-empty directory path"},
		{"empty legacy package rejected", "", false, "", true, "", "--package requires a non-empty directory path"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := resolveVerifyPackageDirFlag(tc.pkgDir, tc.pkgDirSet, tc.legacy, tc.legacySet)
			if tc.wantErrSub != "" {
				if err == nil {
					t.Fatalf("expected error containing %q, got nil", tc.wantErrSub)
				}
				if !strings.Contains(err.Error(), tc.wantErrSub) {
					t.Fatalf("error = %q, want substring %q", err.Error(), tc.wantErrSub)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got != tc.wantDir {
				t.Fatalf("got %q, want %q", got, tc.wantDir)
			}
		})
	}
}

func writeMinimalTestPackage(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	manifest := `[package]
name = "acme/flagtest"
version = "0.1.0"
edition = "1"

[exports]
modules = ["acme/flagtest/core"]
`
	core := `module acme/flagtest/core

export pure func add(x: int, y: int) -> int
  ensures { result == x + y }
{
  x + y
}
`
	coreTest := `module core_test

import acme/flagtest/core (add)

test "add works" {
  add(2, 3) == 5
}
`
	if err := os.WriteFile(filepath.Join(dir, "ailang.toml"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "core.ail"), []byte(core), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "core_test.ail"), []byte(coreTest), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestUnifiedPackageDirFlag_CLI(t *testing.T) {
	bin := buildAilang(t)
	dir := writeMinimalTestPackage(t)
	other := t.TempDir()

	// check --package-dir and legacy --package
	t.Run("check", func(t *testing.T) {
		_, stderr, code := runAilangBin(t, bin, "check", "--package-dir", dir)
		if code != 0 {
			t.Fatalf("check --package-dir exited %d, stderr:\n%s", code, stderr)
		}
		_, legacyStderr, legacyCode := runAilangBin(t, bin, "check", "--package", dir)
		if legacyCode != 0 {
			t.Fatalf("check --package exited %d, stderr:\n%s", legacyCode, legacyStderr)
		}
		if strings.Contains(strings.ToLower(legacyStderr), "deprecat") {
			t.Errorf("unexpected deprecation noise on check --package: %s", legacyStderr)
		}
		_, conflictStderr, conflictCode := runAilangBin(t, bin, "check", "--package-dir", dir, other)
		if conflictCode != 2 {
			t.Fatalf("check --package-dir with extra positional exited %d, want 2; stderr:\n%s", conflictCode, conflictStderr)
		}
		_, emptyStderr, emptyCode := runAilangBin(t, bin, "check", "--package-dir", "")
		if emptyCode != 2 {
			t.Fatalf("check --package-dir '' exited %d, want 2; stderr:\n%s", emptyCode, emptyStderr)
		}
		_, verifyStderr, verifyCode := runAilangBin(t, bin, "check", "--package-dir", dir, "--verify")
		if verifyCode != 2 {
			t.Fatalf("check --package-dir --verify exited %d, want 2; stderr:\n%s", verifyCode, verifyStderr)
		}
		_, fixStderr, fixCode := runAilangBin(t, bin, "check", "--package-dir", dir, "--fix")
		if fixCode != 2 {
			t.Fatalf("check --package-dir --fix exited %d, want 2; stderr:\n%s", fixCode, fixStderr)
		}
		_, sbStderr, sbCode := runAilangBin(t, bin, "check", "--package-dir", dir, "--strict-bytecode")
		if sbCode == 0 {
			t.Fatalf("check --package-dir --strict-bytecode exited 0, want non-zero; stderr:\n%s", sbStderr)
		}
	})

	// test --package-dir and legacy --package --format json <dir>
	t.Run("test", func(t *testing.T) {
		stdout, stderr, code := runAilangBin(t, bin, "test", "--no-color", "--package-dir", dir)
		if code != 0 {
			t.Fatalf("test --package-dir exited %d\nstdout:\n%s\nstderr:\n%s", code, stdout, stderr)
		}
		legacyStdout, legacyStderr, legacyCode := runAilangBin(t, bin, "test", "--no-color", "--package", "--format", "json", dir)
		if legacyCode != 0 {
			t.Fatalf("test --package --format json exited %d\nstdout:\n%s\nstderr:\n%s", legacyCode, legacyStdout, legacyStderr)
		}
		if strings.Contains(strings.ToLower(legacyStderr), "deprecat") {
			t.Errorf("unexpected deprecation noise on test --package: %s", legacyStderr)
		}
		if !strings.Contains(legacyStdout, `"passed_tests": 1`) && !strings.Contains(legacyStdout, `"passed_tests":1`) {
			t.Errorf("expected passing test JSON output, got:\n%s", legacyStdout)
		}
		_, conflictStderr, conflictCode := runAilangBin(t, bin, "test", "--package-dir", dir, "--package", other)
		if conflictCode != 2 {
			t.Fatalf("test conflicting --package-dir/--package exited %d, want 2; stderr:\n%s", conflictCode, conflictStderr)
		}
		_, extraStderr, extraCode := runAilangBin(t, bin, "test", "--package-dir", dir, other)
		if extraCode != 2 {
			t.Fatalf("test --package-dir with extra positional exited %d, want 2; stderr:\n%s", extraCode, extraStderr)
		}
		_, emptyStderr, emptyCode := runAilangBin(t, bin, "test", "--package-dir", "")
		if emptyCode != 2 {
			t.Fatalf("test --package-dir '' exited %d, want 2; stderr:\n%s", emptyCode, emptyStderr)
		}
	})

	// verify --package-dir, legacy --package, and conflict rejection
	t.Run("verify", func(t *testing.T) {
		_, conflictStderr, conflictCode := runAilangBin(t, bin, "verify", "--package-dir", dir, "--package", other)
		if conflictCode != 2 || !strings.Contains(conflictStderr, "conflicts") {
			t.Fatalf("verify conflicting flags exited %d, want 2; stderr:\n%s", conflictCode, conflictStderr)
		}
		_, emptyStderr, emptyCode := runAilangBin(t, bin, "verify", "--package-dir", "")
		if emptyCode != 2 {
			t.Fatalf("verify --package-dir '' exited %d, want 2; stderr:\n%s", emptyCode, emptyStderr)
		}
		_, emptyLegacyStderr, emptyLegacyCode := runAilangBin(t, bin, "verify", "--package", "")
		if emptyLegacyCode != 2 {
			t.Fatalf("verify --package '' exited %d, want 2; stderr:\n%s", emptyLegacyCode, emptyLegacyStderr)
		}
		// Run verify --package-dir and --package (JSON report exits 0 with Z3 or 1 if Z3 absent; flag parsing must succeed).
		out1, err1, code1 := runAilangBin(t, bin, "verify", "--json", "--package-dir", dir)
		out2, err2, code2 := runAilangBin(t, bin, "verify", "--json", "--package", dir)
		if code1 == 2 || strings.Contains(err1, "flag provided") {
			t.Fatalf("verify --package-dir flag error: code=%d stderr=%s stdout=%s", code1, err1, out1)
		}
		if code2 == 2 || strings.Contains(err2, "flag provided") {
			t.Fatalf("verify --package flag error: code=%d stderr=%s stdout=%s", code2, err2, out2)
		}
		if strings.Contains(strings.ToLower(err2), "deprecat") {
			t.Errorf("unexpected deprecation noise on verify --package: %s", err2)
		}
		if code1 != code2 {
			t.Errorf("verify --package-dir exit %d != verify --package exit %d", code1, code2)
		}
	})
}
