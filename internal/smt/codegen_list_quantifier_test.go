package smt_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/sunholo-data/ailang/internal/smt"
	"github.com/sunholo-data/ailang/internal/verification"
)

func TestListQuantifiersAllAny(t *testing.T) {
	src := `module list_quantifiers
import std/list (all, any, length, map)

type Entry = { active: bool, score: int }

pure func isPos(x: int) -> bool = x > 0

-- Motivating contract from M-VERIFY-LIST-QUANTIFIERS-ALL-ANY
export func isRepealed(selfInForce: bool, basis: [bool]) -> bool ! {}
ensures { result == (selfInForce && basis != [] && all(\g. g, basis)) } {
  selfInForce && basis != [] && all(\g. g, basis)
}

-- Mutated body: missing basis != [] guard -> direct counterexample
export func isRepealedMissingEmptyGuard(selfInForce: bool, basis: [bool]) -> bool ! {}
ensures { result == (selfInForce && basis != [] && all(\g. g, basis)) } {
  selfInForce && all(\g. g, basis)
}

-- Mutated body: negated all -> direct counterexample
export func isRepealedNegated(selfInForce: bool, basis: [bool]) -> bool ! {}
ensures { result == (selfInForce && basis != [] && all(\g. g, basis)) } {
  selfInForce && basis != [] && !all(\g. g, basis)
}

-- Composition with length(basis) > 0
export func isRepealedLen(selfInForce: bool, basis: [bool]) -> bool ! {}
ensures { result == (selfInForce && length(basis) > 0 && all(\g. g, basis)) } {
  selfInForce && basis != [] && all(\g. g, basis)
}

-- Unbounded [int] quantifiers
export func allPositive(xs: [int]) -> bool ! {}
requires { all(\x. x > 0, xs) }
ensures { result == true } {
  all(\x. x >= 1, xs)
}

export func allPositiveFalse(xs: [int]) -> bool ! {}
requires { all(\x. x >= 0, xs) }
ensures { result == true } {
  all(\x. x > 0, xs)
}

export func anyPositive(xs: [int]) -> bool ! {}
requires { any(\x. x > 0, xs) }
ensures { result == true } {
  any(\x. x >= 1, xs)
}

export func anyPositiveFalse(xs: [int]) -> bool ! {}
ensures { result == true } {
  any(\x. x > 0, xs)
}

export func anyZeroImpliesNotAllPos(xs: [int]) -> bool ! {}
requires { any(\x. x == 0, xs) }
ensures { result == false } {
  all(\x. x > 0, xs)
}

-- De Morgan duality holds for lists of arbitrary length
export func deMorganAllAny(xs: [int]) -> bool ! {}
ensures { result == true } {
  all(\x. x > 0, xs) == !any(\x. x <= 0, xs)
}

-- Empty list vacuity: all(p, []) == true, any(p, []) == false
export func emptyAllInt() -> bool ! {}
ensures { result == true } {
  all(\x. x > 0, [])
}

export func emptyAnyInt() -> bool ! {}
ensures { result == false } {
  any(\x. x > 0, [])
}

export func emptyAllBool() -> bool ! {}
ensures { result == true } {
  all(\g. g, [])
}

export func emptyAnyBool() -> bool ! {}
ensures { result == false } {
  any(\g. g, [])
}

-- False contracts on empty list must refute (never verified)
export func emptyAllFalse() -> bool ! {}
ensures { result == false } {
  all(\x. x > 0, [])
}

export func emptyAnyFalse() -> bool ! {}
ensures { result == true } {
  any(\x. x > 0, [])
}

-- Record lists
export func allActiveOk(es: [Entry]) -> bool ! {}
requires { all(\e. e.active && e.score > 0, es) }
ensures { result == true } {
  all(\e. e.active, es)
}

export func anyHighScoreFalse(es: [Entry]) -> bool ! {}
requires { all(\e. e.score <= 10, es) }
ensures { result == true } {
  any(\e. e.score > 10, es)
}

export func emptyAllRecord(es: [Entry]) -> bool ! {}
requires { length(es) == 0 }
ensures { result == true } {
  all(\e. e.active, es)
}

-- Nested all/any with same-named binder \x (no binder capture)
export func nestedSameBinder(matrix: [[int]]) -> bool ! {}
requires { all(\x. all(\x. x > 0, x), matrix) }
ensures { result == true } {
  all(\x. all(\x. x >= 1, x), matrix)
}

export func nestedSameBinderTwoLists(xs: [int], ys: [int]) -> bool ! {}
requires { length(xs) > 0, all(\x. any(\x. x > 0, ys), xs) }
ensures { result == true } {
  any(\y. y > 0, ys)
}

export func nestedSameBinderTwoListsFalse(xs: [int], ys: [int]) -> bool ! {}
requires { length(xs) > 0, all(\x. any(\x. x >= 0, ys), xs) }
ensures { result == true } {
  all(\y. y > 0, ys)
}

-- Outer parameter capture
export func allAboveLo(xs: [int], lo: int) -> bool ! {}
requires { all(\x. x > lo, xs) }
ensures { result == true } {
  all(\x. x >= lo, xs)
}

-- Named pure function predicate
export func allNamedPos(xs: [int]) -> bool ! {}
requires { all(isPos, xs) }
ensures { result == true } {
  all(\x. x > 0, xs)
}

export func allNamedPosFalse(xs: [int]) -> bool ! {}
ensures { result == true } {
  all(isPos, xs)
}

-- Non-literal function parameter must skip cleanly (no silent unsoundness)
export func allParamSkipped(pred: int -> bool, xs: [int]) -> bool ! {}
ensures { result == true } {
  all(pred, xs)
}

-- Composing all with map (map is bounded-specialized, all quantifies over its result)
export func allAfterMap(xs: [int]) -> bool ! {}
requires { length(xs) <= 2, all(\x. x >= 0, xs) }
ensures { result == true } {
  all(\x. x > 0, map(\y. y + 1, xs))
}
`

	path := filepath.Join(t.TempDir(), "list_quantifiers.ail")
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	report, _ := verifySource(t, path, src)

	want := map[string]string{
		"isRepealed":                    "verified",
		"isRepealedMissingEmptyGuard":   "counterexample",
		"isRepealedNegated":             "counterexample",
		"isRepealedLen":                 "verified",
		"allPositive":                   "verified",
		"allPositiveFalse":              "counterexample",
		"anyPositive":                   "verified",
		"anyPositiveFalse":              "counterexample",
		"anyZeroImpliesNotAllPos":       "verified",
		"deMorganAllAny":                "verified",
		"emptyAllInt":                   "verified",
		"emptyAnyInt":                   "verified",
		"emptyAllBool":                  "verified",
		"emptyAnyBool":                  "verified",
		"emptyAllRecord":                "verified",
		"emptyAllFalse":                 "counterexample",
		"emptyAnyFalse":                 "counterexample",
		"allActiveOk":                   "verified",
		"anyHighScoreFalse":             "counterexample",
		"nestedSameBinder":              "verified",
		"nestedSameBinderTwoLists":      "verified",
		"nestedSameBinderTwoListsFalse": "counterexample",
		"allAboveLo":                    "verified",
		"allNamedPos":                   "verified",
		"allNamedPosFalse":              "counterexample",
		"allParamSkipped":               "skipped",
		"allAfterMap":                   "verified",
	}

	got := make(map[string]smt.VerifyResult, len(report.Results))
	for _, r := range report.Results {
		got[r.Function] = r
	}

	for fn, wantStatus := range want {
		r, ok := got[fn]
		if !ok {
			t.Errorf("%s: missing result", fn)
			continue
		}
		if r.Status != wantStatus {
			t.Errorf("%s: status %q (reason: %s), want %q", fn, r.Status, r.Reason, wantStatus)
		}
		// Every verified direct-quantifier proof (except allAfterMap which uses map)
		// must be exact (BoundedDepth == 0).
		if wantStatus == "verified" && fn != "allAfterMap" && r.BoundedDepth != 0 {
			t.Errorf("%s: expected exact unbounded proof (BoundedDepth == 0), got %d", fn, r.BoundedDepth)
		}
	}
}

func TestListQuantifiersBV64(t *testing.T) {
	src := `module list_quantifiers_bv64
import std/list (all, any)

export func allNonNegBV(xs: [int]) -> bool ! {}
requires { all(\x. x > 0, xs) }
ensures { result == true } {
  all(\x. x >= 1, xs)
}

export func anyPosBVFalse(xs: [int]) -> bool ! {}
ensures { result == true } {
  any(\x. x > 0, xs)
}
`
	path := filepath.Join(t.TempDir(), "list_quantifiers_bv64.ail")
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	report, _ := verifySourceWith(t, path, src, smt.VerifyOptions{
		IntModel: verification.IntModelInt64,
	})
	want := map[string]string{
		"allNonNegBV":   "verified",
		"anyPosBVFalse": "counterexample",
	}
	for _, r := range report.Results {
		if w, ok := want[r.Function]; ok {
			delete(want, r.Function)
			if r.Status != w {
				t.Errorf("%s (bv64): status %q (%s), want %q", r.Function, r.Status, r.Reason, w)
			}
		}
	}
	for fn := range want {
		t.Errorf("%s (bv64): missing result", fn)
	}
}
