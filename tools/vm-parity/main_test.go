package main

import (
	"strings"
	"testing"
)

const ranOnVM = "→ Type checking...\n✓ Running p.ail\n✓ Running p.ail via bytecode VM\n"

// TST-VMDEF-01: what counts as a difference. The VM may only add a position to
// the end of an error line.
func TestDifferences(t *testing.T) {
	base := Run{Exit: 1, Stdout: "a\nb\n", Stderr: "Error: execution failed: index 5 out of bounds\n"}
	with := func(change func(*Run)) Run { r := base; change(&r); return r }
	for _, tc := range []struct {
		name string
		vm   Run
		want string
	}{
		{"same", base, ""},
		{"status lines", with(func(r *Run) { r.Stderr = ranOnVM + r.Stderr }), ""},
		{"position added", with(func(r *Run) {
			r.Stderr = "Error: execution failed: index 5 out of bounds (in m.f at m.ail:3)\n"
		}), ""},
		{"exit code", with(func(r *Run) { r.Exit = 2 }), "exit code"},
		{"output", with(func(r *Run) { r.Stdout = "a\nc\n" }), "output differs at line 2"},
		{"missing last newline", with(func(r *Run) { r.Stdout = "a\nb" }), "output differs"},
		{"other wording", with(func(r *Run) { r.Stderr = "Error: execution failed: vm: index 5 out of bounds\n" }), "error text"},
		{"text added that is not a position", with(func(r *Run) {
			r.Stderr = "Error: execution failed: index 5 out of bounds (op ADD)\n"
		}), "error text"},
		{"error text missing", with(func(r *Run) { r.Stderr = "" }), "error text"},
		{"extra line", with(func(r *Run) { r.Stderr += "panic: x\n" }), "error text"},
		{"timeout", with(func(r *Run) { r.TimedOut = true }), "timed out"},
	} {
		got := strings.Join(differences(base, tc.vm), "\n")
		if tc.want == "" && got != "" || !strings.Contains(got, tc.want) {
			t.Errorf("%s: got %q, want %q", tc.name, got, tc.want)
		}
	}
}

// TST-VMDEF-06: a program or one function leaving the VM is seen and named.
func TestObserveAndDepartures(t *testing.T) {
	const warning = "⚠ bytecode: 2 evaluator-only function(s) reachable from main run on the evaluator via the bridge (--strict-bytecode rejects them as BC001):\n"
	helper := ranOnVM + warning + "    std/tar.extract at <embedded>/std/tar.ail:20: compiler: not yet wired\n    m.big at m.ail:9: too many registers\n"
	for _, tc := range []struct {
		name, stderr string
		allowed      Exception
		want         []string
	}{
		{"wholly on the VM", ranOnVM, Exception{}, nil},
		{"two functions moved", helper, Exception{}, []string{"m.big ran on the evaluator: too many", "std/tar.extract ran on the evaluator"}},
		{"one is listed", helper, Exception{Crosses: map[string]string{"std/tar.extract": "compiler: not yet wired"}}, []string{"m.big"}},
		{"the entry moved", ranOnVM + warning + "    m.main at m.ail:2: too many registers\n", Exception{}, []string{"the whole program ran on the evaluator: too many"}},
		{"the program moved", "⚠ bytecode path unavailable (m.f at m.ail:7 is odd); falling back to evaluator\n", Exception{}, []string{"the whole program ran on the evaluator: m.f at m.ail is odd"}},
		{"it never started", "Error: type error at m.ail:3:4\n", Exception{}, []string{"refused it before it started: Error: type error at m.ail"}},
		{"nothing says which engine ran", "✓ Running p.ail\n", Exception{}, []string{"never started"}},
		{"the exception is stale", ranOnVM, Exception{Evaluator: "x"}, []string{"no longer true"}},
		{"the cause changed", helper, Exception{Crosses: map[string]string{"std/tar.extract": "y", "m.big": "too many registers"}}, []string{"changed"}},
	} {
		got := departures(tc.allowed, observe(tc.stderr, "main"))
		if len(got) != len(tc.want) {
			t.Errorf("%s: got %q, want %q", tc.name, got, tc.want)
			continue
		}
		for i := range got {
			if !strings.Contains(got[i], tc.want[i]) {
				t.Errorf("%s: got %q, want %q", tc.name, got[i], tc.want[i])
			}
		}
	}
}

func TestNoNetworkAndNoKeys(t *testing.T) {
	for _, c := range []string{"Net", "Stream"} {
		if strings.Contains(","+grantedCaps+",", ","+c+",") {
			t.Errorf("the gate grants %s", c)
		}
	}
	got := withoutCredentials([]string{"PATH=/bin", "SOME_API_KEY=x", "GITHUB_TOKEN=y",
		"AILANG_STORAGE_MESSAGING=gcp", "AILANG_MESSAGES_PROJECT=p", "AILANG_TRACE_VALUES=off", "OTEL_EXPORTER_OTLP_ENDPOINT=z"})
	if len(got) != 1 || got[0] != "PATH=/bin" {
		t.Errorf("environment passed on: %q", got)
	}
}
