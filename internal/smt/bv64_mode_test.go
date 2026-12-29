package smt_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/smt"
	"github.com/sunholo-data/ailang/internal/verification"
)

// TST-BITOP-05, TST-BITOP-06, TST-BITOP-07, TST-BITOP-12, TST-BITOP-13
// TST-BITOP-14, TST-BITOP-15, TST-BITOP-16, TST-BITOP-17
func TestBV64Verification(t *testing.T) {
	path := filepath.Join("testdata", "bitwise", "bv64.ail")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, mode := range []string{verification.IntModelUnbounded, verification.IntModelInt64} {
		t.Run(mode, func(t *testing.T) {
			report, _ := verifySourceWith(t, path, string(data), smt.VerifyOptions{IntModel: mode, Verbose: true})
			if got := report.NumericModel.IntSort; got != "mixed (Int, BitVec64)" {
				t.Errorf("module evidence: want mixed Int and BitVec64, got %q", got)
			}
			results := map[string]smt.VerifyResult{}
			for _, r := range report.Results {
				results[r.Function] = r
			}
			assert := func(name, status string, code verification.ReasonCode, sort string) smt.VerifyResult {
				t.Helper()
				r := results[name]
				if r.Status != status || r.ReasonCode != code {
					t.Errorf("%s: want %s/%q, got %s/%q (%s)", name, status, code, r.Status, r.ReasonCode, r.Reason)
				}
				if sort != "" && (r.NumericModel == nil || r.NumericModel.IntSort != sort) {
					t.Errorf("%s: want int sort %s, got %+v", name, sort, r.NumericModel)
				}
				return r
			}
			sign := assert("signBit", "counterexample", verification.Counterexample, "BitVec64")
			assertBinding(t, sign.Model, "sq", "63")
			assertBinding(t, sign.Model, "result", "-9223372036854775808")
			assert("clearLowest", "verified", "", "BitVec64")
			assert("shift", "counterexample", "shift_negative", "BitVec64")
			for _, name := range []string{"shiftInFalseRequires", "shiftBeforeGuard", "shiftInEnsures", "shiftInPredicateHelper"} {
				assert(name, "counterexample", verification.ShiftNegative, "BitVec64")
			}
			assert("shiftAfterGuard", "verified", "", "BitVec64")
			assert("shiftShortCircuit", "verified", "", "BitVec64")
			assert("shiftHelperShortCircuit", "verified", "", "BitVec64")
			assert("shiftLambdaShortCircuit", "verified", "", "BitVec64")
			lambda := results["shiftInPredicateLambda"]
			if (lambda.Status != "counterexample" && lambda.Status != "inconclusive") ||
				lambda.NumericModel == nil || lambda.NumericModel.IntSort != "BitVec64" ||
				!strings.Contains(lambda.Reason, "a shift count may be negative") {
				t.Errorf("shiftInPredicateLambda: expected BV64 shift obligation, got %s/%q (%s)", lambda.Status, lambda.ReasonCode, lambda.Reason)
			}
			assert("shiftAfterPriorEnsures", "counterexample", verification.Counterexample, "BitVec64")
			box := assert("fromBox", "skipped", verification.UnsupportedEncoding, "")
			if !strings.Contains(box.Reason, "BV64 mode is scalar-only") {
				t.Errorf("scalar-only reason missing: %s", box.Reason)
			}
			caller := assert("caller", "verified", "", "Int")
			if !strings.Contains(caller.SMTLib, "(declare-fun $spec_bit (Int) Int)") {
				t.Errorf("expected opaque bit helper in Int encoding: %s", caller.SMTLib)
			}
			maskStatus, maskCode := "verified", verification.ReasonCode("")
			if mode == verification.IntModelInt64 {
				maskStatus, maskCode = "counterexample", verification.IntOverflow
			}
			mask := assert("maskedInc", maskStatus, maskCode, "BitVec64")
			if !strings.Contains(mask.SMTLib, "(define-fun $f_inc") || !strings.Contains(mask.SMTLib, "bvadd") {
				t.Errorf("expected BV64 arithmetic in inc helper: %s", mask.SMTLib)
			}
			assert("divide", "verified", "", "BitVec64")
			assert("machineEdge", "verified", "", "BitVec64")
			assert("divideInt", "counterexample", verification.Counterexample, "Int")
			assert("divideUnguarded", "inconclusive", verification.BoundedInconclusive, "BitVec64")
			if mode == verification.IntModelInt64 {
				weak := assert("clearLowestWeak", "counterexample", verification.IntOverflow, "BitVec64")
				assertBinding(t, weak.Model, "b", "-9223372036854775808")
			} else {
				weak := assert("clearLowestWeak", "verified", "", "BitVec64")
				if len(weak.Caveats) != 1 || weak.Caveats[0].Kind != smt.CaveatIntOverflow {
					t.Errorf("want overflow caveat, got %+v", weak.Caveats)
				} else {
					assertBinding(t, weak.Caveats[0].Model, "b", "-9223372036854775808")
				}
			}
			assert("twice", "verified", "", "BitVec64")
			assert("requiresBitwise", "verified", "", "BitVec64")
			assert("unrelated", "skipped", verification.UnsupportedEncoding, "")
		})
	}
}

func assertBinding(t *testing.T, bindings []smt.ModelBinding, name, value string) {
	t.Helper()
	for _, b := range bindings {
		if b.Name == name && b.Value == value {
			return
		}
	}
	t.Errorf("expected %s = %s in model %+v", name, value, bindings)
}
