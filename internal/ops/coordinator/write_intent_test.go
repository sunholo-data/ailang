package coordinator

import (
	"errors"
	"testing"

	"github.com/sunholo-data/ailang/internal/ops/mission/policy"
)

// TST-CHD-01
func TestReplayedIntentExecutesNothingAndReturnsStoredOutcome(t *testing.T) {
	w := NewWriteIntent(KindHandoff, "task-1", "", "sprint-evaluator", []byte("body"))
	calls := 0
	exec := func() (string, error) { calls++; return "dispatched", nil }

	ledger, first, err := GateIntent(FinalizationLedger{}, w, TierAct, true, "owner-a", exec)
	if err != nil {
		t.Fatal(err)
	}
	if !first.Executed || first.Outcome != "dispatched" || calls != 1 {
		t.Fatalf("first run: %+v calls=%d", first, calls)
	}

	// Round-trip the ledger through storage, as a redelivery would see it.
	stored, err := MarshalLedger(ledger)
	if err != nil {
		t.Fatal(err)
	}
	reloaded, err := UnmarshalLedger(stored)
	if err != nil {
		t.Fatal(err)
	}
	_, replay, err := GateIntent(reloaded, w, TierAct, true, "owner-b", exec)
	if err != nil {
		t.Fatal(err)
	}
	if calls != 1 {
		t.Fatalf("replay executed the effect again (calls=%d)", calls)
	}
	if !replay.Replayed || replay.Executed || replay.Outcome != "dispatched" || replay.Verdict != policy.VerdictApprove {
		t.Fatalf("replay should return the stored outcome without executing: %+v", replay)
	}
}

func TestHeldAndShadowIntentsAreRecordedNotExecuted(t *testing.T) {
	for _, c := range []struct {
		tier    string
		verdict string
	}{
		{TierPropose, policy.VerdictHold},
		{TierShadow, policy.VerdictRecordOnly},
		{TierOff, policy.VerdictRefuse},
	} {
		w := NewWriteIntent(KindHandoff, "task-2", "", "x", nil)
		ledger, res, err := GateIntent(FinalizationLedger{}, w, c.tier, true, "o", func() (string, error) {
			t.Fatalf("tier %s executed the effect", c.tier)
			return "", nil
		})
		if err != nil {
			t.Fatal(err)
		}
		e := ledger[intentLedgerPrefix+w.Key]
		if res.Verdict != c.verdict || e.Verdict != c.verdict || e.State != FinalizationDone || e.Rule != "tier "+c.tier {
			t.Errorf("tier %s: result %+v, ledger %+v", c.tier, res, e)
		}
	}
}

func TestMalformedIntentIsRefused(t *testing.T) {
	w := NewWriteIntent("teleport", "task-3", "", "x", nil)
	_, res, err := GateIntent(FinalizationLedger{}, w, TierAct, true, "o", func() (string, error) {
		t.Fatal("a malformed intent executed")
		return "", nil
	})
	var refusal *IntentRefusal
	if !errors.As(err, &refusal) || refusal.Code != "intent_malformed" || res.Reason != "intent_malformed" {
		t.Fatalf("want intent_malformed, got res=%+v err=%v", res, err)
	}
}

func TestFailedExecutionStaysPendingForRetry(t *testing.T) {
	w := NewWriteIntent(KindHandoff, "task-4", "", "x", nil)
	ledger, _, err := GateIntent(FinalizationLedger{}, w, TierAct, true, "o", func() (string, error) {
		return "", errors.New("store down")
	})
	if err == nil {
		t.Fatal("want the executor's error")
	}
	if ledger.IsDone(intentLedgerPrefix + w.Key) {
		t.Fatal("a failed effect was recorded done; a retry would skip it")
	}
}

// The handoff intent's key is the handoff message id: one identity.
func TestHandoffIntentKeyIsTheMessageID(t *testing.T) {
	for _, work := range []string{"", "0123456789abcdef0123"} {
		if got, want := HandoffIntent("task-5", "sprint-evaluator", work).Key, HandoffMessageIDForWork("task-5", "sprint-evaluator", work); got != want {
			t.Errorf("work %q: intent key %q != message id %q", work, got, want)
		}
	}
}

func TestIntentKeyDependsOnEveryField(t *testing.T) {
	base := NewWriteIntent(KindMergePR, "t", "", "repo#1", []byte("p"))
	for name, other := range map[string]WriteIntent{
		"task":    NewWriteIntent(KindMergePR, "u", "", "repo#1", []byte("p")),
		"kind":    NewWriteIntent(KindHandoff, "t", "", "repo#1", []byte("p")),
		"target":  NewWriteIntent(KindMergePR, "t", "", "repo#2", []byte("p")),
		"payload": NewWriteIntent(KindMergePR, "t", "", "repo#1", []byte("q")),
	} {
		if other.Key == base.Key {
			t.Errorf("changing %s did not change the key", name)
		}
	}
}

func TestHandoffTierReadsHandoffRowsOnly(t *testing.T) {
	// skip_approval is (approval_card, act): it must not auto-approve a
	// handoff, which it never did.
	if got := handoffTier(&AgentConfig{SkipApproval: true}, "next"); got != TierPropose {
		t.Fatalf("skip_approval made a handoff %s", got)
	}
	if got := handoffTier(&AgentConfig{AutoApproveHandoffTo: []string{"next"}}, "next"); got != TierAct {
		t.Fatalf("per-edge grant: %s", got)
	}
	if got := handoffTier(&AgentConfig{AutoApproveHandoffTo: []string{"next"}}, "other"); got != TierPropose {
		t.Fatalf("per-edge grant leaked to another target: %s", got)
	}
}
