package coordinator

import (
	"errors"

	"github.com/sunholo-data/ailang/internal/ops/observatory"
)

// M-COORDINATOR-EXECUTION-TRUST M2 — a no-op is an outcome, not a silence.
//
// `completed` used to mean "the executor exited 0", which is not the same as
// "work landed" and could not be told apart from it. Measured store-wide: 1,249
// completion records, 16 marked completed, 6 that ever changed a file.
//
// The fix is a new terminal status rather than a boolean on `completed`, and
// the reason is which way an old consumer is wrong. A consumer that has never
// heard of `no_changes` reads it as NOT completed, i.e. as not-success — it
// surfaces the problem. A boolean would have been read as success by exactly
// the queries that matter. Ruled by Mark 2026-09-02 (design doc D3).
//
// The tables below exist because the enumeration of consumers was, in the
// design doc's first draft, a hand-written list that was wrong in kind (V19).
// A hand-written list goes stale the moment someone adds a status; a table the
// tests iterate cannot.

// TaskStatusNoChanges is terminal: the run finished, was expected to change
// something, and produced no diff and no branch.
const TaskStatusNoChanges TaskStatus = "no_changes"

// TaskStatusEscalated is terminal: the run stopped on a cap (output length,
// steps, cost, the token ceiling) before it finished, and a human decides what
// happens next (M-COUNTING-HOUSE-DISCIPLINE W6, reason code cap_reached). It
// is not failed: running out of room is not a mistake, and a red row would
// read as one. Like no_changes, a consumer that has never heard of it reads it
// as not-success, which is the safe direction.
const TaskStatusEscalated TaskStatus = "escalated"

// AllTaskStatuses enumerates every declared status. Anything added to the
// constant block belongs here, and the exhaustiveness test will say so.
func AllTaskStatuses() []TaskStatus {
	return []TaskStatus{
		TaskStatusPending,
		TaskStatusQueued,
		TaskStatusRunning,
		TaskStatusPendingApproval,
		TaskStatusCompleted,
		TaskStatusNoChanges,
		TaskStatusFailed,
		TaskStatusRejected,
		TaskStatusCancelled,
		TaskStatusDuplicate,
		TaskStatusBlocked,
		TaskStatusEscalated,
	}
}

// terminalByStatus is the single answer to "is this task over?".
//
// It replaces a literal string comparison in pubsub_completion_handler.go
// (`task.Status == "completed" || "failed" || "cancelled"`) which would not
// have recognised no_changes as terminal, letting the task be re-processed.
var terminalByStatus = map[TaskStatus]bool{
	TaskStatusPending:         false,
	TaskStatusQueued:          false,
	TaskStatusRunning:         false,
	TaskStatusPendingApproval: false, // work done, but the task is not over — a human still rules
	TaskStatusCompleted:       true,
	TaskStatusNoChanges:       true,
	TaskStatusFailed:          true,
	TaskStatusRejected:        true,
	TaskStatusCancelled:       true,
	TaskStatusDuplicate:       true,
	// Terminal for THIS attempt: re-running changes nothing until the
	// precondition is fixed, and the fix is not something the agent can do.
	TaskStatusBlocked: true,
	// Terminal: the agent cannot continue a capped run; a human picks it up
	// from the pushed branch and the handoff notes.
	TaskStatusEscalated: true,
}

