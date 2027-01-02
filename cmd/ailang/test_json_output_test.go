package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const jsonOutputTestSource = `module json_output_test

test "passes" { true }
`

// The vacuous vehicle must be a type the runner cannot derive a generator
// for, and that target keeps moving as #517 lands: records became derivable at
// Lane B1 M3, same-file ADTs at M4. The vehicle is an IMPORTED type (std/ai's
// AIError record): B1 deliberately leaves imported and refined types
// underivable (deferred to B2 on the evaluator fuel budget). It used to be an
// unresolved type name, which is TC_UNBOUND_TYPE_001 since #1485. If a future
// milestone does derive imported types, this test fails loudly rather than
// silently ceasing to exercise the vacuous path — which is the whole point:
// the assertion below is the ONLY end-to-end pin on `ailang test` exiting 1 for
// a suite whose properties never ran.
const mixedVacuousTestSource = `module mixed_vacuous_test
import std/ai (AIError)

export func anchor(x: int) -> int ! {}
ensures { result == x }
{
  x
}

export func shiftX(p: AIError, dx: int) -> int ! {}
ensures { result == dx }
{
  dx
}

export func headOr(xs: list[int], d: int) -> int ! {}
ensures { result == result }
{
  match xs { [] => d, ::(x, _) => x }
}

export func main() -> int ! {} { 0 }
`

func TestTestCommand_MixedVacuousSuiteExitSemantics(t *testing.T) {
	bin := buildAilang(t)
	file := filepath.Join(t.TempDir(), "mixed_vacuous_test.ail")
	if err := os.WriteFile(file, []byte(mixedVacuousTestSource), 0o644); err != nil {
		t.Fatal(err)
	}

	stdout, stderr, exit := runAilangBin(t, bin, "test", "--format", "json", file)
	if exit != 1 {
		t.Fatalf("expected vacuous mixed suite to exit 1, got %d\nstdout:\n%s\nstderr:\n%s", exit, stdout, stderr)
	}
	var output struct {
		Success      bool `json:"success"`
		PassedTests  int  `json:"passed_tests"`
		VacuousSkips int  `json:"vacuous_skips"`
		Properties   []struct {
			Name     string `json:"name"`
			Status   string `json:"status"`
			TestsRun int    `json:"tests_run"`
			SkipKind string `json:"skip_kind"`
		} `json:"properties"`
	}
	if err := json.Unmarshal([]byte(stdout), &output); err != nil {
		t.Fatalf("stdout is not pure JSON: %v\n%s", err, stdout)
	}
	if output.Success || output.PassedTests != 2 || output.VacuousSkips != 1 {
		t.Fatalf("unexpected mixed result: %+v", output)
	}
	if len(output.Properties) != 3 {
		t.Fatalf("expected 3 properties, got %d", len(output.Properties))
	}
	if output.Properties[1].SkipKind != "no_generator" {
		t.Fatalf("shiftX skip kind = %q", output.Properties[1].SkipKind)
	}
	if output.Properties[2].Status != "pass" || output.Properties[2].TestsRun != 100 {
		t.Fatalf("headOr did not run 100 passing cases: %+v", output.Properties[2])
	}

	_, _, allowExit := runAilangBin(t, bin, "test", "--allow-skips", "--format", "json", file)
	if allowExit != 0 {
		t.Fatalf("--allow-skips expected exit 0, got %d", allowExit)
	}

	human, _, humanExit := runAilangBin(t, bin, "test", file)
	if humanExit != 1 {
		t.Fatalf("human mode expected exit 1, got %d", humanExit)
	}
	if !strings.Contains(human, "no generator for parameter p: AIError") {
		t.Fatalf("human output missing exact skip reason:\n%s", human)
	}
	if strings.Contains(human, "All tests passed!") {
		t.Fatalf("human output retained false-green headline:\n%s", human)
	}
}

