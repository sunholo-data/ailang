package coordinator

import (
	"context"
	"io"
	"log"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/ops/mission/policy"
	"github.com/sunholo-data/ailang/internal/ops/pubsub"
)

// TST-CHD-09 (coordinator half): a completion the job reported as failed WITH
// a cap signal ends the task escalated/cap_reached, never failed; it carries
// the handoff notes on the task and in the stage error, and asks nobody for an
// approval. Without notes (a harness that cannot resume) it is still escalated.
func TestCappedCompletionEndsEscalatedNotFailed(t *testing.T) {
	for _, c := range []struct {
		name  string
		notes string
	}{{"claude with notes", "Done: parser. Next: tests."}, {"pi without notes", ""}} {
		t.Run(c.name, func(t *testing.T) {
			h := newFinalizeHarness(t, handoffAgent(true))
			completion := pubsub.TaskCompletion{TaskID: h.task.ID, Status: "failed", ErrorMsg: "cap_reached: step_exhausted",
				CapSignal: "step_exhausted", HandoffNotes: c.notes}
			outcome, esc, ok := CompletionOutcomeOf(completion)
			if !ok || outcome != OutcomeEscalated {
				t.Fatalf("outcome %s ok=%v", outcome, ok)
			}
			if _, err := FinalizeTaskCompletion(context.Background(), h.deps, FinalizeInput{
				Task: h.task, Result: &ExecuteResult{Error: completion.ErrorMsg}, Outcome: outcome, Escalation: esc,
			}, &CloudStrategy{Completion: completion}); err != nil {
				t.Fatal(err)
			}
			if got := h.taskStatus(t); got != TaskStatusEscalated {
				t.Fatalf("task status %s, want escalated", got)
			}
			if h.approval(t) != nil || len(h.handoffs(t)) != 0 {
				t.Fatal("an escalated run asked for an approval or handed off")
			}
			l, _ := h.store.GetTaskFinalization(context.Background(), h.task.ID)
			if e := l.Escalation(); e == nil || e.Signal != "step_exhausted" || e.Notes != c.notes {
				t.Fatalf("escalation on the task: %+v", e)
			}
			stage, err := h.obs.GetStage(context.Background(), h.stage)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.HasPrefix(stage.ErrorMessage, ReasonCapReached) || (c.notes != "" && !strings.Contains(stage.ErrorMessage, c.notes)) {
				t.Fatalf("stage error %q", stage.ErrorMessage)
			}
		})
	}
}

// A failure with no cap signal, and every completion from a job that predates
// the field, still fails.
func TestUncappedFailedCompletionStillFails(t *testing.T) {
	outcome, esc, ok := CompletionOutcomeOf(pubsub.TaskCompletion{Status: "failed", ErrorMsg: "boom"})
	if !ok || outcome != OutcomeFailed || esc != nil {
		t.Fatalf("got %s %+v", outcome, esc)
	}
	if outcome, _, _ := CompletionOutcomeOf(pubsub.TaskCompletion{Status: "completed", CapSignal: "length"}); outcome != OutcomeCompleted {
		t.Fatalf("a completed run with a stray cap signal became %s", outcome)
	}
}

// cap_reached is in the policy's closed set and goes to the system queue.
func TestCapReachedIsARoutedReasonCode(t *testing.T) {
	p := ladderPolicy(t)
	if q, err := p.Route(ReasonCapReached); err != nil || q != policy.QueueSystem {
		t.Fatalf("%s routes to %q (%v)", ReasonCapReached, q, err)
	}
}

// The local daemon's capped run ends escalated too, with the cap recorded.
func TestLocalCappedRunEndsEscalated(t *testing.T) {
	h := newFinalizeHarness(t, handoffAgent(false))
	d := &Daemon{taskStore: h.store, logger: log.New(io.Discard, "", 0)}
	d.escalateCappedTask(context.Background(), h.task, &ExecuteResult{CapSignal: "cost_killed", Error: "budget"})
	if got := h.taskStatus(t); got != TaskStatusEscalated {
		t.Fatalf("local capped run ended %s", got)
	}
	l, _ := h.store.GetTaskFinalization(context.Background(), h.task.ID)
	if e := l.Escalation(); e == nil || e.Signal != "cost_killed" {
		t.Fatalf("escalation %+v", e)
	}
}
