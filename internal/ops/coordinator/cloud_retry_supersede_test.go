package coordinator

import (
	"bytes"
	"context"
	"log"
	"strings"
	"testing"
	"time"

	"github.com/sunholo-data/ailang/internal/ops/messaging"
	"github.com/sunholo-data/ailang/internal/ops/observatory"
	"github.com/sunholo-data/ailang/internal/ops/pubsub"
)

func TestReopenForSupersede_ArchivesLiveEffectsAndSurvivesSecondReopen(t *testing.T) {
	// Absent / empty ledger is a no-op.
	var nilLedger FinalizationLedger
	if got := nilLedger.reopenForSupersede(); got != nil {
		t.Fatalf("nil ledger reopen = %v, want nil", got)
	}
	empty := FinalizationLedger{}
	if got := empty.reopenForSupersede(); len(got) != 0 {
		t.Fatalf("empty ledger reopen = %v, want empty", got)
	}

	t1 := time.Date(2026, 12, 15, 10, 0, 0, 0, time.UTC)
	t2 := t1.Add(5 * time.Minute)
	ledger := FinalizationLedger{
		EffectTaskStatus: {State: FinalizationDone, At: t1, Attempt: 1, Owner: "coord-1"},
		EffectStageError: {State: FinalizationDone, At: t1, Attempt: 1, Owner: "coord-1", Error: "signal: killed"},
		harmLedgerKey:    {State: FinalizationDone, At: t1, Attempt: 1, Kind: "harm", Outcome: "H0"},
		"intent:open_pr": {State: FinalizationDone, At: t1, Attempt: 1, Kind: "open_pr", Outcome: "ok"},
	}

	reopened := ledger.reopenForSupersede()
	if reopened.IsDone(EffectTaskStatus) {
		t.Fatalf("live %s should be cleared after reopen", EffectTaskStatus)
	}
	if reopened.IsDone(EffectStageError) {
		t.Fatalf("live %s should be cleared after reopen", EffectStageError)
	}
	archived, ok := reopened["superseded:"+EffectTaskStatus]
	if !ok || archived.State != FinalizationDone || !archived.At.Equal(t1) || archived.Attempt != 1 {
		t.Fatalf("superseded:task_status = %+v (ok=%v), want round-1 entry intact", archived, ok)
	}
	if errEntry, ok := reopened["superseded:"+EffectStageError]; !ok || errEntry.Error != "signal: killed" {
		t.Fatalf("superseded:stage_error = %+v (ok=%v), want error intact", errEntry, ok)
	}
	// Non-effect keys survive untouched.
	if _, ok := reopened[harmLedgerKey]; !ok {
		t.Fatalf("%s must survive reopen untouched", harmLedgerKey)
	}
	if _, ok := reopened["intent:open_pr"]; !ok {
		t.Fatalf("intent:* key must survive reopen untouched")
	}
	if got := reopened.SupersededRounds(); got != 1 {
		t.Fatalf("SupersededRounds() = %d, want 1", got)
	}

	// Simulate a second round writing task_status and reopening again:
	// the first audit entry must survive intact.
	reopened[EffectTaskStatus] = FinalizationEntry{State: FinalizationDone, At: t2, Attempt: 2, Owner: "coord-2"}
	reopened2 := reopened.reopenForSupersede()
	if reopened2.IsDone(EffectTaskStatus) {
		t.Fatalf("live %s should be cleared after second reopen", EffectTaskStatus)
	}
	if got := reopened2["superseded:"+EffectTaskStatus]; !got.At.Equal(t1) || got.Owner != "coord-1" {
		t.Fatalf("first audit entry was clobbered: %+v", got)
	}
	if got := reopened2["superseded:2:"+EffectTaskStatus]; !got.At.Equal(t2) || got.Owner != "coord-2" {
		t.Fatalf("second audit entry missing or wrong: %+v", got)
	}
	if got := reopened2.SupersededRounds(); got != 2 {
		t.Fatalf("SupersededRounds() = %d, want 2", got)
	}
}

