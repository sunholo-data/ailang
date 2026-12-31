package main

import (
	"bytes"
	"strings"
	"testing"
	"testing/iotest"
)

// #2890: the worker wrote stderr first, but the stdout copier ran first.
// Schedule the two reads explicitly so this fails independently of host load.
func TestPolicyOutputDelayedStderr(t *testing.T) {
	const diagnostic = "program stderr line\n"
	for _, size := range []int{2048, 8192} {
		var stdout, stderr bytes.Buffer
		killed := false
		output := &policyOutput{limit: 2048, cancel: func() { killed = true }}
		output.copyStream(&stdout, strings.NewReader(strings.Repeat("x", size)), false)
		output.copyStream(&stderr, strings.NewReader(diagnostic), true)
		output.finish(&stdout)
		if !killed || stderr.String() != diagnostic || stdout.Len()+stderr.Len() > 2048 {
			t.Errorf("stdout input %d: killed=%t, forwarded stdout=%d stderr=%q", size, killed, stdout.Len(), stderr.String())
		}
	}
}

func TestPolicyOutputBudget(t *testing.T) {
	for _, tc := range []struct {
		name             string
		limit            int64
		out, err         string
		wantOut, wantErr string
		overflow         bool
	}{
		{"unlimited", 0, "abcd", "error", "abcd", "error", false},
		{"stdout at limit", 8, "abcdefgh", "", "abcdefgh", "", false},
		{"shared exact limit", 8, "abcdefg", "!", "abcdefg", "!", false},
		{"stderr uses reserve", 8, "abcdefgh", "!!!", "abcdef", "!!", true},
		{"stderr flood", 8, "abcd", "123456789", "abcd", "1234", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			kills := 0
			output := &policyOutput{limit: tc.limit, cancel: func() { kills++ }}
			output.copyStream(&stdout, iotest.OneByteReader(strings.NewReader(tc.out)), false)
			output.copyStream(&stderr, strings.NewReader(tc.err), true)
			output.finish(&stdout)
			if stdout.String() != tc.wantOut || stderr.String() != tc.wantErr ||
				output.overCap != tc.overflow || (kills == 1) != tc.overflow {
				t.Fatalf("stdout=%q stderr=%q overflow=%t kills=%d", stdout.String(), stderr.String(), output.overCap, kills)
			}
		})
	}
}

func TestRunPolicy_StderrBeforeStdoutFlood(t *testing.T) {
	dir := t.TempDir()
	pol := writePolicy(t, dir, "allowed_caps = [\"IO\"]\nentry = \"main\"\nmax_output_bytes = 2048\ntimeout_ms = 10000\n")
	file := writeAil(t, dir, "prog.ail", `module prog
import std/io (println, eprintln)
import std/string (repeat)
export func main() -> () ! {IO} {
  eprintln("program stderr line");
  println(repeat("x", 8192))
}
`)
	stdout, stderr, code := runAilangBin(t, buildAilang(t), "run", "--policy", pol, file)
	if code != 3 || !strings.Contains(stderr, `"reason":"output_limit"`) ||
		strings.Count(stderr, "program stderr line\n") != 1 || len(stdout)+len("program stderr line\n") > 2048 {
		t.Fatalf("exit %d, stdout bytes %d, stderr %q", code, len(stdout), stderr)
	}
}
