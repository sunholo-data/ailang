//go:build !windows

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRunProcessAllowEnv(t *testing.T) {
	bin := buildAilang(t)
	t.Setenv("CHILD_KEEP", "visible")
	t.Setenv("CHILD_DROP", "hidden")
	file := filepath.Join(t.TempDir(), "childenv.ail")
	if err := os.WriteFile(file, []byte(`module childenv
import std/io (println)
import std/stream (SourceText, ProcessExited, asyncExecProcessLines, selectEvents)
export func main() -> () ! {IO, Process, Stream} {
  let child = asyncExecProcessLines("sh", ["-c", "echo x$CHILD_KEEP/$CHILD_DROP"], "child", 1);
  selectEvents([child], \ev. match ev {
    SourceText(_, line) => { println(line); true },
    ProcessExited(_, _) => false,
    _ => true
  })
}
`), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ flag, want string }{
		{"", "xvisible/hidden"},
		{"--process-allow-env=CHILD_KEEP", "xvisible/"},
		{"--process-allow-env=", "x/"},
		{"--process-allow-env=CHILD_MISSING", "x/"},
	} {
		args := []string{"run", "--caps", "IO,Process,Stream", "--process-allowlist", "sh"}
		if tc.flag != "" {
			args = append(args, tc.flag)
		}
		out, stderr, code := runAilangBin(t, bin, append(args, file)...)
		if code != 0 || strings.TrimSpace(out) != tc.want {
			t.Errorf("%q: want %q, got %q (exit %d): %.300s", tc.flag, tc.want, out, code, stderr)
		}
	}

	_, stderr, code := runAilangBin(t, bin, "run", "--process-allow-env=CHILD_KEEP,", file)
	if code != 2 || !strings.Contains(stderr, "expected comma-separated variable names") {
		t.Errorf("malformed list: exit %d: %.300s", code, stderr)
	}
}
