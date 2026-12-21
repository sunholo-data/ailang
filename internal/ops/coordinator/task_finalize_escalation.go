package coordinator

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/sunholo-data/ailang/internal/ops/observatory"
	"github.com/sunholo-data/ailang/internal/ops/pubsub"
)

// Escalated runs (M-COUNTING-HOUSE-DISCIPLINE W6, M8): a run that stopped on a
// cap ends escalated with reason cap_reached, never failed. The job reports the
// cap as a fact (pubsub.TaskCompletion.CapSignal) beside Status "failed", so a
// coordinator that predates this records what it always did; this one decides
// escalated.

// ReasonCapReached is the policy's reason code for a capped run (routes to the
// system queue).
const ReasonCapReached = "cap_reached"

// escalationLedgerKey holds the escalation in the task's finalisation ledger:
// Reason cap_reached, Rule the cap signal, Outcome the handoff notes.
const escalationLedgerKey = "escalation"

// maxHandoffNotes bounds the notes kept on the task (the turn is capped at 4k
// tokens; this is the byte ceiling behind it).
const maxHandoffNotes = 24 << 10

// Escalation is why a run was escalated and what it left for the next person.
type Escalation struct {
	Signal string // executor.CapSignal*
	Notes  string // from a resumed final turn; "" on harnesses that cannot resume
}

// StageMessage is the stage error a person reads in `ailang chains view`.
func (e *Escalation) StageMessage() string {
	if e == nil {
		return ReasonCapReached
	}
	msg := fmt.Sprintf("%s (%s): the run stopped on a cap before it finished; the branch holds its work", ReasonCapReached, e.Signal)
	if e.Notes == "" {
		return msg + ". No handoff notes (this harness cannot resume a finished session)."
	}
	return msg + ". Handoff notes:\n" + e.Notes
}

// CompletionOutcomeOf maps a completion onto the finalisation outcome: the
// reported status, except that:
//   - a failed run that stopped on a cap is escalated;
//   - a no_changes run carrying an error message is failed (an environment or
//     tooling failure with zero diff is never a benign no_changes outcome, #2598).
func CompletionOutcomeOf(c pubsub.TaskCompletion) (CompletionOutcome, *Escalation, bool) {
	outcome, ok := completionOutcome(c.Status)
	if !ok {
		return "", nil, false
	}
	if outcome == OutcomeNoChanges && strings.TrimSpace(c.ErrorMsg) != "" {
		return OutcomeFailed, nil, true
	}
	if outcome == OutcomeFailed && c.CapSignal != "" {
		notes := strings.TrimSpace(c.HandoffNotes)
		if len(notes) > maxHandoffNotes {
			notes = notes[:maxHandoffNotes] + "\n[truncated]"
		}
		return OutcomeEscalated, &Escalation{Signal: c.CapSignal, Notes: notes}, true
	}
	return outcome, nil, true
}

// Escalation returns the task's recorded escalation, or nil.
func (l FinalizationLedger) Escalation() *Escalation {
	e, ok := l[escalationLedgerKey]
	if !ok {
		return nil
	}
	return &Escalation{Signal: e.Rule, Notes: e.Outcome}
}

// recordEscalation writes the escalation onto the task's ledger, once.
func (f *finalizer) recordEscalation() {
	if f.in.Outcome != OutcomeEscalated || f.in.Escalation == nil || f.ledger.IsDone(escalationLedgerKey) {
		return
	}
	if f.ledger == nil {
		f.ledger = FinalizationLedger{}
	}
	f.ledger[escalationLedgerKey] = FinalizationEntry{State: FinalizationDone, At: time.Now(), Attempt: 1, Kind: "escalation",
		Reason: ReasonCapReached, Rule: f.in.Escalation.Signal, Outcome: f.in.Escalation.Notes}
}

// escalateCappedTask is the local daemon's end for a capped run: escalated,
// worktree kept, the stage error naming the cap.
func (d *Daemon) escalateCappedTask(ctx context.Context, task *TaskRecord, result *ExecuteResult) {
	esc := &Escalation{Signal: result.CapSignal}
	if _, err := d.taskStore.CompareAndSetTaskStatus(ctx, task.ID, FinalizableFrom(), TaskStatusEscalated); err != nil {
		d.logger.Printf("Warning: Failed to mark task %s escalated: %v", task.ID, err)
	}
	if l, err := d.taskStore.GetTaskFinalization(ctx, task.ID); err == nil {
		if l == nil {
			l = FinalizationLedger{}
		}
		l[escalationLedgerKey] = FinalizationEntry{State: FinalizationDone, At: time.Now(), Attempt: 1, Kind: "escalation", Reason: ReasonCapReached, Rule: esc.Signal}
		if err := d.taskStore.SetTaskFinalization(ctx, task.ID, l); err != nil {
			d.logger.Printf("Warning: Failed to record the escalation of %s: %v", task.ID, err)
		}
	}
	d.updateChainStageStatus(ctx, task, observatory.StageStatusFailed)
	d.updateChainStatus(ctx, task, observatory.ChainStatusFailed)
	d.updateStageSession(ctx, task, result.SessionID)
	d.updateStageMetrics(ctx, task, result)
	d.updateChainMetrics(ctx, task, result)
	d.updateStageError(ctx, task, esc.StageMessage())
	d.logger.Printf("Task %s escalated: %s (%s); worktree kept", task.ID, ReasonCapReached, esc.Signal)
}
