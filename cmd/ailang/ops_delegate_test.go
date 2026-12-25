package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func writeExecutableStub(t *testing.T, path, body string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(body), 0o755); err != nil {
		t.Fatalf("write stub %s: %v", path, err)
	}
}

func TestOpsDelegate_FindOpsBinary(t *testing.T) {
	t.Run("prefers sibling over PATH", func(t *testing.T) {
		dir := t.TempDir()
		pathDir := t.TempDir()

		selfPath := filepath.Join(dir, "ailang")
		siblingOps := filepath.Join(dir, opsBinaryName())
		pathOps := filepath.Join(pathDir, opsBinaryName())

		writeExecutableStub(t, selfPath, "#!/bin/sh\nexit 0\n")
		writeExecutableStub(t, siblingOps, "#!/bin/sh\nexit 0\n")
		writeExecutableStub(t, pathOps, "#!/bin/sh\nexit 0\n")
		t.Setenv("PATH", pathDir)

		got, ok := findOpsBinary(selfPath)
		if !ok || got != siblingOps {
			t.Fatalf("findOpsBinary = (%q, %v), want (%q, true)", got, ok, siblingOps)
		}
	})

	t.Run("falls back to PATH when no sibling", func(t *testing.T) {
		dir := t.TempDir()
		pathDir := t.TempDir()

		selfPath := filepath.Join(dir, "ailang")
		pathOps := filepath.Join(pathDir, opsBinaryName())

		writeExecutableStub(t, selfPath, "#!/bin/sh\nexit 0\n")
		writeExecutableStub(t, pathOps, "#!/bin/sh\nexit 0\n")
		t.Setenv("PATH", pathDir)

		got, ok := findOpsBinary(selfPath)
		if !ok || got != pathOps {
			t.Fatalf("findOpsBinary = (%q, %v), want (%q, true)", got, ok, pathOps)
		}
	})

	t.Run("rejects symlink loop back to self", func(t *testing.T) {
		if runtime.GOOS == "windows" {
			t.Skip("symlinks require elevated privileges on Windows")
		}
		dir := t.TempDir()
		selfPath := filepath.Join(dir, "ailang")
		loopOps := filepath.Join(dir, opsBinaryName())

		writeExecutableStub(t, selfPath, "#!/bin/sh\nexit 0\n")
		if err := os.Symlink(selfPath, loopOps); err != nil {
			t.Fatalf("symlink: %v", err)
		}
		t.Setenv("PATH", dir)

		if got, ok := findOpsBinary(selfPath); ok {
			t.Fatalf("expected symlink loop to be rejected, got (%q, true)", got)
		}
	})

	t.Run("returns false when absent everywhere", func(t *testing.T) {
		dir := t.TempDir()
		selfPath := filepath.Join(dir, "ailang")
		writeExecutableStub(t, selfPath, "#!/bin/sh\nexit 0\n")
		t.Setenv("PATH", t.TempDir())

		if got, ok := findOpsBinary(selfPath); ok {
			t.Fatalf("expected absent, got (%q, true)", got)
		}
	})
}

