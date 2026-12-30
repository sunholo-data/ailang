package smt

// verify_caller_requires.go — call-site requires in a function with no
// ensures (M-VERIFY-CALL-SITE-REQUIRES follow-up, the gap docs/LIMITATIONS.md
// names: "callers with no ensures").
//
// Since M3 a call inside a function with an ensures is checked against its
// callee's requires. A function with no ensures — an uncontracted export, or a
// requires-only function — never reached the solver, so its calls were never
// checked: `export func f(x: int) -> int { pos(x) }` passed while pos requires
// x > 0. Here such a function is encoded like any other (its own requires
// assumed) and only its callee-requires obligation queries are solved.
//
// The finding is ADVISORY by default: a caveat of kind requires_violation on
// the function's existing row, whose status, reason code and exit-tally
// membership are unchanged — v1.0.0-rc.1 is in soak and a currently green
// `verify` must stay green. VerifyOptions.EnforceCallerRequires (the
// commands' --strict) makes it a counterexample with reason
// requires_violation, counted in the exit tally like any other.
//
// Only a definite violation is reported: a model that may rest on an
// uninterpreted value, or one found under bounded unrolling, is not one. A
// function that calls nothing with a requires is not encoded at all.
//
// A call that could NOT be checked is said so, never dropped: a function
// outside the decidable fragment, or a call the solver left undecided, gets a
// requires_unchecked caveat naming the callees and the reason (advisory, the
// exit status unchanged). Until 2026-12-01 such a function kept its row
// unchanged, so the only trace was requires_callees without requires_checked
// in --json: in examples/chess every move-generation function mixes a record
// with bitwise operators (outside the 64-bit mode, which is scalar-only), and
// `pieceAt` passing an unconstrained square to `bit` (requires 0..63) printed
// nothing at all.

import (
	"sort"
	"strings"

	"github.com/sunholo-data/ailang/internal/core"
	"github.com/sunholo-data/ailang/internal/verification"
)

// CaveatRequiresViolation marks, on a function with no ensures, a call that
// may break its callee's requires (advisory unless EnforceCallerRequires).
const CaveatRequiresViolation = "requires_violation"

// CaveatRequiresUnchecked marks, on a function with no ensures, calls to
// callees with a requires that the verifier could not check (advisory).
const CaveatRequiresUnchecked = "requires_unchecked"

const callerRequiresAdvice = "the function has no ensures, so this is advisory and does not change the exit status " +
	"(--strict makes it a violation); add a requires that implies the callee's, or guard the call"

// callerRequires checks the calls of funcName, a function with no ensures whose
// row is row, against their callees' requires, and returns row with the
// outcome: RequiresChecked, plus a requires_violation caveat per violated callee
// — or, when enforced, a counterexample row in its place.
func (e *verifyEnv) callerRequires(funcName string, meta *core.DeclMeta, row VerifyResult) VerifyResult {
	if meta == nil || meta.VariantOf != "" {
		return row
	}
	_, body := unwrapLambda(findFuncBody(e.prog, funcName))
	if body == nil {
		return row
	}
	callees := requiresCallees([]core.CoreExpr{body}, funcName, e.owner, e.prog, e.imported)
	if len(callees) == 0 {
		return row // nothing to check: no new solver work and no new output
	}
	ef, skip := e.encode(funcName, meta, true)
	if skip != nil {
		return withUnchecked(row, callees, skip.Reason)
	}
	boundedDepth := 0
	if ef.depth > 0 && isRecursiveInModule(ef.innerBody, "", funcName, e.owner) {
		boundedDepth = ef.depth
	}
	if ef.enc.HOFBoundedDepth > boundedDepth {
		boundedDepth = ef.enc.HOFBoundedDepth
	}
	cfg := SolverConfig{Timeout: e.opts.Timeout}
	var violations []VerifyResult
	var undecided []string
	for _, ob := range ef.enc.Obligations {
		if isNumericObligation(ob.Callee) {
			continue // int64 / NaN obligations are not this check's (no ensures, no proof to qualify)
		}
		sr, err := solveChecked(ob.SMTLib, cfg)
		if err != nil {
			undecided = append(undecided, ob.Callee)
			continue
		}
		r := solverVerifyResult(funcName, sr, boundedDepth, false)
		switch {
		case r.Status == "verified":
			row.RequiresChecked = append(row.RequiresChecked, ob.Callee)
		case r.Status == "counterexample" && !ob.DependsOnUninterpreted:
			row.RequiresChecked = append(row.RequiresChecked, ob.Callee)
			r.ReasonCode = verification.RequiresViolation
			r.Reason = requiresReason(ob.Callee)
			r.Model = formatModelBindings(r.Model, ob.SMTLib)
			violations = append(violations, r)
		default:
			// inconclusive, unknown, or a model over an uninterpreted value:
			// undecided, so neither checked nor a finding — but said so.
			undecided = append(undecided, ob.Callee)
		}
	}
	if len(undecided) > 0 {
		row = withUnchecked(row, undecided, "the solver could not decide the call (inconclusive, or the model rests on an uninterpreted value)")
	}
	if len(violations) == 0 {
		return row
	}
	if e.opts.EnforceCallerRequires {
		v := violations[0]
		reasons := make([]string, len(violations))
		for i, x := range violations {
			reasons[i] = x.Reason
		}
		return VerifyResult{
			Function:        funcName,
			Status:          "counterexample",
			ReasonCode:      verification.RequiresViolation,
			Reason:          strings.Join(reasons, "; ") + " (the function has no ensures; checked under --strict)",
			Model:           v.Model,
			Duration:        v.Duration,
			RequiresChecked: row.RequiresChecked,
		}
	}
	for _, v := range violations {
		row.Caveats = append(row.Caveats, Caveat{Kind: CaveatRequiresViolation, Detail: v.Reason + "; " + callerRequiresAdvice, Model: v.Model})
	}
	return row
}

// withUnchecked adds the requires_unchecked caveat: the callees reached (deduplicated,
// sorted) whose requires were not checked in row's function, and why.
func withUnchecked(row VerifyResult, callees []string, reason string) VerifyResult {
	seen := map[string]bool{}
	var names []string
	for _, c := range callees {
		if !seen[c] {
			seen[c] = true
			names = append(names, c)
		}
	}
	sort.Strings(names)
	row.Caveats = append(row.Caveats, Caveat{
		Kind:   CaveatRequiresUnchecked,
		Detail: "calls reaching " + strings.Join(names, ", ") + " (directly or through a helper) were not checked against their requires: " + reason + "; advisory, the exit status is unchanged",
	})
	return row
}
