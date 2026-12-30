package smt

import (
	"github.com/sunholo-data/ailang/internal/core"
)

// inductionMode is the mode a Verify run uses: the option, else the default.
func inductionMode(opts VerifyOptions) string {
	if opts.Induction != "" {
		return opts.Induction
	}
	return InductionMode
}

// inductionEligible: the bounded result is one induction may improve. A
// counterexample, a skip before the solver and an error are never retried, so
// induction can only turn an undecided or bounded result into a proof.
func inductionEligible(vr VerifyResult) bool {
	switch vr.Status {
	case "inconclusive", "unknown":
		return true
	case "verified":
		return vr.BoundedDepth > 0
	case "skipped":
		return true // after the solver, a skip is an undecided query (unrolledUndecided, uninterpretedUndecided)
	}
	return false
}

// tryInductiveProof re-encodes funcName with its self-calls by contract
// (induction.go) and returns the verified result when the inductive query is
// unsat AND every call obligation, the self-calls' requires included, is
// discharged. Anything else returns vr unchanged: the bounded verdict stands.
func tryInductiveProof(vr VerifyResult, mode, funcName string, params []FunctionParam, body core.CoreExpr, returnSort string,
	meta *core.DeclMeta, adt map[string][]ADTVariant, encOpts EncodeFunctionOpts, cfg SolverConfig, opts VerifyOptions) VerifyResult {
	if !inductionEligible(vr) {
		return vr
	}
	plan := recogniseInductionInModule(mode, funcName, encOpts.ModulePath, params, body, meta, encOpts.Program, encOpts.ImportedPrograms)
	if plan == nil {
		return vr
	}
	encOpts.Induction = plan
	encOpts.RecursiveDepth = 0
	enc, err := EncodeFunction(funcName, params, body, returnSort, meta, adt, encOpts)
	if err != nil {
		return vr
	}
	sr, err := solveChecked(enc.SMTLib, cfg)
	if err != nil || sr.Status != StatusVerified {
		return vr
	}
	ivr := solverVerifyResult(funcName, sr, enc.HOFBoundedDepth, opts.Verbose)
	if len(enc.Obligations) > 0 {
		ivr = checkCallObligations(ivr, funcName, enc, cfg, enc.HOFBoundedDepth, opts)
	}
	if ivr.Status != "verified" {
		return vr
	}
	ivr = boundedObligationsCaveat(ivr, enc.UncheckedObligations)
	ivr = opaqueHelpersCaveat(ivr, enc.OpaqueHelpers)
	ivr = floatCaveat(ivr, enc.SMTLib)
	ivr.Induction = plan.Label()
	if vr.Status == "verified" && addsCaveatKind(ivr, vr) {
		// The bounded run already verified it (depth past the requires bound)
		// without this caveat. The hypothesis knows only the declared ensures,
		// so it can invent a spurious int_overflow model; keep the cleaner row.
		return vr
	}
	if opts.Verbose {
		ivr.SMTLib = enc.SMTLib
	}
	return ivr
}

// addsCaveatKind: next carries a caveat kind that prev does not.
func addsCaveatKind(next, prev VerifyResult) bool {
	had := map[string]bool{}
	for _, c := range prev.Caveats {
		had[c.Kind] = true
	}
	for _, c := range next.Caveats {
		if !had[c.Kind] {
			return true
		}
	}
	return false
}
