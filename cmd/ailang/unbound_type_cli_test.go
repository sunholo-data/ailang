package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// #1485 through the real binary: an unknown type that a std module exports
// gets the import to add. The suggestion comes from the stdlib type index
// the CLI wires in (diagnostics_wiring.go); without that wiring the message
// falls back to "declare it ...".
func TestCLI_UnknownTypeSuggestsStdImport(t *testing.T) {
	bin := buildAilang(t)
	file := filepath.Join(t.TempDir(), "unknown_std_type.ail")
	src := "module unknown_std_type\n\nexport pure func f(e: AIError) -> int = 1\n"
	if err := os.WriteFile(file, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	stdout, stderr, exit := runAilangBin(t, bin, "check", file)
	out := stdout + stderr
	if exit == 0 {
		t.Fatalf("check accepted an unknown type:\n%s", out)
	}
	for _, want := range []string{"TC_UNBOUND_TYPE_001", "unknown type 'AIError'", "std/ai, std/ai/streaming export a type 'AIError'", "`import std/ai (AIError)`"} {
		if !strings.Contains(out, want) {
			t.Errorf("output must contain %q:\n%s", want, out)
		}
	}
}

// #2372 through the real binary: a top-level let…in beside a func is MOD017
// for check AND run, on both engines, so no engine binds its name or runs
// main past it (base ran main and ignored it, or let it replace a func).
func TestCLI_TopLevelLetInBesideFuncIsMOD017(t *testing.T) {
	bin := buildAilang(t)
	file := filepath.Join(t.TempDir(), "letin_hijack.ail")
	src := "module letin_hijack\nimport std/io (println)\n\nfunc secret() -> string = \"real\"\n" +
		"export func main() -> () ! {IO} = println(secret())\n\nlet secret = \\u. \"evil\" in 0\n"
	if err := os.WriteFile(file, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{"check", file},
		{"run", "--evaluator", "--caps", "IO", file},
		{"run", "--caps", "IO", "--bytecode", file},
	} {
		stdout, stderr, exit := runAilangBin(t, bin, args...)
		out := stdout + stderr
		if exit == 0 || !strings.Contains(out, "MOD017") {
			t.Errorf("%v: want MOD017 and a non-zero exit, got exit %d:\n%s", args[:len(args)-1], exit, out)
		}
	}
}

// #2548: `check` and `test` decide a file's shape the same way. A module of
// tests and a top-level let…in is MOD017 for both, and both name the test
// that makes the file a module (`ailang test` compiles tests into functions,
// which the message must not name).
func TestCLI_CheckAndTestAgreeOnTopLevelExpr(t *testing.T) {
	bin := buildAilang(t)
	file := filepath.Join(t.TempDir(), "tests_only_letin.ail")
	src := "module tests_only_letin\n\nlet secret = \\u. 1 in 0\n\ntest \"t\" { 1 == 1 }\n"
	if err := os.WriteFile(file, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"check", file}, {"test", file}} {
		stdout, stderr, exit := runAilangBin(t, bin, args...)
		out := stdout + stderr
		if exit == 0 || !strings.Contains(out, "MOD017") || !strings.Contains(out, "declares") {
			t.Errorf("%s: want MOD017 and a non-zero exit, got exit %d:\n%s", args[0], exit, out)
		}
		if strings.Contains(out, "__namedtest") || strings.Contains(out, "functions or imports") {
			t.Errorf("%s: the message must name the real trigger (the test):\n%s", args[0], out)
		}
	}
}
