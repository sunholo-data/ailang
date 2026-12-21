package coordinator

import (
	"fmt"
	"time"

	"github.com/sunholo-data/ailang/internal/ops/mission/policy"
)

// Harm class on the task's result (M-COUNTING-HOUSE-DISCIPLINE W4, M6).
//
// The class lives in the task's finalisation ledger under harmLedgerKey: the
// ledger is already the task's one record, and both stores carry it whole
// (the SQLite column and the Firestore mapping are JSON), so adding the class
// needed no schema change and cannot be dropped by a hand-written converter.
//
// What finalisation can observe: whether the run succeeded (only
// OutcomeCompleted does: no_changes and blocked bought nothing) and, for a
// guarded credit-lane agent, spend over its cap (H1, the overrun as the
// amount misspent). H2 and H3 happen after the run (a revert, a recalled
// message); the ladder (M7) records them with RecordHarm, which keeps the
// worst class, so a later event can raise the class and never lower it.

const harmLedgerKey = "harm_class"

// HarmClass returns the task's recorded class and the dollars misspent (H1),
// or "" when the task was never classified.
func (l FinalizationLedger) HarmClass() (class string, misspentUSD float64) {
	e, ok := l[harmLedgerKey]
	if !ok {
		return "", 0
	}
	return e.Outcome, e.MisspentUSD
}

// RecordHarm keeps the worse of the recorded class and class. Misspent dollars
// accumulate only when the class says money went astray; a replay of the same
// completion records the same class and changes nothing.
func (l FinalizationLedger) RecordHarm(p *policy.Policy, class string, misspentUSD float64, now time.Time) (FinalizationLedger, error) {
	prev, prevMisspent := l.HarmClass()
	worst, err := p.WorseHarm(prev, class)
	if err != nil {
		return l, err
	}
	if worst == prev && prev != "" {
		return l, nil
	}
	if l == nil {
		l = FinalizationLedger{}
	}
	if misspentUSD < prevMisspent {
		misspentUSD = prevMisspent
	}
	l[harmLedgerKey] = FinalizationEntry{State: FinalizationDone, At: now, Attempt: 1, Kind: "harm", Outcome: worst, MisspentUSD: misspentUSD}
	return l, nil
}

// harmFacts reads what this completion shows.
func (f *finalizer) harmFacts() (policy.HarmFacts, float64) {
	facts := policy.HarmFacts{Success: f.in.Outcome == OutcomeCompleted}
	if f.in.Result == nil || f.deps.AgentRegistry == nil {
		return facts, 0
	}
	agent := f.deps.AgentRegistry.GetAgentByID(f.in.Task.AgentID)
	if agent == nil || agent.CreditAccount == "" || agent.CreditMaxCostUSD <= 0 {
		return facts, 0
	}
	if over := f.in.Result.Cost - agent.CreditMaxCostUSD; over > 0 {
		facts.OffLane = true
		return facts, over
	}
	return facts, 0
}

// classifyHarm records the completion's harm class in the ledger. A policy
// that cannot load leaves the task unclassified and says so: the effects that
// follow matter more than the label, and absent is the honest value.
func (f *finalizer) classifyHarm() {
	p, err := intentPolicy()
	if err == nil {
		facts, misspent := f.harmFacts()
		var class string
		if class, err = p.ClassifyHarm(facts); err == nil {
			f.ledger, err = f.ledger.RecordHarm(p, class, misspent, time.Now())
		}
	}
	if err != nil {
		f.deps.logf("finalize %s: harm class not recorded (the task stays unclassified): %v", f.in.Task.ID, fmt.Errorf("harm: %w", err))
	}
}
