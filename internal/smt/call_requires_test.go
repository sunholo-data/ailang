package smt_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/smt"
	"github.com/sunholo-data/ailang/internal/verification"
)

// M3 (M-VERIFY-CALL-SITE-REQUIRES, decision D1(a)): a call that may break its
// callee's requires is a counterexample with reason requires_violation. Before
// it, caller and viaLetBad were VERIFIED (S1): the callee's requires was never
// checked at the call.
func TestCallSiteRequiresAreChecked(t *testing.T) {
	dir, err := filepath.Abs(filepath.Join("testdata", "call_requires"))
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)
	cases := map[string]map[string]struct {
		status string
		code   verification.ReasonCode
		reason string
	}{
		"s1.ail": {
			"one":       {"verified", "", ""},
			"caller":    {"counterexample", verification.RequiresViolation, "call to one"},
			"guarded":   {"verified", "", ""}, // the branch implies the requires
			"viaLet":    {"verified", "", ""}, // the let-bound value meets it
			"viaLetBad": {"counterexample", verification.RequiresViolation, "call to one"},
		},
		"cr.ail": {
			// Contract-path callee (body not encodable): checked the same way.
			"useOk":  {"verified", "", ""},
			"useBad": {"counterexample", verification.RequiresViolation, "call to wordsAtLeast"},
			// A requires with no encoding: the call cannot be checked, so the
			// caller is skipped, never verified.
			"useOpaque": {"skipped", verification.UnsupportedEncoding, `requires of "opaque" cannot be encoded`},
			// describe's own ensures calls one(n) unguarded; that is describe's
			// contract, not useDescribe's call, so it is not the caller's to discharge.
			"useDescribe": {"verified", "", ""},
		},
	}
	for file, want := range cases {
		src, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		report, _ := verifySource(t, file, string(src))
		got := map[string]int{}
		for i, r := range report.Results {
			got[r.Function] = i
		}
		for fn, w := range want {
			i, ok := got[fn]
			if !ok {
				t.Errorf("%s %s: no result", file, fn)
				continue
			}
			r := report.Results[i]
			if r.Status != w.status || (w.code != "" && r.ReasonCode != w.code) || !strings.Contains(r.Reason, w.reason) {
				t.Errorf("%s %s: %s %s %q, want %s %s containing %q", file, fn, r.Status, r.ReasonCode, r.Reason, w.status, w.code, w.reason)
			}
		}
	}
}

// A function with no ensures — uncontracted, requires-only, or `ensures
// { true }` — never reached the solver, so its calls were never checked
// against the callee's requires (LIMITATIONS: "callers with no ensures").
// They are now: by default an advisory requires_violation caveat on the
// unchanged row (status, reason code and exit tally as before: v1.0.0-rc.1
// soak), and a counterexample under EnforceCallerRequires (--strict). A
// function that calls nothing with a requires, or is outside the decidable
// fragment, is left exactly as it was.
func TestCallerRequiresWithoutEnsures(t *testing.T) {
	dir, err := filepath.Abs(filepath.Join("testdata", "call_requires"))
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)
	src, err := os.ReadFile("noensures.ail")
	if err != nil {
		t.Fatal(err)
	}
	type want struct {
		status  string
		code    verification.ReasonCode
		finding bool // a requires_violation on pos
		checked bool // pos in RequiresChecked
	}
	advisory := map[string]want{
		"pos":                 {"verified", "", false, false},
		"uncontracted":        {"uncontracted", verification.Uncontracted, true, true},
		"uncontractedGuarded": {"uncontracted", verification.Uncontracted, false, true},
		"onlyRequires":        {"skipped", verification.MissingPostcondition, true, true},
		"onlyRequiresOk":      {"skipped", verification.MissingPostcondition, false, true},
		"trivialEnsures":      {"skipped", verification.MissingPostcondition, true, true},
		"viaHelper":           {"uncontracted", verification.Uncontracted, true, true},
		"plain":               {"uncontracted", verification.Uncontracted, false, false},
		"effectful":           {"uncontracted", verification.Uncontracted, false, false},
	}
	for _, enforce := range []bool{false, true} {
		report, _ := verifySourceWith(t, "noensures.ail", string(src), smt.VerifyOptions{EnforceCallerRequires: enforce})
		got := map[string]smt.VerifyResult{}
		for _, r := range report.Results {
			got[r.Function] = r
		}
		for fn, w := range advisory {
			r, ok := got[fn]
			if !ok {
				t.Errorf("enforce=%v %s: no result", enforce, fn)
				continue
			}
			if enforce && w.finding {
				// Under --strict the finding IS the row: a counterexample with
				// a model, counted in the exit tally.
				w = want{"counterexample", verification.RequiresViolation, false, true}
				if len(r.Model) == 0 || !strings.Contains(r.Reason, "call to pos") || !smt.IsObligation(r) {
					t.Errorf("enforce %s: want a counted counterexample with a model naming pos, got %+v", fn, r)
				}
			}
			finding := false
			for _, c := range r.Caveats {
				if c.Kind == smt.CaveatRequiresViolation {
					finding = true
					if len(c.Model) == 0 || !strings.Contains(c.Detail, "call to pos") {
						t.Errorf("enforce=%v %s: caveat without a model naming pos: %+v", enforce, fn, c)
					}
				}
			}
			checked := len(r.RequiresChecked) == 1 && r.RequiresChecked[0] == "pos"
			if r.Status != w.status || r.ReasonCode != w.code || finding != w.finding || checked != w.checked {
				t.Errorf("enforce=%v %s: got %s %s finding=%v checked=%v (%v), want %s %s finding=%v checked=%v",
					enforce, fn, r.Status, r.ReasonCode, finding, checked, r.RequiresChecked, w.status, w.code, w.finding, w.checked)
			}
		}
		// The exit tally: advisory findings never count; enforced ones do.
		tally := report.Tally()
		wantCE := 0
		if enforce {
			wantCE = 4 // uncontracted, onlyRequires, trivialEnsures, viaHelper
		}
		if tally.Counterexample != wantCE || tally.Verified != 1 {
			t.Errorf("enforce=%v: tally %+v, want %d counterexamples and 1 verified", enforce, tally, wantCE)
		}
		if code := verification.ExitCode(tally, verification.ExitPolicy{Strict: enforce}); code != map[bool]int{false: 0, true: 1}[enforce] {
			t.Errorf("enforce=%v: exit %d", enforce, code)
		}
	}
}