func TestEvaluateTerminalCompletion_Matrix(t *testing.T) {
	completionLedger := FinalizationLedger{
		EffectTaskStatus: {State: FinalizationDone, At: time.Now(), Attempt: 1},
	}
	detectorLedger := FinalizationLedger{} // stale detector never writes the ledger

	outcomes := []CompletionOutcome{
		OutcomeCompleted,
		OutcomeNoChanges,
		OutcomeFailed,
		OutcomeBlocked,
		OutcomeEscalated,
	}

	for _, status := range TerminalStatuses() {
		for _, outcome := range outcomes {
			for _, tc := range []struct {
				name   string
				ledger FinalizationLedger
			}{
				{"completion-written", completionLedger},
				{"detector-written", detectorLedger},
			} {
				wantSupersede := status == TaskStatusFailed &&
					tc.name == "completion-written" &&
					(outcome == OutcomeCompleted || outcome == OutcomeNoChanges)

				got, reason := evaluateTerminalCompletion(status, tc.ledger, outcome)
				if got != wantSupersede {
					t.Errorf("status=%s ledger=%s incoming=%s: got supersede=%v (reason=%q), want %v",
						status, tc.name, outcome, got, reason, wantSupersede)
				}
				if !got && reason == "" {
					t.Errorf("status=%s ledger=%s incoming=%s: skip must include an explicit reason",
						status, tc.name, outcome)
				}
				if got && reason != "" {
					t.Errorf("status=%s ledger=%s incoming=%s: supersede must return empty reason, got %q",
						status, tc.name, outcome, reason)
				}
			}
		}
	}

	// Guard-2 specific reason check: detector-imposed failure names the stale detector.
	if ok, reason := evaluateTerminalCompletion(TaskStatusFailed, detectorLedger, OutcomeCompleted); ok || !strings.Contains(reason, "stale detector") {
		t.Fatalf("detector-failed guard: ok=%v reason=%q, want skip naming stale detector", ok, reason)
	}
}

func newSupersedeHandlerHarness(t *testing.T, skipApproval bool) (*finalizeHarness, *CompletionHandler, *bytes.Buffer) {
	t.Helper()
	agent := &AgentConfig{
		ID:                  "design-doc-creator",
		Inbox:               "design-doc-creator",
		Workspace:           "sunholo-data/ailang",
		SkipApproval:        skipApproval,
		TriggerOnComplete:   []string{"sprint-planner"},
		AutoApproveHandoffs: true,
	}
	h := newFinalizeHarness(t, agent)
	// Seed task in queued (cloud in-flight state).
	if _, err := h.store.CompareAndSetTaskStatus(context.Background(), h.task.ID, AllTaskStatuses(), TaskStatusQueued); err != nil {
		t.Fatalf("seed queued: %v", err)
	}
	var buf bytes.Buffer
	logger := log.New(&buf, "", 0)
	handler := NewCompletionHandler(nil, h.store, h.msgs, h.deps.AgentRegistry, logger)
	handler.SetFinalizationDeps(h.obs, "coord-supersede-test")
	return h, handler, &buf
}

