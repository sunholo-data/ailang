package coordinator

import (
	"fmt"
	"time"

	"github.com/sunholo-data/ailang/internal/ops/mission/policy"
	"github.com/sunholo-data/ailang/internal/ops/pubsub"
)

// PR write intents (M-COUNTING-HOUSE-DISCIPLINE W1 Phase 2, M4).
//
// Opening a PR and merging one run in two processes with no task ledger: the
// cloud job wrapper (open, enable auto-merge) and the `coordinator prs` command
// (merge on approval). Both go through GateJobIntent, which applies the same
// policy module and the same live eligibility check, and returns the decision
// as a record. The job sends its records home in the completion
// (pubsub.TaskCompletion.Intents) and the finaliser adds them to the task's
// ledger (MergeIntentRecords), so the ledger stays the one record.
//
// The job keeps opening the PR rather than the coordinator: moving it would
// change both sides of the job/coordinator contract at once, and a new job
// deployed before a new coordinator would push work that nobody opened a PR
// for. Recorded in the sprint notes.

// KindOpenPR is the write-intent kind for opening a PR.
const KindOpenPR = "open_pr"

// KindPushBranch is the write-intent kind for the job pushing the task branch:
// with the child holding no push credential (D3), the only write path.
const KindPushBranch = "push_branch"

// PushBranchIntent is the intent to push head to branch in repo. The head is
// the payload: pushing another commit is another intent.
func PushBranchIntent(taskID, repo, branch, head string) WriteIntent {
	return NewWriteIntent(KindPushBranch, taskID, "", repo+":"+branch, []byte(head))
}

// OpenPRTier is the tier of every open_pr intent. Opening a PR is how work
// reaches a reviewer: it is itself a proposal, and no agent has ever needed a
// grant for it. A row cannot lower it today; that is a decision for when one
// is wanted, not a default to invent now.
const OpenPRTier = TierAct

// PR intent outcomes.
const (
	PROutcomeOpened           = "opened"
	PROutcomeAutoMergeEnabled = "auto_merge_enabled"
	PROutcomeMerged           = "merged"
	PROutcomeMergePending     = "merge_pending" // --auto armed; GitHub merges on green
	PROutcomeUnknown          = "outcome_unknown"
	PushOutcomePushed         = "pushed"
)

// FilesOutsidePatterns returns the files no declared artifact pattern covers.
// The one implementation of "does this change stay inside the agent's scope",
// shared by the merge verdict (DecidePR) and the job's auto-merge check.
func FilesOutsidePatterns(patterns, files []string) []string {
	var outside []string
	for _, f := range files {
		if !MatchesArtifactPattern(patterns, f) {
			outside = append(outside, f)
		}
	}
	return outside
}

// OpenPRIntent is the intent to open a PR from branch into base in repo
// ("owner/name"). The base is the payload, so the same branch opened against a
// different base is a different intent.
func OpenPRIntent(taskID, repo, branch, base string) WriteIntent {
	return NewWriteIntent(KindOpenPR, taskID, "", repo+":"+branch, []byte(base))
}

// MergePRIntent is the intent to merge PR number in repo at headSHA. The head
// is the payload: a merge decided on one head is not a merge of another.
func MergePRIntent(taskID, repo string, number int, headSHA string) WriteIntent {
	return NewWriteIntent(KindMergePR, taskID, "", fmt.Sprintf("%s#%d", repo, number), []byte(headSHA))
}