func TestTestCommand_JSONStdoutSingleFile(t *testing.T) {
	bin := buildAilang(t)
	file := filepath.Join(t.TempDir(), "json_output_test.ail")
	if err := os.WriteFile(file, []byte(jsonOutputTestSource), 0o644); err != nil {
		t.Fatal(err)
	}

	stdout, stderr, exit := runAilangBin(t, bin, "test", "--format", "json", file)
	if exit != 0 {
		t.Fatalf("expected exit 0, got %d\nstderr:\n%s", exit, stderr)
	}
	var output map[string]any
	if err := json.Unmarshal([]byte(stdout), &output); err != nil {
		t.Fatalf("stdout is not pure JSON: %v\nstdout:\n%s", err, stdout)
	}
	if !strings.Contains(stderr, "Running tests in") {
		t.Fatalf("expected preamble on stderr, got %q", stderr)
	}

	humanStdout, _, humanExit := runAilangBin(t, bin, "test", file)
	if humanExit != 0 {
		t.Fatalf("expected human mode exit 0, got %d", humanExit)
	}
	if !strings.Contains(humanStdout, "Running tests in") {
		t.Fatalf("human preamble moved off stdout: %q", humanStdout)
	}
}

func TestTestCommand_JSONStdoutPackage(t *testing.T) {
	bin := buildAilang(t)
	dir := t.TempDir()
	manifest := `[package]
name = "test/json_output"
version = "0.1.0"
edition = "1"
`
	if err := os.WriteFile(filepath.Join(dir, "ailang.toml"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "json_output_test.ail"), []byte(jsonOutputTestSource), 0o644); err != nil {
		t.Fatal(err)
	}

	stdout, stderr, exit := runAilangBin(t, bin, "test", "--package", "--format", "json", dir)
	if exit != 0 {
		t.Fatalf("expected exit 0, got %d\nstderr:\n%s", exit, stderr)
	}
	var output map[string]any
	if err := json.Unmarshal([]byte(stdout), &output); err != nil {
		t.Fatalf("package stdout is not pure JSON: %v\nstdout:\n%s", err, stdout)
	}
	if !strings.Contains(stderr, "Package test/json_output") {
		t.Fatalf("expected package preamble on stderr, got %q", stderr)
	}
}

