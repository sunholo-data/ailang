package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/pkg/feedbackhook"
)

func writeStub(t *testing.T, path, body string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(body), 0o755); err != nil {
		t.Fatalf("write stub %s: %v", path, err)
	}
}

func TestLangDelegate_FindLangBinary(t *testing.T) {
	t.Run("prefers sibling over PATH", func(t *testing.T) {
		dir := t.TempDir()
		pathDir := t.TempDir()
		selfPath := filepath.Join(dir, "ailang-ops")
		siblingLang := filepath.Join(dir, langBinaryName())
		pathLang := filepath.Join(pathDir, langBinaryName())

		writeStub(t, selfPath, "#!/bin/sh\nexit 0\n")
		writeStub(t, siblingLang, "#!/bin/sh\nexit 0\n")
		writeStub(t, pathLang, "#!/bin/sh\nexit 0\n")
		t.Setenv("PATH", pathDir)

		got, ok := findLangBinary(selfPath)
		if !ok || got != siblingLang {
			t.Fatalf("findLangBinary = (%q, %v), want (%q, true)", got, ok, siblingLang)
		}
	})

	t.Run("rejects symlink loop back to self", func(t *testing.T) {
		if runtime.GOOS == "windows" {
			t.Skip("symlinks require elevated privileges on Windows")
		}
		dir := t.TempDir()
		selfPath := filepath.Join(dir, "ailang-ops")
		loopLang := filepath.Join(dir, langBinaryName())

		writeStub(t, selfPath, "#!/bin/sh\nexit 0\n")
		if err := os.Symlink(selfPath, loopLang); err != nil {
			t.Fatalf("symlink: %v", err)
		}
		t.Setenv("PATH", dir)

		if got, ok := findLangBinary(selfPath); ok {
			t.Fatalf("expected symlink loop to be rejected, got (%q, true)", got)
		}
	})
}

func TestLangDelegate_EndToEndAndLoopGuard(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX shell stub used for end-to-end exec delegation")
	}

	binDir := t.TempDir()
	opsBin := filepath.Join(binDir, "ailang-ops")
	buildCmd := exec.Command("go", "build", "-o", opsBin, ".")
	if out, err := buildCmd.CombinedOutput(); err != nil {
		t.Fatalf("go build ./cmd/ailang-ops: %v\n%s", err, out)
	}

	// 1. Absent companion ailang -> exit 2 naming ailang.
	absentCmd := exec.Command(opsBin, "check", "foo.ail")
	absentCmd.Env = []string{"PATH=" + t.TempDir()}
	absentOut, absentErr := absentCmd.CombinedOutput()
	exitErr, ok := absentErr.(*exec.ExitError)
	if !ok || exitErr.ExitCode() != 2 {
		t.Fatalf("absent ailang: exit = %v, want 2; out=%q", absentErr, absentOut)
	}
	if !strings.Contains(string(absentOut), "ailang") {
		t.Fatalf("absent ailang message should name ailang, got %q", absentOut)
	}

	// 2. Place stub ailang beside ailang-ops.
	langStub := filepath.Join(binDir, "ailang")
	writeStub(t, langStub, `#!/bin/sh
if [ "$1" = "--version" ]; then
  echo "AILANG v9.9.9-lang-stub"
  exit 0
fi
if [ "$1" = "check" ] && [ "$2" = "fail17" ]; then
  echo "err-from-lang" >&2
  exit 17
fi
echo "LANG_DELEGATED:$*:FROM=${AILANG_DELEGATED_FROM}"
`)

	// 3. Ping-pong loop guard: AILANG_DELEGATED_FROM already set -> exit 2 immediately.
	loopCmd := exec.Command(opsBin, "check", "foo.ail")
	loopCmd.Env = []string{"PATH=" + t.TempDir(), "AILANG_DELEGATED_FROM=ailang"}
	loopOut, loopErr := loopCmd.CombinedOutput()
	loopExit, ok := loopErr.(*exec.ExitError)
	if !ok || loopExit.ExitCode() != 2 {
		t.Fatalf("loop guard: exit = %v, want 2; out=%q", loopErr, loopOut)
	}
	if !strings.Contains(string(loopOut), "AILANG_DELEGATED_FROM") {
		t.Fatalf("loop guard message should name AILANG_DELEGATED_FROM, got %q", loopOut)
	}

	// 4. Happy-path delegation sets AILANG_DELEGATED_FROM=ailang-ops and forwards exit code.
	for _, tc := range []struct {
		name     string
		args     []string
		wantOut  string
		wantCode int
	}{
		{"language command", []string{"check", "hello.ail"}, "LANG_DELEGATED:check hello.ail:FROM=ailang-ops", 0},
		{"help language command", []string{"help", "check"}, "LANG_DELEGATED:help check:FROM=ailang-ops", 0},
		{"exit code forwarding", []string{"check", "fail17"}, "err-from-lang", 17},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cmd := exec.Command(opsBin, tc.args...)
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
				t.Fatalf("exit code = %d, want %d; out=%q", gotCode, tc.wantCode, out)
			}
			if !strings.Contains(string(out), tc.wantOut) {
				t.Fatalf("output %q does not contain %q", string(out), tc.wantOut)
			}
		})
	}

	t.Run("version reports sibling ailang", func(t *testing.T) {
		cmd := exec.Command(opsBin, "version")
		cmd.Env = []string{"PATH=" + t.TempDir()}
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("ailang-ops version failed: %v\n%s", err, out)
		}
		if !strings.Contains(string(out), "Lang:   v9.9.9-lang-stub") {
			t.Fatalf("expected Lang version line in output, got:\n%s", out)
		}
	})
}

func TestRunAsName_ClearsDelegatedFrom(t *testing.T) {
	t.Setenv("AILANG_DELEGATED_FROM", "ailang")
	var seen string
	err := runAsName("coordinator", func([]string) error {
		seen = os.Getenv("AILANG_DELEGATED_FROM")
		return nil
	}, []string{"status"})
	if err != nil {
		t.Fatalf("runAsName: %v", err)
	}
	if seen != "" {
		t.Fatalf("AILANG_DELEGATED_FROM leaked into matched ops command: got %q, want empty", seen)
	}
}

func TestOpsRegistry_HostedServeAPIAndFeedbackHook(t *testing.T) {
	initOpsRegistry()
	if _, ok := opsByName["serve-api"]; !ok {
		t.Fatalf("expected serve-api to be registered in ailang-ops for hosted MCP submit_feedback (D6)")
	}
	if feedbackhook.Current() == nil {
		t.Fatalf("expected pkg/feedbackhook handler to be registered by initOpsRegistry")
	}
}
