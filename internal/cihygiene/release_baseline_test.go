package cihygiene

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

type buildWorkflow struct {
	Jobs map[string]struct {
		Strategy struct {
			Matrix struct {
				Include []map[string]string `yaml:"include"`
			} `yaml:"matrix"`
		} `yaml:"strategy"`
		Steps []struct {
			Name string            `yaml:"name"`
			Uses string            `yaml:"uses"`
			Run  string            `yaml:"run"`
			If   string            `yaml:"if"`
			Env  map[string]string `yaml:"env"`
		} `yaml:"steps"`
	} `yaml:"jobs"`
}

func loadBuildWorkflow(t *testing.T, name string) buildWorkflow {
	t.Helper()
	p := filepath.Join(workflowDir, name)
	b, err := os.ReadFile(p) //nolint:gosec // fixed repo-relative path
	if err != nil {
		t.Fatalf("read %s: %v", p, err)
	}
	var wf buildWorkflow
	if err := yaml.Unmarshal(b, &wf); err != nil {
		t.Fatalf("parse %s: %v", p, err)
	}
	return wf
}

// TestReleaseLinuxAMD64Baseline pins the GitHub #2660 fix
// (M-LINUX-AMD64-RELEASE-BASELINE):
//  1. release.yml build-release sets GOAMD64=v1 on its build step so Go never
//     emits x86-64-v2/v3/v4 instructions.
//  2. The linux/amd64 matrix entry does not float on ubuntu-latest (which can
//     upgrade to an x86-64-v3 userspace) and keeps CGO_ENABLED=1 for SQLite
//     with baseline CGO_CFLAGS (-march=x86-64).
//  3. Pre-upload verification (tools/ci/verify_linux_amd64_baseline.sh) runs
//     before actions/upload-artifact and exists as an executable script.
//  4. build.yml build also pins GOAMD64=v1 on its Build binary step.
func TestReleaseLinuxAMD64Baseline(t *testing.T) {
	rel := loadBuildWorkflow(t, "release.yml")
	job, ok := rel.Jobs["build-release"]
	if !ok {
		t.Fatal("release.yml: job build-release not found")
	}

	var foundLinuxAMD64 bool
	for _, entry := range job.Strategy.Matrix.Include {
		if entry["goos"] == "linux" && entry["goarch"] == "amd64" {
			foundLinuxAMD64 = true
			if entry["os"] == "" || entry["os"] == "ubuntu-latest" {
				t.Errorf("release.yml: linux/amd64 matrix entry must pin a baseline Ubuntu runner (got %q), not floating ubuntu-latest", entry["os"])
			}
			if entry["cgo_enabled"] != "1" {
				t.Errorf("release.yml: linux/amd64 matrix entry must set cgo_enabled: \"1\" to preserve SQLite (got %q)", entry["cgo_enabled"])
			}
			if !strings.Contains(entry["cgo_cflags"], "-march=x86-64") {
				t.Errorf("release.yml: linux/amd64 matrix entry must pin baseline cgo_cflags with -march=x86-64 (got %q)", entry["cgo_cflags"])
			}
		}
	}
	if !foundLinuxAMD64 {
		t.Fatal("release.yml: build-release matrix has no linux/amd64 entry")
	}

	buildIdx, verifyIdx, uploadUnixIdx := -1, -1, -1
	for i, step := range job.Steps {
		if strings.Contains(step.Run, "go build") {
			buildIdx = i
			if got := step.Env["GOAMD64"]; got != "v1" {
				t.Errorf("release.yml: build-release step %q must set env GOAMD64=v1 (got %q)", step.Name, got)
			}
		}
		if strings.Contains(step.Run, "tools/ci/verify_linux_amd64_baseline.sh") {
			verifyIdx = i
		}
		if strings.HasPrefix(step.Uses, "actions/upload-artifact@") && strings.Contains(step.Name, "Unix") {
			uploadUnixIdx = i
		}
	}
	if buildIdx < 0 {
		t.Fatal("release.yml: build-release has no go build step")
	}
	if verifyIdx < 0 {
		t.Fatal("release.yml: build-release does not invoke tools/ci/verify_linux_amd64_baseline.sh")
	}
	if uploadUnixIdx < 0 {
		t.Fatal("release.yml: build-release has no Unix upload-artifact step")
	}
	if verifyIdx >= uploadUnixIdx {
		t.Errorf("release.yml: verify_linux_amd64_baseline.sh (step %d) must run before Unix artifact upload (step %d)", verifyIdx, uploadUnixIdx)
	}

	scriptPath := filepath.Join("..", "..", "tools", "ci", "verify_linux_amd64_baseline.sh")
	info, err := os.Stat(scriptPath)
	if err != nil {
		t.Fatalf("expected %s to exist: %v", scriptPath, err)
	}
	if runtime.GOOS != "windows" && info.Mode()&0o111 == 0 {
		t.Errorf("%s must be executable (mode %o)", scriptPath, info.Mode())
	}

	bld := loadBuildWorkflow(t, "build.yml")
	bjob, ok := bld.Jobs["build"]
	if !ok {
		t.Fatal("build.yml: job build not found")
	}
	var foundBuildStep bool
	for _, step := range bjob.Steps {
		if strings.Contains(step.Run, "go build") {
			foundBuildStep = true
			if got := step.Env["GOAMD64"]; got != "v1" {
				t.Errorf("build.yml: build step %q must set env GOAMD64=v1 (got %q)", step.Name, got)
			}
		}
	}
	if !foundBuildStep {
		t.Fatal("build.yml: build job has no go build step")
	}
}
