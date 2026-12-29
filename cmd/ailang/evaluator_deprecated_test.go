package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/runner"
	"github.com/sunholo-data/ailang/internal/testutil"
)

// --evaluator says on stderr that it is deprecated, once, and changes neither
// the output nor the exit code. The default engine says nothing.
func TestEvaluatorIsDeprecated(t *testing.T) {
	bin := testutil.FindAilangBinary(t)
	file := filepath.Join(t.TempDir(), "hello.ail")
	src := "module hello\n\nimport std/io (println)\n\nfunc two() -> int tests [((), 2)] { 2 }\n\nexport func main() -> () ! {IO} { println(show(two())) }\n"
	if err := os.WriteFile(file, []byte(src), 0o600); err != nil {
		t.Fatal(err)
	}
	run := []string{"run", "--relax-modules", "--caps", "IO", "--entry", "main"}
	for _, c := range []struct {
		name  string
		args  []string
		env   string
		times int
	}{
		{"run", append(run, "--evaluator"), "", 1},
		{"run on the VM", run, "", 0},
		{"run --quiet", append(run, "--quiet", "--evaluator"), "", 0},
		{"run without warnings", append(run, "--evaluator"), "AILANG_QUIET_WARNINGS=1", 0},
		{"test", []string{"test", "--evaluator"}, "", 1},
		{"test on the VM", []string{"test"}, "", 0},
	} {
		t.Run(c.name, func(t *testing.T) {
			cmd := exec.Command(bin, append(append([]string{}, c.args...), file)...)
			var stdout, stderr strings.Builder
			cmd.Stdout, cmd.Stderr, cmd.Env = &stdout, &stderr, append(os.Environ(), c.env)
			if err := cmd.Run(); err != nil {
				t.Fatalf("%v\n%s%s", err, stdout.String(), stderr.String())
			}
			if n := strings.Count(stderr.String(), runner.EvaluatorDeprecated); n != c.times {
				t.Errorf("%d notices, want %d:\n%s", n, c.times, stderr.String())
			}
			if strings.Contains(stdout.String(), "deprecated") {
				t.Errorf("the notice is in the output:\n%s", stdout.String())
			}
			if c.args[0] == "run" && strings.TrimSpace(stdout.String()) != "2" {
				t.Errorf("output %q, want 2", stdout.String())
			}
		})
	}
}
