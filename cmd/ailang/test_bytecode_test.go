package main

// The engine flags of `ailang test` (#1487), end to end: the JSON report on stdout
// is the same on both engines, and stderr names the engine when asked to.

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestTestCommandEngineFlags(t *testing.T) {
	bin := buildAilang(t)
	dir := t.TempDir()
	file := filepath.Join(dir, "engine_test.ail")
	src := `module engine_test

pure func sq(x: float) -> float = x * x

test "passes" { sq(3.0) == 9.0 }

test "fails" { sq(2.0) == 5.0 }

test "non-bool body" { sq(1.0) }

test "runtime error" { 1 / 0 == 0 }
`
	if err := os.WriteFile(file, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}

	// Durations differ run to run; everything else must match.
	report := func(stdout string) map[string]any {
		t.Helper()
		var m map[string]any
		if err := json.Unmarshal([]byte(stdout), &m); err != nil {
			t.Fatalf("decode JSON report: %v\n%s", err, stdout)
		}
		delete(m, "total_duration")
		delete(m, "total_duration_ms")
		if tests, ok := m["tests"].([]any); ok {
			for _, tc := range tests {
				if tm, ok := tc.(map[string]any); ok {
					delete(tm, "duration")
					delete(tm, "duration_ms")
				}
			}
		}
		return m
	}

	evOut, evErr, evExit := runAilangBin(t, bin, "test", "--evaluator", "--json", "--no-color", file)
	if evExit == 0 || strings.Contains(evErr, "bytecode:") {
		t.Fatalf("--evaluator: exit %d, want non-zero and no engine line:\n%s", evExit, evErr)
	}
	for _, tc := range []struct{ flag, summary string }{
		{"--no-color", ""}, // the default engine is not worth a line
		{"--bytecode", "bytecode: 4 ran on the VM, 0 on the evaluator"},
		{"--strict-bytecode", "bytecode: 4 ran on the VM, 0 on the evaluator"},
	} {
		// Flags after the path, as parseTestArgs allows.
		out, errOut, exit := runAilangBin(t, bin, "test", "--json", file, tc.flag)
		if exit != evExit {
			t.Errorf("%s: exit %d, want %d", tc.flag, exit, evExit)
		}
		if got, want := report(out), report(evOut); !reflect.DeepEqual(got, want) {
			t.Errorf("%s: the report differs\nvm:        %v\nevaluator: %v", tc.flag, got, want)
		}
		if tc.summary == "" && strings.Contains(errOut, "bytecode:") || !strings.Contains(errOut, tc.summary) {
			t.Errorf("%s: stderr %q, want %q", tc.flag, errOut, tc.summary)
		}
	}

	if _, errOut, exit := runAilangBin(t, bin, "test", "--evaluator", "--strict-bytecode", file); exit != 2 ||
		!strings.Contains(errOut, "--evaluator cannot be combined") {
		t.Errorf("both engines: exit %d, %q", exit, errOut)
	}
}
