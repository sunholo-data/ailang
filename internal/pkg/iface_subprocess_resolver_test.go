package pkg

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// TestResolveIfaceBinary_PinnedWinsOverPath pins the CLI's own binary as the
// identity computer even when it is not named `ailang` and another `ailang`
// sits on PATH. That pair is the 2026-10-19 PUB005 case: a renamed v0.54.15
// build silently hashed with the installed v0.52.0.
//
// Kills: a resolver that ignores the pin, or prefers PATH over it.
func TestResolveIfaceBinary_PinnedWinsOverPath(t *testing.T) {
	stubDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(stubDir, "ailang"), []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", stubDir)
	pinned := filepath.Join(t.TempDir(), "ailang-v0.54.15")
	UseIfaceBinary(pinned)
	t.Cleanup(func() { UseIfaceBinary("") })

	got, err := realResolveIfaceBinary()
	if err != nil {
		t.Fatalf("resolveIfaceBinary: %v", err)
	}
	if got != pinned {
		t.Fatalf("resolved %q, want the pinned binary %q", got, pinned)
	}
}

// TestResolveIfaceBinary_FallsBackToPath exercises the REAL resolver's
// unpinned branch (the registry validator's): resolution must go through
// exec.LookPath and find the binary on PATH.
//
// Kills: an inverted or short-circuited fallback that returns the test binary,
// and a resolver that ignores PATH entirely.
func TestResolveIfaceBinary_FallsBackToPath(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("stub binary permissions differ on windows; the predicate test covers the naming half")
	}

	// Precondition, asserted rather than assumed: nothing is pinned in a test
	// process, or this test would take the pinned branch and prove nothing.
	if pinnedIfaceBinary != "" {
		t.Fatalf("instrument failure: %q is pinned, so the PATH branch is not reachable here", pinnedIfaceBinary)
	}

	stubDir := t.TempDir()
	stub := filepath.Join(stubDir, "ailang")
	if err := os.WriteFile(stub, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", stubDir)

	// Call the real implementation, not the TestMain override.
	got, err := realResolveIfaceBinary()
	if err != nil {
		t.Fatalf("resolveIfaceBinary: %v", err)
	}
	if got != stub {
		t.Fatalf("resolved %q, want the stub on PATH %q", got, stub)
	}
}

// TestResolveIfaceBinary_ErrorsWhenAbsent pins the refusal branch: no ailang on
// PATH and nothing pinned must produce an error, never a bare path
// that would later exec something arbitrary.
func TestResolveIfaceBinary_ErrorsWhenAbsent(t *testing.T) {
	t.Setenv("PATH", t.TempDir()) // empty dir: nothing named ailang
	got, err := realResolveIfaceBinary()
	if err == nil {
		t.Fatalf("expected an error when no ailang is on PATH, got %q", got)
	}
}

// stopAtIfaceResolution lets limit tests observe admission without starting a
// compiler. A slow subprocess can otherwise exhaust the compile deadline after
// the manifest has already passed the check. These tests must run serially.
func stopAtIfaceResolution(t *testing.T) error {
	t.Helper()
	reached := errors.New("reached interface binary resolution")
	previous := resolveIfaceBinary
	resolveIfaceBinary = func() (string, error) { return "", reached }
	t.Cleanup(func() { resolveIfaceBinary = previous })
	return reached
}

func TestBuildModuleIface_ExportLimitBoundary(t *testing.T) {
	reached := stopAtIfaceResolution(t)
	const modulePath = "test/pkg/boundary"
	dir := writeIfaceFixture(t, modulePath, "")
	lim := DefaultPublishLimits()
	lim.MaxExportedModules = 1

	if _, err := BuildModuleIface(t.Context(), dir, modulePath, lim); !errors.Is(err, reached) {
		t.Errorf("single module at limit should reach binary resolution, got %v", err)
	}
	if _, err := BuildModuleIfaces(t.Context(), dir, []string{modulePath}, lim); !errors.Is(err, reached) {
		t.Errorf("batch at limit should reach binary resolution, got %v", err)
	}

	// The batch requests only one module, but the limit applies to the whole manifest.
	writeFile(t, filepath.Join(dir, "ailang.toml"), manifestFor(`"test/pkg/boundary", "test/pkg/other"`))
	_, err := BuildModuleIfaces(t.Context(), dir, []string{modulePath}, lim)
	if err == nil || !strings.Contains(err.Error(), "exceeding limit of 1") {
		t.Errorf("batch should reject over-limit manifest before binary resolution, got %v", err)
	}
}
