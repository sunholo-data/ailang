//go:build !ailang_lang

package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/sunholo-data/ailang/internal/config"
	"github.com/sunholo-data/ailang/internal/gitexec"
	"github.com/sunholo-data/ailang/internal/ops/coordinator"
	"github.com/sunholo-data/ailang/internal/ops/mission/policy"
	"github.com/sunholo-data/ailang/internal/ops/pubsub"
)

// The job wrapper's write intents (M-COUNTING-HOUSE-DISCIPLINE M4).
//
// Opening the PR and enabling auto-merge are write intents: the policy module
// approves them by tier and judges them on facts read live, here, immediately
// before the effect. The decisions go home in the completion
// (gitEvidence.Intents -> TaskCompletion.Intents) and the coordinator adds them
// to the task's ledger.

// settledPRLookupFn is the one "has this branch already landed" read
// (coordinator.LookupSettledPR); a variable so a test can serve it.
var settledPRLookupFn = coordinator.LookupSettledPR

// settledPRReadAttempts bounds the landed read. A transient GitHub error must
// not fail a task whose work is pushed, but an unbounded retry is how a job
// outlives its timeout.
const settledPRReadAttempts = 3

// livePRFacts reads what the policy needs to judge a PR intent: whether the
// branch's PR already merged, and what the branch changes against base. Any
// read that failed makes ReadOK false, which the policy answers with
// outcome_unknown, never with an ineligible_* refusal.
//
// patterns is the merge scope; nil for open_pr, which never checks scope.
// An agent that declares no patterns has every file outside them.
func livePRFacts(ctx context.Context, token, repo, branch, workDir, base string, patterns []string) policy.PRFacts {
	var settled *coordinator.LandedPR
	var lookupErr error
	for i := 0; i < settledPRReadAttempts; i++ {
		if settled, lookupErr = settledPRLookupFn(ctx, token, repo, branch); lookupErr == nil {
			break
		}
		if i+1 < settledPRReadAttempts {
			time.Sleep(time.Duration(i+1) * time.Second)
		}
	}
	files, diffErr := changedFiles(ctx, workDir, base)
	if lookupErr != nil {
		fmt.Fprintf(os.Stderr, "execute-job: could not read whether %s already landed: %v\n", branch, lookupErr)
	}
	if diffErr != nil {
		fmt.Fprintf(os.Stderr, "execute-job: could not diff %s against origin/%s: %v\n", branch, base, diffErr)
	}
	return policy.PRFacts{
		ReadOK:          lookupErr == nil && diffErr == nil,
		Landed:          settled != nil && settled.State == "MERGED",
		Ahead:           len(files) > 0,
		OutsidePatterns: len(coordinator.FilesOutsidePatterns(patterns, files)),
	}
}

// openPRUnderIntent files the open_pr intent and runs open under it.
//
// opened=false with a nil error is a refusal that is not a failure: the work
// already landed, or the branch adds nothing to base, so there is nothing for a
// reviewer to see. outcome_unknown (a failed read, or a create that failed) is
// returned as an error, because the work is pushed and may have reached no
// reviewer.
func openPRUnderIntent(ctx context.Context, token, owner, repo, branch, base, taskID, workDir string, open func() (string, error)) (rec pubsub.WriteIntentRecord, opened bool, err error) {
	full := owner + "/" + repo
	w := coordinator.OpenPRIntent(taskID, full, branch, base)
	facts := func() policy.PRFacts { return livePRFacts(ctx, token, full, branch, workDir, base, nil) }
	rec, err = coordinator.GateJobIntent(w, coordinator.OpenPRTier, facts, open)
	if err != nil {
		var refusal *coordinator.IntentRefusal
		if errors.As(err, &refusal) && refusal.Code != coordinator.PROutcomeUnknown && refusal.Code != "intent_malformed" {
			fmt.Printf("execute-job: no PR opened for %s: %s\n", branch, refusal.Code)
			return rec, false, nil
		}
		return rec, false, err
	}
	return rec, rec.Outcome == coordinator.PROutcomeOpened, nil
}

// autoMergeUnderIntent files the merge_pr intent for enabling auto-merge on a
// PR the job just opened. The tier is act only when the agent holds an
// auto-merge grant (the dispatcher sets AILANG_AUTO_MERGE[_CODE] from its
// rows); otherwise the intent is recorded as held, which is what "a human
// merges this" always meant. Scope is checked by the policy against the
// declared patterns; the docs-only floor and the code-mode gates stay in
// maybeEnableAutoMerge as the effect's own preconditions.
func autoMergeUnderIntent(ctx context.Context, token, owner, repo string, prNum int, branch, taskID, workDir, base string) pubsub.WriteIntentRecord {
	tier := coordinator.TierPropose
	patterns := artifactPatternsFromEnv()
	if config.AutoMergeCode() {
		tier, patterns = coordinator.TierAct, codeMergeSettingsFromEnv().patterns
	} else if config.AutoMerge() {
		tier = coordinator.TierAct
	}
	head, _ := gitexec.CommandContext(ctx, "-C", workDir, "rev-parse", "HEAD").Output()
	full := owner + "/" + repo
	w := coordinator.MergePRIntent(taskID, full, prNum, strings.TrimSpace(string(head)))
	// An armed auto-merge waits for CI (M10): the wait carries a deadline, and
	// the coordinator's sweep settles it.
	if cw, err := coordinator.WithCIAwait(w, time.Now()); err == nil {
		w = cw
	} else {
		fmt.Fprintf(os.Stderr, "execute-job: no wait deadline for #%d (the intake refuses a wait without one): %v\n", prNum, err)
		w.Await = policy.AwaitCIGreen
	}
	facts := func() policy.PRFacts { return livePRFacts(ctx, token, full, branch, workDir, base, patterns) }
	rec, err := coordinator.GateJobIntent(w, tier, facts, func() (string, error) {
		return maybeEnableAutoMerge(ctx, token, owner, repo, prNum, workDir, base), nil
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "execute-job: auto-merge NOT enabled on #%d: %v\n", prNum, err)
	}
	return rec
}

// pushTaskBranch pushes HEAD to branch as a push_branch write intent. The
// push's read-back is assertRemoteMatchesHead: "git push exited 0" and "the
// work is published" were the same claim until 2026-09-13, and they came apart
// (the push sent an unmoved ref, exited 0, and the completion listed a document
// that was on no published branch). A push or read-back that fails is
// outcome_unknown, and the task fails as it always did.
func pushTaskBranch(ctx context.Context, workDir, repoURL, branch, taskID string) (pubsub.WriteIntentRecord, error) {
	head, _ := gitexec.CommandContext(ctx, "-C", workDir, "rev-parse", "HEAD").Output()
	repo := gitHubOwnerRepoFromURL(repoURL)
	if repo == "" {
		repo = repoURL
	}
	w := coordinator.PushBranchIntent(taskID, repo, branch, strings.TrimSpace(string(head)))
	return coordinator.GateJobIntent(w, coordinator.TierAct, nil, func() (string, error) {
		pushCmd := gitexec.CommandContext(ctx, "-C", workDir, "push", "origin", pushRefspec(branch))
		pushCmd.Stdout = os.Stdout
		pushCmd.Stderr = os.Stderr
		if err := pushCmd.Run(); err != nil {
			return "", fmt.Errorf("git push failed: %w", err)
		}
		fmt.Printf("execute-job: pushed branch %s\n", branch)
		if err := assertRemoteMatchesHead(ctx, workDir, branch); err != nil {
			return "", err
		}
		return coordinator.PushOutcomePushed, nil
	})
}
