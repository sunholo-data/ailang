package smt

import (
	"fmt"
	"github.com/sunholo-data/ailang/internal/strutil"
	"strings"

	"github.com/sunholo-data/ailang/internal/verification"
)

// Caveat qualifies a result without changing its status: something the proof
// does not cover, with an input that shows it when one exists.
type Caveat struct {
	Kind   string         `json:"kind"`
	Detail string         `json:"detail"`
	Model  []ModelBinding `json:"model,omitempty"`
}

// Caveat kinds.
const (
	CaveatIntOverflow          = "int_overflow"
	CaveatIntOverflowUndecided = "int_overflow_undecided"
	CaveatFloatInputs          = "float_inputs_assumed_non_nan"
	CaveatObligationsBounded   = "obligations_checked_to_depth"
	CaveatVacuous              = "vacuous"
)

const intOverflowDetail = "an int + - * may leave the int64 range for some inputs (runtime int wraps at 64 bits); bound the inputs in requires, or run with --int-model=int64 to make this a violation"

const vacuousCaveatDetail = "vacuous proof: the solver's model has no input that satisfies requires, so this proof covers no inputs (a runtime input may still satisfy requires because floats round and integers wrap)"

// AddVacuousCaveat attaches CaveatVacuous to vr if it is not already present,
// leaving vr.Status unchanged. Only Verify calls it: `verify --exercise` starts
// from Verify's results, so both commands show the same caveat.
func AddVacuousCaveat(vr VerifyResult) VerifyResult {
	for _, c := range vr.Caveats {
		if c.Kind == CaveatVacuous {
			return vr
		}
	}
	vr.Caveats = append(vr.Caveats, Caveat{
		Kind:   CaveatVacuous,
		Detail: vacuousCaveatDetail,
	})
	return vr
}

// checkCallObligations runs the obligation queries of a verified result: callee
// requires at each call (M3, D1 a) and the numeric operations (M4, D2 a′ and
// D4 b′). The postcondition was proved assuming every obligation; the result
// stays verified only if each is shown to hold — except int64 overflow, which
// by default is a caveat on the verified result.
func checkCallObligations(vr VerifyResult, funcName string, enc *EncodeResult, cfg SolverConfig, boundedDepth int, opts VerifyOptions) VerifyResult {
	for _, ob := range enc.Obligations {
		if !isNumericObligation(ob.Callee) {
			vr.RequiresChecked = append(vr.RequiresChecked, ob.Callee)
		}
	}
	intChecked := opts.IntModel == verification.IntModelInt64
	for _, ob := range enc.Obligations {
		sr, err := solveChecked(ob.SMTLib, cfg)
		if err != nil {
			return VerifyResult{Function: funcName, Status: "error", Reason: fmt.Sprintf("solver error checking %s: %v", obligationLabel(ob.Callee), err), ReasonCode: verification.VerifierError}
		}
		allCached := vr.Cached && sr.Cached
		r := solverVerifyResult(funcName, sr, boundedDepth, opts.Verbose)
		if r.Status == "verified" {
			vr.Cached = allCached
			continue
		}
		if ob.Callee == obligationInt64 && !intChecked &&
			!enc.isBV64Timeout(r) {
			vr.Cached = allCached
			// D2 a′: reported on the verified result, never a verdict change.
			c := Caveat{Kind: CaveatIntOverflow, Detail: intOverflowDetail}
			if r.Status == "counterexample" || (r.Status == "inconclusive" && r.ReasonCode != verification.InvalidModel) {
				c.Model = formatModelBindings(sr.Model, ob.SMTLib)
			} else {
				c.Kind = CaveatIntOverflowUndecided
				c.Detail = "could not decide whether every int + - * stays in the int64 range: " + r.Reason
			}
			vr.Caveats = append(vr.Caveats, c)
			continue
		}
		switch r.Status {
		case "counterexample":
			if ob.DependsOnUninterpreted {
				r = uninterpretedInconclusive(r, funcName, enc.Uninterpreted, sr, opts.Verbose)
				r.Reason = obligationReason(ob.Callee) + "; " + r.Reason
				break
			}
			r.ReasonCode = obligationCode(ob.Callee)
			r.Reason = obligationReason(ob.Callee)
			r.Model = formatModelBindings(r.Model, ob.SMTLib)
		case "inconclusive":
			if r.ReasonCode == verification.InvalidModel {
				r.Reason = obligationReason(ob.Callee) + "; " + r.Reason
			} else {
				r.Reason = obligationReason(ob.Callee) + " only under bounded unrolling; " + r.Reason
			}
		case "unknown":
			if ob.DependsOnUninterpreted && !enc.isBV64Timeout(r) {
				r = uninterpretedUndecided(r, enc.Uninterpreted)
			}
			r.Reason = fmt.Sprintf("could not decide %s: %s", obligationLabel(ob.Callee), r.Reason)
		}
		if opts.Verbose {
			r.SMTLib = ob.SMTLib
		}
		r.Duration += vr.Duration
		r.Cached = allCached
		r.RequiresChecked = vr.RequiresChecked
		return r
	}
	return vr
}

