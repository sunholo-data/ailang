package coordinator

import (
	"context"
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"github.com/sunholo-data/ailang/internal/ops/messaging"
	"github.com/sunholo-data/ailang/internal/ops/mission/policy"
	"github.com/sunholo-data/ailang/internal/ops/pubsub"
)

type ladderHarness struct {
	store *SQLiteStore
	msgs  *messaging.Store
	reg   *AgentRegistry
	deps  LadderDeps
}

func newLadderHarness(t *testing.T, agents ...*AgentConfig) *ladderHarness {
	t.Helper()
	dir := t.TempDir()
	store, err := NewSQLiteStore(filepath.Join(dir, "c.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	msgs, err := messaging.OpenStore(filepath.Join(dir, "m.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = msgs.Close() })
	reg := NewAgentRegistry()
	for _, a := range agents {
		if err := reg.Register(a); err != nil {
			t.Fatal(err)
		}
	}
	d, ok := LadderDepsFor(store, reg, msgs, t.Logf)
	if !ok {
		t.Fatal("the SQLite store keeps no ladder")
	}
	return &ladderHarness{store: store, msgs: msgs, reg: reg, deps: d}
}

func (h *ladderHarness) cards(t *testing.T) []messaging.InboxMessage {
	t.Helper()
	list, err := h.msgs.ListInboxMessages(messaging.InboxListOptions{Inbox: "user"})
	if err != nil {
		t.Fatal(err)
	}
	return list
}

// TST-CHD-06 (coordinator half, end to end on the store): ten answered cards
// file ONE proposal card on the user inbox and change nothing; approving it
// grants the row live; a reported H2 takes it back with no human.
func TestLadderProposalCardApprovalAndHarmThroughTheRegistry(t *testing.T) {
	ctx := context.Background()
	h := newLadderHarness(t, &AgentConfig{ID: "sprint-evaluator", Inbox: "sprint-evaluator"})
	k := LadderKey{AgentID: "sprint-evaluator", Kind: KindApprovalCard}

	var row *LadderRow
	for i := 0; i < 12; i++ {
		var err error
		row, err = RecordLadderEvent(ctx, h.deps, k, LadderEvent{Key: fmt.Sprintf("card:task-%d:1", i), Kind: LadderEventDecided, ApprovedUnchanged: true, Who: "t"})
		if err != nil {
			t.Fatal(err)
		}
	}
	if n := len(h.cards(t)); n != 1 {
		t.Fatalf("%d proposal cards posted, want 1", n)
	}
	if row.Proposal == nil || row.Proposal.Status != ProposalOpen {
		t.Fatalf("no open proposal: %+v", row.Proposal)
	}
	if h.reg.GetAgentByID("sprint-evaluator").SkipApproval {
		t.Fatal("the row was granted before any approval")
	}

	if _, err := DecideLadderProposal(ctx, h.deps, k.ID(), row.Proposal.ID, true, "mark", ""); err != nil {
		t.Fatal(err)
	}
	if !h.reg.GetAgentByID("sprint-evaluator").SkipApproval {
		t.Fatal("the approved promotion did not reach the registry")
	}

	// A fresh process (the coordinator scaled to zero) applies the stored row.
	fresh := NewAgentRegistry()
	if err := fresh.Register(&AgentConfig{ID: "sprint-evaluator", Inbox: "sprint-evaluator"}); err != nil {
		t.Fatal(err)
	}
	if err := SyncLadder(ctx, LadderDeps{Store: h.store, Registry: fresh}); err != nil {
		t.Fatal(err)
	}
	if !fresh.GetAgentByID("sprint-evaluator").SkipApproval || fresh.GetAgentForInbox("sprint-evaluator") != fresh.GetAgentByID("sprint-evaluator") {
		t.Fatal("start-up sync did not apply the row to every index")
	}

	// H2 reported after the fact: the task's class rises, the row drops.
	task := &TaskRecord{ID: "task-reverted", Title: "x", Content: "x", AgentID: "sprint-evaluator"}
	if err := h.store.CreateTask(ctx, task); err != nil {
		t.Fatal(err)
	}
	row, err := ReportTaskHarm(ctx, h.deps, h.store, task.ID, KindApprovalCard, "", policy.HarmH2, "mark")
	if err != nil {
		t.Fatal(err)
	}
	if row.Tier != TierPropose || h.reg.GetAgentByID("sprint-evaluator").SkipApproval {
		t.Fatalf("H2 did not demote: tier %s", row.Tier)
	}
	l, _ := h.store.GetTaskFinalization(ctx, task.ID)
	if c, _ := l.HarmClass(); c != policy.HarmH2 {
		t.Fatalf("task harm class %q, want H2", c)
	}
}

