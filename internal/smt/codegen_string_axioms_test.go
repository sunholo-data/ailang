package smt_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/sunholo-data/ailang/internal/ast"
	"github.com/sunholo-data/ailang/internal/smt"
)

func writeTempAIL(t *testing.T, name, src string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte(src), 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

// TestStringAxioms_ExhaustiveUnicodeSoundness verifies every emitted axiom
// against Go's runtime semantics over all valid Unicode code points 0..0x10FFFF.
func TestStringAxioms_ExhaustiveUnicodeSoundness(t *testing.T) {
	if strings.ToLower("") != "" || strings.ToUpper("") != "" || strings.TrimSpace("") != "" {
		t.Fatal("empty-string identity violated")
	}

	for r := rune(0); r <= 0x10FFFF; r++ {
		if !utf8.ValidRune(r) {
			continue
		}
		s := string(r)
		lo := strings.ToLower(s)
		up := strings.ToUpper(s)

		// 1:1 rune-length preservation
		if utf8.RuneCountInString(lo) != 1 {
			t.Fatalf("ToLower(%U) changed rune length: got %d", r, utf8.RuneCountInString(lo))
		}
		if utf8.RuneCountInString(up) != 1 {
			t.Fatalf("ToUpper(%U) changed rune length: got %d", r, utf8.RuneCountInString(up))
		}

		// Same-function idempotence
		if strings.ToLower(lo) != lo {
			t.Fatalf("ToLower not idempotent at %U: %q -> %q -> %q", r, s, lo, strings.ToLower(lo))
		}
		if strings.ToUpper(up) != up {
			t.Fatalf("ToUpper not idempotent at %U: %q -> %q -> %q", r, s, up, strings.ToUpper(up))
		}

		// Non-case-inversion: ToLower never outputs ASCII 'A'..'Z' (65..90),
		// and ToUpper never outputs ASCII 'a'..'z' (97..122).
		loRune, _ := utf8.DecodeRuneInString(lo)
		if loRune >= 65 && loRune <= 90 {
			t.Fatalf("ToLower(%U) returned ASCII uppercase %U", r, loRune)
		}
		upRune, _ := utf8.DecodeRuneInString(up)
		if upRune >= 97 && upRune <= 122 {
			t.Fatalf("ToUpper(%U) returned ASCII lowercase %U", r, upRune)
		}

		// TrimSpace idempotence
		tr := strings.TrimSpace(s)
		if strings.TrimSpace(tr) != tr {
			t.Fatalf("TrimSpace not idempotent at %U", r)
		}

		// Exact ASCII [0..127] single-character mapping
		if r >= 0 && r <= 127 {
			wantLo := r
			if r >= 65 && r <= 90 {
				wantLo = r + 32
			}
			if lo != string(wantLo) {
				t.Fatalf("ASCII ToLower(%U) = %q, want %q", r, lo, string(wantLo))
			}

			wantUp := r
			if r >= 97 && r <= 122 {
				wantUp = r - 32
			}
			if up != string(wantUp) {
				t.Fatalf("ASCII ToUpper(%U) = %q, want %q", r, up, string(wantUp))
			}
		}
	}

	// Pointwise charAt commutation on multi-rune strings including non-ASCII.
	samples := []string{"", "AbZ09!", "Héllo ſİß 123", "\u017F\u0130\u212A"}
	for _, s := range samples {
		inRunes := []rune(s)
		loRunes := []rune(strings.ToLower(s))
		upRunes := []rune(strings.ToUpper(s))
		if len(loRunes) != len(inRunes) || len(upRunes) != len(inRunes) {
			t.Fatalf("length mismatch on %q", s)
		}
		for i, r := range inRunes {
			if string(loRunes[i]) != strings.ToLower(string(r)) {
				t.Fatalf("ToLower charAt commutation failed on %q[%d]", s, i)
			}
			if string(upRunes[i]) != strings.ToUpper(string(r)) {
				t.Fatalf("ToUpper charAt commutation failed on %q[%d]", s, i)
			}
		}
	}

	// Confirm why cross-idempotence is intentionally NOT emitted:
	// U+017F ('ſ') breaks ToLower(ToUpper(s)) == ToLower(s),
	// U+0130 ('İ') breaks ToUpper(ToLower(s)) == ToUpper(s).
	lowerUpperLongS := strings.ToLower(strings.ToUpper("\u017F"))
	lowerLongS := strings.ToLower("\u017F")
	if lowerUpperLongS == lowerLongS {
		t.Fatal("expected U+017F to refute ToLower(ToUpper(s)) == ToLower(s)")
	}
	upperLowerDottedI := strings.ToUpper(strings.ToLower("\u0130"))
	upperDottedI := strings.ToUpper("\u0130")
	if upperLowerDottedI == upperDottedI {
		t.Fatal("expected U+0130 to refute ToUpper(ToLower(s)) == ToUpper(s)")
	}
}

func TestStringAxioms_AlgebraicAndPointwiseVerify(t *testing.T) {
	src := `module string_axioms_verify
import std/string (length, toLower, toUpper, trim, chars, charAt, replace)
import std/list (nthOr)

func isLetter(c: string) -> bool ! {} {
  toLower(c) != toUpper(c)
}

export func lowerEmpty() -> string ! {}
ensures { result == "" } {
  toLower("")
}

export func upperEmpty() -> string ! {}
ensures { result == "" } {
  toUpper("")
}

export func lowerIdemDirect(s: string) -> string ! {}
ensures { result == toLower(s) } {
  toLower(toLower(s))
}

export func lowerIdemResult(s: string) -> string ! {}
ensures { toLower(result) == result } {
  toLower(s)
}

export func upperIdemDirect(s: string) -> string ! {}
ensures { result == toUpper(s) } {
  toUpper(toUpper(s))
}

export func lowerCharAtCommute(s: string, i: int) -> string ! {}
requires { i >= 0 && i < length(s) }
ensures { result == toLower(charAt(s, i)) } {
  charAt(toLower(s), i)
}

export func upperCharAtCommute(s: string, i: int) -> string ! {}
requires { i >= 0 && i < length(s) }
ensures { result == toUpper(charAt(s, i)) } {
  charAt(toUpper(s), i)
}

export func asciiLowerUpper() -> bool ! {}
ensures { result == true } {
  toLower("A") == "a" && toLower("Z") == "z" && toLower("a") == "a" && toLower("0") == "0" &&
  toUpper("a") == "A" && toUpper("z") == "Z" && toUpper("A") == "A" && toUpper("0") == "0"
}

export func asciiIsLetter() -> bool ! {}
ensures { result == true } {
  isLetter("a") && isLetter("A") && isLetter("z") && isLetter("Z") &&
  !(isLetter("0")) && !(isLetter(" ")) && !(isLetter("!"))
}

export func trimEmpty() -> string ! {}
ensures { result == "" } {
  trim("")
}

export func trimIdem(s: string) -> string ! {}
ensures { result == trim(s) } {
  trim(trim(s))
}

export func charsNthMatchesCharAt(s: string, i: int) -> [string] ! {}
requires { i >= 0 && i < length(s) }
ensures { nthOr(result, i, "") == charAt(s, i) } {
  chars(s)
}

export func replaceEmptyNonEmptyOld(old: string, nw: string) -> string ! {}
requires { old != "" }
ensures { result == "" } {
  replace("", old, nw)
}

-- Soundness: cross-idempotence MUST NOT verify (false on U+017F / U+0130).
export func crossIdemLowerUpperUnsound(s: string) -> string ! {}
ensures { result == toLower(s) } {
  toLower(toUpper(s))
}

export func crossIdemUpperLowerUnsound(s: string) -> string ! {}
ensures { result == toUpper(s) } {
  toUpper(toLower(s))
}

-- Soundness: replace("", "", "x") == "x" != "", so MUST NOT verify.
export func replaceEmptyEmptyOldUnsound() -> string ! {}
ensures { result == "" } {
  replace("", "", "x")
}
`

	// The two cross-idempotence queries take Z3 close to 5s on an idle machine, so
	// the default limit turned "inconclusive" into a timeout skip under load.
	report, _ := verifySourceWith(t, writeTempAIL(t, "string_axioms_verify.ail", src), src,
		smt.VerifyOptions{Timeout: 30 * time.Second})
	want := map[string]string{
		"lowerEmpty":                  "verified",
		"upperEmpty":                  "verified",
		"lowerIdemDirect":             "verified",
		"lowerIdemResult":             "verified",
		"upperIdemDirect":             "verified",
		"lowerCharAtCommute":          "verified",
		"upperCharAtCommute":          "verified",
		"asciiLowerUpper":             "verified",
		"asciiIsLetter":               "verified",
		"trimEmpty":                   "verified",
		"trimIdem":                    "verified",
		"charsNthMatchesCharAt":       "verified",
		"replaceEmptyNonEmptyOld":     "verified",
		"crossIdemLowerUpperUnsound":  "inconclusive",
		"crossIdemUpperLowerUnsound":  "inconclusive",
		"replaceEmptyEmptyOldUnsound": "inconclusive",
	}
	got := map[string]smt.VerifyResult{}
	for _, r := range report.Results {
		got[r.Function] = r
	}
	for fn, w := range want {
		r, ok := got[fn]
		if !ok {
			t.Errorf("%s: missing from report", fn)
			continue
		}
		if r.Status != w {
			t.Errorf("%s: status %q (reason: %s), want %q", fn, r.Status, r.Reason, w)
		}
	}
}

func TestStringAxioms_BuggyCaseFoldingRefutedWithReplay(t *testing.T) {
	src := `module case_folding_mutants
import std/string (length, toLower, toUpper, trim)

-- Mutant 1: flipped != to == in isLetter
export func isLetterMutantEq(c: string) -> bool ! {}
requires { length(c) == 1 && (c == "a" || c == "A") }
ensures { result == true } {
  toLower(c) == toUpper(c)
}

-- Mutant 2: forgot lowercase letters (toLower(c) != c is false on "a")
export func isLetterMutantLowerOnly(c: string) -> bool ! {}
requires { c == "a" }
ensures { result == true } {
  toLower(c) != c
}

-- Mutant 3: claims every char in {"a", "0"} is a letter (refuted by "0")
export func isLetterOverbroad(c: string) -> bool ! {}
requires { c == "a" || c == "0" }
ensures { result == true } {
  toLower(c) != toUpper(c)
}

-- Mutant 4: case-insensitive compare forgot toLower on RHS
export func caseCompareMutant(a: string, b: string) -> bool ! {}
requires { a == "A" && b == "A" }
ensures { result == true } {
  toLower(a) == b
}

-- Mutant 5: trim strictly shrinks every string (refuted by "")
export func trimShrinksMutant(s: string) -> string ! {}
requires { s == "" || s == "x" }
ensures { length(result) < length(s) } {
  trim(s)
}
`

	strArg := func(args []smt.WitnessArg, idx int) (string, bool) {
		if idx >= len(args) {
			return "", false
		}
		lit, ok := args[idx].Literal.(*ast.Literal)
		if !ok || lit.Kind != ast.StringLit {
			return "", false
		}
		s, ok := lit.Value.(string)
		return s, ok
	}

	// Faithful Go-runtime replayer matching AILANG's std/string builtins.
	replayer := func(fn string, args []smt.WitnessArg) smt.ReplayOutcome {
		switch fn {
		case "isLetterMutantEq":
			c, ok := strArg(args, 0)
			if !ok {
				return smt.ReplayOutcome{Detail: "bad arg"}
			}
			res := strings.ToLower(c) == strings.ToUpper(c)
			if !res {
				return smt.ReplayOutcome{Violated: true, Detail: fmt.Sprintf("isLetterMutantEq(%q) = false", c)}
			}
		case "isLetterMutantLowerOnly":
			c, ok := strArg(args, 0)
			if !ok {
				return smt.ReplayOutcome{Detail: "bad arg"}
			}
			res := strings.ToLower(c) != c
			if !res {
				return smt.ReplayOutcome{Violated: true, Detail: fmt.Sprintf("isLetterMutantLowerOnly(%q) = false", c)}
			}
		case "isLetterOverbroad":
			c, ok := strArg(args, 0)
			if !ok {
				return smt.ReplayOutcome{Detail: "bad arg"}
			}
			res := strings.ToLower(c) != strings.ToUpper(c)
			if !res {
				return smt.ReplayOutcome{Violated: true, Detail: fmt.Sprintf("isLetterOverbroad(%q) = false", c)}
			}
		case "caseCompareMutant":
			a, ok1 := strArg(args, 0)
			b, ok2 := strArg(args, 1)
			if !ok1 || !ok2 {
				return smt.ReplayOutcome{Detail: "bad args"}
			}
			res := strings.ToLower(a) == b
			if !res {
				return smt.ReplayOutcome{Violated: true, Detail: fmt.Sprintf("caseCompareMutant(%q, %q) = false", a, b)}
			}
		case "trimShrinksMutant":
			s, ok := strArg(args, 0)
			if !ok {
				return smt.ReplayOutcome{Detail: "bad arg"}
			}
			res := strings.TrimSpace(s)
			if utf8.RuneCountInString(res) >= utf8.RuneCountInString(s) {
				return smt.ReplayOutcome{Violated: true, Detail: fmt.Sprintf("len(trim(%q)) = %d >= %d", s, utf8.RuneCountInString(res), utf8.RuneCountInString(s))}
			}
		}
		return smt.ReplayOutcome{Detail: "postcondition held at runtime"}
	}

	report, _ := verifySourceWith(t, writeTempAIL(t, "case_folding_mutants.ail", src), src, smt.VerifyOptions{Replay: replayer})
	wantFns := []string{
		"isLetterMutantEq",
		"isLetterMutantLowerOnly",
		"isLetterOverbroad",
		"caseCompareMutant",
		"trimShrinksMutant",
	}
	got := map[string]smt.VerifyResult{}
	for _, r := range report.Results {
		got[r.Function] = r
	}
	for _, fn := range wantFns {
		r, ok := got[fn]
		if !ok {
			t.Errorf("%s: missing from report", fn)
			continue
		}
		if r.Status != "counterexample" {
			t.Errorf("%s: status %q (reason: %s), want \"counterexample\"", fn, r.Status, r.Reason)
		}
		if !r.WitnessReplayed {
			t.Errorf("%s: expected WitnessReplayed=true", fn)
		}
	}
}

func TestStringAxioms_ForallPerCharacterProperties(t *testing.T) {
	src := `module forall_per_char
import std/string (length, toLower, toUpper, charAt)

func isLetter(c: string) -> bool ! {} {
  toLower(c) != toUpper(c)
}

export func subSliceLetters(s: string, a: int, b: int, c: int, d: int) -> string ! {}
requires {
  0 <= a && a <= c && c <= d && d <= b && b <= length(s) &&
  (forall i: a..b => isLetter(charAt(s, i)))
}
ensures {
  forall i: c..d => isLetter(charAt(result, i))
} {
  s
}

export func lowerPointwiseForall(s: string, a: int, b: int) -> string ! {}
requires { 0 <= a && a <= b && b <= length(s) }
ensures {
  forall i: a..b => charAt(result, i) == toLower(charAt(s, i))
} {
  toLower(s)
}

export func asciiWordAllLetters(s: string) -> string ! {}
requires { s == "AbZ" }
ensures {
  forall i: 0..3 => isLetter(charAt(result, i))
} {
  s
}
`

	report, _ := verifySource(t, writeTempAIL(t, "forall_per_char.ail", src), src)
	want := []string{"subSliceLetters", "lowerPointwiseForall", "asciiWordAllLetters"}
	got := map[string]smt.VerifyResult{}
	for _, r := range report.Results {
		got[r.Function] = r
	}
	for _, fn := range want {
		r, ok := got[fn]
		if !ok {
			t.Errorf("%s: missing from report", fn)
			continue
		}
		if r.Status != "verified" {
			t.Errorf("%s: status %q (reason: %s), want \"verified\"", fn, r.Status, r.Reason)
		}
	}
}
