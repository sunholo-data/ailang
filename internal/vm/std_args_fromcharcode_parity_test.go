package vm_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func runParityProgram(t *testing.T, name, source, want string) {
	t.Helper()
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(root)
	var outputs [2]string
	for i, strict := range []bool{false, true} {
		t.Run(fmt.Sprintf("%s/strict=%v", name, strict), func(t *testing.T) {
			filename := filepath.Join(t.TempDir(), name+".ail")
			if err := os.WriteFile(filename, []byte(source), 0600); err != nil {
				t.Fatal(err)
			}
			out, err := runMapModule(t, filename, source, strict)
			if err != nil {
				t.Fatalf("strict=%v failed: %v", strict, err)
			}
			got := strings.TrimSpace(out)
			outputs[i] = got
			if got != want {
				t.Errorf("strict=%v got %q, want %q", strict, got, want)
			}
		})
	}
	if outputs[0] != outputs[1] {
		t.Errorf("%s parity mismatch: eval=%q vs vm=%q", name, outputs[0], outputs[1])
	}
}

func TestStdArgsStrictEngineParity(t *testing.T) {
	source := `module test_args
import std/args (
  FlagSpec, BoolFlag, ValueFlag, MultiFlag,
  ArgError, UnknownFlag, MissingValue, UnexpectedValue,
  ParsedArgs, parse, hasFlag, getValue, getValueOr, getValues, usage, formatError
)
import std/result (Result, Ok, Err)
import std/option (Option, Some, None)
import std/string (contains)

pure func specs() -> [FlagSpec] = [
  BoolFlag("apply", "a", "Apply changes"),
  BoolFlag("verbose", "v", "Verbose output"),
  ValueFlag("out", "o", "Output path"),
  MultiFlag("tag", "t", "Filter tag")
]

pure func checkEmpty() -> bool =
  match parse([], specs()) {
    Ok(p) =>
      p.positional == [] &&
      p.bools == [] &&
      !hasFlag(p, "apply") &&
      getValue(p, "out") == None &&
      getValueOr(p, "out", "def") == "def" &&
      getValues(p, "tag") == [],
    Err(_) => false
  }

pure func checkBoolDoesNotConsumeNext() -> bool =
  -- Explicitly covers the filecrm "--apply dir" case and bool deduplication
  match parse(["--apply", "dir", "-a", "-v", "--verbose"], specs()) {
    Ok(p) =>
      p.positional == ["dir"] &&
      hasFlag(p, "apply") &&
      hasFlag(p, "verbose") &&
      p.bools == ["apply", "verbose"],
    Err(_) => false
  }

pure func checkValuesAndMulti() -> bool =
  match parse([
    "pos1",
    "--out", "first.txt",
    "--tag", "alpha",
    "--out=a=b.txt",
    "-t", "beta",
    "pos2",
    "--tag=gamma",
    "-o", "-dashval"
  ], specs()) {
    Ok(p) =>
      p.positional == ["pos1", "pos2"] &&
      getValue(p, "out") == Some("-dashval") &&
      getValueOr(p, "out", "none") == "-dashval" &&
      getValues(p, "tag") == ["alpha", "beta", "gamma"],
    Err(_) => false
  }

pure func checkTerminatorDashAndNegatives() -> bool =
  match parse(["-", "-1", "-3.5", "--", "--apply", "-o", "--", "tail"], specs()) {
    Ok(p) =>
      !hasFlag(p, "apply") &&
      p.positional == ["-", "-1", "-3.5", "--apply", "-o", "--", "tail"],
    Err(_) => false
  }

pure func expectErr(res: Result[ParsedArgs, ArgError], want: ArgError) -> bool =
  match res {
    Err(e) => e == want,
    Ok(_) => false
  }

pure func checkErrors() -> bool =
  let e1 = expectErr(parse(["--nope"], specs()), UnknownFlag("--nope")) in
  let e2 = expectErr(parse(["--nope=1"], specs()), UnknownFlag("--nope")) in
  let e3 = expectErr(parse(["-z"], specs()), UnknownFlag("-z")) in
  let e4 = expectErr(parse(["--out"], specs()), MissingValue("--out")) in
  let e5 = expectErr(parse(["-o"], specs()), MissingValue("-o")) in
  let e6 = expectErr(parse(["--tag"], specs()), MissingValue("--tag")) in
  let e7 = expectErr(parse(["--verbose=true"], specs()), UnexpectedValue("--verbose=true")) in
  let e8 = formatError(UnknownFlag("--x")) == "unknown flag: --x" in
  let e9 = formatError(MissingValue("-o")) == "flag requires a value: -o" in
  let e10 = formatError(UnexpectedValue("--v=1")) == "flag does not take a value: --v=1" in
  e1 && e2 && e3 && e4 && e5 && e6 && e7 && e8 && e9 && e10

pure func checkUsage() -> bool =
  let u = usage("mycli", specs()) in
  let emptyU = usage("mycli", []) in
  contains(u, "Usage: mycli [options]") &&
  contains(u, "-a, --apply") &&
  contains(u, "-o, --out <value>") &&
  contains(u, "-t, --tag <value> (repeatable)") &&
  emptyU == "Usage: mycli"

export func main() -> bool =
  checkEmpty() &&
  checkBoolDoesNotConsumeNext() &&
  checkValuesAndMulti() &&
  checkTerminatorDashAndNegatives() &&
  checkErrors() &&
  checkUsage()
`
	runParityProgram(t, "test_args", source, "true")
}

func TestStdStringFromCharCodeStrictEngineParity(t *testing.T) {
	source := `module test_from_char_code
import std/string (charCode, fromCharCode, length)

export func main() -> bool =
  fromCharCode(65) == "A" &&
  fromCharCode(97) == "a" &&
  fromCharCode(233) == "é" &&
  fromCharCode(8364) == "€" &&
  fromCharCode(128512) == "😀" &&
  fromCharCode(127881) == "🎉" &&
  charCode(fromCharCode(0)) == 0 &&
  charCode(fromCharCode(65)) == 65 &&
  charCode(fromCharCode(8364)) == 8364 &&
  charCode(fromCharCode(55295)) == 55295 &&
  charCode(fromCharCode(57344)) == 57344 &&
  charCode(fromCharCode(128512)) == 128512 &&
  charCode(fromCharCode(1114111)) == 1114111 &&
  fromCharCode(-1) == "" &&
  fromCharCode(55296) == "" &&
  fromCharCode(57343) == "" &&
  fromCharCode(1114112) == "" &&
  length(fromCharCode(0)) == 1 &&
  length(fromCharCode(-5)) == 0
`
	runParityProgram(t, "test_from_char_code", source, "true")
}
