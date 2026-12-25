package main

import (
	"strings"
	"testing"
)

// The one difference listed for every program: only its exact shape is allowed.
func TestAsIfRecorded(t *testing.T) {
	const (
		start = `{"event":"module_start"}`
		fs    = `{"effect":{"args":["f"],"effect_name":"FS","op_name":"readFile"},"event":"effect"}`
	)
	printed := func(s string) string {
		return `{"effect":{"args":["` + s + `"],"effect_name":"IO","op_name":"println"},"event":"effect"}`
	}
	run := func(engine, stderr string, events ...string) Run {
		return Run{Stdout: strings.Join(events, "\n"), Stderr: stderr, Trace: Trace{Events: events, Engine: engine}}
	}
	eval := func(events ...string) Run { return run("evaluator", "Error: x\n", events...) }
	good := eval(start, strayPrefix+"a", fs, strayPrefix+"b")
	for _, tc := range []struct {
		name     string
		eval, vm Run
		want     string
	}{
		{"as listed", good, run("vm", "a\nb\nError: x (in m.f at m.ail:3)\n", start, printed("a"), fs, printed("b")), ""},
		{"a line is missing", good, run("vm", "a\nError: x\n", start, printed("a"), fs), "printed other lines"},
		{"another text", good, run("vm", "a\nc\nError: x\n", start, printed("a"), fs, printed("c")), "printed other lines"},
		{"printed but recorded otherwise", good, run("vm", "a\nb\nError: x\n", start, printed("a"), fs, printed("c")), "recorded other lines"},
		{"printed but not recorded", good, run("vm", "a\nb\nError: x\n", start, printed("a"), fs), "recorded other lines"},
		{"another event is missing", good, run("vm", "a\nb\nError: x\n", start, printed("a"), printed("b")), "not all in the VM's trace"},
		{"another event is added", good, run("vm", "a\nb\nError: x\n", start, printed("a"), fs, fs, printed("b")), "only the VM recorded"},
		{"other error text", good, run("vm", "a\nb\nError: y\n", start, printed("a"), fs, printed("b")), "printed other lines"},
		{"other exit code", good, func() Run {
			r := run("vm", "a\nb\nError: x\n", start, printed("a"), fs, printed("b"))
			r.Exit = 1
			return r
		}(), "exit code"},
	} {
		got := strings.Join(judge(check{}, tc.eval, tc.vm, Exception{}), "\n")
		if tc.want == "" && got != "" || !strings.Contains(got, tc.want) {
			t.Errorf("%s: got %q, want %q", tc.name, got, tc.want)
		}
	}
}

// The shared entry needs a reason, and goes when it no longer applies.
func TestSharedDifferenceIsListed(t *testing.T) {
	listed := map[string]Exception{everyProgram: {Differs: map[string]Difference{preludePrintln: {Why: "#1"}}}}
	seen, unseen := []*program{{file: "p", stray: true}}, []*program{{file: "p"}}
	for _, tc := range []struct {
		name     string
		programs []*program
		known    map[string]Exception
		only     string
		want     int
	}{
		{"listed and seen", seen, listed, "", 0},
		{"not listed", seen, nil, "", 1},
		{"fixed", unseen, listed, "", 1},
		{"not in the part that ran", unseen, listed, "p", 0},
		{"neither", unseen, nil, "", 0},
	} {
		if got := sharedDifference(tc.programs, tc.known, tc.only); got != tc.want {
			t.Errorf("%s: %d failures, want %d", tc.name, got, tc.want)
		}
	}
}
