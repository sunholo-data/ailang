package coordinator

import (
	"context"
	"strings"
	"time"

	"github.com/sunholo-data/ailang/internal/ops/mission/policy"
)

// Bounded waits (M-COUNTING-HOUSE-DISCIPLINE W6, M10).
//
// A write intent whose effect completes later (an auto-merge armed on a PR
// waits for CI, then GitHub merges) carries Await and AwaitUntil on its ledger
// record. The landed-card sweep, which already reads each pending card's PR,
// settles the wait: a merged PR meets it, a closed one ends it, and an open one
// past its deadline is await_deadline_exceeded, routed to the system queue,
// with no follow-up dispatched. Nothing waits forever, and nothing polls but
// the orchestrator.

// awaitPRState reduces a settled-PR lookup to what awaitSettle reads: "merged",
// "closed", or "" for a PR still open (the lookup returns none).
func awaitPRState(pr *LandedPR) string {
	if pr == nil {
		return ""
	}
	return strings.ToLower(pr.State)
}

// HasOpenAwaits reports whether any intent on the ledger is still waiting.
func (l FinalizationLedger) HasOpenAwaits() bool {
	for _, e := range l {
		if e.Await != "" && e.AwaitOutcome == "" {
			return true
		}
	}
	return false
}

// SettleAwaits settles every open wait on the ledger against the PR's state.
// It returns the keys that ended await_deadline_exceeded.
func (l FinalizationLedger) SettleAwaits(p *policy.Policy, prState string, now time.Time) (FinalizationLedger, []string, bool, error) {
	var exceeded []string
	changed := false
	for key, e := range l {
		if e.Await == "" || e.AwaitOutcome != "" {
			continue
		}
		settled, outcome, reason, err := p.AwaitSettle(prState, now.After(e.AwaitUntil))
		if err != nil {
			return l, nil, changed, err
		}
		if !settled {
			continue
		}
		e.AwaitOutcome = outcome
		if reason != "" {
			e.Reason = reason
			exceeded = append(exceeded, key)
		}
		l[key] = e
		changed = true
	}
	return l, exceeded, changed, nil
}

// settleTaskAwaits is the sweep's step for one pending card. exceeded=true
// means a wait ran out: the caller dispatches nothing for this task.
func (d *Daemon) settleTaskAwaits(ctx context.Context, task *TaskRecord, pr *LandedPR, now time.Time) (exceeded bool) {
	l, err := d.taskStore.GetTaskFinalization(ctx, task.ID)
	if err != nil || !l.HasOpenAwaits() {
		return false
	}
	p, err := intentPolicy()
	if err != nil {
		d.logger.Printf("Warning: awaits on %s not settled: %v", task.ID, err)
		return false
	}
	l, keys, changed, err := l.SettleAwaits(p, awaitPRState(pr), now)
	if err != nil {
		d.logger.Printf("Warning: awaits on %s not settled: %v", task.ID, err)
		return false
	}
	if changed {
		if err := d.taskStore.SetTaskFinalization(ctx, task.ID, l); err != nil {
			d.logger.Printf("Warning: settled awaits on %s not recorded: %v", task.ID, err)
		}
	}
	for _, k := range keys {
		q, _ := p.Route(policy.ReasonAwaitDeadlineExceeded)
		d.logger.Printf("EXCEPTION queue=%s reason=%s task=%s intent=%s target=%s deadline=%s: the wait ran out; nothing follows",
			q, policy.ReasonAwaitDeadlineExceeded, task.ID, k, l[k].Target, l[k].AwaitUntil.Format(time.RFC3339))
	}
	return len(keys) > 0
}
