package types

// rowCounters persists the Unifier's fresh row-variable counters across
// InferWithConstraints and CheckCoreExpr calls on the same CoreTypeChecker
// (#2334), matching CoreTypeChecker.inferFreshCounter (M-TVAR-COLLISION-FIX).
//
// Without this, every call starts a new Unifier with rowVarCounter == 0 and
// rowUnifier.freshCounter == 0. A contract clause checks its parameters at
// their scheme's row variables (sig.Instantiate), so a scheme carrying
// `ρ_empty_N` from the declaration's own body collided with the clause
// unifier's freshly minted `ρ_empty_N` and failed TC_REC_003 (occurs check).
type rowCounters struct {
	recordRow  int // Unifier.rowVarCounter (ρ_empty_N)
	unifierRow int // RowUnifier.freshCounter (ρuN)
}

func (tc *CoreTypeChecker) restoreFreshCounters(ctx *InferenceContext) {
	ctx.freshCounter = tc.inferFreshCounter
	if ctx.unifier == nil {
		return
	}
	ctx.unifier.rowVarCounter = tc.inferRowCounters.recordRow
	if ctx.unifier.rowUnifier != nil {
		ctx.unifier.rowUnifier.freshCounter = tc.inferRowCounters.unifierRow
	}
}

func (tc *CoreTypeChecker) saveFreshCounters(ctx *InferenceContext) {
	tc.inferFreshCounter = ctx.freshCounter
	if ctx.unifier == nil {
		return
	}
	tc.inferRowCounters.recordRow = ctx.unifier.rowVarCounter
	if ctx.unifier.rowUnifier != nil {
		tc.inferRowCounters.unifierRow = ctx.unifier.rowUnifier.freshCounter
	}
}