// observatoryByStatus maps each status onto the observatory's smaller vocabulary.
//
// This was a switch with a `default: pending` arm, which meant an unmapped
// status silently reported as still-running — and TaskStatusDuplicate was
// ALREADY falling through it before this milestone added anything.
var observatoryByStatus = map[TaskStatus]observatory.TaskStatus{
	TaskStatusPending:         observatory.TaskStatusPending,
	TaskStatusQueued:          observatory.TaskStatusPending,
	TaskStatusRunning:         observatory.TaskStatusRunning,
	TaskStatusPendingApproval: observatory.TaskStatusCompleted,
	TaskStatusCompleted:       observatory.TaskStatusCompleted,
	// A no-op run is not a success. Reporting it as completed would restore
	// exactly the ambiguity this milestone removes.
	TaskStatusNoChanges: observatory.TaskStatusFailed,
	TaskStatusFailed:    observatory.TaskStatusFailed,
	TaskStatusRejected:  observatory.TaskStatusFailed,
	TaskStatusCancelled: observatory.TaskStatusFailed,
	TaskStatusDuplicate: observatory.TaskStatusFailed,
	// Not a success: the work did not happen. Reporting it as completed would
	// put a task nobody ran into the success column, which is the ambiguity
	// TaskStatusNoChanges above was separated out to remove.
	TaskStatusBlocked: observatory.TaskStatusFailed,
	// The observatory has no escalated; not-success is the honest bucket, and
	// the stage error says cap_reached.
	TaskStatusEscalated: observatory.TaskStatusFailed,
}

// TerminalStatuses returns every status that means the task is over, derived
// from the same table IsTerminalStatus reads. It replaces a hand-maintained
// list in the worktree sweep that had already drifted — it omitted
// TaskStatusDuplicate, so those worktrees were never cleaned up.
func TerminalStatuses() []TaskStatus {
	out := make([]TaskStatus, 0, len(terminalByStatus))
	for _, s := range AllTaskStatuses() { // AllTaskStatuses for a stable order
		if terminalByStatus[s] {
			out = append(out, s)
		}
	}
	return out
}

// IsTerminalStatus reports whether a task in this status is over.
// An unknown status is NOT terminal: treating an unrecognised value as finished
// would silently drop work, so the safe direction is to keep looking at it.
func IsTerminalStatus(s TaskStatus) bool {
	return terminalByStatus[s]
}

// ClassifyCompletionStatus decides the terminal status of a finished run.
//
// expectChanges comes from the coordinator's trusted dispatch metadata — the
// SAME authority boundary as WorkTier, and deliberately not from
// classifyTaskType(), which is a substring match over sender-controlled message
// content (design doc V18). M2's first draft used the task type here and
// inherited exactly the hole M1a was rewritten to remove.
//
// An acknowledge-only dispatch (expectChanges=false) is supposed to change
// nothing: it completes cleanly, creates no branch and is not an error. That
// path was added deliberately on 2026-08-26 for probe tasks, to stop orphan
// branches and `422 "No commits between..."` PR failures, and it stays.
func ClassifyCompletionStatus(changedFiles []string, branchPushed bool, expectChanges bool) TaskStatus {
	if len(changedFiles) > 0 || branchPushed {
		return TaskStatusCompleted
	}
	if !expectChanges {
		return TaskStatusCompleted
	}
	return TaskStatusNoChanges
}

// ErrTaskNotClaimable is returned by MarkTaskQueued when the task was not in
// pending status, i.e. some other dispatcher already claimed it (or it has
// since moved on). It is a NORMAL outcome under concurrency, not a fault: the
// caller skips the task and the winner dispatches it exactly once.
//
// Distinguishable from a store failure on purpose. A dispatcher that cannot
// tell "someone else has this" from "the database is broken" either dispatches
// twice or stops dispatching, and both were reachable before this existed.
var ErrTaskNotClaimable = errors.New("task not claimable: not in pending status")

// ErrTaskNotCancellable is MarkTaskCancelled refusing a task that is no longer
// pending. Cancel stops work that has not started; a running task's executor
// would still finish and write over the cancel, and a pending_approval task is
// decided with reject, which also resolves its card.
var ErrTaskNotCancellable = errors.New("task not cancellable: only a pending task can be cancelled")

// ErrTaskNotFound is GetTask reporting that no task has the requested ID, as
// opposed to the store failing. Every Store wraps it, so callers test with
// errors.Is. A cloud completion for an unknown task is acked on this, not
// returned: returning it made the push endpoint answer 500 and Pub/Sub
// redeliver the same orphan completion for its full 24h retention.
var ErrTaskNotFound = errors.New("task not found")
