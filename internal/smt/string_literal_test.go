package smt

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/sunholo-data/ailang/internal/core"
)

func encodeStringLit(t *testing.T, s string) string {
	t.Helper()
	got, err := EncodeExpr(&core.Lit{Kind: core.StringLit, Value: s})
	if err != nil {
		t.Fatalf("encode %q: %v", s, err)
	}
	return got
}

// TestStringLiteralLengthMatchesRuntime (TST-VRA-01): Z3 must see as many
// characters as the runtime counts. Non-ASCII text went out as raw UTF-8 and a
// backslash as two, so verify proved length("éa") == 3 for a program returning 2.
func TestStringLiteralLengthMatchesRuntime(t *testing.T) {
	if !Z3Available() {
		t.Skip("z3 not available")
	}
	for _, s := range []string{"", "abc", "éa", "😀x", `a\b`, `\u{41}`, `\u0041`, `say "hi"`, "a\nb\tc\x00\x7f", "e\u0301"} {
		lit, want := encodeStringLit(t, s), utf8.RuneCountInString(s)
		for _, c := range []struct {
			length int
			status SolverStatus
		}{{want, StatusVerified}, {want + 1, StatusCounterexample}} {
			res, err := Solve(fmt.Sprintf("(assert (not (= (str.len %s) %d)))\n(check-sat)\n", lit, c.length), DefaultSolverConfig())
			if err != nil {
				t.Fatalf("solve %q: %v", s, err)
			}
			if res.Status != c.status {
				t.Errorf("str.len of %q == %d: status %s, want %s (sent %s)", s, c.length, res.Status, c.status, lit)
			}
		}
	}
}

// TestStringLiteralRoundTripsThroughModel (TST-VRA-02): a literal read back
// from a Z3 model is the text that was encoded.
func TestStringLiteralRoundTripsThroughModel(t *testing.T) {
	if !Z3Available() {
		t.Skip("z3 not available")
	}
	want := "q\" b\\ n\n é 😀 \\u{41}"
	res, err := Solve(fmt.Sprintf("(declare-const s String)\n(assert (= s %s))\n(check-sat)\n(get-model)\n", encodeStringLit(t, want)), DefaultSolverConfig())
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Model) != 1 {
		t.Fatalf("want one binding, got status %s model %+v", res.Status, res.Model)
	}
	exprs, err := ParseSExprs(res.Model[0].Value)
	if err != nil || len(exprs) != 1 || exprs[0].Str == nil {
		t.Fatalf("model value %q is not a string: %v", res.Model[0].Value, err)
	}
	got, err := unescapeZ3String(*exprs[0].Str)
	if err != nil || got != want {
		t.Errorf("read back %q (%v), want %q", got, err, want)
	}
}

// TestStringLiteralOutsideZ3RangeIsRefused: Z3 characters stop at U+2FFFF, so
// a literal beyond that must not be encoded as something else.
func TestStringLiteralOutsideZ3RangeIsRefused(t *testing.T) {
	encodeStringLit(t, "\U0002FFFF")
	for s, want := range map[string]string{"\U00030000": "U+30000", "a\xff": "not valid UTF-8"} {
		_, err := EncodeExpr(&core.Lit{Kind: core.StringLit, Value: s})
		if !errors.Is(err, ErrUnsupportedConstruct) || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: error %v, want one naming %q", s, err, want)
		}
	}
}
