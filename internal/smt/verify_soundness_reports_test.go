package smt_test

import (
	"os"
	"testing"

	"github.com/sunholo-data/ailang/internal/smt"
	"github.com/sunholo-data/ailang/internal/verification"
)

// verifyStatuses runs verify over source and returns each contracted
// function's status.
func verifyStatuses(t *testing.T, filename, source string) map[string]string {
	t.Helper()
	t.Chdir(t.TempDir()) // the loader resolves the module from the working directory
	if err := os.WriteFile(filename, []byte(source), 0o600); err != nil {
		t.Fatal(err)
	}
	report, _ := verifySource(t, filename, source)
	got := make(map[string]string)
	for _, r := range report.Results {
		if r.Status != "uncontracted" {
			got[r.Function] = r.Status + " " + r.Reason
		}
	}
	return got
}

func wantStatus(t *testing.T, got map[string]string, fn, status string) {
	t.Helper()
	s, ok := got[fn]
	if !ok {
		t.Fatalf("%s: no result in %v", fn, got)
	}
	if len(s) < len(status) || s[:len(status)] != status {
		t.Errorf("%s: got %q, want %s", fn, s, status)
	}
}

// #2741: substring(s, -1, 1) returns s's first character at runtime (the
// start is clamped to 0). The encoding took SMT-LIB's "" for a negative
// offset and proved `result == ""`.
func TestVerifySubstringNegativeStartIsTheRuntimeClamp(t *testing.T) {
	got := verifyStatuses(t, "seam.ail", `module seam

import std/string (substring, length)

export pure func headOrNothing(s: string) -> string
  requires { length(s) >= 1 }
  ensures { result == "" }
{
  substring(s, -1, 1)
}

export pure func headClamped(s: string) -> string
  requires { length(s) >= 1 }
  ensures { result == substring(s, 0, 1) }
{
  substring(s, -1, 1)
}
`)
	wantStatus(t, got, "headOrNothing", "counterexample")
	wantStatus(t, got, "headClamped", "verified")
}

// #2745: a negative end panicked at runtime while verify proved "". The
// runtime now clamps the end to 0, so the proof is about the function that runs.
func TestVerifySubstringNegativeEndIsEmpty(t *testing.T) {
	got := verifyStatuses(t, "neg1.ail", `module neg1

import std/string (substring)

export pure func emptyCut(s: string, b: int) -> string
  requires { b < 0 }
  ensures { result == "" }
{ substring(s, 0, b) }
`)
	wantStatus(t, got, "emptyCut", "verified")
}

// #2743: `b.quote` on a newtype-record ADT (`type Box = Box({quote: string})`)
// type-checks as a projection, but the encoder applied the record's selector to
// the Box sort and Z3 rejected the program. Two newtypes share the field x, a
// field named x must not be shadowed by the accessor's parameter, and a false
// contract must still be refuted, not proved vacuously.
func TestVerifyNewtypeRecordAccess(t *testing.T) {
	got := verifyStatuses(t, "nt.ail", `module nt

import std/string (length)

type Box = Box({ quote: string })
type Pt = Pt({ x: int, y: int })
type Px = Px({ x: int, tag: string })

export pure func mk(q: string) -> Option[Box]
  ensures { match result { Some(b) => length(b.quote) > 0, None => true } }
{
  if length(q) > 0 then Some(Box({ quote: q })) else None
}

export pure func sumPt(p: Pt) -> int
  ensures { result == p.x + p.y }
{ p.x + p.y }

export pure func wrongPt(p: Pt) -> int
  ensures { result == p.x }
{ p.x + p.y }

export pure func pxX(q: Px) -> int
  ensures { result == q.x }
{ q.x }

export pure func mkPtWrong(a: int) -> Pt
  ensures { result.x >= 0 }
{ Pt({ x: a, y: 0 }) }
`)
	for _, fn := range []string{"mk", "sumPt", "pxX"} {
		wantStatus(t, got, fn, "verified")
	}
	for _, fn := range []string{"wrongPt", "mkPtWrong"} {
		wantStatus(t, got, fn, "counterexample")
	}
}

// Found by TestVerifierAgreesWithVM. absInt and a division by -1 return the
// smallest int for the smallest int, and _list_extract starts at 0 for a negative
// offset; verify proved the opposite of each, the first two with no overflow
// warning and even under --int-model=int64.
func TestVerifyIntExtremesAndNegativeExtract(t *testing.T) {
	src := `module extremes

import std/math (absInt)

export pure func magnitude(a: int) -> int
  ensures { result >= 0 }
{ absInt(a) }

export pure func flip(a: int, d: int) -> int
  requires { a < 0, d == -1 }
  ensures { result > 0 }
{ a / d }

export pure func halve(a: int) -> int
  requires { a >= 0 }
  ensures { result <= a }
{ a / 2 }

export pure func cut(xs: [int]) -> [int]
  requires { xs == [1, 2, 3] }
  ensures { result == [] }
{ _list_extract(xs, 0 - 1, 2) }
`
	got := verifyStatuses(t, "extremes.ail", src)
	wantStatus(t, got, "cut", "counterexample")
	for model, want := range map[string]string{verification.IntModelUnbounded: "verified", verification.IntModelInt64: "counterexample"} {
		report, _ := verifySourceWith(t, "extremes.ail", src, smt.VerifyOptions{IntModel: model})
		for _, r := range report.Results {
			switch r.Function {
			case "magnitude", "flip":
				if r.Status != want || (want == "verified") != (len(r.Caveats) == 1 && r.Caveats[0].Kind == smt.CaveatIntOverflow) {
					t.Errorf("%s under %s: %s with caveats %v", r.Function, model, r.Status, r.Caveats)
				}
			case "halve":
				if r.Status != "verified" || len(r.Caveats) != 0 {
					t.Errorf("halve under %s: %s with caveats %v, want verified with none", model, r.Status, r.Caveats)
				}
			}
		}
	}
}