// GateJobIntent runs one write intent for a caller with no task ledger (the
// job wrapper, the `prs` command): intake, approval by tier, the live
// eligibility check, execute, record. facts is nil for a kind with no live
// eligibility rule (push_branch: the push's own read-back is its check).
//
// Eligibility is read AFTER approval and immediately before exec, so the facts
// are as fresh as they can be when the effect runs, and a held intent costs no
// GitHub read. facts must set ReadOK=false when any read failed.
//
// The returned error is an *IntentRefusal when the intent was refused
// (ineligible_*, or outcome_unknown when a read or the effect itself failed);
// the record says the same thing. A hold or shadow returns no error: the record
// is the answer, and acting on it is the caller's business.
func GateJobIntent(w WriteIntent, tier string, facts func() policy.PRFacts, exec func() (string, error)) (pubsub.WriteIntentRecord, error) {
	rec := pubsub.WriteIntentRecord{Key: w.Key, Kind: w.Kind, Target: w.Target, Rule: "tier " + tier, At: time.Now().UTC().Format(time.RFC3339)}
	p, err := intentPolicy()
	if err != nil {
		return rec, fmt.Errorf("write intent %s: no policy: %w", w.Key, err)
	}
	kinds, err := p.Kinds()
	if err != nil {
		return rec, err
	}
	if code, err := intakeIntent(p, w, kinds, time.Now()); err != nil {
		rec.Verdict, rec.Reason = policy.VerdictRefuse, code
		return rec, err
	}

	d, err := p.Decide(tier, true)
	if err != nil {
		return rec, err
	}
	rec.Verdict, rec.Reason = d.Verdict, d.Reason
	if d.Verdict != policy.VerdictApprove {
		rec.Outcome = d.Verdict
		return rec, nil
	}

	if facts != nil {
		f := facts()
		f.Kind = w.Kind
		ok, reason, err := p.EligiblePR(f)
		if err != nil {
			return rec, err
		}
		if !ok {
			rec.Verdict, rec.Reason = policy.VerdictRefuse, reason
			return rec, &IntentRefusal{Code: reason, Detail: fmt.Sprintf("%s %s is not eligible", w.Kind, w.Target)}
		}
	}

	out, execErr := exec()
	if execErr != nil {
		// The effect may or may not have happened (a 500 can follow a create).
		// Compensation is to say so and let a retry's eligibility read find out;
		// nothing is deleted.
		rec.Reason, rec.Outcome = PROutcomeUnknown, PROutcomeUnknown
		return rec, &IntentRefusal{Code: PROutcomeUnknown, Detail: execErr.Error()}
	}
	rec.Outcome = out
	if waitsAfter(w, out) {
		rec.Await, rec.AwaitUntil = w.Await, w.AwaitUntil.UTC().Format(time.RFC3339)
	}
	return rec, nil
}

// waitingOutcomes are the effect outcomes that leave a condition to wait on:
// an auto-merge armed (GitHub merges when CI is green).
var waitingOutcomes = map[string]bool{PROutcomeAutoMergeEnabled: true, PROutcomeMergePending: true}

// waitsAfter reports whether the intent's record must carry its wait: only an
// effect that ran and is now waiting. A hold, a refusal, a failure or an
// immediate merge has nothing to wait for, and recording one would later read
// as a missed deadline.
func waitsAfter(w WriteIntent, outcome string) bool {
	return w.Await != "" && waitingOutcomes[outcome]
}

// WithCIAwait marks a merge intent as waiting for CI, with the policy's
// default deadline from now.
func WithCIAwait(w WriteIntent, now time.Time) (WriteIntent, error) {
	p, err := intentPolicy()
	if err != nil {
		return w, err
	}
	until, err := p.AwaitDeadline(policy.AwaitCIGreen, now)
	if err != nil {
		return w, err
	}
	w.Await, w.AwaitUntil = policy.AwaitCIGreen, until
	return w, nil
}

// MergeIntentRecords adds the job's decided intents to the ledger under
// "intent:<key>". An entry already done is kept: the ledger's record wins over
// a replayed completion. outcome_unknown stays pending, with the reason as its
// error, so it reads as unresolved rather than as done.
func (l FinalizationLedger) MergeIntentRecords(recs []pubsub.WriteIntentRecord) FinalizationLedger {
	if len(recs) == 0 {
		return l
	}
	if l == nil {
		l = FinalizationLedger{}
	}
	for _, r := range recs {
		slot := intentLedgerPrefix + r.Key
		if r.Key == "" || l.IsDone(slot) {
			continue
		}
		at, err := time.Parse(time.RFC3339, r.At)
		if err != nil {
			at = time.Now()
		}
		e := FinalizationEntry{
			State: FinalizationDone, At: at, Attempt: 1, Owner: "job",
			Kind: r.Kind, Target: r.Target, Verdict: r.Verdict, Reason: r.Reason, Rule: r.Rule, Outcome: r.Outcome,
			Await: r.Await,
		}
		if u, err := time.Parse(time.RFC3339, r.AwaitUntil); err == nil {
			e.AwaitUntil = u
		}
		if r.Reason == PROutcomeUnknown {
			e.State, e.Error = FinalizationPending, PROutcomeUnknown
		}
		l[slot] = e
	}
	return l
}