func obligationLabel(name string) string {
	switch name {
	case obligationInt64:
		return "whether every int + - * stays in the int64 range"
	case obligationShift:
		return "whether every shift count is nonnegative"
	case obligationNaN:
		return "whether a float operation can produce NaN or ±Infinity"
	}
	return fmt.Sprintf("whether every call to %s meets its requires", name)
}

func obligationReason(name string) string {
	switch name {
	case obligationInt64:
		return "an int + - * may leave the int64 range (--int-model=int64)"
	case obligationShift:
		return "a shift count may be negative (runtime raises RT_SHIFT)"
	case obligationNaN:
		return "a float operation may produce NaN or ±Infinity (division or remainder by zero, sqrt of a negative, log of a non-positive)"
	}
	return requiresReason(name)
}

func obligationCode(name string) verification.ReasonCode {
	switch name {
	case obligationInt64:
		return verification.IntOverflow
	case obligationShift:
		return verification.ShiftNegative
	case obligationNaN:
		return verification.FloatNaNOrInf
	}
	return verification.RequiresViolation
}

func requiresReason(callee string) string {
	return fmt.Sprintf("a call to %s may break its requires", callee)
}

var realSort = strutil.NewLazyRegexp(`\bReal\b`)

// floatCaveat notes, on a verified result whose encoding uses floats, that its
// float inputs are assumed to be ordinary numbers (D4 b′).
func floatCaveat(vr VerifyResult, smtlib string) VerifyResult {
	if vr.Status == "verified" && realSort.Get().MatchString(smtlib) {
		vr.Caveats = append(vr.Caveats, Caveat{Kind: CaveatFloatInputs, Detail: "float inputs are assumed to be ordinary numbers (not NaN or ±Infinity); float operations that could produce them are checked"})
	}
	return vr
}

// unrolledUndecided reports a solver unknown (often a timeout on nonlinear
// arithmetic) reached through a bounded unrolling as a skip: an undecided
// approximation is not a new failure. The unrolling is of recursive helpers
// (callees), of the function's map/filter/foldl chains (hof), or both; with
// neither, the unknown stands.
func unrolledUndecided(vr VerifyResult, callees []string, hof bool) VerifyResult {
	if hof {
		callees = append(append([]string(nil), callees...), "its map/filter/foldl chains")
	}
	if len(callees) == 0 {
		return vr
	}
	vr.Status = "skipped"
	vr.ReasonCode = verification.UnsupportedEncoding
	vr.Reason = fmt.Sprintf("the solver could not decide this contract through the bounded unrolling of %s (%s)", strings.Join(callees, ", "), vr.Reason)
	return vr
}

// boundedObligationsCaveat records, on a verified result, the obligations
// checked only to the unrolling depth of a recursive helper or a HOF lambda.
func boundedObligationsCaveat(vr VerifyResult, names []string) VerifyResult {
	vr.UncheckedObligations = names
	if vr.Status != "verified" || len(names) == 0 {
		return vr
	}
	labels := make([]string, len(names))
	for i, n := range names {
		labels[i] = obligationLabel(n)
	}
	vr.Caveats = append(vr.Caveats, Caveat{Kind: CaveatObligationsBounded, Detail: "checked only to the unrolling depth of a recursive helper or a map/filter/foldl lambda (deeper calls are not checked): " + strings.Join(labels, "; ")})
	return vr
}
