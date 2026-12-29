package main

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// runTestJSON runs `ailang test --json args...` in a directory with files, and
// returns the report, stderr and the exit code. It fails the test after a minute.
func runTestJSON(t *testing.T, files map[string]string, args ...string) (testReport, string, int) {
	t.Helper()
	dir := t.TempDir()
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, buildAilang(t), append([]string{"test", "--json"}, args...)...)
	cmd.Dir = dir
	var stdout, stderr strings.Builder
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	_ = cmd.Run()
	var rep testReport
	if err := json.Unmarshal([]byte(stdout.String()), &rep); err != nil {
		t.Fatalf("no JSON report (%v)\nstdout: %s\nstderr: %s", err, stdout.String(), stderr.String())
	}
	return rep, stderr.String(), cmd.ProcessState.ExitCode()
}

type testReport struct {
	Passed     int `json:"passed_tests"`
	Failed     int `json:"failed_tests"`
	Tests      []testReportEntry
	Properties []testReportEntry
}

type testReportEntry struct {
	Name, Status, Error, Location string
	TestsRun                      int `json:"tests_run"`
}

// A file that does not parse was reported as "✗ parse" and nothing else.
func TestTestCommandShowsParseError(t *testing.T) {
	rep, _, code := runTestJSON(t, map[string]string{
		"bad_test.ail": "module bad_test\n\ntest \"a\" { 1 == }\n",
	}, "bad_test.ail")
	if code != 1 || len(rep.Tests) != 1 {
		t.Fatalf("exit %d, tests %+v; want exit 1 and one test", code, rep.Tests)
	}
	got := rep.Tests[0]
	if got.Location != "bad_test.ail:3:17" {
		t.Errorf("location = %q, want bad_test.ail:3:17", got.Location)
	}
	for _, want := range []string{"PAR_NO_PREFIX_PARSE at bad_test.ail:3:17", `test "a" { 1 == }`} {
		if !strings.Contains(got.Error, want) {
			t.Errorf("error does not contain %q:\n%s", want, got.Error)
		}
	}
}

const spinSource = "pure func spin(n: int) -> int = if n < 0 then n else spin(n + 1)\n"

// An endless test ran until somebody stopped it by hand.
func TestTestCommandTimeout(t *testing.T) {
	files := map[string]string{
		"a_test.ail": "module a_test\n" + spinSource +
			"test \"before\" { true }\ntest \"endless\" { spin(0) == 1 }\ntest \"after\" { true }\n",
		"b_test.ail": "module b_test\ntest \"b\" { true }\n",
		"p_test.ail": "module p_test\n" + spinSource + "property \"endless\" (x: int) { spin(x * x) == x }\n",
	}
	for _, engine := range [][]string{nil, {"--evaluator"}} {
		rep, stderr, code := runTestJSON(t, files, append([]string{"--timeout", "1s", "a_test.ail", "b_test.ail"}, engine...)...)
		if code != 1 || rep.Passed != 1 || rep.Failed != 1 || len(rep.Tests) != 2 {
			t.Fatalf("%v: exit %d, %+v; want exit 1, one pass, one failure", engine, code, rep)
		}
		if e := rep.Tests[1]; e.Name != "endless" || !strings.Contains(e.Error, "timed out after 1s") || !strings.Contains(e.Error, "1 more of this file not run") {
			t.Errorf("%v: %+v", engine, e)
		}
		if !strings.Contains(stderr, "1 file(s) not run: b_test.ail") {
			t.Errorf("%v: stderr does not name the file that did not run:\n%s", engine, stderr)
		}
	}
	rep, _, code := runTestJSON(t, map[string]string{"b_test.ail": files["b_test.ail"]}, "--timeout", "30s", "b_test.ail")
	if code != 0 || rep.Passed != 1 {
		t.Errorf("a test within the limit: exit %d, %+v", code, rep)
	}
}

// Option and Result fields are generated, both constructors of each, on both engines.
func TestTestCommandGeneratesOptionAndResult(t *testing.T) {
	src := `module opt
import std/option (Option, Some, None, getOrElse)
type D = { v: Option[string], n: Option[int] }
export pure func size(d: D) -> int
  ensures { result >= 0 }
{ match d.v { Some(s) => 1, None => 0 } }
export pure func pick(r: Result[int, string], o: Option[[int]]) -> bool
  ensures { result }
{ match r { Ok(n) => n == n, Err(s) => s == s } }
export pure func eq(o: Option[int]) -> bool
  ensures { result }
{ match o { Some(n) => o == Some(n) && getOrElse(o, n + 1) == n, None => o == None } }
export pure func neverNone(o: Option[int]) -> bool
  ensures { result }
{ match o { Some(n) => true, None => false } }
export pure func neverSome(o: Option[int]) -> bool
  ensures { result }
{ match o { Some(n) => false, None => true } }
`
	for _, engine := range [][]string{nil, {"--evaluator"}} {
		rep, _, _ := runTestJSON(t, map[string]string{"opt.ail": src}, append([]string{"opt.ail"}, engine...)...)
		for _, p := range rep.Properties {
			want := "pass"
			if strings.HasPrefix(p.Name, "never") {
				want = "fail"
			}
			if p.Status != want {
				t.Errorf("%v: %s is %s, want %s: %s", engine, p.Name, p.Status, want, p.Error)
			}
			if want == "pass" && p.TestsRun != 100 {
				t.Errorf("%v: %s ran %d cases, want 100", engine, p.Name, p.TestsRun)
			}
		}
		if len(rep.Properties) != 5 {
			t.Errorf("%v: %d properties, want 5", engine, len(rep.Properties))
		}
	}
}

// The skip names the field type that has no generator, not only the parameter's type.
func TestTestCommandNamesTypeWithoutGenerator(t *testing.T) {
	rep, _, code := runTestJSON(t, map[string]string{"e.ail": `module e
import std/map (Map)
type E = { name: string, m: Option[Map[string, int]] }
export pure func g(e: E) -> int
  ensures { result >= 0 }
{ 1 }
export pure func f(k: int -> int) -> int
  ensures { result >= 0 }
{ 1 }
`}, "e.ail")
	if code != 1 || len(rep.Properties) != 2 {
		t.Fatalf("exit %d, %+v", code, rep.Properties)
	}
	if got, want := rep.Properties[0].Error, "no generator for parameter e: E (because of Map[string, int])"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	if got := rep.Properties[1].Error; strings.Contains(got, "because of") {
		t.Errorf("the parameter's own type is repeated: %q", got)
	}
}