func TestCompletionHandler_SupersedesCompletionFailedTaskAndBlocksRedelivery(t *testing.T) {
	ctx := context.Background()
	h, handler, logs := newSupersedeHandlerHarness(t, false)

	// Attempt 0 fails and is banked by a completion.
	attempt0 := pubsub.TaskCompletion{
		TaskID:    h.task.ID,
		AgentID:   "design-doc-creator",
		Status:    "failed",
		ErrorMsg:  "signal: killed",
		NumTurns:  2,
		SessionID: "sess-attempt-0",
	}
	if err := handler.handleCompletion(ctx, attempt0); err != nil {
		t.Fatalf("attempt 0 failed: %v", err)
	}

	afterFail, err := h.store.GetTask(ctx, h.task.ID)
	if err != nil {
		t.Fatalf("get task after attempt 0: %v", err)
	}
	if afterFail.Status != TaskStatusFailed {
		t.Fatalf("status after attempt 0 = %s, want failed", afterFail.Status)
	}
	if afterFail.CompletedAt == nil {
		t.Fatalf("completed_at after completion-failed attempt 0 is nil, want non-nil")
	}

	// Attempt 1 succeeds and publishes completed.
	attempt1 := pubsub.TaskCompletion{
		TaskID:       h.task.ID,
		AgentID:      "design-doc-creator",
		Status:       "completed",
		BranchName:   "coordinator/" + h.task.ID,
		BaseCommit:   "aaa111",
		HeadCommit:   "bbb222",
		ChangedFiles: []string{"design_docs/planned/foo.md"},
		NumTurns:     14,
		InputTokens:  5000,
		OutputTokens: 1200,
		CostUSD:      0.42,
		SessionID:    "sess-attempt-1",
	}
	if err := handler.handleCompletion(ctx, attempt1); err != nil {
		t.Fatalf("attempt 1 failed: %v", err)
	}

	if !strings.Contains(logs.String(), "SUPERSEDE") {
		t.Fatalf("expected SUPERSEDE log line, got:\n%s", logs.String())
	}
	if !strings.Contains(logs.String(), "superseded_rounds=1") {
		t.Fatalf("expected superseded_rounds=1 in log, got:\n%s", logs.String())
	}

	got, err := h.store.GetTask(ctx, h.task.ID)
	if err != nil {
		t.Fatalf("get task after supersede: %v", err)
	}
	if got.Status != TaskStatusPendingApproval {
		t.Fatalf("status after supersede = %s, want pending_approval", got.Status)
	}

	ledger, err := h.store.GetTaskFinalization(ctx, h.task.ID)
	if err != nil {
		t.Fatalf("get ledger: %v", err)
	}
	if _, ok := ledger["superseded:"+EffectTaskStatus]; !ok {
		t.Fatalf("expected superseded:task_status audit entry in ledger: %+v", ledger)
	}
	if !ledger.IsDone(EffectTaskStatus) || !ledger.IsDone(EffectApproval) {
		t.Fatalf("expected task_status and approval done in ledger: %+v", ledger)
	}

	// Stage status updated and stage error cleared from the failed round.
	stages, err := h.obs.GetChainStages(ctx, h.chain, observatory.ChainReadOptions{})
	if err != nil || len(stages) != 1 {
		t.Fatalf("get stages: %v (len=%d)", err, len(stages))
	}
	if stages[0].Status != observatory.StageStatusAwaitingApproval {
		t.Fatalf("stage status = %s, want awaiting_approval", stages[0].Status)
	}
	if stages[0].ErrorMessage != "" {
		t.Fatalf("stage error = %q, want cleared after supersede", stages[0].ErrorMessage)
	}

	// Exactly one approval row exists.
	approvals, err := h.store.ListPendingApprovals(ctx)
	if err != nil {
		t.Fatalf("list approvals: %v", err)
	}
	if len(approvals) != 1 {
		t.Fatalf("approvals count = %d, want 1", len(approvals))
	}
	// Exactly one handoff message was delivered to sprint-planner's inbox.
	handoffs, err := h.msgs.ListInboxMessages(messaging.InboxListOptions{Inbox: "sprint-planner"})
	if err != nil {
		t.Fatalf("list sprint-planner inbox: %v", err)
	}
	if len(handoffs) != 1 {
		t.Fatalf("sprint-planner handoff messages = %d, want 1", len(handoffs))
	}

	// Redelivery of attempt 0's failure after supersede must NOT regress.
	logs.Reset()
	if err := handler.handleCompletion(ctx, attempt0); err != nil {
		t.Fatalf("redelivery of attempt 0 returned error: %v", err)
	}
	afterRedelivery, err := h.store.GetTask(ctx, h.task.ID)
	if err != nil {
		t.Fatalf("get task after redelivery: %v", err)
	}
	if afterRedelivery.Status != TaskStatusPendingApproval {
		t.Fatalf("redelivery of attempt 0 regressed status to %s", afterRedelivery.Status)
	}
	approvals, _ = h.store.ListPendingApprovals(ctx)
	if len(approvals) != 1 {
		t.Fatalf("approvals count after redelivery = %d, want 1", len(approvals))
	}
}

func TestCompletionHandler_DoesNotSupersedeStaleDetectorFailure(t *testing.T) {
	ctx := context.Background()
	h, handler, logs := newSupersedeHandlerHarness(t, false)

	// Stale detector fails the task via MarkTaskFailed (writes NO finalization ledger).
	if err := h.store.MarkTaskFailed(ctx, h.task.ID, context.DeadlineExceeded); err != nil {
		t.Fatalf("MarkTaskFailed: %v", err)
	}

	lateSuccess := pubsub.TaskCompletion{
		TaskID:       h.task.ID,
		AgentID:      "design-doc-creator",
		Status:       "completed",
		BranchName:   "coordinator/" + h.task.ID,
		ChangedFiles: []string{"a.md"},
	}
	if err := handler.handleCompletion(ctx, lateSuccess); err != nil {
		t.Fatalf("handleCompletion: %v", err)
	}
	got, _ := h.store.GetTask(ctx, h.task.ID)
	if got.Status != TaskStatusFailed {
		t.Fatalf("detector-failed task was superseded to %s, want failed", got.Status)
	}
	if !strings.Contains(logs.String(), "stale detector") {
		t.Fatalf("expected skip reason mentioning stale detector, got:\n%s", logs.String())
	}
}

