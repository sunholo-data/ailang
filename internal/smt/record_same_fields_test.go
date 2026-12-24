package smt_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/smt"
)

// Issue #2933: when two loaded record types share the exact same field names
// and field types (e.g. PdfTextLayer in the verified module and
// PopplerTextLayer in an imported module), `ailang verify` nondeterministically
// picked the wrong record constructor (`mk_PopplerTextLayer` for a `PdfTextLayer`
// result) on ~12 of 30 runs, failing with a Z3 sort mismatch.
func TestVerify_SameFieldRecordTypesDeterministic(t *testing.T) {
	if !smt.Z3Available() {
		t.Skip("Z3 unavailable")
	}

	dir := t.TempDir()
	t.Chdir(dir)

	popplerSrc := `module pdf_poppler

export type PopplerTextLayer = {
  charCount: int,
  hasText: bool,
  pageCount: int
}

export pure func popplerEmpty() -> PopplerTextLayer {
  { charCount: 0, hasText: false, pageCount: 0 }
}

export pure func popplerChars(p: PopplerTextLayer) -> int {
  p.charCount
}
`
	if err := os.WriteFile(filepath.Join(dir, "pdf_poppler.ail"), []byte(popplerSrc), 0o600); err != nil {
		t.Fatal(err)
	}

	backendSrc := `module pdf_backend_external

import std/option (Option, Some, None)
import pdf_poppler (PopplerTextLayer, popplerEmpty, popplerChars)

export type PdfTextLayer = {
  charCount: int,
  hasText: bool,
  pageCount: int
}

export type ZTextLayer = {
  charCount: int,
  hasText: bool,
  pageCount: int
}

pure func pdfChars(p: PdfTextLayer) -> int {
  p.charCount
}

export pure func pdfTextLayerUnknown() -> PdfTextLayer
  ensures { result.charCount == 0 && result.hasText == false && result.pageCount == 0 }
{
  { charCount: 0, hasText: false, pageCount: 0 }
}

export pure func zTextLayerUnknown() -> ZTextLayer
  ensures { result.charCount == 0 && result.pageCount == 0 }
{
  { charCount: 0, hasText: false, pageCount: 0 }
}

export pure func pdfFromBranch(flag: bool) -> PdfTextLayer
  ensures { result.pageCount >= 0 }
{
  if flag then { charCount: 10, hasText: true, pageCount: 1 }
  else { charCount: 0, hasText: false, pageCount: 0 }
}

export pure func convertFromPoppler(p: PopplerTextLayer) -> PdfTextLayer
  requires { p.charCount >= 0 && p.pageCount >= 0 }
  ensures { result.charCount == p.charCount && result.pageCount == p.pageCount }
{
  { charCount: p.charCount, hasText: p.hasText, pageCount: p.pageCount }
}

export pure func convertToPoppler(p: PdfTextLayer) -> PopplerTextLayer
  requires { p.charCount >= 0 && p.pageCount >= 0 }
  ensures { result.charCount == p.charCount && result.pageCount == p.pageCount }
{
  { charCount: p.charCount, hasText: p.hasText, pageCount: p.pageCount }
}

export pure func matchBothRecordPatterns(a: PdfTextLayer, b: PopplerTextLayer) -> int
  requires { a.charCount >= 0 && b.charCount >= 0 }
  ensures { result == a.charCount + b.charCount }
{
  let ca = match a { { charCount: c, hasText: _, pageCount: _ } => c };
  let cb = match b { { charCount: c, hasText: _, pageCount: _ } => c };
  ca + cb
}

export pure func roundtripPopplerHelper() -> PdfTextLayer
  ensures { result.charCount == 0 }
{
  let p = popplerEmpty();
  { charCount: p.charCount, hasText: p.hasText, pageCount: p.pageCount }
}

export pure func localTypedLetsAndUpdates() -> int
  ensures { result == 15 }
{
  let a: PdfTextLayer = { charCount: 2, hasText: true, pageCount: 1 };
  let b: PopplerTextLayer = { charCount: 5, hasText: false, pageCount: 1 };
  let a2 = { a | charCount: 10 };
  a2.charCount + b.charCount
}

export pure func optionWrappedAndCallArgs(flag: bool) -> int
  ensures { result >= 13 }
{
  let opt: Option[PdfTextLayer] = if flag then Some({ charCount: 4, hasText: true, pageCount: 1 }) else None;
  let fromOpt = match opt {
    Some({ charCount: c, hasText: _, pageCount: _ }) => c,
    None => 0
  };
  fromOpt + pdfChars({ charCount: 9, hasText: true, pageCount: 1 }) + popplerChars({ charCount: 4, hasText: false, pageCount: 1 })
}
`
	backendPath := filepath.Join(dir, "pdf_backend_external.ail")
	if err := os.WriteFile(backendPath, []byte(backendSrc), 0o600); err != nil {
		t.Fatal(err)
	}

	const wantVerified = 9
	var firstScripts map[string]string
	for run := 0; run < 35; run++ {
		report, _ := verifySourceWith(t, backendPath, backendSrc, smt.VerifyOptions{Verbose: true})
		if report.Errors != 0 || report.Skipped != 0 || report.Counterexample != 0 {
			for _, r := range report.Results {
				if r.Status != "verified" {
					t.Logf("run %d: %s => status=%s reason=%s", run, r.Function, r.Status, r.Reason)
				}
			}
			t.Fatalf("run %d: expected all %d functions verified, got verified=%d skipped=%d errors=%d counterexample=%d",
				run, wantVerified, report.Verified, report.Skipped, report.Errors, report.Counterexample)
		}
		if report.Verified != wantVerified {
			t.Fatalf("run %d: verified = %d, want %d", run, report.Verified, wantVerified)
		}
		if firstScripts == nil {
			firstScripts = make(map[string]string, len(report.Results))
			for _, r := range report.Results {
				firstScripts[r.Function] = r.SMTLib
			}
		} else {
			for _, r := range report.Results {
				if r.SMTLib != firstScripts[r.Function] {
					t.Fatalf("run %d: nondeterministic SMT-LIB for %s:\n--- run 0 ---\n%s\n--- run %d ---\n%s",
						run, r.Function, firstScripts[r.Function], run, r.SMTLib)
				}
			}
		}
	}
}

func TestVerify_UntypedAmbiguousRecordLiteralSkipsDeterministically(t *testing.T) {
	if !smt.Z3Available() {
		t.Skip("Z3 unavailable")
	}

	src := `module ambiguous_untyped_record

export type LayerA = { charCount: int, hasText: bool }
export type LayerB = { charCount: int, hasText: bool }

export pure func untypedProjection() -> int
  ensures { result == 7 }
{
  let r = { charCount: 7, hasText: false };
  r.charCount
}
`
	path := filepath.Join(t.TempDir(), "ambiguous_untyped_record.ail")
	if err := os.WriteFile(path, []byte(src), 0o600); err != nil {
		t.Fatal(err)
	}

	var firstReason string
	for run := 0; run < 20; run++ {
		report, _ := verifySource(t, path, src)
		if report.Errors != 0 || report.Skipped != 1 || len(report.Results) != 1 {
			t.Fatalf("run %d: expected 1 deterministic skip and 0 errors, got %+v", run, report)
		}
		got := report.Results[0].Reason
		if !strings.Contains(got, "LayerA, LayerB") {
			t.Fatalf("run %d: expected sorted candidate list in skip reason, got %q", run, got)
		}
		if run == 0 {
			firstReason = got
		} else if got != firstReason {
			t.Fatalf("run %d: skip reason changed from %q to %q", run, firstReason, got)
		}
	}
}
