package clikit

import (
	"bytes"
	"flag"
	"io"
	"os"
	"reflect"
	"strings"
	"testing"
)

func TestCommandHelpers(t *testing.T) {
	called := false
	adapted := NoArgs(func() { called = true })
	if err := adapted([]string{"ignored"}); err != nil {
		t.Fatalf("NoArgs returned error: %v", err)
	}
	if !called {
		t.Fatal("NoArgs did not invoke wrapped function")
	}

	for _, tc := range []struct {
		args []string
		want bool
	}{
		{nil, false},
		{[]string{}, false},
		{[]string{"--help"}, true},
		{[]string{"-h"}, true},
		{[]string{"--help", "extra"}, true},
		{[]string{"sub", "--help"}, false},
		{[]string{"-v"}, false},
	} {
		if got := WantsHelp(tc.args); got != tc.want {
			t.Errorf("WantsHelp(%v) = %v, want %v", tc.args, got, tc.want)
		}
	}

	if got := HelpPad("abc", 6); got != "   " {
		t.Errorf("HelpPad(%q, 6) = %q, want 3 spaces", "abc", got)
	}
	if got := HelpPad("abcdef", 6); got != " " {
		t.Errorf("HelpPad(%q, 6) = %q, want 1 space", "abcdef", got)
	}
	if got := HelpPad("abcdefgh", 4); got != " " {
		t.Errorf("HelpPad(%q, 4) = %q, want 1 space", "abcdefgh", got)
	}
}

func captureStdoutStderr(t *testing.T, fn func()) (stdout, stderr string) {
	t.Helper()
	origOut, origErr := os.Stdout, os.Stderr
	outR, outW, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	errR, errW, err := os.Pipe()
	if err != nil {
		outR.Close()
		outW.Close()
		t.Fatal(err)
	}
	os.Stdout, os.Stderr = outW, errW
	defer func() {
		os.Stdout, os.Stderr = origOut, origErr
	}()

	fn()

	_ = outW.Close()
	_ = errW.Close()
	outBytes, _ := io.ReadAll(outR)
	errBytes, _ := io.ReadAll(errR)
	_ = outR.Close()
	_ = errR.Close()
	return string(outBytes), string(errBytes)
}

func TestEmitJSON(t *testing.T) {
	out, errOut := captureStdoutStderr(t, func() {
		EmitJSON(map[string]int{"count": 3})
	})
	if errOut != "" {
		t.Errorf("unexpected stderr: %q", errOut)
	}
	if !strings.Contains(out, "\"count\": 3") {
		t.Errorf("stdout = %q, want indented JSON with count", out)
	}

	out, errOut = captureStdoutStderr(t, func() {
		EmitJSON(func() {})
	})
	if out != "" {
		t.Errorf("expected empty stdout on encode error, got %q", out)
	}
	if !strings.Contains(errOut, "json encode error") {
		t.Errorf("stderr = %q, want json encode error", errOut)
	}
}

func TestWrapText(t *testing.T) {
	if got := WrapText("short line", 40); got != "short line" {
		t.Errorf("short line = %q", got)
	}
	got := WrapText("one two three four\nalpha beta gamma delta", 10)
	want := "one two\nthree four\nalpha beta\ngamma\ndelta"
	if got != want {
		t.Errorf("WrapText =\n%q\nwant:\n%q", got, want)
	}
	if got := WrapText("superlongword next", 5); got != "superlongword\nnext" {
		t.Errorf("long word = %q", got)
	}
}

