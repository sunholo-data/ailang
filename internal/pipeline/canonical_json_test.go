package pipeline

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// The module pipeline currently refuses evaluation independently of DryLink.
// Observe the actual request so a change to the publish path cannot silently
// drop either safeguard while producing identical interface JSON.
func TestCanonicalJSONRequestsDryLink(t *testing.T) {
	dir := t.TempDir()
	writeCanonicalJSONFixture(t, filepath.Join(dir, "ailang.toml"), "[package]\nname = \"acme/demo\"\nversion = \"0.1.0\"\nedition = \"1\"\n")
	writeCanonicalJSONFixture(t, filepath.Join(dir, "answer.ail"), "module acme/demo/answer\n\nexport pure func answer() -> int = 42\n")
	stop := errors.New("stop at compiler boundary")
	run := func(_ context.Context, cfg Config, src Source) (Result, error) {
		if !cfg.DryLink || cfg.Mode != ModeCheck || src.IsREPL {
			t.Errorf("want check-only file compilation, got DryLink=%t Mode=%v IsREPL=%t", cfg.DryLink, cfg.Mode, src.IsREPL)
		}
		return Result{}, stop
	}
	_, err := buildCanonicalJSON(context.Background(), dir, "acme/demo/answer", false, run)
	if !errors.Is(err, stop) {
		t.Fatalf("expected compiler error to propagate, got %v", err)
	}
}

func TestBuildCanonicalJSON_ReturnsErrorNotExit(t *testing.T) {
	if os.Getenv("AILANG_CANONICAL_JSON_EXIT_PROBE") == "1" {
		_, err := BuildCanonicalJSON(context.Background(), t.TempDir(), "missing")
		if err == nil {
			os.Exit(43)
		}
		os.Exit(42)
	}

	cmd := exec.Command(os.Args[0], "-test.run=^TestBuildCanonicalJSON_ReturnsErrorNotExit$")
	cmd.Env = append(os.Environ(), "AILANG_CANONICAL_JSON_EXIT_PROBE=1")
	err := cmd.Run()
	var exitErr *exec.ExitError
	if !errors.As(err, &exitErr) || exitErr.ExitCode() != 42 {
		t.Fatalf("BuildCanonicalJSON terminated its caller or failed to return the missing-file error: exit=%v, want 42", err)
	}
}

func TestBuildCanonicalJSON_ModulePathResolution(t *testing.T) {
	dir := t.TempDir()
	missing := filepath.Join(dir, "declared", "module.ail")
	_, err := BuildCanonicalJSON(context.Background(), dir, "declared/module")
	if err == nil {
		t.Fatal("BuildCanonicalJSON succeeded without the resolved .ail source file")
	}
	if !strings.Contains(filepath.ToSlash(err.Error()), filepath.ToSlash(missing)) {
		t.Fatalf("error %q does not name resolved missing file %q", err, missing)
	}
}

func TestBuildCanonicalJSON_ContextCancelled(t *testing.T) {
	dir := t.TempDir()
	writeCanonicalJSONFixture(t, filepath.Join(dir, "main.ail"), "module main\n\nexport pure func answer() -> int = 42\n")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := BuildCanonicalJSON(ctx, dir, "main")
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("BuildCanonicalJSON error = %v, want context.Canceled", err)
	}
}

func TestBuildCanonicalJSON_ResolvesIntraPackageImport(t *testing.T) {
	dir := t.TempDir()
	writeCanonicalJSONFixture(t, filepath.Join(dir, "helper.ail"), "module helper\n\nexport pure func value() -> int = 42\n")
	writeCanonicalJSONFixture(t, filepath.Join(dir, "main.ail"), "module main\n\nimport helper (value)\n\nexport pure func answer() -> int = value()\n")
	jsonBytes, err := BuildCanonicalJSON(context.Background(), dir, "main")
	if err != nil {
		t.Fatalf("BuildCanonicalJSON failed to resolve sibling import: %v", err)
	}
	if !strings.Contains(string(jsonBytes), `"name": "answer"`) {
		t.Fatalf("normalized interface does not contain imported module consumer: %s", jsonBytes)
	}
}

func writeCanonicalJSONFixture(t *testing.T, path, source string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("create fixture directory: %v", err)
	}
	if err := os.WriteFile(path, []byte(source), 0o644); err != nil {
		t.Fatalf("write fixture: %v", err)
	}
}

// A flat package needs its manifest to resolve acme/demo/answer to answer.ail.
// A broken manifest must not turn into a misleading missing-source diagnostic.
func TestBuildCanonicalJSON_FlatPackageManifest(t *testing.T) {
	const pkgHeader = "[package]\nname = \"acme/demo\"\nversion = \"0.1.0\"\n"
	for _, tc := range []struct {
		name, manifest, wantErr string
	}{
		{"valid", pkgHeader + "edition = \"1\"\n", ""},
		{"missing edition", pkgHeader, "edition is required"},
		{"malformed TOML", "[package", "failed to parse"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			writeCanonicalJSONFixture(t, filepath.Join(dir, "answer.ail"), "module acme/demo/answer\n\nexport pure func answer() -> int = 42\n")
			writeCanonicalJSONFixture(t, filepath.Join(dir, "ailang.toml"), tc.manifest)
			got, err := BuildCanonicalJSON(context.Background(), dir, "acme/demo/answer")
			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), "ailang.toml") || !strings.Contains(err.Error(), tc.wantErr) || errors.Is(err, os.ErrNotExist) {
					t.Fatalf("want manifest error containing %q, got %v", tc.wantErr, err)
				}
				return
			}
			if err != nil || !strings.Contains(string(got), `"name": "answer"`) {
				t.Fatalf("expected exported answer in flat package interface, got %s, err %v", got, err)
			}
		})
	}
}
