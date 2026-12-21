package coordinator

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"time"

	"github.com/sunholo-data/ailang/internal/ops/messaging"
	"github.com/sunholo-data/ailang/internal/ops/observatory"
	"github.com/sunholo-data/ailang/internal/ops/pubsub"
)

// CompletionHandler processes task completions and updates task status
// in the coordinator's store when Cloud Run Jobs finish.
// Completions arrive either via pull subscription (Start) or push HTTP endpoint
// (HandleCompletion).
type CompletionHandler struct {
	subscriber    *pubsub.Subscriber
	taskStore     Store
	msgStore      messaging.MessageStore // For posting completion notifications
	agentRegistry *AgentRegistry         // For checking skip_approval config
	// obsBackend lets a cloud completion advance its chain and stage. Without it
	// this path wrote task status and nothing else, which is why every chain in
	// production sat "active" with a stage frozen at "pending" — 315 of them, the
	// oldest for four months (M-COMPLETION-PATH-PARITY).
	obsBackend observatory.Backend
	// instanceID names this coordinator on finalisation ledger claims.
	instanceID string
	logger     *log.Logger
}

// SetFinalizationDeps wires the collaborators cloud finalisation needs beyond the
// task store. Both are optional for construction but the completion path is
// materially degraded without them, and says so at startup rather than silently.
func (h *CompletionHandler) SetFinalizationDeps(obsBackend observatory.Backend, instanceID string) {
	h.obsBackend = obsBackend
	h.instanceID = instanceID
	if obsBackend == nil && h.logger != nil {
		h.logger.Printf("CompletionHandler: no observatory backend — cloud completions will not advance their chain or stage")
	}
}

// NewCompletionHandler creates a handler that processes task completions.
// msgStore and agentRegistry are optional — if nil, completion notifications
// and skip_approval handling are disabled (backwards compatible).
func NewCompletionHandler(subscriber *pubsub.Subscriber, taskStore Store, msgStore messaging.MessageStore, agentRegistry *AgentRegistry, logger *log.Logger) *CompletionHandler {
	return &CompletionHandler{
		subscriber:    subscriber,
		taskStore:     taskStore,
		msgStore:      msgStore,
		agentRegistry: agentRegistry,
		logger:        logger,
	}
}

// HandleCompletion processes a task completion from either pull subscription
// or push HTTP endpoint. Returns nil to ack bad data (prevent retry loops).
func (h *CompletionHandler) HandleCompletion(data []byte, attrs map[string]string) error {
	completion, err := pubsub.DecodeTaskCompletion(data)
	if err != nil {
		h.logger.Printf("CompletionHandler: failed to decode completion: %v", err)
		return nil // Ack to avoid retry loop on bad data.
	}

	h.logger.Printf("CompletionHandler: received completion for task %s (status=%s, agent=%s)",
		completion.TaskID, completion.Status, completion.AgentID)

	if err := h.handleCompletion(context.Background(), completion); err != nil {
		h.logger.Printf("CompletionHandler: failed to handle completion for task %s: %v",
			completion.TaskID, err)
		return fmt.Errorf("handle completion: %w", err)
	}

	return nil
}

// Start begins listening for completions via pull subscription in the background.
// Not used in push mode — the HTTP handler calls HandleCompletion() directly.
func (h *CompletionHandler) Start(ctx context.Context) {
	go func() {
		err := h.subscriber.Subscribe(ctx, pubsub.SubCompletionsCoordinator, func(ctx context.Context, data []byte, attrs map[string]string) error {
			return h.HandleCompletion(data, attrs)
		})
		if err != nil && ctx.Err() == nil {
			h.logger.Printf("CompletionHandler: subscription error: %v", err)
		}
	}()
}

