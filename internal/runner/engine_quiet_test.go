package runner

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A program whose main cannot run on the VM. Under 1.6.0 every plain
// `ailang run` of one started with a warning its user could do nothing about.
const evalOnlyMain = `module quiet_engine
import std/io (println)
import std/list (takeMap, length)

type Algo = Algo(int)

pure func unwrap(a: Algo) -> int = match a { Algo(n) => n * length(takeMap(1, \x. x, [n])) }

export func main() -> () ! {IO} = println(show(unwrap(Algo(42))))
`

func TestDefaultEngineMovesToTheEvaluatorQuietly(t *testing.T) {
	file := filepath.Join(t.TempDir(), "quiet_engine.ail")
	if err := os.WriteFile(file, []byte(evalOnlyMain), 0o600); err != nil {
		t.Fatal(err)
	}
	const warning = "evaluator-only function(s) reachable from main"
	for _, tc := range []struct {
		name string
		opts Options
		warn bool
	}{
		{"default", Options{Quiet: true}, false},
		{"default, batch", Options{Quiet: true, Batch: true, ProgramArgs: []string{"a", "b"}}, false},
		{"--verbose", Options{}, true},
		{"--bytecode", Options{Quiet: true, BytecodeMode: true}, true},
	} {
		report := filepath.Join(t.TempDir(), "engine")
		t.Setenv("AILANG_ENGINE_REPORT", report)
		tc.opts.Filename, tc.opts.Entry, tc.opts.Caps, tc.opts.ArgsJSON = file, "main", "IO", "null"
		r := runWithDefault(t, true, tc.opts)
		if r.code != 0 || !strings.Contains(r.out, "42\n") {
			t.Errorf("%s: exit %d, output %q, stderr %q", tc.name, r.code, r.out, r.errOut)
		}
		if ran, _ := os.ReadFile(report); string(ran) != EngineEvaluator {
			t.Errorf("%s: ran on %q; the program must need the evaluator", tc.name, ran)
		}
		if got := strings.Contains(r.errOut, warning); got != tc.warn {
			t.Errorf("%s: warned %t, want %t; stderr:\n%s", tc.name, got, tc.warn, r.errOut)
		}
		if !tc.warn && strings.Contains(r.errOut, "evaluator") {
			t.Errorf("%s: stderr mentions the engine:\n%s", tc.name, r.errOut)
		}
	}
}
