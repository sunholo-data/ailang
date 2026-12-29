package smt_test

import (
	"strings"
	"testing"
)

// M-VERIFY-QUALIFIED-NAMES, #3017. In each fixture two modules define the same
// name and mean different things by it. A claim that holds only for the wrong
// one must be refuted, or at least not proved.
func TestQualifiedNamesProveTheRightFunction(t *testing.T) {
	got := verifyFixtureFile(t, "qualified_names", "q/main.ail")
	requireStatuses(t, got, map[string]string{
		"trueGood": "verified", "falseBad": "counterexample",
		// The collision one module further down.
		"trueVia": "verified", "falseVia": "counterexample",
		// A parameter with the name of a colliding function.
		"falseHid": "counterexample",
		// The colliding name only in the contract.
		"falseInContract": "counterexample",
		// Two recursive helpers with one name and different base cases. Without the
		// CLI's runtime replay the false claim stays open; it must not be proved.
		"trueRec": "verified", "falseRec": "inconclusive",
	})
}

func TestQualifiedNamesContractedFunctionSharesItsCalleesName(t *testing.T) {
	requireStatuses(t, verifyFixtureFile(t, "qualified_names", "q/self.ail"), map[string]string{"clamp0": "counterexample"})
}

func TestQualifiedNamesKeepConstantsApart(t *testing.T) {
	for name, r := range verifyFixtureFile(t, "qualified_names", "q/constants.ail") {
		if r.Status == "verified" || r.Status == "error" {
			t.Errorf("%s: got %s (%s)", name, r.Status, r.Reason)
		}
	}
}

// A user function named like a library function the encoder maps natively.
func TestQualifiedNamesKeepLibraryOperationsApart(t *testing.T) {
	got := verifyFixtureFile(t, "qualified_names", "q/library.ail")
	requireStatuses(t, got, map[string]string{
		"ours": "verified", "theirs": "counterexample", "theirsRight": "verified", "trimmed": "verified",
	})
}

func TestQualifiedNamesLeaveNoCollisionInTheFixtures(t *testing.T) {
	for _, file := range []string{"q/main.ail", "q/self.ail", "q/constants.ail", "q/library.ail"} {
		t.Run(file, func(t *testing.T) {
			for name, r := range verifyFixtureFile(t, "qualified_names", file) {
				if strings.Contains(r.Reason, "bare name") || strings.Contains(r.Reason, "name check") {
					t.Errorf("%s: %s", name, r.Reason)
				}
			}
		})
	}
}

// A helper's contract reads its module's constant `limit`; the caller has a
// parameter of that name, and shares its own name with the helper.
func TestQualifiedNamesKeepTheCallersParameterOut(t *testing.T) {
	requireStatuses(t, verifyFixtureFile(t, "qualified_names", "q/capture_root.ail"), map[string]string{"read": "counterexample"})
}
