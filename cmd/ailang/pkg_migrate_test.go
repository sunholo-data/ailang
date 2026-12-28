package main

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/pkg"
)

type migrateRoundTripFunc func(*http.Request) (*http.Response, error)

func (f migrateRoundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func newMigrateTestClient(t *testing.T, idx pkg.RegistryIndex) *pkg.RegistryClient {
	t.Helper()
	body, err := json.Marshal(idx)
	if err != nil {
		t.Fatal(err)
	}
	hc := &http.Client{
		Transport: migrateRoundTripFunc(func(r *http.Request) (*http.Response, error) {
			if r.URL.Path == "/index.json" {
				return &http.Response{
					StatusCode: http.StatusOK,
					Header:     http.Header{"Content-Type": []string{"application/json"}},
					Body:       io.NopCloser(bytes.NewReader(body)),
				}, nil
			}
			return &http.Response{
				StatusCode: http.StatusNotFound,
				Body:       io.NopCloser(strings.NewReader("not found")),
			}, nil
		}),
	}
	return pkg.NewRegistryClientWithHTTP("https://registry.test", hc)
}

func TestRunPkgMigrate_ResolvesMovedToAndLatestFromIndex(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, pkg.ManifestFile), []byte(`[package]
name = "app/consumer"
version = "0.1.0"
edition = "1"

[dependencies]
"sunholo/relativity" = "0.15.0"
`), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "main.ail"), []byte(`module app/main
import pkg/sunholo/relativity/core (gamma)
export pure func run() -> float = gamma(0.5)
`), 0644); err != nil {
		t.Fatal(err)
	}

	client := newMigrateTestClient(t, pkg.RegistryIndex{Packages: []pkg.IndexEntry{
		{Name: "sunholo/relativity", Latest: "0.15.1", Stability: "deprecated", MovedTo: "stapledon/relativity"},
		{Name: "stapledon/relativity", Latest: "0.16.0", Stability: "experimental"},
		{Name: "sunholo/active", Latest: "1.0.0", Stability: "stable"},
	}})

	var buf bytes.Buffer
	err := runPkgMigrate(&buf, []string{"sunholo/relativity", "--dir", dir}, client, func(string) error { return nil })
	if err != nil {
		t.Fatalf("runPkgMigrate: %v", err)
	}
	gotManifest, _ := os.ReadFile(filepath.Join(dir, pkg.ManifestFile))
	if !strings.Contains(string(gotManifest), `"stapledon/relativity" = "0.16.0"`) {
		t.Errorf("manifest did not resolve latest 0.16.0:\n%s", gotManifest)
	}

	// Non-deprecated package without explicit target must fail loudly.
	buf.Reset()
	if err := runPkgMigrate(&buf, []string{"sunholo/active", "--dir", dir}, client, nil); err == nil || !strings.Contains(err.Error(), "no moved_to target") {
		t.Errorf("expected fail-loud error for non-moved package, got %v", err)
	}
}

func TestRunPkgMigrate_ExplicitTargetAndVersionOffline(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, pkg.ManifestFile), []byte(`[package]
name = "app/consumer"
version = "0.1.0"
edition = "1"

[dependencies]
"sunholo/relativity" = "0.15.0"
`), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "main.ail"), []byte(`module app/main
import pkg/sunholo/relativity/core (gamma as g)
import pkg/sunholo/relativity/units as Units
export pure func run() -> float = g(0.5)
`), 0644); err != nil {
		t.Fatal(err)
	}

	var buf bytes.Buffer
	postCalled := false
	err := runPkgMigrate(&buf, []string{
		"sunholo/relativity", "stapledon/relativity",
		"--version", "0.16.0",
		"--dir", dir,
	}, nil, func(gotDir string) error {
		postCalled = true
		if gotDir != dir {
			t.Errorf("postCheck dir = %q, want %q", gotDir, dir)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("runPkgMigrate: %v", err)
	}
	if !postCalled {
		t.Error("expected postCheck (lock + check) to run")
	}
	if !strings.Contains(buf.String(), "Migrated sunholo/relativity → stapledon/relativity") {
		t.Errorf("unexpected output:\n%s", buf.String())
	}

	gotManifest, _ := os.ReadFile(filepath.Join(dir, pkg.ManifestFile))
	if !strings.Contains(string(gotManifest), `"stapledon/relativity" = "0.16.0"`) {
		t.Errorf("manifest not migrated:\n%s", gotManifest)
	}
	gotAIL, _ := os.ReadFile(filepath.Join(dir, "main.ail"))
	if !strings.Contains(string(gotAIL), "import pkg/stapledon/relativity/core (gamma as g)") ||
		!strings.Contains(string(gotAIL), "import pkg/stapledon/relativity/units as Units") {
		t.Errorf("main.ail not migrated:\n%s", gotAIL)
	}
}

func TestRunPkgMigrate_DryRunSkipsWritesAndPostCheck(t *testing.T) {
	dir := t.TempDir()
	orig := `[package]
name = "app/consumer"
version = "0.1.0"
edition = "1"

[dependencies]
"sunholo/relativity" = { path = "../relativity" }
`
	if err := os.WriteFile(filepath.Join(dir, pkg.ManifestFile), []byte(orig), 0644); err != nil {
		t.Fatal(err)
	}

	var buf bytes.Buffer
	postCalled := false
	err := runPkgMigrate(&buf, []string{
		"sunholo/relativity", "stapledon/relativity",
		"--dry-run", "--dir", dir,
	}, nil, func(string) error {
		postCalled = true
		return nil
	})
	if err != nil {
		t.Fatalf("dry run failed: %v", err)
	}
	if postCalled {
		t.Error("postCheck must not run on --dry-run")
	}
	if !strings.Contains(buf.String(), "[dry-run]") || !strings.Contains(buf.String(), "path dependency preserved") {
		t.Errorf("unexpected dry-run output:\n%s", buf.String())
	}
	disk, _ := os.ReadFile(filepath.Join(dir, pkg.ManifestFile))
	if string(disk) != orig {
		t.Error("--dry-run modified ailang.toml")
	}
}

func TestRunPkgMigrate_PostCheckFailureFailsLoudly(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, pkg.ManifestFile), []byte(`[package]
name = "app/consumer"
version = "0.1.0"
edition = "1"

[dependencies]
"sunholo/relativity" = { path = "../relativity" }
`), 0644); err != nil {
		t.Fatal(err)
	}

	var buf bytes.Buffer
	err := runPkgMigrate(&buf, []string{
		"sunholo/relativity", "stapledon/relativity", "--dir", dir,
	}, nil, func(string) error {
		return io.ErrUnexpectedEOF
	})
	if err == nil {
		t.Fatal("expected postCheck error to fail loudly")
	}
}

func TestRunPkgMigrate_Help(t *testing.T) {
	var buf bytes.Buffer
	if err := runPkgMigrate(&buf, []string{"--help"}, nil, nil); err != nil {
		t.Fatalf("--help returned error: %v", err)
	}
	if !strings.Contains(buf.String(), "Usage: ailang pkg migrate") {
		t.Errorf("missing usage text:\n%s", buf.String())
	}
}