// k consecutive outcome_unknown on the job's intents demote the handoff grant
// that decided them, and handoffTier then decides on the demoted tier.
func TestLadderUnknownStreakDemotesAHandoffGrant(t *testing.T) {
	agent := &AgentConfig{ID: "pkg-x", Inbox: "pkg:x", AutoApproveHandoffs: true}
	h := newLadderHarness(t, agent)
	deps := &FinalizeDeps{TaskStore: h.store, MsgStore: h.msgs, AgentRegistry: h.reg}
	task := &TaskRecord{ID: "task-u", AgentID: "pkg-x"}
	if handoffTier(h.reg.GetAgentByID("pkg-x"), "sprint-evaluator") != TierAct {
		t.Fatal("precondition: the handoff is granted")
	}
	for i := 0; i < 3; i++ {
		rec := pubsub.WriteIntentRecord{Key: fmt.Sprintf("wi:%d", i), Kind: KindHandoff, Target: "sprint-evaluator",
			Verdict: policy.VerdictApprove, Reason: PROutcomeUnknown, Outcome: PROutcomeUnknown}
		recordIntentOutcomesOnLadder(context.Background(), deps, task, []pubsub.WriteIntentRecord{rec, rec}) // a duplicate counts once
	}
	a := h.reg.GetAgentByID("pkg-x")
	if handoffTier(a, "sprint-evaluator") != TierPropose || a.AutoApproveHandoffs {
		t.Fatalf("three outcome_unknown left the handoff at %s (flag %v)", handoffTier(a, "sprint-evaluator"), a.AutoApproveHandoffs)
	}
	// The quota PAUSE puts the row at off, and the handoff decision reads off.
	if _, err := RecordLadderEvent(context.Background(), h.deps, LadderKey{AgentID: "pkg-x", Kind: KindHandoff}, LadderEvent{Kind: LadderEventPause, Who: "quota"}); err != nil {
		t.Fatal(err)
	}
	if got := handoffTier(h.reg.GetAgentByID("pkg-x"), "sprint-evaluator"); got != TierOff {
		t.Fatalf("a paused handoff row decides at %s, want off", got)
	}
}

// The job's intents reach the ladder through finalisation itself.
func TestFinalizeFeedsJobIntentOutcomesToTheLadder(t *testing.T) {
	h := newFinalizeHarness(t, handoffAgent(true))
	agent := func() *AgentConfig { return h.deps.AgentRegistry.GetAgentByID("design-doc-creator") }
	if handoffTier(agent(), "sprint-planner") != TierAct {
		t.Fatal("precondition: the handoff is granted")
	}
	for i := 0; i < 3; i++ {
		strategy := &CloudStrategy{Completion: pubsub.TaskCompletion{Intents: []pubsub.WriteIntentRecord{{
			Key: fmt.Sprintf("wi:merge-%d", i), Kind: KindHandoff, Target: "sprint-planner",
			Verdict: policy.VerdictApprove, Reason: PROutcomeUnknown, Outcome: PROutcomeUnknown}}}}
		if _, err := FinalizeTaskCompletion(context.Background(), h.deps, FinalizeInput{Task: h.task, Outcome: OutcomeFailed}, strategy); err != nil {
			t.Fatal(err)
		}
	}
	if got := handoffTier(agent(), "sprint-planner"); got != TierPropose {
		t.Fatalf("three outcome_unknown through finalisation left the handoff at %s", got)
	}
}

