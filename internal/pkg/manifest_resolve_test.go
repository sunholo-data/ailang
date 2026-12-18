package pkg

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// M-PKG-PARALLEL-AGENTS Sprint 3, M1: declaring checkpoint resolution.

func loadManifestText(t *testing.T, body string) (*PackageManifest, error) {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, ManifestFile), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return LoadManifest(dir)
}

const resolveHeader = "[package]\nname = \"demo/app\"\nversion = \"0.1.0\"\nedition = \"1\"\n"

func TestManifestResolvePerDependency(t *testing.T) {
	m, err := loadManifestText(t, resolveHeader+`[dependencies]
"demo/core" = { path = "../core", resolve = "checkpoint" }
"demo/util" = { path = "../util" }
"demo/live" = { path = "../live", resolve = "live" }
"sunholo/json" = "0.3.1"
`)
	if err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{"demo/core": ResolveCheckpoint, "demo/util": ResolveLive, "demo/live": ResolveLive, "sunholo/json": ResolveLive} {
		if got := m.DependencyResolve(name); got != want {
			t.Errorf("%s: resolve %q, want %q", name, got, want)
		}
	}
}

func TestManifestWorkspaceResolutionDefault(t *testing.T) {
	m, err := loadManifestText(t, resolveHeader+`[workspace-resolution]
default = "checkpoint"
[dependencies]
"demo/core" = { path = "../core" }
"demo/scratch" = { path = "../scratch", resolve = "live" }
"sunholo/json" = "0.3.1"
`)
	if err != nil {
		t.Fatal(err)
	}
	if got := m.DependencyResolve("demo/core"); got != ResolveCheckpoint {
		t.Errorf("workspace default not applied: %q", got)
	}
	if got := m.DependencyResolve("demo/scratch"); got != ResolveLive {
		t.Errorf("per-dependency override lost: %q", got)
	}
	// A registry dependency is immutable already; the workspace default is
	// about path dependencies only.
	if got := m.DependencyResolve("sunholo/json"); got != ResolveLive {
		t.Errorf("registry dependency picked up the workspace default: %q", got)
	}
}

func TestManifestResolveRefusals(t *testing.T) {
	for name, tc := range map[string]struct{ body, want string }{
		"unknown value": {resolveHeader + "[dependencies]\n\"demo/core\" = { path = \"../core\", resolve = \"snapshot\" }\n", `resolve = "snapshot"`},
		"not a string":  {resolveHeader + "[dependencies]\n\"demo/core\" = { path = \"../core\", resolve = true }\n", "resolve must be a string"},
		"registry dep":  {resolveHeader + "[dependencies]\n\"sunholo/json\" = { version = \"0.3.1\", resolve = \"checkpoint\" }\n", "only a path dependency"},
		"git dep":       {resolveHeader + "[dependencies]\n\"sunholo/a\" = { git = \"https://x\", tag = \"v1\", resolve = \"checkpoint\" }\n", "only a path dependency"},
		"bad default":   {resolveHeader + "[workspace-resolution]\ndefault = \"latest\"\n", `[workspace-resolution].default = "latest"`},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := loadManifestText(t, tc.body)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("want error containing %q, got %v", tc.want, err)
			}
		})
	}
}
