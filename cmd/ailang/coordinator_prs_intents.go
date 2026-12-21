//go:build !ailang_lang

package main

import (
	"context"
	"fmt"
	"os"
	"time"

	"github.com/sunholo-data/ailang/internal/ops/coordinator"
	"github.com/sunholo-data/ailang/internal/ops/messaging"
	"github.com/sunholo-data/ailang/internal/ops/mission/policy"
	"github.com/sunholo-data/ailang/internal/ops/pubsub"
)

// Merging an approved task's PR is a merge_pr write intent
// (M-COUNTING-HOUSE-DISCIPLINE M4).

// prMerger is the slice of the GitHub client a merge needs.
type prMerger interface {
	FindPRForBranch(repo, branch string) (*messaging.PullRequest, error)
	MergePR(repo string, number int, subject, body string) error
}

// ledgerStore is the slice of the task store that holds the ledger.
type ledgerStore interface {
	GetTaskFinalization(ctx context.Context, taskID string) (coordinator.FinalizationLedger, error)
	SetTaskFinalization(ctx context.Context, taskID string, ledger coordinator.FinalizationLedger) error
}

// mergeUnderIntent merges pr as a merge_pr intent and records the decision in
// the task's ledger.
//
// The tier is act: DecidePR said merge, which needs the task approved (the
// human's decision) and the branch inside the agent's declared scope (the
// policy's eligibility, moments ago). Immediately before merging, the PR is
// read again: one that is no longer open has settled since the listing (in
// practice, merged by hand or by GitHub's auto-merge) and is refused as
// ineligible_already_landed, so the merge never runs twice. A failed read is
// outcome_unknown.
//
// After the merge, the PR is read back. Gone from the open list means merged;
// still open means `--auto` is waiting on required checks (merge_pending). A
// failed read-back is outcome_unknown: the merge was asked for and nobody knows
// whether it happened. Compensation is that record, never a branch deletion.
func mergeUnderIntent(ctx context.Context, gh prMerger, store ledgerStore, repo string, pr *messaging.PullRequest, taskID, subject, body string) (string, error) {
	w := coordinator.MergePRIntent(taskID, repo, pr.Number, "")
	// `--auto` may leave the merge waiting on checks (M10): bounded like any wait.
	w, err := coordinator.WithCIAwait(w, time.Now())
	if err != nil {
		return "", err
	}
	facts := func() policy.PRFacts {
		cur, err := gh.FindPRForBranch(repo, pr.HeadRefName)
		return policy.PRFacts{ReadOK: err == nil, Landed: err == nil && cur == nil, Ahead: len(pr.Files) > 0}
	}
	rec, err := coordinator.GateJobIntent(w, coordinator.TierAct, facts, func() (string, error) {
		if err := gh.MergePR(repo, pr.Number, subject, body); err != nil {
			return "", err
		}
		after, err := gh.FindPRForBranch(repo, pr.HeadRefName)
		if err != nil {
			return "", fmt.Errorf("merge of #%d requested, but the read-back failed: %w", pr.Number, err)
		}
		if after == nil {
			return coordinator.PROutcomeMerged, nil
		}
		return coordinator.PROutcomeMergePending, nil
	})
	if store != nil {
		ledger, lerr := store.GetTaskFinalization(ctx, taskID)
		if lerr == nil {
			lerr = store.SetTaskFinalization(ctx, taskID, ledger.MergeIntentRecords([]pubsub.WriteIntentRecord{rec}))
		}
		if lerr != nil {
			fmt.Fprintf(os.Stderr, "  %s merge of #%d not recorded in %s's ledger: %v\n", yellow("!"), pr.Number, taskID, lerr)
		}
	}
	return rec.Outcome, err
}
