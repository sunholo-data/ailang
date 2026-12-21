package coordinator

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"testing"

	"github.com/sunholo-data/ailang/internal/ops/messaging"
	"github.com/sunholo-data/ailang/internal/ops/mission/policy"
)

// intentForKind builds one intent of each kind, through the constructor the
// production path uses where there is one.
func intentForKind(kind string) WriteIntent {
	switch kind {
	case KindHandoff:
		return HandoffIntent("task-k", "sprint-evaluator", "work-1")
	case KindPushBranch:
		return PushBranchIntent("task-k", "o/r", "coordinator/task-k", "abc123")
	case KindOpenPR:
		return OpenPRIntent("task-k", "o/r", "coordinator/task-k", "dev")
	case KindMergePR:
		return MergePRIntent("task-k", "o/r", 7, "abc123")
	case KindSendMessage:
		return SendMessageIntent("task-k", HumanApprovalInbox, "task-k:approval", []byte("decide"))
	case KindPostComment:
		return PostCommentIntent("task-k", "o/r", 12, "stage done")
	}
	return NewWriteIntent(kind, "task-k", "", "o/r:dev", []byte(kind))
}

// eligibilityForKind is the live check each kind runs, with facts that pass.
// Kinds with no live state to re-read (a push, a direct push, an approval card,
// a handoff) have none: intake and the tier are their whole gate.
func eligibilityForKind(kind string) eligibilityCheck {
	switch kind {
	case KindOpenPR, KindMergePR:
		return func(p *policy.Policy) (bool, string, error) {
			return p.EligiblePR(policy.PRFacts{Kind: kind, ReadOK: true, Ahead: true})
		}
	case KindSendMessage, KindPostComment:
		return func(p *policy.Policy) (bool, string, error) {
			return p.EligibleMessage(policy.MessageFacts{Kind: kind, ReadOK: true, TargetKnown: true})
		}
	}
	return nil
}

// TST-CHD-01 (extended over all eight kinds, M12)
func TestEveryKindPassesTheGateOnceAndReplaysWithoutExecuting(t *testing.T) {
	p, err := intentPolicy()
	if err != nil {
		t.Fatal(err)
	}
	kinds, err := p.Kinds()
	if err != nil {
		t.Fatal(err)
	}
	if len(kinds) != 8 {
		t.Fatalf("the policy has %d kinds, want the eight of W1: %v", len(kinds), kinds)
	}
	for _, kind := range kinds {
		t.Run(kind, func(t *testing.T) {
			w := intentForKind(kind)
			if w.Kind != kind {
				t.Fatalf("constructor for %q built kind %q: the Go wire name drifted from the module", kind, w.Kind)
			}
			calls := 0
			exec := func() (string, error) { calls++; return "done", nil }
			ledger, first, err := gateIntent(FinalizationLedger{}, w, TierAct, true, "owner-a", eligibilityForKind(kind), exec)
			if err != nil {
				t.Fatal(err)
			}
			if !first.Executed || calls != 1 || first.Verdict != policy.VerdictApprove {
				t.Fatalf("first run: %+v calls=%d", first, calls)
			}
			stored, err := MarshalLedger(ledger)
			if err != nil {
				t.Fatal(err)
			}
			reloaded, err := UnmarshalLedger(stored)
			if err != nil {
				t.Fatal(err)
			}
			if e := reloaded[intentLedgerPrefix+w.Key]; e.Kind != kind || e.Rule != "tier act" {
				t.Fatalf("the ledger record lost the kind or rule: %+v", e)
			}
			_, replay, err := gateIntent(reloaded, w, TierAct, true, "owner-b", eligibilityForKind(kind), exec)
			if err != nil {
				t.Fatal(err)
			}
			if calls != 1 || !replay.Replayed || replay.Executed || replay.Outcome != "done" {
				t.Fatalf("replay must return the stored outcome without executing: %+v calls=%d", replay, calls)
			}
		})
	}
}

func TestIneligibleMessageIsRecordedRefusedAndNeverExecuted(t *testing.T) {
	for _, c := range []struct {
		name    string
		w       WriteIntent
		known   bool
		readErr error
		reason  string
	}{
		{"unknown inbox", SendMessageIntent("task-m", "nobody-reads-this", "", []byte("hi")), false, nil, "ineligible_inbox_unknown"},
		{"comment with no thread", PostCommentIntent("task-m", "o/r", 0, "hi"), false, nil, "intent_malformed"},
		{"failed read", SendMessageIntent("task-m", "user", "", []byte("hi")), true, errors.New("registry unavailable"), "outcome_unknown"},
	} {
		t.Run(c.name, func(t *testing.T) {
			calls := 0
			exec := func() (string, error) { calls++; return "sent", nil }
			known := func() (bool, error) { return c.known, c.readErr }
			ledger, res, err := GateMessageIntent(FinalizationLedger{}, c.w, "owner", known, exec)
			if err != nil {
				t.Fatal(err)
			}
			if calls != 0 || res.Executed || res.Verdict != policy.VerdictRefuse || res.Reason != c.reason {
				t.Fatalf("want refused %s and nothing executed: %+v calls=%d", c.reason, res, calls)
			}
			e := ledger[intentLedgerPrefix+c.w.Key]
			if e.Reason != c.reason || e.Verdict != policy.VerdictRefuse || !ledger.IsDone(intentLedgerPrefix+c.w.Key) {
				t.Fatalf("the refusal must be on the ledger, where the histogram reads it: %+v", e)
			}
			_, replay, _ := GateMessageIntent(ledger, c.w, "owner", known, exec)
			if calls != 0 || !replay.Replayed || replay.Reason != c.reason {
				t.Fatalf("replaying a refusal must return it, not execute: %+v calls=%d", replay, calls)
			}
		})
	}
}

