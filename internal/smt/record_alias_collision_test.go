package smt

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sunholo-data/ailang/internal/core"
	"github.com/sunholo-data/ailang/internal/pipeline"
	"github.com/sunholo-data/ailang/internal/types"
)

// TestVerifyIdenticalFieldRecordAliasesAcrossModules_Deterministic reproduces #2933:
// when an entry module and an imported module each declare a record type alias with
// identical fields (e.g. PdfTextLayer and PopplerTextLayer), Verify must deterministically
// construct each record literal with its own checked constructor (mk_PdfTextLayer),
// never picking mk_PopplerTextLayer via Go map iteration over field sets.
func TestVerifyIdenticalFieldRecordAliasesAcrossModules_Deterministic(t *testing.T) {
	if !Z3Available() {
		t.Skip("Z3 unavailable")
	}

	dir := t.TempDir()
	t.Chdir(dir)

	popplerSrc := `module poppler

export type PopplerTextLayer = { chars: int, ok: bool, pages: int }

export pure func popplerEmpty() -> PopplerTextLayer {
  { chars: 0, ok: false, pages: 0 }
}
`
	entrySrc := `module pdf_backend_external
import poppler (popplerEmpty)

export type PdfTextLayer = { chars: int, ok: bool, pages: int }

export pure func pdfTextLayerUnknown() -> PdfTextLayer
  ensures { result.chars == 0 && result.pages == 0 && result.ok == false }
{
  { chars: 0, ok: false, pages: 0 }
}

export pure func pdfTextLayerFromPoppler() -> PdfTextLayer
  ensures { result.chars == 0 && result.pages == 0 }
{
  let p = popplerEmpty();
  { chars: p.chars, ok: p.ok, pages: p.pages }
}
`
	if err := os.WriteFile(filepath.Join(dir, "poppler.ail"), []byte(popplerSrc), 0600); err != nil {
		t.Fatal(err)
	}
	entryFile := filepath.Join(dir, "pdf_backend_external.ail")
	if err := os.WriteFile(entryFile, []byte(entrySrc), 0600); err != nil {
		t.Fatal(err)
	}

	r, err := pipeline.Run(pipeline.Config{DryLink: true, RelaxModules: true}, pipeline.Source{
		Filename: entryFile,
		Code:     entrySrc,
	})
	if err != nil {
		t.Fatalf("pipeline.Run error: %v", err)
	}
	if len(r.Errors) > 0 {
		t.Fatalf("pipeline errors: %v", r.Errors)
	}

	modules := make(map[string]VerifyModule)
	for path, mod := range r.Modules {
		if mod != nil {
			ti, _ := mod.CoreTI.(types.CoreTypeInfo)
			modules[path] = VerifyModule{File: mod.File, Core: mod.Core, CoreTI: ti}
		}
	}

	var firstScripts []string
	for run := 0; run < 30; run++ {
		report := Verify(r.Artifacts.Core, r.Artifacts.AST, modules, VerifyOptions{
			CoreTI:  r.Artifacts.CoreTI,
			Timeout: 2 * time.Second,
			Verbose: true,
		})
		if report.Verified != 2 || report.Errors != 0 || report.Skipped != 0 {
			for _, res := range report.Results {
				t.Logf("run %d result %s: status=%s reason=%s\n%s", run, res.Function, res.Status, res.Reason, res.SMTLib)
			}
			t.Fatalf("run %d: got verified=%d errors=%d skipped=%d, want verified=2 errors=0 skipped=0",
				run, report.Verified, report.Errors, report.Skipped)
		}
		scripts := make([]string, 0, len(report.Results))
		for _, res := range report.Results {
			if res.Function == "pdfTextLayerUnknown" && !strings.Contains(res.SMTLib, "(mk_PdfTextLayer ") {
				t.Fatalf("run %d: pdfTextLayerUnknown missing mk_PdfTextLayer:\n%s", run, res.SMTLib)
			}
			scripts = append(scripts, res.SMTLib)
		}
		if run == 0 {
			firstScripts = scripts
		} else {
			for i := range scripts {
				if scripts[i] != firstScripts[i] {
					t.Fatalf("run %d script[%d] differs from run 0:\n--- run 0 ---\n%s\n--- run %d ---\n%s",
						run, i, firstScripts[i], run, scripts[i])
				}
			}
		}
	}
}

