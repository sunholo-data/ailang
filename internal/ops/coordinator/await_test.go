package coordinator

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/sunholo-data/ailang/internal/ops/mission/policy"
	"github.com/sunholo-data/ailang/internal/ops/pubsub"
)

func seedAwait(t *testing.T, f *stageCrossingFixture, until time.Time) string {
	t.Helper()
	key := intentLedgerPrefix + "wi:merge"
	l := FinalizationLedger{key: {State: FinalizationDone, At: time.Now(), Attempt: 1, Kind: KindMergePR,
		Target: "sunholo-data/ailang#7", Verdict: policy.VerdictApprove, Outcome: PROutcomeAutoMergeEnabled,
		Await: policy.AwaitCIGreen, AwaitUntil: until}}
	if err := f.store.SetTaskFinalization(context.Background(), f.task.ID, l); err != nil {
		t.Fatal(err)
	}
	return key
}

// TST-CHD-12 (sweep): a wait on ci_green past its deadline with the PR still
// open resolves await_deadline_exceeded, routes to the system queue and
// dispatches nothing; before the deadline it stays open.
func TestAwaitPastDeadlineResolvesExceededWithNoFollowUp(t *testing.T) {
	f, d, _ := landedFixture(t, nil) // the PR is still open: no settled PR
	key := seedAwait(t, f, time.Now().Add(-time.Minute))

	d.runLandedCardSweep(context.Background(), "tok")

	l, _ := f.store.GetTaskFinalization(context.Background(), f.task.ID)
	e := l[key]
	if e.AwaitOutcome != policy.ReasonAwaitDeadlineExceeded || e.Reason != policy.ReasonAwaitDeadlineExceeded {
		t.Fatalf("wait not resolved exceeded: %+v", e)
	}
	if q, err := ladderPolicy(t).Route(e.Reason); err != nil || q != policy.QueueSystem {
		t.Fatalf("%s routes to %q (%v), want system", e.Reason, q, err)
	}
	if n := len(sprintPlannerInbox(t, f)); n != 0 {
		t.Fatalf("an exceeded wait dispatched %d follow-up(s)", n)
	}
	task, _ := f.store.GetTask(context.Background(), f.task.ID)
	if task.Status != TaskStatusPendingApproval {
		t.Fatalf("task moved to %s", task.Status)
	}
}

func TestAwaitBeforeDeadlineStaysOpen(t *testing.T) {
	f, d, _ := landedFixture(t, nil)
	key := seedAwait(t, f, time.Now().Add(time.Hour))
	d.runLandedCardSweep(context.Background(), "tok")
	l, _ := f.store.GetTaskFinalization(context.Background(), f.task.ID)
	if l[key].AwaitOutcome != "" {
		t.Fatalf("an open wait before its deadline was settled: %+v", l[key])
	}
}

// A merged PR meets the wait, whenever it lands, and the card resolves as before.
func TestAwaitMetByMergeLetsTheCardResolve(t *testing.T) {
	f, d, _ := landedFixture(t, nil)
	settledPRLookup = func(context.Context, string, string, string) (*LandedPR, error) {
		return &LandedPR{Number: 7, State: "MERGED", HeadRefName: BranchForTask(f.task.ID), MergedAt: "2026-12-01T10:00:00Z"}, nil
	}
	key := seedAwait(t, f, time.Now().Add(-time.Minute)) // landed after the deadline: still met
	d.runLandedCardSweep(context.Background(), "tok")
	l, _ := f.store.GetTaskFinalization(context.Background(), f.task.ID)
	if l[key].AwaitOutcome != "merged" || l[key].Reason == policy.ReasonAwaitDeadlineExceeded {
		t.Fatalf("merge did not meet the wait: %+v", l[key])
	}
	if task, _ := f.store.GetTask(context.Background(), f.task.ID); task.Status != TaskStatusCompleted {
		t.Fatalf("card not resolved by the merge: %s", task.Status)
	}
}

// TST-CHD-12 (intake): a waiting intent with no deadline is refused and nothing runs.
func TestWaitWithoutDeadlineIsRefusedAtIntake(t *testing.T) {
	w := MergePRIntent("task-w", "o/r", 3, "sha")
	w.Await = policy.AwaitCIGreen
	rec, err := GateJobIntent(w, TierAct, nil, noExec(t))
	var refusal *IntentRefusal
	if !errors.As(err, &refusal) || refusal.Code != "await_missing_deadline" || rec.Reason != "await_missing_deadline" {
		t.Fatalf("rec=%+v err=%v", rec, err)
	}
	_, res, err := GateIntent(nil, w, TierAct, true, "o", noExec(t))
	if !errors.As(err, &refusal) || res.Reason != "await_missing_deadline" {
		t.Fatalf("GateIntent: res=%+v err=%v", res, err)
	}
	w.AwaitUntil = time.Now().Add(48 * time.Hour)
	if _, err := GateJobIntent(w, TierAct, nil, noExec(t)); !errors.As(err, &refusal) || refusal.Code != "await_missing_deadline" {
		t.Fatalf("a 48h wait passed intake: %v", err)
	}
}

// A wait is recorded only when the effect ran and is waiting.
func TestWaitIsRecordedOnlyWhenWaiting(t *testing.T) {
	w, err := WithCIAwait(MergePRIntent("task-r", "o/r", 4, "sha"), time.Now())
	if err != nil || w.AwaitUntil.IsZero() {
		t.Fatalf("%+v %v", w, err)
	}
	for _, c := range []struct {
		tier, outcome string
		want          bool
	}{
		{TierAct, PROutcomeAutoMergeEnabled, true},
		{TierAct, "auto_merge_not_enabled", false},
		{TierAct, PROutcomeMerged, false},
		{TierPropose, "", false}, // held: nothing ran
	} {
		rec, _ := GateJobIntent(w, c.tier, nil, func() (string, error) { return c.outcome, nil })
		if got := rec.Await != "" && rec.AwaitUntil != ""; got != c.want {
			t.Errorf("tier %s outcome %q: recorded wait %v, want %v (%+v)", c.tier, c.outcome, got, c.want, rec)
		}
	}
	rec, _ := GateJobIntent(w, TierAct, nil, func() (string, error) { return PROutcomeAutoMergeEnabled, nil })
	l := FinalizationLedger(nil).MergeIntentRecords([]pubsub.WriteIntentRecord{rec})
	if e := l[intentLedgerPrefix+rec.Key]; e.Await != policy.AwaitCIGreen || e.AwaitUntil.IsZero() {
		t.Fatalf("the job's wait did not reach the ledger: %+v", e)
	}
}
