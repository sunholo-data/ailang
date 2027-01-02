package testing

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/sunholo-data/ailang/internal/lexer"
	"github.com/sunholo-data/ailang/internal/parser"
)

func TestModuleQualified_QualifiedTestID(t *testing.T) {
	if got := QualifiedTestID("world/quotas", "test_validate"); got != "world/quotas.test_validate" {
		t.Errorf("QualifiedTestID with module = %q, want %q", got, "world/quotas.test_validate")
	}
	if got := QualifiedTestID("", "test_validate"); got != "test_validate" {
		t.Errorf("QualifiedTestID without module = %q, want %q", got, "test_validate")
	}
}

func TestModuleQualified_ReporterJSONIncludesModuleAndID(t *testing.T) {
	suite := NewSuiteResult("All Tests")
	suite.AddTestResult(TestResult{
		Module:   "world/quotas",
		Name:     "test_validate",
		Status:   StatusPass,
		Duration: 2 * time.Millisecond,
		Location: "world/quotas/quotas_test.ail:5:1",
	})
	suite.AddTestResult(TestResult{
		Module:   "world/delivery",
		Name:     "test_validate",
		Status:   StatusPass,
		Duration: 3 * time.Millisecond,
		Location: "world/delivery/delivery_test.ail:5:1",
	})
	suite.AddPropertyResult(PropertyResult{
		Module:   "world/quotas",
		Name:     "check_property_1",
		Status:   StatusPass,
		TestsRun: 100,
		Duration: 5 * time.Millisecond,
		Location: "world/quotas/quotas.ail:10:1",
	})
	suite.AddPropertyResult(PropertyResult{
		Module:   "world/delivery",
		Name:     "check_property_1",
		Status:   StatusPass,
		TestsRun: 100,
		Duration: 6 * time.Millisecond,
		Location: "world/delivery/delivery.ail:10:1",
	})

	var buf bytes.Buffer
	if err := NewReporter(FormatJSON, &buf, false).Report(suite); err != nil {
		t.Fatalf("Report() error: %v", err)
	}

	var doc struct {
		Tests []struct {
			ID     string `json:"id"`
			Module string `json:"module"`
			Name   string `json:"name"`
		} `json:"tests"`
		Properties []struct {
			ID     string `json:"id"`
			Module string `json:"module"`
			Name   string `json:"name"`
		} `json:"properties"`
	}
	if err := json.Unmarshal(buf.Bytes(), &doc); err != nil {
		t.Fatalf("invalid JSON: %v\n%s", err, buf.String())
	}

	if len(doc.Tests) != 2 {
		t.Fatalf("got %d tests, want 2", len(doc.Tests))
	}
	wantTestIDs := []string{"world/quotas.test_validate", "world/delivery.test_validate"}
	wantModules := []string{"world/quotas", "world/delivery"}
	for i, tc := range doc.Tests {
		if tc.Name != "test_validate" {
			t.Errorf("tests[%d].name = %q, want %q", i, tc.Name, "test_validate")
		}
		if tc.Module != wantModules[i] {
			t.Errorf("tests[%d].module = %q, want %q", i, tc.Module, wantModules[i])
		}
		if tc.ID != wantTestIDs[i] {
			t.Errorf("tests[%d].id = %q, want %q", i, tc.ID, wantTestIDs[i])
		}
	}

	if len(doc.Properties) != 2 {
		t.Fatalf("got %d properties, want 2", len(doc.Properties))
	}
	wantPropIDs := []string{"world/quotas.check_property_1", "world/delivery.check_property_1"}
	for i, pc := range doc.Properties {
		if pc.Name != "check_property_1" {
			t.Errorf("properties[%d].name = %q, want %q", i, pc.Name, "check_property_1")
		}
		if pc.Module != wantModules[i] {
			t.Errorf("properties[%d].module = %q, want %q", i, pc.Module, wantModules[i])
		}
		if pc.ID != wantPropIDs[i] {
			t.Errorf("properties[%d].id = %q, want %q", i, pc.ID, wantPropIDs[i])
		}
	}
}

