package coordinator

import (
	"context"
	"encoding/json"
	"log"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/ops/messaging"
	"github.com/sunholo-data/ailang/internal/ops/observatory"
	"github.com/sunholo-data/ailang/internal/ops/pubsub"
)

// Regression tests for #2598: an environment/execution failure with zero diff
// must never be misclassified as a benign no_changes completion, and its error
// message must be preserved even when no session/turns started.
func TestCompletionOutcomeOf_NoChangesWithErrorIsFailed(t *testing.T) {
	outcome, esc, ok := CompletionOutcomeOf(pubsub.TaskCompletion{
		Status:   "no_changes",
		ErrorMsg: "missing registry cache",
	})
	if !ok || outcome != OutcomeFailed || esc != nil {
		t.Fatalf("got outcome=%q esc=%+v ok=%v, want failed", outcome, esc, ok)
	}

	// Clean no_changes with empty/whitespace error remains OutcomeNoChanges.
	for _, msg := range []string{"", "   "} {
		outcome, esc, ok = CompletionOutcomeOf(pubsub.TaskCompletion{
			Status:   "no_changes",
			ErrorMsg: msg,
		})
		if !ok || outcome != OutcomeNoChanges || esc != nil {
			t.Fatalf("msg=%q: got outcome=%q esc=%+v ok=%v, want no_changes", msg, outcome, esc, ok)
		}
	}
}

func TestCompletionHandler_ZeroDiffErrorRecordedAsFailed(t *testing.T) {
	cases := []struct {
		name   string
		status string
		errMsg string
	}{
		{
			name:   "no_changes_with_env_error_promoted_to_failed",
			status: "no_changes",
			errMsg: "environment failure: registry package not provisioned",
		},
		{
			name:   "failed_with_no_session_preserves_error",
			status: "failed",
			errMsg: "pre-flight failed: missing package",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := newFinalizeHarness(t, handoffAgent(true))
			handler := NewCompletionHandler(nil, h.store, h.msgs, h.deps.AgentRegistry, log.Default())
			handler.SetFinalizationDeps(h.obs, "coord-test")

			completion := pubsub.TaskCompletion{
				TaskID:   h.task.ID,
				AgentID:  h.task.AgentID,
				Status:   tc.status,
				ErrorMsg: tc.errMsg,
				// Deliberately zero SessionID, NumTurns, ToolCallCount, ArtifactGCSPath
				// to model a pre-flight / environment failure before the agent ran.
			}
			if err := handler.handleCompletion(context.Background(), completion); err != nil {
				t.Fatalf("handleCompletion: %v", err)
			}

			if got := h.taskStatus(t); got != TaskStatusFailed {
				t.Errorf("task status = %q, want %q", got, TaskStatusFailed)
			}
			stage, err := h.obs.GetStage(context.Background(), h.stage)
			if err != nil {
				t.Fatalf("get stage: %v", err)
			}
			if stage.Status != observatory.StageStatusFailed {
				t.Errorf("stage status = %q, want %q", stage.Status, observatory.StageStatusFailed)
			}
			if stage.ErrorMessage != tc.errMsg {
				t.Errorf("stage error = %q, want %q", stage.ErrorMessage, tc.errMsg)
			}
			chain, err := h.obs.GetChain(context.Background(), h.chain, observatory.ChainReadOptions{})
			if err != nil {
				t.Fatalf("get chain: %v", err)
			}
			if chain.Status != observatory.ChainStatusFailed {
				t.Errorf("chain status = %q, want %q", chain.Status, observatory.ChainStatusFailed)
			}

			msgs, err := h.msgs.ListInboxMessages(messaging.InboxListOptions{Inbox: h.task.AgentID})
			if err != nil {
				t.Fatalf("list inbox messages: %v", err)
			}
			if len(msgs) != 1 {
				t.Fatalf("expected 1 completion notification, got %d", len(msgs))
			}
			if !strings.Contains(msgs[0].Title, "failed") {
				t.Errorf("notification title = %q, want it to contain \"failed\"", msgs[0].Title)
			}
			var payload map[string]interface{}
			if err := json.Unmarshal([]byte(msgs[0].Payload), &payload); err != nil {
				t.Fatalf("unmarshal payload: %v", err)
			}
			if payload["status"] != "failed" {
				t.Errorf("payload status = %v, want \"failed\"", payload["status"])
			}
			if payload["error_msg"] != tc.errMsg {
				t.Errorf("payload error_msg = %v, want %q", payload["error_msg"], tc.errMsg)
			}
		})
	}
}
