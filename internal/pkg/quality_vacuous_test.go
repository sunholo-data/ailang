package pkg

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAuditVacuousContractsSource_DetectsVacuousPatterns(t *testing.T) {
	cases := []struct {
		name    string
		src     string
		wantFn  string
		wantSub string
	}{
		{
			name: "bare true",
			src: `module demo/v
export pure func f(x: int) -> int
  ensures { true }
= x + 1
`,
			wantFn:  "f",
			wantSub: "bare true",
		},
		{
			name: "result equals result",
			src: `module demo/v
export pure func refl(x: int) -> int
  ensures { result == result }
= x
`,
			wantFn:  "refl",
			wantSub: "reflexive equality",
		},
		{
			name: "length(result) >= 0",
			src: `module demo/v
export pure func items(xs: [int]) -> [int]
  ensures { length(result) >= 0 }
= xs
`,
			wantFn:  "items",
			wantSub: "always-true length bound",
		},
		{
			name: "listLen(result) >= 0",
			src: `module demo/v
export pure func items(xs: [int]) -> [int]
  ensures { listLen(result) >= 0 }
= xs
`,
			wantFn:  "items",
			wantSub: "always-true length bound",
		},
		{
			name: "strLen(result) >= 0",
			src: `module demo/v
export pure func label(x: string) -> string
  ensures { strLen(result) >= 0 }
= x
`,
			wantFn:  "label",
			wantSub: "always-true length bound",
		},
		{
			name: "len(result) >= 0",
			src: `module demo/v
export pure func slice(xs: [int]) -> [int]
  ensures { len(result) >= 0 }
= xs
`,
			wantFn:  "slice",
			wantSub: "always-true length bound",
		},
		{
			name: "reversed 0 <= length(result)",
			src: `module demo/v
export pure func items(xs: [int]) -> [int]
  ensures { 0 <= length(result) }
= xs
`,
			wantFn:  "items",
			wantSub: "always-true length bound",
		},
		{
			name: "length(result) > -1",
			src: `module demo/v
export pure func items(xs: [int]) -> [int]
  ensures { length(result) > -1 }
= xs
`,
			wantFn:  "items",
			wantSub: "always-true length bound",
		},
		{
			name: "module qualified length",
			src: `module demo/v
import std/list as L
export pure func items(xs: [int]) -> [int]
  ensures { L.length(result) >= 0 }
= xs
`,
			wantFn:  "items",
			wantSub: "always-true length bound",
		},
		{
			name: "Ok(_) => true and Err(_) => true",
			src: `module demo/v
export pure func parse(s: string) -> Result[int, string]
  ensures { match result { Ok(_) => true, Err(_) => true } }
= Ok(0)
`,
			wantFn:  "parse",
			wantSub: "Ok(_) => true",
		},
		{
			name: "Ok(_) => true and Err(e) => strLen(e) >= 0",
			src: `module demo/v
export pure func parse(s: string) -> Result[int, string]
  ensures { match result { Ok(_) => true, Err(e) => strLen(e) >= 0 } }
= Ok(0)
`,
			wantFn:  "parse",
			wantSub: "Ok(_) => true",
		},
		{
			name: "conjunction of two vacuous predicates",
			src: `module demo/v
export pure func f(x: int) -> int
  ensures { result == result && true }
= x
`,
			wantFn:  "f",
			wantSub: "all conjuncts vacuous",
		},
		{
			name: "disjunction with vacuous branch",
			src: `module demo/v
export pure func f(x: int) -> int
  ensures { x > 0 || true }
= x
`,
			wantFn:  "f",
			wantSub: "tautological disjunction",
		},
		{
			name: "negation of false",
			src: `module demo/v
export pure func f(x: int) -> int
  ensures { not(false) }
= x
`,
			wantFn:  "f",
			wantSub: "negation of false",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			findings := AuditVacuousContractsSource("demo.ail", []byte(tc.src))
			if len(findings) != 1 {
				t.Fatalf("got %d finding(s) %+v, want 1", len(findings), findings)
			}
			got := findings[0]
			if got.File != "demo.ail" || got.Line == 0 || got.Function != tc.wantFn {
				t.Errorf("finding header = %+v, want demo.ail:<line> %s", got, tc.wantFn)
			}
			if !strings.Contains(got.Reason, tc.wantSub) {
				t.Errorf("reason = %q, want substring %q", got.Reason, tc.wantSub)
			}
		})
	}
}

func TestAuditVacuousContractsSource_AllowsMeaningfulContracts(t *testing.T) {
	cases := []struct {
		name string
		src  string
	}{
		{
			name: "length upper bound",
			src: `module demo/ok
export pure func take(p: [int]) -> [int]
  ensures { length(result) <= length(p) }
= p
`,
		},
		{
			name: "vacuous conjunct paired with real bound",
			src: `module demo/ok
export pure func take(p: [int]) -> [int]
  ensures { length(result) >= 0 && length(result) <= length(p) }
= p
`,
		},
		{
			name: "meaningful Ok postcondition",
			src: `module demo/ok
export pure func parsePos(s: string) -> Result[int, string]
  ensures { match result { Ok(v) => v >= 0, Err(_) => true } }
= Ok(1)
`,
		},
		{
			name: "Ok(_) => true with Err(_) => false asserts totality",
			src: `module demo/ok
export pure func alwaysOk(x: int) -> Result[int, string]
  ensures { match result { Ok(_) => true, Err(_) => false } }
= Ok(x)
`,
		},
		{
			name: "non-exported helper ignored",
			src: `module demo/ok
pure func helper(x: int) -> int
  ensures { true }
= x
`,
		},
		{
			name: "unparseable source yields no spurious findings",
			src:  `module demo/broken export func (`,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if findings := AuditVacuousContractsSource("ok.ail", []byte(tc.src)); len(findings) != 0 {
				t.Fatalf("unexpected vacuous findings: %+v", findings)
			}
		})
	}
}

func TestAuditVacuousContractsDir_SkipsTestsAndSmoke(t *testing.T) {
	dir := t.TempDir()
	good := `module demo/a
export pure func bound(p: [int]) -> [int]
  ensures { length(result) <= length(p) }
= p
`
	bad := `module demo/b
export pure func nope(xs: [int]) -> [int]
  ensures { length(result) >= 0 }
= xs
`
	testFile := `module demo/b_test
export pure func ignored(xs: [int]) -> [int]
  ensures { true }
= xs
`
	if err := os.WriteFile(filepath.Join(dir, "a.ail"), []byte(good), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "b.ail"), []byte(bad), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "b_test.ail"), []byte(testFile), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, SmokeFile), []byte(testFile), 0o644); err != nil {
		t.Fatal(err)
	}
	findings, err := AuditVacuousContractsDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(findings) != 1 || findings[0].File != "b.ail" || findings[0].Function != "nope" {
		t.Fatalf("findings = %+v, want single b.ail nope", findings)
	}
}