func TestModuleQualified_ReporterJSONOmitsEmptyModule(t *testing.T) {
	suite := NewSuiteResult("adhoc.ail")
	suite.AddTestResult(TestResult{Name: "bare_test", Status: StatusPass})
	suite.AddPropertyResult(PropertyResult{Name: "bare_prop", Status: StatusPass, TestsRun: 10})

	var buf bytes.Buffer
	if err := NewReporter(FormatJSON, &buf, false).Report(suite); err != nil {
		t.Fatalf("Report() error: %v", err)
	}

	var doc map[string]any
	if err := json.Unmarshal(buf.Bytes(), &doc); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}
	testEntry := doc["tests"].([]any)[0].(map[string]any)
	if _, hasMod := testEntry["module"]; hasMod {
		t.Errorf("expected empty module to be omitted on test entry, got %v", testEntry["module"])
	}
	if testEntry["id"] != "bare_test" {
		t.Errorf("test id = %v, want %q", testEntry["id"], "bare_test")
	}

	propEntry := doc["properties"].([]any)[0].(map[string]any)
	if _, hasMod := propEntry["module"]; hasMod {
		t.Errorf("expected empty module to be omitted on property entry, got %v", propEntry["module"])
	}
	if propEntry["id"] != "bare_prop" {
		t.Errorf("property id = %v, want %q", propEntry["id"], "bare_prop")
	}
}

func TestModuleQualified_RunnerPopulatesModuleOnTestsAndProperties(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "quotas.ail")
	src := `module world/quotas

export pure func double(x: int) -> int
  tests [ (2, 4) ]
{
  x + x
}

export pure func check(x: int) -> int
  ensures { result == x }
{
  x
}

test "test_validate" { double(3) == 6 }
`
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	p := parser.New(lexer.New(src, path))
	file := p.ParseFile()
	if errs := p.Errors(); len(errs) > 0 {
		t.Fatalf("parse errors: %v", errs)
	}

	cfg := TestConfig{
		WorkspaceRoot: dir,
		SeedMode:      SeedModeDerived,
		MasterSeed:    0,
	}
	res, err := RunTestsFromFileWithConfig(path, file, cfg)
	if err != nil {
		t.Fatalf("RunTestsFromFileWithConfig: %v", err)
	}
	if len(res.Tests) != 2 {
		t.Fatalf("got %d tests, want 2 (1 inline + 1 named): %+v", len(res.Tests), res.Tests)
	}
	for _, tr := range res.Tests {
		if tr.Module != "world/quotas" {
			t.Errorf("test %q module = %q, want %q", tr.Name, tr.Module, "world/quotas")
		}
		if tr.ID() != "world/quotas."+tr.Name {
			t.Errorf("test %q ID() = %q, want %q", tr.Name, tr.ID(), "world/quotas."+tr.Name)
		}
	}
	if len(res.Properties) != 1 {
		t.Fatalf("got %d properties, want 1: %+v", len(res.Properties), res.Properties)
	}
	pr := res.Properties[0]
	if pr.Module != "world/quotas" {
		t.Errorf("property %q module = %q, want %q", pr.Name, pr.Module, "world/quotas")
	}
	if pr.ID() != "world/quotas."+pr.Name {
		t.Errorf("property %q ID() = %q, want %q", pr.Name, pr.ID(), "world/quotas."+pr.Name)
	}
}

func TestModuleQualified_RunnerPopulatesModuleOnCompileFailure(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "broken.ail")
	src := `module world/broken

export pure func bad(x: int) -> int { "not an int" }

test "test_validate" { bad(1) == 1 }
`
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	p := parser.New(lexer.New(src, path))
	file := p.ParseFile()
	if errs := p.Errors(); len(errs) > 0 {
		t.Fatalf("parse errors: %v", errs)
	}

	cfg := TestConfig{
		WorkspaceRoot: dir,
		SeedMode:      SeedModeDerived,
		MasterSeed:    0,
	}
	res, err := RunTestsFromFileWithConfig(path, file, cfg)
	if err != nil {
		t.Fatalf("RunTestsFromFileWithConfig: %v", err)
	}
	if len(res.Tests) == 0 {
		t.Fatal("expected at least 1 failure test result for broken module")
	}
	if res.Tests[0].Module != "world/broken" {
		t.Errorf("compile failure module = %q, want %q", res.Tests[0].Module, "world/broken")
	}
}
