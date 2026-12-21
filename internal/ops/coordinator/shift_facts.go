package coordinator

import (
	"fmt"
	"slices"
	"strings"
	"time"
)

// The shift-facts header (M-COUNTING-HOUSE-DISCIPLINE W6, D5; M9).
//
// Every dispatched run starts with a short statement of the facts of its
// shift, generated from the agent's intent rows: what happens to its work,
// what checks it, whether it may be compared with another harness, and its
// limits. Truth in the prompt, as a fixed text that is versioned and reviewed
// like code; the version is banked on every run (TaskCompletion.HeaderVersion)
// so a change of wording is a visible boundary in the data.
//
// D5 (Mark, 2026-11-30): a shadow is told it is a shadow, and the primary is
// told its run may be compared with another harness's, so the ONLY line that
// differs between the two is the shadow's "will not land". Shadows ran without
// a header until this version, which makes the before/after on the shadow
// stream the measurement D5 asks for.
//
// The header goes in the system role (memory: teaching in the system role
// survives compaction; a user-message preamble does not).

// ShiftFactsVersion names the header's wording. Bump it whenever the text
// changes: TestShiftFactsVersionPinsTheText fails until you do.
const ShiftFactsVersion = "sf-1"

// ShiftCaps are the run's limits, as dispatched.
type ShiftCaps struct {
	Timeout    string  // wall clock, e.g. "1h"
	MaxCostUSD float64 // 0 = no per-task cost cap
}

// Header line keys, in order. The shadow's "will not land" line is the only
// one that depends on whether the run is the shadow.
const shiftFactsWillNotLand = "- Your output will not land: nothing you produce is pushed, merged, opened as a PR or sent anywhere. Do the task exactly as you would if it did."

// HeaderFor renders the header for one run of agent, and its version.
func HeaderFor(agent *AgentConfig, shadow bool, caps ShiftCaps) (text, version string) {
	if agent == nil {
		return "", ""
	}
	rows := agent.effectiveRows()
	var b strings.Builder
	fmt.Fprintf(&b, "SHIFT FACTS (%s). How this run works. These are facts about the run, not extra instructions.\n", ShiftFactsVersion)
	fmt.Fprintf(&b, "- You are running as agent %q.\n", agent.ID)
	fmt.Fprintf(&b, "- What happens to your work: %s\n", landingFact(rows))
	fmt.Fprintf(&b, "- What checks it: %s\n", checkingFact(agent, rows))
	if agent.Shadow != nil && agent.Shadow.Enabled {
		b.WriteString("- Your run may be compared with another harness's run of the same task. Both are graded the same way.\n")
		if shadow {
			b.WriteString(shiftFactsWillNotLand + "\n")
		}
	}
	fmt.Fprintf(&b, "- Limits: %s. If you reach a limit, stop and say where you stopped: the run then ends escalated for a person to pick up, not failed.\n", capsFact(caps))
	return b.String(), ShiftFactsVersion
}

func rowTier(rows []IntentRow, kind string) string {
	for _, r := range rows {
		if r.Intent == IntentAny && r.Kind == kind && r.Target == "" {
			return r.Tier
		}
	}
	return TierPropose
}

func landingFact(rows []IntentRow) string {
	if rowTier(rows, KindApprovalCard) != TierAct {
		return "you are a proposer. Nothing you produce lands until a person approves it."
	}
	if rowTier(rows, KindMergePR) == TierAct {
		return "no approval card is raised for your work, and its pull request may merge automatically once its checks pass."
	}
	return "no approval card is raised for your work; its pull request is merged by a person."
}

func checkingFact(agent *AgentConfig, rows []IntentRow) string {
	parts := []string{"CI runs on your branch's pull request"}
	if slices.Contains(agent.TriggerOnComplete, "sprint-evaluator") || slices.Contains(agent.AutoApproveHandoffTo, "sprint-evaluator") {
		parts = append(parts, "sprint-evaluator scores the work against its plan")
	}
	if rowTier(rows, KindApprovalCard) != TierAct {
		parts = append(parts, "a person reviews the result before it lands")
	}
	return strings.Join(parts, "; ") + "."
}

func capsFact(c ShiftCaps) string {
	limits := []string{}
	if c.Timeout != "" {
		limits = append(limits, "wall clock "+c.Timeout)
	}
	if c.MaxCostUSD > 0 {
		limits = append(limits, fmt.Sprintf("cost $%.2f", c.MaxCostUSD))
	}
	limits = append(limits, "your harness's turn and output limits")
	return strings.Join(limits, ", ")
}

// shiftCapsOf reads the caps a dispatch carries.
func shiftCapsOf(p DispatchParams) ShiftCaps {
	return ShiftCaps{Timeout: p.Timeout, MaxCostUSD: p.MaxCostUSD}
}

// shiftFactsLedgerKey records, on the task's ledger, the header version its
// agent ran under (Outcome), as the job reported it.
const shiftFactsLedgerKey = "shift_facts"

// HeaderVersion returns the shift-facts version the task ran under, or "".
func (l FinalizationLedger) HeaderVersion() string {
	return l[shiftFactsLedgerKey].Outcome
}

// recordHeaderVersion banks the version the job reported. The job's report is
// the record, not the dispatch: an older job that ignored the header reports
// none, and the task then honestly carries none.
func (f *finalizer) recordHeaderVersion() {
	cs, ok := f.strategy.(*CloudStrategy)
	if !ok || cs.Completion.HeaderVersion == "" || f.ledger.IsDone(shiftFactsLedgerKey) {
		return
	}
	if f.ledger == nil {
		f.ledger = FinalizationLedger{}
	}
	f.ledger[shiftFactsLedgerKey] = FinalizationEntry{State: FinalizationDone, At: time.Now(), Attempt: 1, Kind: "shift_facts", Outcome: cs.Completion.HeaderVersion}
}
