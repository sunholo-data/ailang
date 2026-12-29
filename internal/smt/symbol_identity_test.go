package smt_test

import (
	"strings"
	"testing"
)

// TST-VSI-01, TST-VSI-02: each file has a clash of names that once gave a false proof
// (M-VERIFY-SYMBOL-IDENTITY). The contracts that are true stay proved.
func TestClashingNamesGiveNoFalseProof(t *testing.T) {
	for file, want := range map[string]map[string]string{
		"operator":    {"pagesAreTens": "counterexample", "halfIsOne": "counterexample", "quotientOnly": "verified"},
		"local":       {"localCall": "skipped"},
		"quantified":  {"hides": "counterexample"},
		"types":       {"aliasCall": "skipped", "recordCall": "skipped", "aliasParam": "skipped", "sameRecord": "verified"},
		"lambda":      {"captured": "inconclusive", "bound": "inconclusive"},
		"accessor":    {"wrapped": "counterexample", "movedLeft": "counterexample", "inline": "counterexample"},
		"constructor": {"first": "skipped"},
	} {
		t.Run(file, func(t *testing.T) {
			requireStatuses(t, verifyFixtureFile(t, "symbol_identity", file+".ail"), want)
		})
	}
}

// TST-VSI-10: refusals name the clash, and counterexamples show AILANG names.
func TestClashingNamesAreReportedInAILANGTerms(t *testing.T) {
	for _, c := range []struct{ file, function, want string }{
		{"types", "aliasParam", "the type name Amt has two different definitions"},
		{"constructor", "first", "the constructor div of type P starts with a lower-case letter"},
		{"local", "localCall", "call of the local function value inc"},
	} {
		t.Run(c.function, func(t *testing.T) {
			if r := verifyFixtureFile(t, "symbol_identity", c.file+".ail")[c.function]; !strings.Contains(r.Reason, c.want) {
				t.Errorf("reason %q does not say %q", r.Reason, c.want)
			}
		})
	}
	t.Run("model", func(t *testing.T) {
		r := verifyFixtureFile(t, "symbol_identity", "accessor.ail")["inline"]
		text := ""
		for _, b := range r.Model {
			text += b.Name + " = " + b.Value + "\n"
		}
		if strings.Contains(text+r.Reason, "$") || !strings.Contains(text, "left: 3") {
			t.Errorf("model %q, reason %q", text, r.Reason)
		}
	})
}
