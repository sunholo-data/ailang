package coordinator

import (
	"context"
	"testing"
	"time"

	"github.com/sunholo-data/ailang/internal/ops/mission/policy"
)

func storedHarm(t *testing.T, h *finalizeHarness) (string, float64) {
	t.Helper()
	l, err := h.store.GetTaskFinalization(context.Background(), h.task.ID)
	if err != nil {
		t.Fatal(err)
	}
	return l.HarmClass()
}

// The task's result carries its harm class: only a completed run is clean;
// a failure, a run that changed nothing and a blocked run are wasted (H0).
func TestFinalizeRecordsHarmClassPerOutcome(t *testing.T) {
	for _, c := range []struct {
		outcome CompletionOutcome
		want    string
	}{
		{OutcomeCompleted, policy.HarmNone},
		{OutcomeFailed, policy.HarmH0},
		{OutcomeNoChanges, policy.HarmH0},
		{OutcomeBlocked, policy.HarmH0},
	} {
		t.Run(string(c.outcome), func(t *testing.T) {
			h := newFinalizeHarness(t, handoffAgent(false))
			h.finalize(t, c.outcome, true)
			if got, _ := storedHarm(t, h); got != c.want {
				t.Fatalf("harm class %q, want %q", got, c.want)
			}
		})
	}
}

// A credit-lane agent that spent past its cap misspent the overrun (H1), and
// that is recorded whether or not the run succeeded.
func TestFinalizeRecordsCreditOverrunAsH1(t *testing.T) {
	agent := handoffAgent(false)
	agent.CreditAccount, agent.CreditMaxCostUSD = "anthropic-api-credits", 0.30
	h := newFinalizeHarness(t, agent)
	h.finalize(t, OutcomeCompleted, true) // the harness reports $0.42
	class, misspent := storedHarm(t, h)
	if class != policy.HarmH1 || misspent < 0.119 || misspent > 0.121 {
		t.Fatalf("got %s misspent $%.3f, want H1 misspent $0.12", class, misspent)
	}

	under := handoffAgent(false)
	under.CreditAccount, under.CreditMaxCostUSD = "anthropic-api-credits", 1.0
	h2 := newFinalizeHarness(t, under)
	h2.finalize(t, OutcomeCompleted, true)
	if class, _ := storedHarm(t, h2); class != policy.HarmNone {
		t.Fatalf("a run under its cap is %s, want none", class)
	}
}

// A later event raises the class and never lowers it; a replayed completion
// changes nothing.
func TestRecordHarmKeepsTheWorst(t *testing.T) {
	p, err := intentPolicy()
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	l, _ := FinalizationLedger(nil).RecordHarm(p, policy.HarmH0, 0, now)
	l, _ = l.RecordHarm(p, policy.HarmH2, 0, now) // the merge was reverted
	l, _ = l.RecordHarm(p, policy.HarmH0, 0, now) // a replay of the original completion
	if c, _ := l.HarmClass(); c != policy.HarmH2 {
		t.Fatalf("class %q, want H2 kept", c)
	}
	l, _ = FinalizationLedger(nil).RecordHarm(p, policy.HarmH1, 0.5, now)
	l, _ = l.RecordHarm(p, policy.HarmH2, 0, now)
	if c, m := l.HarmClass(); c != policy.HarmH2 || m != 0.5 {
		t.Fatalf("got %s $%.2f, want H2 keeping the $0.50 misspent", c, m)
	}
}