// handleCompletion updates the task store based on the completion status.
func (h *CompletionHandler) handleCompletion(ctx context.Context, completion pubsub.TaskCompletion) error {
	task, err := h.taskStore.GetTask(ctx, completion.TaskID)
	if errors.Is(err, ErrTaskNotFound) {
		task, err = nil, nil // Ack below: a retry cannot make the task exist.
	}
	if err != nil {
		return fmt.Errorf("get task %s: %w", completion.TaskID, err)
	}
	if task == nil {
		h.logger.Printf("CompletionHandler: task %s not found, ignoring completion", completion.TaskID)
		return nil // Idempotent: task may not exist in this coordinator.
	}

	// Bind the claim to the dispatch BEFORE anything else reads it (M-SEC2
	// SEC2.2, completion_binding.go). Rejected, the message is acked —
	// redelivering a forged claim cannot make it true — and the task is left
	// exactly as it was. The prefix is stable so a log-based alert can key on it.
	if reason := completionBindingViolation(task, completion); reason != "" {
		h.logger.Printf("ERROR: CompletionHandler: COMPLETION_REJECTED task=%s claimed_agent=%q expected_agent=%q task_status=%s claimed_status=%s branch=%q: %s — acked and dropped, task state unchanged",
			completion.TaskID, completion.AgentID, task.AgentID, task.Status, completion.Status, completion.BranchName, reason)
		return nil
	}

	// Determine the incoming completion's outcome before the terminal decision,
	// since supersede eligibility depends on whether the incoming completion is
	// success-column (M-CLOUD-RETRY-AND-LANE-LIMITS D1).
	outcome, escalation, ok := CompletionOutcomeOf(completion)
	if !ok {
		h.logger.Printf("CompletionHandler: unknown completion status %q for task %s", completion.Status, completion.TaskID)
		return nil
	}

	// Three-way terminal decision (M-CLOUD-RETRY-AND-LANE-LIMITS D1, D-FLEET-39 A):
	//  - non-terminal: normal finalisation (Supersedes: false).
	//  - terminal + eligible (completion-written failed + incoming success-column):
	//    supersede via FinalizeTaskCompletion with Supersedes: true.
	//  - terminal + ineligible: skip with an explicit reason for alerting.
	supersedes := false
	if IsTerminalStatus(task.Status) {
		ledger, lErr := h.taskStore.GetTaskFinalization(ctx, task.ID)
		if lErr != nil {
			return fmt.Errorf("get task finalization %s: %w", completion.TaskID, lErr)
		}
		eligible, skipReason := evaluateTerminalCompletion(task.Status, ledger, outcome)
		if !eligible {
			h.logger.Printf("CompletionHandler: task %s already in terminal state %q, skipping (%s)",
				completion.TaskID, task.Status, skipReason)
			return nil
		}
		supersedes = true
		h.logger.Printf("CompletionHandler: task %s terminal %s (completion-written); incoming %s — SUPERSEDE",
			completion.TaskID, task.Status, outcome)
	}

	// Build ExecuteResult from completion metrics so they're stored in Firestore.
	// Include ErrorMsg and Summary so pre-flight/environment failures with no
	// session or turns still preserve their error message on the stage (#2598).
	var execResult *ExecuteResult
	if completion.SessionID != "" || completion.NumTurns > 0 || completion.ToolCallCount > 0 || completion.ArtifactGCSPath != "" || completion.ErrorMsg != "" || completion.Summary != "" {
		execResult = &ExecuteResult{
			// A no_changes or failed run is not a success — that distinction is
			// the whole point of the status (M-COORDINATOR-EXECUTION-TRUST M2, #2598).
			Success:         outcome == OutcomeCompleted,
			SessionID:       completion.SessionID,
			NumTurns:        completion.NumTurns,
			ToolCallCount:   completion.ToolCallCount,
			InputTokens:     completion.InputTokens,
			OutputTokens:    completion.OutputTokens,
			TokensUsed:      completion.InputTokens + completion.OutputTokens,
			Cost:            completion.CostUSD,
			Duration:        time.Duration(completion.DurationMS) * time.Millisecond,
			ArtifactGCSPath: completion.ArtifactGCSPath,
			// The transcript tail: an evaluator's verdict line is read from it.
			Output: completion.Summary,
		}
		if completion.ErrorMsg != "" {
			execResult.Error = completion.ErrorMsg
		}
	}

	// One finalisation path for both executors (M-COMPLETION-PATH-PARITY M1).
	//
	// This used to be a switch that set a status and posted a notification —
	// two effects, against the daemon path's ten. Everything in that difference
	// was dead in production: the approval record, the agent handoffs that
	// depend on it, and all chain and stage progression. The configured pipeline
	// design-doc-creator -> sprint-planner -> ... has therefore never advanced
	// past its first stage.
	skipApproval := false
	if h.agentRegistry != nil {
		if agent := h.agentRegistry.GetAgentByID(completion.AgentID); agent != nil {
			skipApproval = agent.SkipApproval
		}
	}

	deps := &FinalizeDeps{
		TaskStore:     h.taskStore,
		MsgStore:      h.msgStore,
		ObsBackend:    h.obsBackend,
		AgentRegistry: h.agentRegistry,
		Logger:        h.logger,
		Owner:         h.instanceID,
	}
	report, err := FinalizeTaskCompletion(ctx, deps, FinalizeInput{
		Task:         task,
		Result:       execResult,
		Outcome:      outcome,
		BranchName:   completion.BranchName,
		SkipApproval: skipApproval,
		Escalation:   escalation,
		Supersedes:   supersedes,
	}, &CloudStrategy{Completion: completion})
	if err != nil {
		return fmt.Errorf("finalize task %s: %w", completion.TaskID, err)
	}
	if supersedes {
		h.logger.Printf("CompletionHandler: task %s -> %s (branch=%s, turns=%d, tools=%d) applied=%v skipped=%v superseded_rounds=%d",
			completion.TaskID, outcome, completion.BranchName, completion.NumTurns, completion.ToolCallCount,
			report.Applied, report.Skipped, report.Ledger.SupersededRounds())
	} else {
		h.logger.Printf("CompletionHandler: task %s -> %s (branch=%s, turns=%d, tools=%d) applied=%v skipped=%v",
			completion.TaskID, outcome, completion.BranchName, completion.NumTurns, completion.ToolCallCount,
			report.Applied, report.Skipped)
	}

	// The agent's own inbox notice stays: the portal and sidecar poll for it.
	// Note this is NOT a reply to whoever sent the original request — completions
	// land in the agent's inbox and correlate home only via correlation_id.
	// Not for a shadow: its result lives in the shadow comparison, and a
	// completion notice in the agent's inbox would announce work nobody asked for.
	// Not when a supersede lost the CAS race (e.g. human rejected in the window).
	if task.ShadowOf == "" && !(supersedes && report.Ledger[EffectTaskStatus].State == FinalizationSuperseded) {
		notify := completion
		if outcome == OutcomeFailed && TaskStatus(notify.Status) == TaskStatusNoChanges {
			notify.Status = string(TaskStatusFailed)
		}
		h.postCompletionNotification(ctx, task, notify)
	}

	return nil
}