// TestVerifyIdenticalFieldRecordAliasesSameModule_Deterministic verifies that two
// record aliases with identical fields declared in the same module (including
// let-bound record literals, conversions between the two types, and parametric ADT
// constructors) encode with each literal's checked record constructor on every run.
func TestVerifyIdenticalFieldRecordAliasesSameModule_Deterministic(t *testing.T) {
	if !Z3Available() {
		t.Skip("Z3 unavailable")
	}

	dir := t.TempDir()
	t.Chdir(dir)

	src := `module same_mod_records
import std/option (Option, Some, None)

export type PdfTextLayer = { chars: int, ok: bool, pages: int }
export type PopplerTextLayer = { chars: int, ok: bool, pages: int }

export pure func makePdf(n: int) -> PdfTextLayer
  requires { n >= 0 }
  ensures { result.chars == n }
{
  { chars: n, ok: n > 0, pages: 1 }
}

export pure func convertLayer(p: PopplerTextLayer) -> PdfTextLayer
  ensures { result.chars == p.chars && result.pages == p.pages }
{
  let out = { chars: p.chars, ok: p.ok, pages: p.pages };
  out
}

export pure func wrapPdf(n: int) -> Option[PdfTextLayer]
  ensures { match result { Some(l) => l.chars == n, None => false } }
{
  Some({ chars: n, ok: true, pages: 1 })
}

export pure func sumPattern(a: PdfTextLayer, b: PopplerTextLayer) -> int
  ensures { result == a.chars + b.chars }
{
  let ca = match a { { chars, ok, pages } => chars };
  let cb = match b { { chars, ok, pages } => chars };
  ca + cb
}
`
	f := filepath.Join(dir, "same_mod_records.ail")
	if err := os.WriteFile(f, []byte(src), 0600); err != nil {
		t.Fatal(err)
	}

	r, err := pipeline.Run(pipeline.Config{DryLink: true, RelaxModules: true}, pipeline.Source{
		Filename: f,
		Code:     src,
	})
	if err != nil {
		t.Fatalf("pipeline.Run error: %v", err)
	}
	if len(r.Errors) > 0 {
		t.Fatalf("pipeline errors: %v", r.Errors)
	}

	modules := make(map[string]VerifyModule)
	for path, mod := range r.Modules {
		if mod != nil {
			ti, _ := mod.CoreTI.(types.CoreTypeInfo)
			modules[path] = VerifyModule{File: mod.File, Core: mod.Core, CoreTI: ti}
		}
	}

	var firstScripts []string
	for run := 0; run < 20; run++ {
		report := Verify(r.Artifacts.Core, r.Artifacts.AST, modules, VerifyOptions{
			CoreTI:  r.Artifacts.CoreTI,
			Timeout: 2 * time.Second,
			Verbose: true,
		})
		if report.Verified != 4 || report.Errors != 0 || report.Skipped != 0 {
			for _, res := range report.Results {
				t.Logf("run %d result %s: status=%s reason=%s\n%s", run, res.Function, res.Status, res.Reason, res.SMTLib)
			}
			t.Fatalf("run %d: got verified=%d errors=%d skipped=%d, want verified=4 errors=0 skipped=0",
				run, report.Verified, report.Errors, report.Skipped)
		}
		scripts := make([]string, 0, len(report.Results))
		for _, res := range report.Results {
			scripts = append(scripts, res.SMTLib)
		}
		if run == 0 {
			firstScripts = scripts
		} else {
			for i := range scripts {
				if scripts[i] != firstScripts[i] {
					t.Fatalf("run %d script[%d] differs from run 0", run, i)
				}
			}
		}
	}
}

// TestFilterSMTInputsForFunction_CollidingRecordAliasesDeterministic runs without Z3
// and verifies that demand-closure seeding never depends on Go map iteration order
// when multiple record aliases share the same field set.
func TestFilterSMTInputsForFunction_CollidingRecordAliasesDeterministic(t *testing.T) {
	body := &core.Record{
		Fields: map[string]core.CoreExpr{
			"chars": &core.Lit{Kind: core.IntLit, Value: int64(0)},
			"ok":    &core.Lit{Kind: core.BoolLit, Value: false},
			"pages": &core.Lit{Kind: core.IntLit, Value: int64(0)},
		},
	}
	recFields := map[string]types.Type{
		"chars": &types.TCon{Name: "int"},
		"ok":    &types.TCon{Name: "bool"},
		"pages": &types.TCon{Name: "int"},
	}
	aliases := map[string]*types.TRecord{
		"PdfTextLayer":     {Fields: recFields, TypeName: "PdfTextLayer"},
		"PopplerTextLayer": {Fields: recFields, TypeName: "PopplerTextLayer"},
	}

	var firstKeys string
	for i := 0; i < 50; i++ {
		_, gotAliases, _ := FilterSMTInputsForFunction(nil, "PdfTextLayer", body, nil, aliases, nil)
		var keys []string
		for k := range gotAliases {
			keys = append(keys, k)
		}
		// Sort keys for canonical set comparison across runs.
		if len(keys) == 2 && keys[0] > keys[1] {
			keys[0], keys[1] = keys[1], keys[0]
		}
		joined := strings.Join(keys, ",")
		if i == 0 {
			firstKeys = joined
		} else if joined != firstKeys {
			t.Fatalf("iteration %d: FilterSMTInputsForFunction returned aliases %q, run 0 returned %q", i, joined, firstKeys)
		}
	}
}
