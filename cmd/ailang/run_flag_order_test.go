package main

import (
	"flag"
	"strings"
	"testing"
)

func TestMisplacedRunFlag(t *testing.T) {
	fs := flag.NewFlagSet("run", flag.ContinueOnError)
	fs.String("args-json", "null", "")
	fs.String("entry", "main", "")
	fs.Bool("bytecode", false, "")

	cases := []struct {
		after []string
		want  string
	}{
		{[]string{"--args-json", "{}"}, "--args-json"},
		{[]string{"-entry=main"}, "-entry=main"},
		{[]string{"in.txt", "--bytecode"}, "--bytecode"},
		{[]string{"--", "--args-json", "x"}, ""}, // explicit program args
		{[]string{"--user-flag", "x"}, ""},       // not a run flag: the program's
		{[]string{"-", "in.txt"}, ""},            // stdin marker
		{nil, ""},
	}
	for _, c := range cases {
		if got := misplacedRunFlag(fs, c.after); got != c.want {
			t.Errorf("misplacedRunFlag(%q) = %q, want %q", c.after, got, c.want)
		}
	}
}

func TestRunProgramArgumentGuidance(t *testing.T) {
	for _, tc := range []struct {
		name string
		args []string
		code int
		want string
	}{
		{"help", []string{"run", "--help"}, 0, "<file.ail> [-- <program arguments>]"},
		{"missing file", []string{"run"}, 1, "<file.ail> [-- <program arguments>]"},
		{"flag collision", []string{"run", "args.ail", "report", "--seed", "7"}, 1, "immediately after the file"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			out, stderr, code := runCLI(t, tc.args...)
			if code != tc.code || !strings.Contains(out+stderr, tc.want) {
				t.Fatalf("exit %d, want %d and %q in output: %.400s", code, tc.code, tc.want, out+stderr)
			}
		})
	}
}
