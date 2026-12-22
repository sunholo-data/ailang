package smt_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/smt"
)

// Tuples are the built-in datatypes TupleN (tuple_sorts.go). Every function
// here was skipped before ("tuple expressions cannot be encoded"); the false
// contracts are refuted, not proved.
func TestTupleSorts(t *testing.T) {
	path := filepath.Join("testdata", "tuples", "tuples.ail")
	src, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	report, _ := verifySource(t, path, string(src))
	want := map[string]string{
		"swap": "verified", "swapBad": "counterexample", "third": "verified",
		"emptyFirst": "verified", "classify": "verified", "classifyBad": "counterexample",
		"someSum": "verified", "firstKey": "verified", "sumPair": "verified",
		"pairEq": "verified", "pairEqBad": "counterexample", "viaSplit": "verified",
		"sameLiteral": "verified", "edgeSum": "verified",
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
		t.Errorf("%s: no result", fn)
	}
}

// Unit is the 0-tuple Tuple0: a Result[(), E] helper, a unit-returning helper
// and a unit parameter encode (each was skipped before).
func TestUnitSort(t *testing.T) {
	path := filepath.Join("testdata", "tuples", "unit.ail")
	src, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	// Depth 2, as the CLI: zeroRec is unrolled.
	report, _ := verifySourceWith(t, path, string(src), smt.VerifyOptions{RecursiveDepth: 2})
	want := map[string]string{"stoppedCase": "verified", "stoppedBad": "counterexample", "throughNoop": "verified", "unitParamBad": "counterexample", "zeroRec": "verified"}
	for _, r := range report.Results {
		if w, ok := want[r.Function]; ok {
			delete(want, r.Function)
			if r.Status != w {
				t.Errorf("%s: status %q (%s), want %q", r.Function, r.Status, r.Reason, w)
			}
		}
	}
	for fn := range want {
		t.Errorf("%s: no result", fn)
	}
}

// A declared type named like a tuple datatype keeps its name; a function that
// needs that sort is skipped, never encoded over the wrong datatype.
func TestTupleSortShadowed(t *testing.T) {
	path := filepath.Join("testdata", "tuples", "shadow.ail")
	src, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	report, _ := verifySource(t, path, string(src))
	got := map[string]string{}
	for _, r := range report.Results {
		got[r.Function] = r.Status
		if r.Function == "fst" && !strings.Contains(r.Reason, "shadows the verifier's datatype for 2-tuples") {
			t.Errorf("fst: reason %q does not name the shadowed tuple sort", r.Reason)
		}
		if r.Function == "unitArg" && !strings.Contains(r.Reason, "shadows the verifier's datatype for unit, ()") {
			t.Errorf("unitArg: reason %q does not name the shadowed unit sort", r.Reason)
		}
	}
	if got["fst"] != "skipped" || got["unitArg"] != "skipped" || got["plain"] != "verified" {
		t.Errorf("statuses %v, want fst and unitArg skipped, plain verified", got)
	}
}

// Regression for #2875: when multiple distinct TupleN sorts exist in the same
// SMT closure (e.g. MdParseState carrying [(string, string)] and [(int, int)]
// alongside a helper constructing (Option[HtmlLayoutItem], Option[HtmlLayoutItem])),
// Z3 4.16+ rejects unqualified mk_TupleN as an ambiguous constant reference.
func TestTupleMultipleSortsDisambiguated(t *testing.T) {
	src := `module multi_tuple
import std/list (nth)
import std/option (Option, Some, None)

export type HtmlLayoutItem = Heading(string) | Para(string)
export type MdParseState = MdParseState([(string, string)], [(int, int)])

func htmlLayoutStartsAt(items: [HtmlLayoutItem], i: int) -> bool {
  match (nth(items, i), nth(items, i + 1)) {
    (Some(_), Some(_)) => true,
    _ => false
  }
}

export pure func parseLike(st: MdParseState, items: [HtmlLayoutItem], i: int) -> bool
  requires { i < 0 }
  ensures { result == false }
{
  match st {
    MdParseState(_, _) => htmlLayoutStartsAt(items, i)
  }
}

export pure func multiTupleBad(st: MdParseState, p: (int, string)) -> int
  ensures { match p { (n, _) => result == n + 1 } }
{
  let flagPair = (1, true);
  match st {
    MdParseState(_, _) => match flagPair { (_, _) => match p { (n, _) => n } }
  }
}

export pure func unrollMultiTuple(st: MdParseState, n: int) -> (int, bool)
  requires { n >= 0 && n <= 1 }
  ensures { match result { (k, _) => k == n } }
{
  match st {
    MdParseState(_, _) =>
      if n <= 0 then (0, true)
      else (match unrollMultiTuple(st, n - 1) { (k, _) => k + 1 }, false)
  }
}
`
	f := filepath.Join(t.TempDir(), "multi_tuple.ail")
	if err := os.WriteFile(f, []byte(src), 0600); err != nil {
		t.Fatal(err)
	}
	report, _ := verifySourceWith(t, f, src, smt.VerifyOptions{RecursiveDepth: 2, Verbose: true})
	want := map[string]string{
		"parseLike":        "verified",
		"multiTupleBad":    "counterexample",
		"unrollMultiTuple": "verified",
	}
	for _, r := range report.Results {
		w, ok := want[r.Function]
		if !ok {
			continue
		}
		delete(want, r.Function)
		if r.Status != w {
			t.Errorf("%s: status %q (reason: %s), want %q", r.Function, r.Status, r.Reason, w)
		}
		if r.Function == "parseLike" && !strings.Contains(r.SMTLib, "((as mk_Tuple2 (Tuple2 (Option HtmlLayoutItem) (Option HtmlLayoutItem)))") {
			t.Errorf("parseLike SMT-LIB missing sort-qualified mk_Tuple2")
		}
		if r.Function == "multiTupleBad" && r.Status == "counterexample" {
			foundP := false
			for _, b := range r.Model {
				if b.Name == "p" {
					foundP = true
					if !strings.HasPrefix(b.Value, "(") || !strings.HasSuffix(b.Value, ")") {
						t.Errorf("multiTupleBad model binding p = %q, want formatted tuple", b.Value)
					}
				}
			}
			if !foundP {
				t.Errorf("multiTupleBad model missing parameter p: %+v", r.Model)
			}
		}
	}
	for fn := range want {
		t.Errorf("%s: no result", fn)
	}
}