func TestOpsDelegate_EndToEnd(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX shell stub used for end-to-end exec delegation")
	}

	binDir := t.TempDir()
	langBin := filepath.Join(binDir, "ailang")
	buildCmd := exec.Command("go", "build", "-tags", "ailang_lang", "-o", langBin, ".")
	if out, err := buildCmd.CombinedOutput(); err != nil {
		t.Fatalf("go build -tags ailang_lang: %v\n%s", err, out)
	}

	// 1. Absent ailang-ops -> exit 2 naming ailang-ops.
	absentCmd := exec.Command(langBin, "coordinator", "status")
	absentCmd.Env = []string{"PATH=" + t.TempDir()}
	absentOut, absentErr := absentCmd.CombinedOutput()
	if absentErr == nil {
		t.Fatalf("expected exit 2 when ailang-ops absent, got exit 0; output=%q", absentOut)
	}
	exitErr, ok := absentErr.(*exec.ExitError)
	if !ok || exitErr.ExitCode() != 2 {
		t.Fatalf("expected exit code 2, got %v; output=%q", absentErr, absentOut)
	}
	if !strings.Contains(string(absentOut), "ailang-ops") {
		t.Fatalf("expected message naming ailang-ops, got %q", absentOut)
	}

	// 1b. Core confinement commands (`policy-tool`, `policy-check`) live in
	//     core ailang and must succeed under a scrubbed PATH with no ailang-ops
	//     installed (#2990).
	for _, coreCmd := range []string{"policy-tool", "policy-check"} {
		t.Run("core "+coreCmd+" without ailang-ops", func(t *testing.T) {
			cmd := exec.Command(langBin, coreCmd, "--help")
			cmd.Env = []string{"PATH=" + t.TempDir()}
			out, err := cmd.CombinedOutput()
			if err != nil {
				t.Fatalf("ailang %s --help failed without ailang-ops: %v\n%s", coreCmd, err, out)
			}
			if strings.Contains(string(out), "requires ailang-ops") {
				t.Fatalf("ailang %s --help unexpectedly requested ailang-ops:\n%s", coreCmd, out)
			}
		})
	}

	// 2. Ping-pong loop guard: AILANG_DELEGATED_FROM already set -> exit 2 immediately.
	loopCmd := exec.Command(langBin, "messages", "list")
	loopCmd.Env = []string{"PATH=" + t.TempDir(), "AILANG_DELEGATED_FROM=ailang-ops"}
	loopOut, loopErr := loopCmd.CombinedOutput()
	loopExit, ok := loopErr.(*exec.ExitError)
	if !ok || loopExit.ExitCode() != 2 {
		t.Fatalf("expected exit code 2 on delegation loop, got %v; output=%q", loopErr, loopOut)
	}
	if !strings.Contains(string(loopOut), "AILANG_DELEGATED_FROM") {
		t.Fatalf("expected message naming AILANG_DELEGATED_FROM, got %q", loopOut)
	}

	// 3. Place stub ailang-ops beside ailang and verify delegation for
	//    top-level, grouped (`ops`, `dev`), `help`, exit-code forwarding,
	//    and `ailang version`.
	opsStub := filepath.Join(binDir, "ailang-ops")
	writeExecutableStub(t, opsStub, `#!/bin/sh
if [ "$1" = "--version" ]; then
  echo "AILANG v9.9.9-ops-stub"
  exit 0
fi
if [ "$1" = "messages" ] && [ "$2" = "fail42" ]; then
  echo "err-from-ops" >&2
  exit 42
fi
echo "OPS_DELEGATED:$*"
`)

	for _, tc := range []struct {
		name     string
		args     []string
		wantOut  string
		wantCode int
	}{
		{"top-level ops", []string{"messages", "list", "--unread"}, "OPS_DELEGATED:messages list --unread", 0},
		{"eval command", []string{"eval", "suite", "--dry-run"}, "OPS_DELEGATED:eval suite --dry-run", 0},
		{"ops group route", []string{"ops", "messages", "list"}, "OPS_DELEGATED:ops messages list", 0},
		{"dev group route", []string{"dev", "design-review", "--help"}, "OPS_DELEGATED:dev design-review --help", 0},
		{"help route", []string{"help", "messages"}, "OPS_DELEGATED:help messages", 0},
		{"exit code forwarding", []string{"messages", "fail42"}, "err-from-ops", 42},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cmd := exec.Command(langBin, tc.args...)
			cmd.Env = []string{"PATH=" + t.TempDir()}
			out, err := cmd.CombinedOutput()
			gotCode := 0
			if err != nil {
				if ee, ok := err.(*exec.ExitError); ok {
					gotCode = ee.ExitCode()
				} else {
					t.Fatalf("exec failed: %v", err)
				}
			}
			if gotCode != tc.wantCode {
				t.Fatalf("exit code = %d, want %d; output=%q", gotCode, tc.wantCode, out)
			}
			if !strings.Contains(string(out), tc.wantOut) {
				t.Fatalf("output %q does not contain %q", string(out), tc.wantOut)
			}
		})
	}

	t.Run("version reports sibling ailang-ops", func(t *testing.T) {
		cmd := exec.Command(langBin, "version")
		cmd.Env = []string{"PATH=" + t.TempDir()}
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("ailang version failed: %v\n%s", err, out)
		}
		if !strings.Contains(string(out), "Ops:    v9.9.9-ops-stub") {
			t.Fatalf("expected Ops version line in output, got:\n%s", out)
		}
	})
}
