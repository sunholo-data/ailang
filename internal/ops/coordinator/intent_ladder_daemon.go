package coordinator

import (
	"context"
	"fmt"
	"time"

	"github.com/sunholo-data/ailang/internal/ops/mission/policy"
	"github.com/sunholo-data/ailang/internal/ops/pubsub"
)

// The ladder's evidence sources (M7). Each turns something the coordinator
// already observes into a LadderEvent on the row that decided it.

// ladderSyncEvery throttles the tick's store read and shadow sweep.
const ladderSyncEvery = 5 * time.Minute

func (d *Daemon) ladderDeps() (LadderDeps, bool) {
	return LadderDepsFor(d.taskStore, d.agentRegistry, d.msgStore, d.logger.Printf)
}

// ladderTick applies rows decided elsewhere (the CLI on another machine) and
// gathers shadow evidence. Best effort: the ladder never fails the tick.
func (d *Daemon) ladderTick(now time.Time) {
	ld, ok := d.ladderDeps()
	if !ok || now.Sub(d.lastLadderSync) < ladderSyncEvery {
		return
	}
	d.lastLadderSync = now
	if err := SyncLadder(d.ctx, ld); err != nil {
		d.logger.Printf("ladder: sync: %v", err)
	}
	if store, ok := d.taskStore.(ShadowComparisonStore); ok {
		d.ladderShadowSweep(ld, store, now)
	}
}

// ladderShadowSweep counts graded shadow comparisons as evidence for every row
// at the shadow tier of the comparison's agent (shadow → propose). A
// comparison counts once (its key) and only inside the row's window (its time).
func (d *Daemon) ladderShadowSweep(ld LadderDeps, store ShadowComparisonStore, now time.Time) {
	var keys []LadderKey
	for _, a := range d.agentRegistry.ListAgents() {
		for _, r := range a.effectiveRows() {
			if r.Intent == IntentAny && r.Tier == TierShadow {
				keys = append(keys, LadderKey{AgentID: a.ID, Kind: r.Kind, Target: r.Target})
			}
		}
	}
	if len(keys) == 0 {
		return
	}
	cs, err := store.ListShadowComparisonsSince(d.ctx, now.Add(-7*24*time.Hour))
	if err != nil {
		d.logger.Printf("ladder: shadow sweep: %v", err)
		return
	}
	for _, c := range cs {
		ev, agentID, ok := shadowEvidence(c)
		if !ok {
			continue
		}
		for _, k := range keys {
			if k.AgentID != agentID {
				continue
			}
			if _, err := RecordLadderEvent(d.ctx, ld, k, ev); err != nil {
				d.logger.Printf("ladder: shadow evidence %s: %v", c.ParentID, err)
			}
		}
	}
}

// shadowEvidence is one graded comparison as an event: both sides graded by
// the same mechanical acceptance, which is the rule's "passes in ≥ the
// primary's pass rate" input.
func shadowEvidence(c *ShadowComparison) (LadderEvent, string, bool) {
	if c.GradeState != ShadowGradeDone || c.Mechanical == nil || c.Primary == nil {
		return LadderEvent{}, "", false
	}
	m := c.Mechanical
	if m.Primary.Ungraded != "" || m.Shadow.Ungraded != "" {
		return LadderEvent{}, "", false
	}
	return LadderEvent{Key: "shadow:" + c.ParentID, Kind: LadderEventShadowRun,
		ShadowPass: m.Shadow.Pass, PrimaryPass: m.Primary.Pass, Who: c.ParentID, At: c.UpdatedAt}, c.Primary.AgentID, true
}

// ladderedKinds are the kinds whose tier a row decides today.
var ladderedKinds = map[string]bool{KindMergePR: true, KindHandoff: true, KindApprovalCard: true}

// recordIntentOutcomesOnLadder feeds the job's intent results to the rows
// that decided them: outcome_unknown lengthens the row's streak (k in a row
// demotes), a settled result ends it. Keyed by the intent and its outcome, so
// a replayed completion counts once.
func recordIntentOutcomesOnLadder(ctx context.Context, deps *FinalizeDeps, task *TaskRecord, recs []pubsub.WriteIntentRecord) {
	ld, ok := LadderDepsFor(deps.TaskStore, deps.AgentRegistry, deps.MsgStore, deps.logf)
	if !ok || task.AgentID == "" {
		return
	}
	agent := deps.AgentRegistry.GetAgentByID(task.AgentID)
	if agent == nil {
		return
	}
	for _, rec := range recs {
		if !ladderedKinds[rec.Kind] || rec.Verdict != policy.VerdictApprove {
			continue
		}
		target := ""
		if rec.Kind == KindHandoff {
			target = rec.Target
		}
		ev := LadderEvent{Key: "intent:" + rec.Key + ":" + rec.Outcome, Kind: LadderEventOutcome,
			Unknown: rec.Reason == PROutcomeUnknown, Who: task.ID}
		if _, err := RecordLadderEvent(ctx, ld, agent.decidingKey(rec.Kind, target), ev); err != nil {
			deps.logf("ladder: %s %s: %v", task.ID, rec.Key, err)
		}
	}
}

// ReportTaskHarm records an H2 or H3 against a task after the fact (a revert of
// its merge, a red dev bisected to it, a message recalled): the task's harm
// class rises (it never falls), and the row that decided the write of kind to
// target is demoted one tier with no human.
func ReportTaskHarm(ctx context.Context, ld LadderDeps, taskStore Store, taskID, kind, target, class, who string) (*LadderRow, error) {
	if class != policy.HarmH2 && class != policy.HarmH3 {
		return nil, fmt.Errorf("only H2 and H3 are reported after the fact, not %q", class)
	}
	task, err := taskStore.GetTask(ctx, taskID)
	if err != nil || task == nil {
		return nil, fmt.Errorf("task %s: %v", taskID, err)
	}
	p, err := intentPolicy()
	if err != nil {
		return nil, err
	}
	l, err := taskStore.GetTaskFinalization(ctx, taskID)
	if err != nil {
		return nil, err
	}
	if l, err = l.RecordHarm(p, class, 0, time.Now().UTC()); err != nil {
		return nil, err
	}
	if err := taskStore.SetTaskFinalization(ctx, taskID, l); err != nil {
		return nil, err
	}
	agent := ld.Registry.GetAgentByID(task.AgentID)
	if agent == nil {
		return nil, fmt.Errorf("task %s: agent %q is not registered; its harm is recorded on the task but no row was demoted", taskID, task.AgentID)
	}
	return RecordLadderEvent(ctx, ld, agent.decidingKey(kind, target),
		LadderEvent{Key: "harm:" + taskID + ":" + kind + ":" + class, Kind: LadderEventHarm, Harm: class, Who: who + " (task " + taskID + ")"})
}
