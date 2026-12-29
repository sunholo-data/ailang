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

type migrateTestTransport func(*http.Request) (*http.Response, error)

func (f migrateTestTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func newMockRegistryClient(index pkg.RegistryIndex) *pkg.RegistryClient {
	body, _ := json.Marshal(index)
	return pkg.NewRegistryClientWithHTTPClient("https://registry.test", &http.Client{
		Transport: migrateTestTransport(func(r *http.Request) (*http.Response, error) {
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
	})
}

func TestPkgSearch_HidesDeprecatedByDefaultAndShowsWithFlag(t *testing.T) {
	index := pkg.RegistryIndex{
		Schema: "ailang.registry/v1",
		Packages: []pkg.IndexEntry{
			{Name: "sunholo/relativity", Latest: "0.15.1", Stability: "deprecated", MovedTo: "stapledon/relativity", AISummary: "Old relativity"},
			{Name: "stapledon/relativity", Latest: "0.16.0", Stability: "stable", AISummary: "New relativity"},
		},
	}
	client := newMockRegistryClient(index)

	var defaultOut bytes.Buffer
	if err := runPkgSearch(&defaultOut, client, []string{"relativity"}); err != nil {
		t.Fatalf("runPkgSearch default: %v", err)
	}
	if strings.Contains(defaultOut.String(), "sunholo/relativity") {
		t.Errorf("default search must hide deprecated package:\n%s", defaultOut.String())
	}
	if !strings.Contains(defaultOut.String(), "stapledon/relativity") {
		t.Errorf("default search missing active package:\n%s", defaultOut.String())
	}

	var allOut bytes.Buffer
	if err := runPkgSearch(&allOut, client, []string{"--include-deprecated", "relativity"}); err != nil {
		t.Fatalf("runPkgSearch --include-deprecated: %v", err)
	}
	if !strings.Contains(allOut.String(), "sunholo/relativity") || !strings.Contains(allOut.String(), "[deprecated → stapledon/relativity]") {
		t.Errorf("--include-deprecated missing deprecated tag:\n%s", allOut.String())
	}
}

func TestRenderPkgInfo_ShowsDeprecationBanner(t *testing.T) {
	payload := `{
		"index": {
			"name": "sunholo/relativity",
			"latest": "0.15.1",
			"versions": ["0.15.1"],
			"ai_summary": "Relativity math",
			"stability": "deprecated",
			"moved_to": "stapledon/relativity",
			"deprecation_note": "Moved to the stapledon/ namespace.",
			"exports": ["relativity/core"]
		},
		"versions": [],
		"dependents": []
	}`

	var out bytes.Buffer
	if err := renderPkgInfo(&out, []byte(payload)); err != nil {
		t.Fatalf("renderPkgInfo: %v", err)
	}
	s := out.String()
	for _, want := range []string{
		"DEPRECATED",
		"stapledon/relativity",
		"Moved to the stapledon/ namespace.",
		"ailang pkg migrate sunholo/relativity stapledon/relativity",
	} {
		if !strings.Contains(s, want) {
			t.Errorf("pkg info output missing %q:\n%s", want, s)
		}
	}
}

func TestRunPkgMigrate_AutoResolvesMovedToAndDryRun(t *testing.T) {
	client := newMockRegistryClient(pkg.RegistryIndex{
		Schema: "ailang.registry/v1",
		Packages: []pkg.IndexEntry{
			{Name: "sunholo/relativity", Latest: "0.15.1", Stability: "deprecated", MovedTo: "stapledon/relativity"},
			{Name: "stapledon/relativity", Latest: "0.16.2", Stability: "stable"},
			{Name: "sunholo/auth", Latest: "0.2.0", Stability: "stable"},
		},
	})

	dir := t.TempDir()
	origToml := `[package]
name = "acme/app"
version = "0.1.0"
edition = "1"

[dependencies]
"sunholo/relativity" = "0.15.0"
`
	origAil := `module acme/app/main
import pkg/sunholo/relativity/core (gamma)
export pure func run(v: float) -> float = gamma(v)
`
	if err := os.WriteFile(filepath.Join(dir, pkg.ManifestFile), []byte(origToml), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "main.ail"), []byte(origAil), 0644); err != nil {
		t.Fatal(err)
	}

	// Failing control: omitting <new> for a non-deprecated package fails loudly.
	var errOut bytes.Buffer
	if err := runPkgMigrate(&errOut, dir, client, []string{"--no-lock", "sunholo/auth"}); err == nil {
		t.Fatal("expected error when omitting target for non-deprecated package")
	}

	// Auto-resolve moved_to + latest version with --no-lock.
	var out bytes.Buffer
	if err := runPkgMigrate(&out, dir, client, []string{"--no-lock", "sunholo/relativity"}); err != nil {
		t.Fatalf("runPkgMigrate: %v\noutput:\n%s", err, out.String())
	}

	gotToml, _ := os.ReadFile(filepath.Join(dir, pkg.ManifestFile))
	if !strings.Contains(string(gotToml), `"stapledon/relativity" = "0.16.2"`) {
		t.Errorf("expected resolved latest version 0.16.2 in ailang.toml:\n%s", string(gotToml))
	}
	gotAil, _ := os.ReadFile(filepath.Join(dir, "main.ail"))
	if !strings.Contains(string(gotAil), "import pkg/stapledon/relativity/core (gamma)") {
		t.Errorf("expected rewritten import in main.ail:\n%s", string(gotAil))
	}
}

func TestRunPkgMigrate_EndToEndLockAndCheck(t *testing.T) {
	root := t.TempDir()

	// Target package already lives at ../mathlib under the new namespace.
	depDir := filepath.Join(root, "mathlib")
	if err := os.MkdirAll(depDir, 0755); err != nil {
		t.Fatal(err)
	}
	depToml := `[package]
name = "stapledon/mathlib"
version = "0.2.0"
edition = "1"

[exports]
modules = ["stapledon/mathlib/core"]
`
	depAil := `module stapledon/mathlib/core

export pure func twice(n: int) -> int = n + n
`
	if err := os.WriteFile(filepath.Join(depDir, pkg.ManifestFile), []byte(depToml), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(depDir, "core.ail"), []byte(depAil), 0644); err != nil {
		t.Fatal(err)
	}

	// Consumer package still references the old namespace sunholo/mathlib.
	appDir := filepath.Join(root, "app")
	if err := os.MkdirAll(appDir, 0755); err != nil {
		t.Fatal(err)
	}
	appToml := `[package]
name = "acme/app"
version = "0.1.0"
edition = "1"

[exports]
modules = ["acme/app/main"]

[dependencies]
"sunholo/mathlib" = { path = "../mathlib" }
`
	appAil := `module acme/app/main

import pkg/sunholo/mathlib/core (twice)
import pkg/sunholo/mathlib/core as M

export pure func quad(n: int) -> int = M.twice(twice(n))
`
	if err := os.WriteFile(filepath.Join(appDir, pkg.ManifestFile), []byte(appToml), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(appDir, "main.ail"), []byte(appAil), 0644); err != nil {
		t.Fatal(err)
	}

	var out bytes.Buffer
	if err := runPkgMigrate(&out, appDir, nil, []string{"sunholo/mathlib", "stapledon/mathlib"}); err != nil {
		t.Fatalf("end-to-end runPkgMigrate failed: %v\noutput:\n%s", err, out.String())
	}
	s := out.String()
	if !strings.Contains(s, "local path dependency preserved") {
		t.Errorf("expected path reminder in output:\n%s", s)
	}
	if !strings.Contains(s, "regenerated ailang.lock") {
		t.Errorf("expected lock regeneration in output:\n%s", s)
	}
	if !strings.Contains(s, "package check passed") {
		t.Errorf("expected package check pass in output:\n%s", s)
	}
	if _, err := os.Stat(filepath.Join(appDir, pkg.LockFileName)); err != nil {
		t.Errorf("expected ailang.lock to be written: %v", err)
	}
}
