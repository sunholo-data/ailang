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
