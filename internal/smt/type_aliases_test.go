package smt_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/core"
	"github.com/sunholo-data/ailang/internal/lexer"
	"github.com/sunholo-data/ailang/internal/parser"
	"github.com/sunholo-data/ailang/internal/smt"
	"github.com/sunholo-data/ailang/internal/types"
)

// Issue #2539: `ailang verify` skipped contracts over a record alias of an
// alias (`type P = { x: int }; type Q = P`) with `undeclared sort "Q"`.
// Alias chains (single-hop and multi-hop) must resolve to P's SMT sort.
func TestVerify_RecordAliasChains(t *testing.T) {
	src := `module test_record_alias_chains

type P = { x: int }
type Q = P
type R = Q

export pure func getP(p: P) -> int
  requires { p.x >= 0 }
  ensures { result >= 0 }
{
  p.x
}

export pure func getQ(q: Q) -> int
  requires { q.x >= 0 }
  ensures { result >= 0 }
{
  q.x
}

export pure func getR(r: R) -> int
  requires { r.x >= 0 }
  ensures { result >= 0 }
{
  r.x
}

export pure func passQToP(q: Q) -> int
  requires { q.x >= 0 }
  ensures { result == q.x }
{
  getP(q)
}

export pure func passRToQ(r: R) -> int
  requires { r.x >= 0 }
  ensures { result == r.x }
{
  getQ(r)
}

export pure func returnR(r: R) -> R
  ensures { result.x == r.x + 1 }
{
  { r | x: r.x + 1 }
}

export pure func badQ(q: Q) -> int
  requires { q.x >= 0 }
  ensures { result > 0 }
{
  q.x
}

export pure func badR(r: R) -> int
  requires { r.x >= 0 }
  ensures { result > 0 }
{
  r.x
}
`
	path := filepath.Join(t.TempDir(), "test_record_alias_chains.ail")
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	report, _ := verifySource(t, path, src)
	want := map[string]string{
		"getP":     "verified",
		"getQ":     "verified",
		"getR":     "verified",
		"passQToP": "verified",
		"passRToQ": "verified",
		"returnR":  "verified",
		"badQ":     "counterexample",
		"badR":     "counterexample",
	}
	for _, r := range report.Results {
		if w, ok := want[r.Function]; ok {
			delete(want, r.Function)
			if r.Status != w {
				t.Errorf("%s: status %q (%s), want %q", r.Function, r.Status, r.Reason, w)
			}
		}
	}
	for fn := range want {
		t.Errorf("%s: missing verification result", fn)
	}
}

func TestVerify_RecordAliasForwardAndNested(t *testing.T) {
	src := `module test_record_alias_nested

type R = Q
type Q = P
type P = { x: int }
type Wrap = { r: R }
type Box = MkBox(Q)

export pure func wrapX(w: Wrap) -> int
  requires { w.r.x >= 0 }
  ensures { result >= 0 }
{
  w.r.x
}

export pure func boxX(b: Box) -> int
  ensures { result >= 0 }
{
  match b {
    MkBox(q) => if q.x >= 0 then q.x else 0
  }
}
`
	path := filepath.Join(t.TempDir(), "test_record_alias_nested.ail")
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	report, _ := verifySource(t, path, src)
	want := map[string]string{
		"wrapX": "verified",
		"boxX":  "verified",
	}
	for _, r := range report.Results {
		if w, ok := want[r.Function]; ok {
			delete(want, r.Function)
			if r.Status != w {
				t.Errorf("%s: status %q (%s), want %q", r.Function, r.Status, r.Reason, w)
			}
		}
	}
	for fn := range want {
		t.Errorf("%s: missing verification result", fn)
	}
}

// Check SMT-LIB encoding directly: Q and R resolve to P's sort with no undeclared
// sort "Q" or "R" leaking into declarations or parameter signatures.
func TestEncode_RecordAliasChainResolvesToBaseSort(t *testing.T) {
	src := `module enc_alias
type P = { x: int }
type Q = P
type R = Q
export pure func f(q: Q, r: R) -> int
  requires { q.x >= 0 && r.x >= 0 }
  ensures { result >= 0 }
{
  q.x + r.x
}
`
	p := parser.New(lexer.New(src, "enc_alias.ail"))
	file := p.ParseFile()
	if len(p.Errors()) > 0 {
		t.Fatalf("parse errors: %v", p.Errors())
	}
	ext := smt.ExtractADTTypesWithRecords(file)
	if _, ok := ext.RecordAliases["P"]; !ok {
		t.Fatalf("expected P in RecordAliases, got %v", ext.RecordAliases)
	}
	if _, ok := ext.RecordAliases["Q"]; ok {
		t.Fatalf("expected Q to alias P rather than declare a separate record sort")
	}

	// Verify with SMT-LIB encoding directly via smt.Verify (which exercises
	// alias resolution in Verify's surfaceFuncs and callee tables) AND also
	// check EncodeFunction over resolved P types.
	res, err := smt.EncodeFunction("f",
		[]smt.FunctionParam{
			{Name: "q", Type: &types.TCon{Name: "P"}},
			{Name: "r", Type: &types.TCon{Name: "P"}},
		},
		&core.BinOp{
			Op:    "+",
			Left:  &core.RecordAccess{Record: &core.Var{Name: "q"}, Field: "x"},
			Right: &core.RecordAccess{Record: &core.Var{Name: "r"}, Field: "x"},
		},
		"Int",
		&core.DeclMeta{Name: "f"},
		ext.ADTTypes,
		smt.EncodeFunctionOpts{RecordTypeAliases: ext.RecordAliases},
	)
	if err != nil {
		t.Fatalf("EncodeFunction failed: %v", err)
	}
	script := res.SMTLib
	if !strings.Contains(script, "(declare-datatype P ") {
		t.Errorf("expected declaration of sort P, got:\n%s", script)
	}
	if strings.Contains(script, "(declare-const q Q)") || strings.Contains(script, "(declare-const r R)") {
		t.Errorf("expected q and r to use sort P, got:\n%s", script)
	}

	// Verify full Verify() pipeline does not skip with undeclared sort "Q" or "R".
	path := filepath.Join(t.TempDir(), "enc_alias.ail")
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	report, _ := verifySource(t, path, src)
	if len(report.Results) != 1 || report.Results[0].Status != "verified" {
		t.Fatalf("expected f verified, got %+v", report.Results)
	}
}
