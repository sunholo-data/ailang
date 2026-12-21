package coordinator

import (
	"context"
	"fmt"

	"github.com/sunholo-data/ailang/internal/ops/mission/policy"
)

// Message and comment write intents (M-COUNTING-HOUSE-DISCIPLINE W1 Phase 4,
// M12): the last two of the eight kinds.
//
// What is routed: the coordinator's own speech. The "approval needed" notice
// it files to an inbox is a send_message intent; every comment the staged
// GitHub pipeline (TaskChain) posts on an issue is a post_comment intent. Both
// pass intake, the policy's eligibility check (is there someone to hear it?),
// the ledger's idempotency (a redelivered completion or a re-run stage hook
// posts nothing twice; before this a re-run posted the same comment again) and
// the decision, and both are recorded on the task's ledger.
//
// What is not: a message or comment an agent sends itself from inside its run
// (`ailang messages send`, `gh issue comment`). The job has no hook between
// the agent's tool call and the effect; routing those is the job wrapper
// owning the agent's outbound channel, as D3 did for its pushes. Recorded in
// the sprint notes as the remaining gap.

// Write-intent kind wire names for the two speaking kinds.
const (
	KindSendMessage = "send_message"
	KindPostComment = "post_comment"
)

// NoticeTier is the tier of the coordinator's own notices and comments. A
// notice that tells a person their decision is needed, or that reports a
// stage's result on the issue they filed, is itself the proposal: it is how
// work reaches a person, as opening a PR is (OpenPRTier). No agent row grants
// it, and holding it for approval would hold the request for approval.
const NoticeTier = TierAct

// Message intent outcomes.
const (
	MessageOutcomeSent           = "sent"
	MessageOutcomeAlreadyPresent = "already_present"
	CommentOutcomePosted         = "posted"
)

// SendMessageIntent is the intent to file message msgID in inbox. Its key IS
// the message id when there is one, so the ledger and PutMessageIfAbsent share
// one identity (as HandoffIntent does); without one, the payload keys it.
func SendMessageIntent(taskID, inbox, msgID string, payload []byte) WriteIntent {
	w := NewWriteIntent(KindSendMessage, taskID, "", inbox, payload)
	if msgID != "" {
		w.Key = msgID
	}
	return w
}

// PostCommentIntent is the intent to post body on issue in repo. The body is
// the payload: the same words on the same issue are one comment.
func PostCommentIntent(taskID, repo string, issue int, body string) WriteIntent {
	return NewWriteIntent(KindPostComment, taskID, "", fmt.Sprintf("%s#%d", repo, issue), []byte(body))
}

// GateMessageIntent runs a send_message or post_comment intent under the
// ledger. targetKnown is the live read (does the inbox exist; is the thread
// named); an error from it is a failed read, which the policy answers
// outcome_unknown.
func GateMessageIntent(ledger FinalizationLedger, w WriteIntent, owner string, targetKnown func() (bool, error), exec func() (string, error)) (FinalizationLedger, IntentResult, error) {
	return gateIntent(ledger, w, NoticeTier, true, owner, func(p *policy.Policy) (bool, string, error) {
		known, readErr := targetKnown()
		return p.EligibleMessage(policy.MessageFacts{Kind: w.Kind, ReadOK: readErr == nil, TargetKnown: known})
	}, exec)
}

// InboxKnown is send_message's eligibility read: an agent serves the inbox, the
// plane declares it human-triage, or it is the human approvals inbox. A nil
// registry knows only the approvals inbox.
func InboxKnown(reg *AgentRegistry, inbox string) bool {
	if inbox == HumanApprovalInbox {
		return true
	}
	if reg == nil || inbox == "" {
		return false
	}
	return reg.GetAgentForInbox(inbox) != nil || reg.IsTriageOnly(inbox)
}

// postComment posts one TaskChain comment as a post_comment intent on the
// task's ledger. The ledger is read and written around the gate, as
// ReportTaskHarm does: the stage hooks run outside finalisation.
func (tc *TaskChain) postComment(ctx context.Context, taskID, repo string, issue int, body string) error {
	if repo == "" {
		repo = tc.poster.Repo()
	}
	ledger, err := tc.store.GetTaskFinalization(ctx, taskID)
	if err != nil {
		return fmt.Errorf("comment on %s#%d: reading the ledger of %s: %w", repo, issue, taskID, err)
	}
	w := PostCommentIntent(taskID, repo, issue, body)
	ledger, res, gateErr := GateMessageIntent(ledger, w, "task-chain", func() (bool, error) {
		return repo != "" && issue > 0, nil
	}, func() (string, error) {
		if err := tc.addComment(repo, issue, body); err != nil {
			return "", err
		}
		return CommentOutcomePosted, nil
	})
	if err := tc.store.SetTaskFinalization(ctx, taskID, ledger); err != nil {
		return fmt.Errorf("comment on %s#%d: recording intent %s: %w", repo, issue, w.Key, err)
	}
	if gateErr != nil {
		return gateErr
	}
	if res.Verdict == policy.VerdictRefuse {
		return &IntentRefusal{Code: res.Reason, Detail: fmt.Sprintf("comment on %s#%d", repo, issue)}
	}
	return nil
}

// addComment is the comment effect: the poster, or the test's fake.
func (tc *TaskChain) addComment(repo string, issue int, body string) error {
	if tc.commentFn != nil {
		return tc.commentFn(repo, issue, body)
	}
	return tc.poster.PostCommentInRepo(repo, issue, body)
}