func TestCompletionHandler_ConvergenceBothOrders(t *testing.T) {
	for _, order := range []string{"fail-then-succeed", "succeed-then-fail"} {
		t.Run(order, func(t *testing.T) {
			ctx := context.Background()
			h, handler, _ := newSupersedeHandlerHarness(t, false)

			failComp := pubsub.TaskCompletion{
				TaskID:   h.task.ID,
				AgentID:  "design-doc-creator",
				Status:   "failed",
				ErrorMsg: "transient crash",
			}
			okComp := pubsub.TaskCompletion{
				TaskID:       h.task.ID,
				AgentID:      "design-doc-creator",
				Status:       "completed",
				BranchName:   "coordinator/" + h.task.ID,
				ChangedFiles: []string{"doc.md"},
				NumTurns:     5,
			}

			if order == "fail-then-succeed" {
				if err := handler.handleCompletion(ctx, failComp); err != nil {
					t.Fatalf("failComp: %v", err)
				}
				if err := handler.handleCompletion(ctx, okComp); err != nil {
					t.Fatalf("okComp: %v", err)
				}
			} else {
				if err := handler.handleCompletion(ctx, okComp); err != nil {
					t.Fatalf("okComp: %v", err)
				}
				if err := handler.handleCompletion(ctx, failComp); err != nil {
					t.Fatalf("failComp: %v", err)
				}
			}

			got, err := h.store.GetTask(ctx, h.task.ID)
			if err != nil {
				t.Fatalf("get task: %v", err)
			}
			if got.Status != TaskStatusPendingApproval {
				t.Fatalf("order=%s: status = %s, want pending_approval", order, got.Status)
			}
			approvals, err := h.store.ListPendingApprovals(ctx)
			if err != nil {
				t.Fatalf("list approvals: %v", err)
			}
			if len(approvals) != 1 {
				t.Fatalf("order=%s: approvals = %d, want 1", order, len(approvals))
			}
			handoffs, err := h.msgs.ListInboxMessages(messaging.InboxListOptions{Inbox: "sprint-planner"})
			if err != nil {
				t.Fatalf("list sprint-planner inbox: %v", err)
			}
			if len(handoffs) != 1 {
				t.Fatalf("order=%s: sprint-planner handoff messages = %d, want 1", order, len(handoffs))
			}
		})
	}
}

func TestFinalizeTaskCompletion_SupersedeLosesRaceToHumanRejection(t *testing.T) {
	ctx := context.Background()
	h := newFinalizeHarness(t, &AgentConfig{
		ID:           "design-doc-creator",
		Inbox:        "design-doc-creator",
		Workspace:    "sunholo-data/ailang",
		SkipApproval: false,
	})
	// Round 1: completion-written failure.
	if _, err := FinalizeTaskCompletion(ctx, h.deps, FinalizeInput{
		Task:    h.task,
		Outcome: OutcomeFailed,
		Result:  &ExecuteResult{Error: "attempt 0 failed"},
	}, nilStrategy{kind: StrategyKindCloud}); err != nil {
		t.Fatalf("round 1: %v", err)
	}

	// Handler fetched task while it was failed...
	fetched, err := h.store.GetTask(ctx, h.task.ID)
	if err != nil || fetched.Status != TaskStatusFailed {
		t.Fatalf("fetched = %v, %v; want failed", fetched, err)
	}

	// ...then a human rejected it before the supersede CAS ran.
	if err := h.store.MarkTaskRejected(ctx, h.task.ID); err != nil {
		t.Fatalf("MarkTaskRejected: %v", err)
	}

	report, err := FinalizeTaskCompletion(ctx, h.deps, FinalizeInput{
		Task:       fetched,
		Outcome:    OutcomeCompleted,
		BranchName: "coordinator/" + h.task.ID,
		Supersedes: true,
	}, nilStrategy{kind: StrategyKindCloud})
	if err != nil {
		t.Fatalf("supersede finalize: %v", err)
	}
	if report.Ledger[EffectTaskStatus].State != FinalizationSuperseded {
		t.Fatalf("task_status state = %s, want superseded", report.Ledger[EffectTaskStatus].State)
	}
	got, _ := h.store.GetTask(ctx, h.task.ID)
	if got.Status != TaskStatusRejected {
		t.Fatalf("human rejection was overwritten: status = %s, want rejected", got.Status)
	}
	approvals, _ := h.store.ListPendingApprovals(ctx)
	if len(approvals) != 0 {
		t.Fatalf("approval created despite lost supersede race: %d", len(approvals))
	}
}