// An answered approval card is evidence for the approval_card row only while
// that row is at propose, and a reworked iteration is decided, not unchanged.
func TestApprovalDecisionsAreLadderEvidence(t *testing.T) {
	h := newLadderHarness(t, &AgentConfig{ID: "doc", Inbox: "doc"})
	params := &ApprovalParams{Store: h.store, AgentRegistry: h.reg, MsgStore: h.msgs}
	recordApprovalOnLadder(context.Background(), params, &TaskRecord{ID: "t1", AgentID: "doc", Iteration: 1}, true)
	recordApprovalOnLadder(context.Background(), params, &TaskRecord{ID: "t1", AgentID: "doc", Iteration: 1}, true) // replay
	recordApprovalOnLadder(context.Background(), params, &TaskRecord{ID: "t2", AgentID: "doc", Iteration: 2}, true)
	rows, err := h.store.ListLadderRows(context.Background())
	if err != nil || len(rows) != 1 {
		t.Fatalf("rows %v %v", rows, err)
	}
	if ev := rows[0].Evidence; ev.Decided != 2 || ev.ApprovedUnchanged != 1 {
		t.Fatalf("evidence %+v, want 2 decided, 1 unchanged", ev)
	}
}

// Evidence from before the row last moved belongs to the old tier.
func TestLadderIgnoresEvidenceFromBeforeTheWindow(t *testing.T) {
	p := ladderPolicy(t)
	c := &ShadowComparison{ParentID: "task-s", GradeState: ShadowGradeDone, Primary: &ShadowRunResult{AgentID: "a"}, UpdatedAt: time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC),
		Mechanical: &ShadowMechanicalGrade{Primary: ShadowSideGrade{Pass: true}, Shadow: ShadowSideGrade{Pass: true}}}
	ev, agentID, ok := shadowEvidence(c)
	if !ok || agentID != "a" || !ev.ShadowPass {
		t.Fatalf("a graded comparison is evidence: %+v %s %v", ev, agentID, ok)
	}
	r := NewLadderRow(LadderKey{AgentID: "a", Kind: KindMergePR}, TierPropose, c.UpdatedAt)
	r.SyncConfigTier(TierShadow, c.UpdatedAt.Add(1)) // moved after the comparison
	if _, changed, err := r.Apply(p, ev, c.UpdatedAt.Add(2)); err != nil || changed || r.Evidence.ShadowRuns != 0 {
		t.Fatalf("old evidence counted: changed=%v %+v %v", changed, r.Evidence, err)
	}
}

// The approval path itself feeds the ladder: one approval through
// ProcessApprovalRequest is one decided proposal on the agent's row.
func TestProcessApprovalRequestRecordsTheDecisionOnTheLadder(t *testing.T) {
	f := newStageCrossingFixture(t)
	ctx := context.Background()
	if _, err := ProcessApprovalRequest(ctx, &ApprovalParams{
		TaskID: f.task.ID, Action: "approve", Channel: "cli", ApprovedBy: "mark",
		Store: f.store, MsgStore: f.msgStore, AgentRegistry: f.registry, SkipMerge: true, SkipHandoffs: true,
	}); err != nil {
		t.Fatal(err)
	}
	rows, err := f.store.ListLadderRows(ctx)
	if err != nil || len(rows) != 1 || rows[0].Key.Kind != KindApprovalCard || rows[0].Evidence.Decided != 1 {
		t.Fatalf("the approval did not reach the ladder: %v %v", rows, err)
	}
}

// An agent whose approval_card row is already act has no card to answer, so
// nothing it does is a decided proposal.
func TestApprovalOnAnActRowIsNotEvidence(t *testing.T) {
	h := newLadderHarness(t, &AgentConfig{ID: "eval", Inbox: "eval", SkipApproval: true})
	recordApprovalOnLadder(context.Background(), &ApprovalParams{Store: h.store, AgentRegistry: h.reg}, &TaskRecord{ID: "t", AgentID: "eval", Iteration: 1}, true)
	if rows, _ := h.store.ListLadderRows(context.Background()); len(rows) != 0 {
		t.Fatalf("an act row collected decided evidence: %+v", rows)
	}
}
