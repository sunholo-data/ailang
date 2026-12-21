package coordinator

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/sunholo-data/ailang/internal/ops/mission/policy"
	"github.com/sunholo-data/ailang/internal/ops/pubsub"
)

func noExec(t *testing.T) func() (string, error) {
	return func() (string, error) {
		t.Fatal("the effect ran")
		return "", nil
	}
}

// TST-CHD-02
func TestOpenPRForAlreadyLandedBranchIsRefusedHardNo(t *testing.T) {
	w := OpenPRIntent("task-1", "sunholo-data/ailang", "coordinator/task-1", "dev")
	rec, err := GateJobIntent(w, OpenPRTier, func() policy.PRFacts {
		return policy.PRFacts{ReadOK: true, Landed: true, Ahead: true}
	}, noExec(t))
	var refusal *IntentRefusal
	if !errors.As(err, &refusal) || refusal.Code != "ineligible_already_landed" {
		t.Fatalf("want ineligible_already_landed, got %v", err)
	}
	if rec.Verdict != policy.VerdictRefuse || rec.Reason != "ineligible_already_landed" || rec.Kind != KindOpenPR {
		t.Fatalf("record: %+v", rec)
	}
	p, err := intentPolicy()
	if err != nil {
		t.Fatal(err)
	}
	if q, err := p.Route(rec.Reason); err != nil || q != policy.QueueHardNo {
		t.Fatalf("%s routes to %q (%v), want hard_no", rec.Reason, q, err)
	}
}

// A failed read during eligibility is outcome_unknown, never ineligible_*:
// not knowing is not evidence that the branch landed.
func TestEligibilityReadErrorIsOutcomeUnknown(t *testing.T) {
	for _, kind := range []string{KindOpenPR, KindMergePR} {
		w := NewWriteIntent(kind, "task-2", "", "r#1", nil)
		rec, err := GateJobIntent(w, TierAct, func() policy.PRFacts {
			return policy.PRFacts{ReadOK: false, Landed: true, Ahead: true}
		}, noExec(t))
		var refusal *IntentRefusal
		if !errors.As(err, &refusal) || refusal.Code != PROutcomeUnknown || rec.Reason != PROutcomeUnknown {
			t.Errorf("%s: want outcome_unknown, got rec=%+v err=%v", kind, rec, err)
		}
	}
}

func TestFailedEffectIsOutcomeUnknown(t *testing.T) {
	w := OpenPRIntent("task-3", "o/r", "b", "main")
	rec, err := GateJobIntent(w, OpenPRTier, func() policy.PRFacts {
		return policy.PRFacts{ReadOK: true, Ahead: true}
	}, func() (string, error) { return "", errors.New("502") })
	var refusal *IntentRefusal
	if !errors.As(err, &refusal) || refusal.Code != PROutcomeUnknown || rec.Outcome != PROutcomeUnknown {
		t.Fatalf("want outcome_unknown, got rec=%+v err=%v", rec, err)
	}
}

func TestHeldMergeReadsNothingAndRunsNothing(t *testing.T) {
	w := MergePRIntent("task-4", "o/r", 7, "sha")
	rec, err := GateJobIntent(w, TierPropose, func() policy.PRFacts {
		t.Fatal("a held intent read GitHub")
		return policy.PRFacts{}
	}, noExec(t))
	if err != nil || rec.Verdict != policy.VerdictHold || rec.Outcome != policy.VerdictHold {
		t.Fatalf("want a recorded hold, got rec=%+v err=%v", rec, err)
	}
}

func TestEligibleOpenRuns(t *testing.T) {
	w := OpenPRIntent("task-5", "o/r", "b", "main")
	rec, err := GateJobIntent(w, OpenPRTier, func() policy.PRFacts {
		return policy.PRFacts{ReadOK: true, Ahead: true}
	}, func() (string, error) { return PROutcomeOpened, nil })
	if err != nil || rec.Verdict != policy.VerdictApprove || rec.Outcome != PROutcomeOpened {
		t.Fatalf("rec=%+v err=%v", rec, err)
	}
}

func TestFilesOutsidePatterns(t *testing.T) {
	got := FilesOutsidePatterns([]string{"design_docs/**/*.md"}, []string{"design_docs/a/b.md", "main.go"})
	if !reflect.DeepEqual(got, []string{"main.go"}) {
		t.Fatalf("got %v", got)
	}
	if got := FilesOutsidePatterns(nil, []string{"a.md"}); len(got) != 1 {
		t.Fatalf("no declared patterns must leave every file outside, got %v", got)
	}
}

func TestMergeIntentRecords(t *testing.T) {
	at := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC).Format(time.RFC3339)
	recs := []pubsub.WriteIntentRecord{
		{Key: "wi:a", Kind: KindOpenPR, Verdict: "approve", Outcome: PROutcomeOpened, At: at},
		{Key: "wi:b", Kind: KindMergePR, Verdict: "approve", Reason: PROutcomeUnknown, Outcome: PROutcomeUnknown, At: at},
	}
	l := FinalizationLedger(nil).MergeIntentRecords(recs)
	if !l.IsDone(intentLedgerPrefix+"wi:a") || l[intentLedgerPrefix+"wi:a"].Outcome != PROutcomeOpened {
		t.Errorf("opened intent not recorded done: %+v", l)
	}
	if l.IsDone(intentLedgerPrefix + "wi:b") {
		t.Errorf("an outcome_unknown intent was recorded done")
	}
	// A replayed completion never overwrites what the ledger already settled.
	replay := []pubsub.WriteIntentRecord{{Key: "wi:a", Kind: KindOpenPR, Verdict: "refuse", Reason: "ineligible_already_landed", At: at}}
	if got := l.MergeIntentRecords(replay)[intentLedgerPrefix+"wi:a"].Outcome; got != PROutcomeOpened {
		t.Errorf("replay overwrote a done entry: outcome %q", got)
	}
}

// The job's records reach the task's ledger through finalisation.
func TestFinalizeRecordsTheJobsIntents(t *testing.T) {
	h := newFinalizeHarness(t, handoffAgent(false))
	strategy := &CloudStrategy{Completion: pubsub.TaskCompletion{
		BaseCommit: "abc", HeadCommit: "def",
		Intents: []pubsub.WriteIntentRecord{{Key: "wi:open", Kind: KindOpenPR, Verdict: "approve", Outcome: PROutcomeOpened, At: time.Now().UTC().Format(time.RFC3339)}},
	}}
	report, err := FinalizeTaskCompletion(context.Background(), h.deps, FinalizeInput{
		Task: h.task, Result: &ExecuteResult{Success: true, SessionID: "s"}, Outcome: OutcomeCompleted,
	}, strategy)
	if err != nil {
		t.Fatal(err)
	}
	if e := report.Ledger[intentLedgerPrefix+"wi:open"]; e.Kind != KindOpenPR || e.Outcome != PROutcomeOpened {
		t.Fatalf("the job's open_pr intent is not in the ledger: %+v", report.Ledger)
	}
}