func TestTaskChainCommentPostsOncePerBodyAndIssue(t *testing.T) {
	store := NewMockStore()
	var posted []string
	tc := &TaskChain{poster: &GitHubPoster{repo: "o/r"}, store: store, commentFn: func(repo string, issue int, body string) error {
		posted = append(posted, fmt.Sprintf("%s#%d %s", repo, issue, body))
		return nil
	}}
	ctx := context.Background()
	for i := 0; i < 2; i++ { // a re-run stage hook posts the same words again
		if err := tc.postComment(ctx, "task-c", "", 12, "Design doc ready"); err != nil {
			t.Fatal(err)
		}
	}
	if err := tc.postComment(ctx, "task-c", "", 12, "Sprint plan ready"); err != nil {
		t.Fatal(err)
	}
	if len(posted) != 2 || posted[0] != "o/r#12 Design doc ready" || posted[1] != "o/r#12 Sprint plan ready" {
		t.Fatalf("want each comment posted once, in the default repo: %q", posted)
	}
	l, _ := store.GetTaskFinalization(ctx, "task-c")
	w := PostCommentIntent("task-c", "o/r", 12, "Design doc ready")
	if e := l[intentLedgerPrefix+w.Key]; e.Kind != KindPostComment || e.Outcome != CommentOutcomePosted || e.Target != "o/r#12" {
		t.Fatalf("the comment's record is missing from the task's ledger: %+v", e)
	}

	// A comment that names no issue is refused on the record, not posted.
	err := tc.postComment(ctx, "task-c", "o/r", 0, "orphan")
	var ref *IntentRefusal
	if !errors.As(err, &ref) || ref.Code != "intent_malformed" || len(posted) != 2 {
		t.Fatalf("want intent_malformed and nothing posted, got %v (posted %d)", err, len(posted))
	}

	// A failed post stays pending, so the next run posts it.
	failing := true
	tc.commentFn = func(repo string, issue int, body string) error {
		if failing {
			return errors.New("502")
		}
		posted = append(posted, body)
		return nil
	}
	if err := tc.postComment(ctx, "task-c", "", 12, "Implementation done"); err == nil {
		t.Fatal("a failed post must report its error")
	}
	failing = false
	if err := tc.postComment(ctx, "task-c", "", 12, "Implementation done"); err != nil || posted[len(posted)-1] != "Implementation done" {
		t.Fatalf("the retry must post: %v %q", err, posted)
	}
}

func TestApprovalNoticeIsASendMessageIntentFiledOnce(t *testing.T) {
	reg := NewAgentRegistry()
	reg.SetTriageOnlyInboxes([]string{HumanApprovalInbox})
	store, err := messaging.OpenStore(filepath.Join(t.TempDir(), "collaboration.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })
	f := &finalizer{
		deps: &FinalizeDeps{MsgStore: store, AgentRegistry: reg},
		in:   FinalizeInput{Task: &TaskRecord{ID: "task-notice1", AgentID: "gone-agent", Title: "a doc"}},
	}
	f.notifyApproval(context.Background(), "decide")
	f.notifyApproval(context.Background(), "decide") // a redelivered finalisation

	msgs, err := store.ListInboxMessages(messaging.InboxListOptions{IncludeRead: true})
	if err != nil || len(msgs) != 1 {
		t.Fatalf("want one notice, got %d (%v)", len(msgs), err)
	}
	e := f.ledger[intentLedgerPrefix+"task-notice1:approval"]
	if e.Kind != KindSendMessage || e.Target != HumanApprovalInbox || e.Outcome != MessageOutcomeSent || e.Verdict != policy.VerdictApprove {
		t.Fatalf("the notice's record is missing or wrong: %+v", e)
	}
}

func TestInboxKnown(t *testing.T) {
	reg := NewAgentRegistry()
	reg.SetTriageOnlyInboxes([]string{"user"})
	for _, c := range []struct {
		reg   *AgentRegistry
		inbox string
		want  bool
	}{
		{reg, HumanApprovalInbox, true},
		{reg, "user", true},
		{reg, "nobody", false},
		{reg, "", false},
		{nil, HumanApprovalInbox, true},
		{nil, "user", false},
	} {
		if got := InboxKnown(c.reg, c.inbox); got != c.want {
			t.Errorf("InboxKnown(%v, %q) = %v, want %v", c.reg != nil, c.inbox, got, c.want)
		}
	}
}
