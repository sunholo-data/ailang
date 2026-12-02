package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestInspectAgent_StdoutHasNoWarningOrEscape: `ailang inspect --format=agent`
// and `--json` are machine-read. A stdlib whose VERSION does not match the
// binary produces a non-fatal warning; it must land on stderr, and stdout
// (piped, so not a terminal) must carry neither the warning nor ANSI escapes.
// The stderr assertion is the control: it proves the mismatch really fired.
func TestInspectAgent_StdoutHasNoWarningOrEscape(t *testing.T) {
	bin := buildAilang(t)

	// A stdlib copy whose VERSION cannot match any binary.
	stdDir := filepath.Join(t.TempDir(), "std")
	if err := os.CopyFS(stdDir, os.DirFS(filepath.Join("..", "..", "std"))); err != nil {
		t.Fatalf("copy std: %v", err)
	}
	if err := os.WriteFile(filepath.Join(stdDir, "VERSION"), []byte("v0.0.0-mismatch-test\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	src := filepath.Join(t.TempDir(), "sample.ail")
	if err := os.WriteFile(src, []byte("module sample\n\nimport std/io (println)\n\nexport func main() -> () ! {IO} { println(\"x\") }\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	var env []string
	for _, kv := range os.Environ() {
		if strings.HasPrefix(kv, "AILANG_NO_VERSION_WARNINGS=") || strings.HasPrefix(kv, "AILANG_QUIET_WARNINGS=") ||
			strings.HasPrefix(kv, "AILANG_STDLIB_PATH=") || strings.HasPrefix(kv, "NO_COLOR=") {
			continue
		}
		env = append(env, kv)
	}
	env = append(env, "AILANG_STDLIB_PATH="+stdDir)

	for _, args := range [][]string{
		{"inspect", "--format=agent", "--relax-modules", src},
		{"inspect", "--json", "--relax-modules", src},
	} {
		var stdout, stderr bytes.Buffer
		cmd := exec.Command(bin, args...)
		cmd.Env = env
		cmd.Stdout = &stdout
		cmd.Stderr = &stderr
		if err := cmd.Run(); err != nil {
			t.Fatalf("%v: %v\nstderr: %s", args, err, stderr.String())
		}
		if strings.Contains(stdout.String(), "Warning:") || strings.Contains(stdout.String(), "version mismatch") {
			t.Errorf("%v: warning leaked to stdout:\n%s", args, stdout.String())
		}
		if !strings.Contains(stderr.String(), "stdlib version mismatch") {
			t.Errorf("%v: control failed — no mismatch warning on stderr: %q", args, stderr.String())
		}
		if strings.Contains(stdout.String(), "\x1b[") {
			t.Errorf("%v: ANSI escape on piped stdout: %q", args, stdout.String())
		}
		if !strings.Contains(stdout.String(), "main") {
			t.Errorf("%v: stdout lacks the summary: %q", args, stdout.String())
		}
	}
}