func TestTestCommand_JSONModuleQualifiedIdentities(t *testing.T) {
	bin := buildAilang(t)
	dir := t.TempDir()

	quotasDir := filepath.Join(dir, "quotas")
	deliveryDir := filepath.Join(dir, "delivery")
	if err := os.MkdirAll(quotasDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(deliveryDir, 0o755); err != nil {
		t.Fatal(err)
	}

	quotasSrc := `module world/quotas

export pure func inc(x: int) -> int
  tests [ (1, 2) ]
{
  x + 1
}

export pure func check(x: int) -> int
  ensures { result == x }
{
  x
}

test "test_validate" { check(2) == 2 }
test "test_fail_closed" { check(0) == 0 }
`
	deliverySrc := `module world/delivery

export pure func inc(x: int) -> int
  tests [ (2, 3) ]
{
  x + 1
}

export pure func check(x: int) -> int
  ensures { result == x }
{
  x
}

test "test_validate" { check(3) == 3 }
test "test_fail_closed" { check(0) == 0 }
`
	qFile := filepath.Join(quotasDir, "quotas_test.ail")
	dFile := filepath.Join(deliveryDir, "delivery_test.ail")
	if err := os.WriteFile(qFile, []byte(quotasSrc), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dFile, []byte(deliverySrc), 0o644); err != nil {
		t.Fatal(err)
	}

	stdout, stderr, exit := runAilangBin(t, bin, "test", "--format", "json", "--no-color", qFile, dFile)
	if exit != 0 {
		t.Fatalf("expected exit 0, got %d\nstdout:\n%s\nstderr:\n%s", exit, stdout, stderr)
	}

	var doc struct {
		Success bool `json:"success"`
		Tests   []struct {
			ID     string `json:"id"`
			Module string `json:"module"`
			Name   string `json:"name"`
			Status string `json:"status"`
		} `json:"tests"`
		Properties []struct {
			ID     string `json:"id"`
			Module string `json:"module"`
			Name   string `json:"name"`
			Status string `json:"status"`
		} `json:"properties"`
	}
	if err := json.Unmarshal([]byte(stdout), &doc); err != nil {
		t.Fatalf("invalid JSON: %v\nstdout:\n%s", err, stdout)
	}
	if !doc.Success {
		t.Fatalf("expected success=true, got %+v", doc)
	}

	wantTestIDs := map[string]string{
		"world/quotas.inc_test_1":         "world/quotas",
		"world/quotas.test_validate":      "world/quotas",
		"world/quotas.test_fail_closed":   "world/quotas",
		"world/delivery.inc_test_1":       "world/delivery",
		"world/delivery.test_validate":    "world/delivery",
		"world/delivery.test_fail_closed": "world/delivery",
	}
	if len(doc.Tests) != len(wantTestIDs) {
		t.Fatalf("got %d tests, want %d: %+v", len(doc.Tests), len(wantTestIDs), doc.Tests)
	}
	seenTests := map[string]bool{}
	for _, tc := range doc.Tests {
		wantMod, ok := wantTestIDs[tc.ID]
		if !ok {
			t.Errorf("unexpected test id %q (module=%q, name=%q)", tc.ID, tc.Module, tc.Name)
			continue
		}
		if tc.Module != wantMod {
			t.Errorf("test id %q: module = %q, want %q", tc.ID, tc.Module, wantMod)
		}
		if tc.ID != tc.Module+"."+tc.Name {
			t.Errorf("test id %q != module.name (%q.%q)", tc.ID, tc.Module, tc.Name)
		}
		seenTests[tc.ID] = true
	}
	if len(seenTests) != len(wantTestIDs) {
		t.Errorf("unique test ids = %d, want %d (seen=%v)", len(seenTests), len(wantTestIDs), seenTests)
	}

	wantPropIDs := map[string]string{
		"world/quotas.check_property_1":   "world/quotas",
		"world/delivery.check_property_1": "world/delivery",
	}
	if len(doc.Properties) != len(wantPropIDs) {
		t.Fatalf("got %d properties, want %d: %+v", len(doc.Properties), len(wantPropIDs), doc.Properties)
	}
	seenProps := map[string]bool{}
	for _, pc := range doc.Properties {
		wantMod, ok := wantPropIDs[pc.ID]
		if !ok {
			t.Errorf("unexpected property id %q (module=%q, name=%q)", pc.ID, pc.Module, pc.Name)
			continue
		}
		if pc.Module != wantMod {
			t.Errorf("property id %q: module = %q, want %q", pc.ID, pc.Module, wantMod)
		}
		if pc.ID != pc.Module+"."+pc.Name {
			t.Errorf("property id %q != module.name (%q.%q)", pc.ID, pc.Module, pc.Name)
		}
		seenProps[pc.ID] = true
	}
	if len(seenProps) != len(wantPropIDs) {
		t.Errorf("unique property ids = %d, want %d (seen=%v)", len(seenProps), len(wantPropIDs), seenProps)
	}

	// Parse failure also preserves the declared module identity.
	badFile := filepath.Join(dir, "bad_parse.ail")
	if err := os.WriteFile(badFile, []byte("module world/bad_parse\n\ntest \"x\" { 1 + }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	badOut, _, badExit := runAilangBin(t, bin, "test", "--format", "json", "--no-color", badFile)
	if badExit == 0 {
		t.Fatalf("expected non-zero exit for parse error\nstdout:\n%s", badOut)
	}
	var badDoc struct {
		Tests []struct {
			ID     string `json:"id"`
			Module string `json:"module"`
			Name   string `json:"name"`
		} `json:"tests"`
	}
	if err := json.Unmarshal([]byte(badOut), &badDoc); err != nil {
		t.Fatalf("invalid JSON on parse failure: %v\nstdout:\n%s", err, badOut)
	}
	if len(badDoc.Tests) != 1 || badDoc.Tests[0].Module != "world/bad_parse" || badDoc.Tests[0].ID != "world/bad_parse.parse" {
		t.Fatalf("parse failure entry = %+v, want module=world/bad_parse id=world/bad_parse.parse", badDoc.Tests)
	}
}