func TestOrDashAndStringHelpers(t *testing.T) {
	if got := OrDash(""); got != "-" {
		t.Errorf("OrDash(\"\") = %q, want -", got)
	}
	if got := OrDash("ok"); got != "ok" {
		t.Errorf("OrDash(\"ok\") = %q, want ok", got)
	}

	for _, tc := range []struct {
		in   string
		want string
	}{
		{"sunholo/foo@1.2.3", "sunholo/foo"},
		{"sunholo/foo", "sunholo/foo"},
	} {
		if got := StripVersion(tc.in); got != tc.want {
			t.Errorf("StripVersion(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}

	for _, tc := range []struct {
		in   string
		want string
	}{
		{"sunholo/motoko-ext-web-search@0.2.0", "web_search"},
		{"sunholo/motoko_ext_cache", "cache"},
		{"plain-pkg@1.0.0", "plain_pkg"},
	} {
		if got := DeriveShortName(tc.in); got != tc.want {
			t.Errorf("DeriveShortName(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}

	orig := []string{"c", "a", "b"}
	sorted := SortedCopy(orig)
	if !reflect.DeepEqual(sorted, []string{"a", "b", "c"}) {
		t.Errorf("SortedCopy = %v", sorted)
	}
	if !reflect.DeepEqual(orig, []string{"c", "a", "b"}) {
		t.Errorf("SortedCopy mutated input: %v", orig)
	}

	if got := SplitCSV("   "); got != nil {
		t.Errorf("SplitCSV(blank) = %v, want nil", got)
	}
	if got := SplitCSV(" a, , b ,c "); !reflect.DeepEqual(got, []string{"a", "b", "c"}) {
		t.Errorf("SplitCSV = %v, want [a b c]", got)
	}
}

func TestMultiFlagAndParseInterleaved(t *testing.T) {
	var tags MultiFlag
	fs := flag.NewFlagSet("interleaved", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.Var(&tags, "tag", "")
	verbose := fs.Bool("v", false, "")

	pos, err := ParseInterleaved(fs, []string{"first", "--tag", "a", "second", "-v", "--tag", "b", "third"})
	if err != nil {
		t.Fatalf("ParseInterleaved: %v", err)
	}
	if !*verbose {
		t.Error("expected -v to be true")
	}
	if tags.String() != "a,b" {
		t.Errorf("tags.String() = %q, want a,b", tags.String())
	}
	if !reflect.DeepEqual(pos, []string{"first", "second", "third"}) {
		t.Errorf("pos = %v, want [first second third]", pos)
	}

	fsErr := flag.NewFlagSet("interleaved-err", flag.ContinueOnError)
	fsErr.SetOutput(io.Discard)
	fsErr.String("name", "", "")
	if _, err := ParseInterleaved(fsErr, []string{"pos", "--name"}); err == nil {
		t.Fatal("expected error for missing flag value")
	}
}

func TestOutputFlags(t *testing.T) {
	fs := flag.NewFlagSet("out", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	jsonFlag := RegisterJSONFlag(fs, "json output")
	var target string
	fs.StringVar(&target, "file", "default.ail", "input file")
	AliasStringFlag(fs, &target, "f", "alias for --file")

	if err := fs.Parse([]string{"--json", "-f", "other.ail"}); err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if !*jsonFlag {
		t.Error("expected --json to be true")
	}
	if target != "other.ail" {
		t.Errorf("target = %q, want other.ail", target)
	}

	for _, tc := range []struct {
		name string
		args []string
		want bool
	}{
		{"default compact", nil, false},
		{"pretty enabled", []string{"--pretty"}, true},
		{"json overrides pretty", []string{"--pretty", "--json"}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			jfs := flag.NewFlagSet("json-only", flag.ContinueOnError)
			jfs.SetOutput(io.Discard)
			isPretty := RegisterJSONOnlyOutputFlags(jfs)
			if err := jfs.Parse(tc.args); err != nil {
				t.Fatalf("Parse: %v", err)
			}
			if got := isPretty(); got != tc.want {
				t.Errorf("isPretty() = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestGuardEvalRemoteRead(t *testing.T) {
	var buf bytes.Buffer

	if err := GuardEvalRemoteRead("run", []string{"--remote", "cloud"}, &buf); err != nil {
		t.Fatalf("unguarded command should pass, got: %v", err)
	}
	if err := GuardEvalRemoteRead("eval", []string{"--model", "gpt", "--", "pos"}, &buf); err != nil {
		t.Fatalf("guarded command without --remote should pass, got: %v", err)
	}

	err := GuardEvalRemoteRead("eval-summary", []string{"--remote"}, &buf)
	if err == nil || !strings.Contains(err.Error(), "eval-summary: --remote requires a mode") {
		t.Fatalf("missing mode error = %v", err)
	}

	err = GuardEvalRemoteRead("eval", []string{"--remote=cloud"}, &buf)
	if err == nil || !strings.Contains(err.Error(), "eval remote read is view-scoped per D-15") {
		t.Fatalf("equals form error = %v", err)
	}

	err = GuardEvalRemoteRead("eval-chains", []string{"list", "-remote", "cloud"}, &buf)
	if err == nil || !strings.Contains(err.Error(), "eval-chains list remote read is view-scoped per D-15") {
		t.Fatalf("eval-chains subcommand error = %v", err)
	}
}

func TestStyleHelpers(t *testing.T) {
	if got := Dim("muted"); !strings.Contains(got, "muted") {
		t.Errorf("Dim(%q) = %q", "muted", got)
	}
	for name, fn := range map[string]func(...interface{}) string{
		"Green":   Green,
		"Red":     Red,
		"Yellow":  Yellow,
		"Cyan":    Cyan,
		"Blue":    Blue,
		"Magenta": Magenta,
		"Bold":    Bold,
	} {
		if got := fn("hi"); !strings.Contains(got, "hi") {
			t.Errorf("%s(%q) = %q", name, "hi", got)
		}
	}
}