// evaluateTerminalCompletion decides whether a completion arriving for a task
// already in a terminal state should supersede the prior terminal record or be
// skipped (M-CLOUD-RETRY-AND-LANE-LIMITS D1, attended ruling D-FLEET-39 A).
//
// Eligible iff ALL three guards hold:
//  1. status is TaskStatusFailed (never success-column or human resolutions).
//  2. ledger.IsDone(EffectTaskStatus) is true (completion-written, not imposed
//     by the stale detector, which calls MarkTaskFailed without a ledger).
//  3. incoming is success-column (OutcomeCompleted or OutcomeNoChanges).
func evaluateTerminalCompletion(status TaskStatus, ledger FinalizationLedger, incoming CompletionOutcome) (bool, string) {
	if status != TaskStatusFailed {
		switch status {
		case TaskStatusCompleted, TaskStatusNoChanges:
			return false, fmt.Sprintf("terminal state %s is success-column", status)
		case TaskStatusRejected, TaskStatusCancelled:
			return false, fmt.Sprintf("terminal state %s is human-authoritative", status)
		default:
			return false, fmt.Sprintf("terminal state %s is not supersede-eligible", status)
		}
	}
	if !ledger.IsDone(EffectTaskStatus) {
		return false, "written by the stale detector, not a completion"
	}
	if incoming != OutcomeCompleted && incoming != OutcomeNoChanges {
		return false, fmt.Sprintf("incoming outcome %s is not success-column", incoming)
	}
	return true, ""
}

// postCompletionNotification sends a message to the agent's inbox with the
// completion status. This allows external clients (portal, sidecar) to poll
// for task completion via GET /api/messages.
func (h *CompletionHandler) postCompletionNotification(ctx context.Context, task *TaskRecord, completion pubsub.TaskCompletion) {
	if h.msgStore == nil {
		return
	}

	// head_commit and base_commit travel WITH the claim. They are on the Pub/Sub
	// struct already but were dropped here, so a poller reading the inbox could
	// see changed_files and had no way to check the branch actually carries
	// them. On 2026-09-13 a completion named a document that was on no published
	// branch, and nothing downstream could tell.
	payload, _ := json.Marshal(map[string]interface{}{
		"task_id":       completion.TaskID,
		"agent_id":      completion.AgentID,
		"status":        completion.Status,
		"branch_name":   completion.BranchName,
		"base_commit":   completion.BaseCommit,
		"head_commit":   completion.HeadCommit,
		"error_msg":     completion.ErrorMsg,
		"changed_files": completion.ChangedFiles,
		// WHY, in the agent's own words. A no_changes completion without this
		// says only that nothing happened, which reads identically whether the
		// agent declined for a good reason or silently did nothing.
		"summary":           completion.Summary,
		"artifact_gcs_path": completion.ArtifactGCSPath,
	})

	// Resolve the agent's INBOX, not its ID: they differ for package agents
	// (ID "pkg-sunholo-auth" watches inbox "pkg:sunholo/auth").
	toInbox := task.AgentID
	if inbox, ok := h.agentRegistry.InboxForAgent(task.AgentID); ok {
		toInbox = inbox
	}

	msg := &messaging.InboxMessage{
		FromAgent:     completion.AgentID,
		ToInbox:       toInbox,
		MessageType:   "completion",
		Title:         fmt.Sprintf("Task %s: %s", completion.TaskID, completion.Status),
		Payload:       string(payload),
		CorrelationID: task.MessageID, // Links back to the original request message
	}

	if err := h.msgStore.InsertInboxMessage(msg); err != nil {
		h.logger.Printf("CompletionHandler: failed to post completion notification for task %s: %v",
			completion.TaskID, err)
	} else {
		h.logger.Printf("CompletionHandler: posted completion notification for task %s (correlation=%s)",
			completion.TaskID, task.MessageID)
	}
}
