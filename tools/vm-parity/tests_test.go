package main

import (
	"strings"
	"testing"
)

// TST-ONEENG-06: what counts as a difference between two reports.
func TestReportsUnlike(t *testing.T) {
	report := func(exit int, json string) testReport { return readReport("--x", exit, []byte(json), "stderr text") }
	const base = `{"success": false, "total_duration": "1ms", "tests": [{"name": "a", "error": "e", "duration_ms": 3}], "properties": [{"name": "p", "seed": 7}]}`
	for _, tc := range []struct {
		name string
		vm   testReport
		want string
	}{
		{"same", report(1, base), ""},
		{"other times", report(1, strings.NewReplacer("1ms", "9ms", ": 3", ": 4").Replace(base)), ""},
		{"exit code", report(0, base), "exit code"},
		{"error text", report(1, strings.Replace(base, `"e"`, `"f"`, 1)), `"error":"f"`},
		{"seed", report(1, strings.Replace(base, "7", "8", 1)), `"seed":8`},
		{"missing test", report(1, `{"success": false, "tests": [], "properties": []}`), "tests: evaluator has 1, VM 0"},
		{"summary", report(1, strings.Replace(base, "false", "true", 1)), "summaries differ"},
		{"no report", report(1, "panic"), "stderr text"},
	} {
		got := report(1, base).unlike(tc.vm)
		if tc.want == "" && got != "" || !strings.Contains(got, tc.want) {
			t.Errorf("%s: got %q, want %q", tc.name, got, tc.want)
		}
	}
	if n := report(1, base).tests(); n != 2 {
		t.Errorf("%d tests, want 2", n)
	}
}

func TestTestedSource(t *testing.T) {
	for src, want := range map[string]bool{
		"pure func f(x: int) -> int\n  tests [(1, 2)] { x }": true,
		"test \"a\" { true }":                                true,
		"property \"a\" { forall(n: int) => true }":          true,
		"func f() -> int ! {} ensures { result > 0 } { 1 }":  true,
		"-- the tests\nfunc test(x: int) -> int { x }":       false,
	} {
		if got := testedSource.MatchString(src); got != want {
			t.Errorf("%q: %t, want %t", src, got, want)
		}
	}
}
