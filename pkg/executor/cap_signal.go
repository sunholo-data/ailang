package executor

// Cap signals (M-COUNTING-HOUSE-DISCIPLINE W6, M8).
//
// A run that stopped because it hit a cap did not fail: it ran out of room.
// The coordinator ends such a task escalated/cap_reached rather than failed,
// so a human sees unfinished work with the reason, instead of a red row that
// reads like a model mistake. This is the one place that says which finish
// reasons are caps, over the canonical vocabulary above.

// Cap signal names, as banked on the completion (pubsub.TaskCompletion.CapSignal).
const (
	CapSignalLength        = "length"         // output truncated at the token cap
	CapSignalStepExhausted = "step_exhausted" // out of turns or steps
	CapSignalCostKilled    = "cost_killed"    // a cost budget stopped the run
	CapSignalTokenCap      = "token_cap"      // the cumulative-token (thrash) ceiling stopped the run
)

// CapSignal reports whether a run ended on a cap, and which. A timeout, an
// idle kill or a crash is not a cap: those are harness or model faults and
// stay failures. Native step-limit spellings ("max_turns" from claude,
// "max_steps" from agent runners) are the same cap as step_exhausted, as the
// eval categoriser already treats them.
func CapSignal(r *Result) (string, bool) {
	if r == nil {
		return "", false
	}
	if r.CostKilledAt > 0 {
		return CapSignalCostKilled, true
	}
	if r.ThrashKilledAt > 0 {
		return CapSignalTokenCap, true
	}
	switch r.FinishReason {
	case FinishLength:
		return CapSignalLength, true
	case FinishStepExhausted, "max_steps", "max_turns":
		return CapSignalStepExhausted, true
	case FinishCostExhausted:
		return CapSignalCostKilled, true
	case FinishThrashAborted:
		return CapSignalTokenCap, true
	}
	return "", false
}
