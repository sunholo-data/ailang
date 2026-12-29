package smt_test

import "testing"

// A function that calls a library operation of its own name is not recursive.
// Under the default unrolling, absInt was VERIFIED for `result == 7` although
// absInt(5) is 0 (v1.8.0 and earlier, no collision needed).
func TestLibraryCallOfTheSameNameIsNotRecursion(t *testing.T) {
	got := verifyFixtureFile(t, "same_names", "q/selfname.ail")
	requireStatuses(t, got, map[string]string{
		"absInt": "counterexample", "length": "counterexample", "floorDiv": "verified",
		"paramWrong": "counterexample", "paramRight": "verified",
	})
}

// A helper's body and contract see none of the caller's names. `limit` is the
// constant 10 in the helper's module and a parameter equal to 1 in the caller;
// taken for the parameter it "proved" that a helper returning 10 returns 1
// (v1.8.0 and earlier, no collision needed). Renaming the parameter, as the
// control does, must not change a verdict.
func TestCallersNamesDoNotReachAHelper(t *testing.T) {
	for _, file := range []string{"q/capture_plain.ail", "q/capture_control.ail"} {
		t.Run(file, func(t *testing.T) {
			requireStatuses(t, verifyFixtureFile(t, "same_names", file), map[string]string{
				"viaConst": "counterexample", "viaRec": "counterexample", "viaLet": "counterexample",
				// plainBody has no contract, so nothing is known of its result here;
				// the CLI's runtime replay reports the violation.
				"viaBody": "inconclusive", "viaRequires": "skipped",
			})
		})
	}
}

// The same for the helper's own parameter inside a lambda in its contract. It must
// be neither the caller's variable nor a function without arguments of that name.
func TestAParameterInAContractsLambdaIsTheHelpersOwn(t *testing.T) {
	requireStatuses(t, verifyFixtureFile(t, "same_names", "q/capture_lambda.ail"), map[string]string{
		"f": "counterexample", "g": "counterexample", "gRight": "verified",
	})
}
