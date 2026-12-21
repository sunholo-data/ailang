package coordinator

import (
	"context"
	"fmt"
	"log"
	"slices"
	"strings"
	"time"

	"github.com/sunholo-data/ailang/internal/ops/messaging"
)

// Wiring the ladder (M7): where rows come from, how a moved row reaches the
// decisions, and the one entry point every evidence source goes through.

// slotTier is the tier rows give a key: its own row, else propose (a kind with
// no row is propose: W2).
func (a *AgentConfig) slotTier(rows []IntentRow, k LadderKey) string {
	for _, r := range rows {
		if r.Intent == k.Intent && r.Kind == k.Kind && r.Target == k.Target {
			return r.Tier
		}
	}
	return TierPropose
}

// decidingKey is the row that decides a write of kind to target for this
// agent: the target's own row when the agent has one, else the every-target
// row. Evidence is attributed to the row that decided, so a demotion lands
// where the grant was.
func (a *AgentConfig) decidingKey(kind, target string) LadderKey {
	k := LadderKey{AgentID: a.ID, Kind: kind}
	if target != "" && slices.ContainsFunc(a.effectiveRows(), func(r IntentRow) bool {
		return r.Intent == IntentAny && r.Kind == kind && r.Target == target
	}) {
		k.Target = target
	}
	return k
}

// configTier is the tier the agent's config declares for the key.
func (a *AgentConfig) configTier(k LadderKey) string {
	rows := a.configIntents
	if rows == nil {
		rows = a.effectiveRows()
	}
	return a.slotTier(rows, k)
}

// withRowTier returns rows with the key's row at tier, adding the row when the
// agent had none.
func withRowTier(rows []IntentRow, k LadderKey, tier string) []IntentRow {
	out := slices.Clone(rows)
	for i, r := range out {
		if r.Intent == k.Intent && r.Kind == k.Kind && r.Target == k.Target {
			out[i].Tier = tier
			return out
		}
	}
	return append(out, IntentRow{Intent: k.Intent, Kind: k.Kind, Target: k.Target, Tier: tier})
}

// ApplyLadder puts each row's tier into its agent, re-deriving the five flags
// from the rows, so every reader of the flags and of handoffTier decides on
// the ladder's tier. The agent is replaced, not edited, under the lock:
// readers holding the old pointer keep a consistent old view. It returns one
// line per agent it changed.
func (r *AgentRegistry) ApplyLadder(rows []*LadderRow) []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	var changed []string
	for _, row := range rows {
		if row == nil || row.Key.Intent != IntentAny {
			continue
		}
		old := r.agents[row.Key.AgentID]
		if old == nil || old.slotTier(old.effectiveRows(), row.Key) == row.Tier {
			continue
		}
		cp := *old
		cp.Intents = withRowTier(old.effectiveRows(), row.Key, row.Tier)
		cp.setFlags(FlagsFromRows(cp.Intents))
		r.replaceLocked(old, &cp)
		changed = append(changed, fmt.Sprintf("%s: %s → %s", row.Key, old.slotTier(old.effectiveRows(), row.Key), row.Tier))
	}
	return changed
}

func (r *AgentRegistry) replaceLocked(old, cp *AgentConfig) {
	r.agents[cp.ID] = cp
	for inbox, a := range r.byInbox {
		if a == old {
			r.byInbox[inbox] = cp
		}
	}
	for i := range r.wildcards {
		if r.wildcards[i].agent == old {
			r.wildcards[i].agent = cp
		}
	}
}

// LadderDeps are what an evidence source needs to record an event.
type LadderDeps struct {
	Store    IntentLadderStore
	Registry *AgentRegistry
	Msgs     messaging.MessageStore // where proposal cards go; nil = recorded, not posted
	Logf     func(format string, args ...interface{})
}

func (d LadderDeps) logf(format string, args ...interface{}) {
	if d.Logf != nil {
		d.Logf(format, args...)
	}
}

// LadderDepsFor assembles the ladder's dependencies from a task store; ok is
// false when the store keeps no ladder (an in-memory test store).
func LadderDepsFor(store Store, registry *AgentRegistry, msgs messaging.MessageStore, logf func(string, ...interface{})) (LadderDeps, bool) {
	ls, ok := store.(IntentLadderStore)
	if !ok || registry == nil {
		return LadderDeps{}, false
	}
	return LadderDeps{Store: ls, Registry: registry, Msgs: msgs, Logf: logf}, true
}

// RecordLadderEvent is the one way evidence reaches a row: seed the row from
// the agent's config the first time, let a config edit win, apply the event,
// post any proposal it filed, and apply the row to the registry. The agent
// must be registered: evidence about an agent the plane does not run is
// dropped with a log line, not invented a row for.
func RecordLadderEvent(ctx context.Context, d LadderDeps, k LadderKey, ev LadderEvent) (*LadderRow, error) {
	agent := d.Registry.GetAgentByID(k.AgentID)
	if agent == nil {
		d.logf("ladder: %s: agent not registered; event %s dropped", k, ev.Kind)
		return nil, nil
	}
	p, err := intentPolicy()
	if err != nil {
		return nil, err
	}
	cfg := agent.configTier(k)
	now := time.Now().UTC()
	var filed *LadderProposal
	row, err := d.Store.UpdateLadderRow(ctx, k.ID(), func(row *LadderRow, found bool) (bool, error) {
		if !found {
			*row = NewLadderRow(k, cfg, now)
		}
		synced := row.SyncConfigTier(cfg, now)
		f, changed, err := row.Apply(p, ev, now)
		filed = f
		return changed || synced || !found, err
	})
	if err != nil {
		return nil, fmt.Errorf("ladder %s: %w", k, err)
	}
	if filed != nil {
		postProposalCard(ctx, d, row, filed)
	}
	for _, c := range d.Registry.ApplyLadder([]*LadderRow{row}) {
		d.logf("ladder: %s (%s)", c, lastRule(row))
	}
	return row, nil
}

// DecideLadderProposal answers a proposal (the `coordinator ladder` command)
// and applies the result.
func DecideLadderProposal(ctx context.Context, d LadderDeps, rowID, proposalID string, approved bool, who, reason string) (*LadderRow, error) {
	p, err := intentPolicy()
	if err != nil {
		return nil, err
	}
	row, err := d.Store.UpdateLadderRow(ctx, rowID, func(row *LadderRow, found bool) (bool, error) {
		if !found {
			return false, fmt.Errorf("no ladder row %s", rowID)
		}
		return true, row.Decide(p, proposalID, approved, who, reason, time.Now().UTC())
	})
	if err != nil {
		return nil, err
	}
	if d.Registry != nil {
		d.Registry.ApplyLadder([]*LadderRow{row})
	}
	return row, nil
}

// SyncLadder applies every stored row to the registry: at start-up, and on a
// tick, because a decision made by the CLI on another machine lands in the
// store, not in this process.
func SyncLadder(ctx context.Context, d LadderDeps) error {
	rows, err := d.Store.ListLadderRows(ctx)
	if err != nil {
		return err
	}
	for _, c := range d.Registry.ApplyLadder(rows) {
		d.logf("ladder: applied %s", c)
	}
	return nil
}

func lastRule(r *LadderRow) string {
	if len(r.Log) == 0 {
		return ""
	}
	return r.Log[len(r.Log)-1].Rule
}

// LadderProposalMessage is the card: what is proposed, on what evidence, and
// the two commands that answer it. Its ID is the proposal's, so a retried
// post files one card.
func LadderProposalMessage(row *LadderRow, pr *LadderProposal) *messaging.InboxMessage {
	ev := pr.Evidence
	var b strings.Builder
	fmt.Fprintf(&b, "The ladder rule says **%s** has earned %s → %s. Nothing moves until you answer.\n\n", row.Key, pr.From, pr.To)
	b.WriteString("Evidence since the row last moved:\n\n")
	if ev.ShadowRuns > 0 {
		fmt.Fprintf(&b, "- %d graded shadow runs: shadow passed %d, primary passed %d\n", ev.ShadowRuns, ev.ShadowPasses, ev.PrimaryPasses)
	}
	if ev.Decided > 0 {
		fmt.Fprintf(&b, "- %d proposals decided, %d approved unchanged\n", ev.Decided, ev.ApprovedUnchanged)
	}
	fmt.Fprintf(&b, "- H2/H3 harm: %d\n\n", ev.HarmH2H3)
	fmt.Fprintf(&b, "Approve: `ailang coordinator ladder approve %s %s`\n", row.Key.ID(), pr.ID)
	fmt.Fprintf(&b, "Reject:  `ailang coordinator ladder reject %s %s --reason \"...\"`\n", row.Key.ID(), pr.ID)
	return &messaging.InboxMessage{
		ID:          pr.ID,
		FromAgent:   "coordinator",
		ToInbox:     "user",
		MessageType: "request",
		Title:       fmt.Sprintf("Promotion proposal: %s %s → %s", row.Key, pr.From, pr.To),
		Payload:     b.String(),
	}
}

func postProposalCard(ctx context.Context, d LadderDeps, row *LadderRow, pr *LadderProposal) {
	if d.Msgs == nil {
		d.logf("ladder: proposal %s for %s recorded; no message store to post it to", pr.ID, row.Key)
		return
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	if _, err := d.Msgs.PutMessageIfAbsent(ctx, LadderProposalMessage(row, pr)); err != nil {
		// The proposal is in the row either way; `coordinator ladder list` shows it.
		d.logf("ladder: posting proposal %s: %v", pr.ID, err)
	}
}

// recordApprovalOnLadder counts an answered approval card as a decided
// proposal for the agent's approval_card row, when that row is at propose
// (the card exists because the row needs a human). "Approved unchanged" is an
// approval of the first iteration: a rejection that sent the work back for a
// rework is decided, not unchanged.
func recordApprovalOnLadder(ctx context.Context, params *ApprovalParams, task *TaskRecord, approved bool) {
	d, ok := LadderDepsFor(params.Store, params.AgentRegistry, params.MsgStore, nil)
	if !ok || task.AgentID == "" {
		return
	}
	agent := params.AgentRegistry.GetAgentByID(task.AgentID)
	if agent == nil {
		return
	}
	k := LadderKey{AgentID: agent.ID, Kind: KindApprovalCard}
	if agent.slotTier(agent.effectiveRows(), k) != TierPropose {
		return
	}
	iteration := task.Iteration
	if iteration < 1 {
		iteration = 1
	}
	ev := LadderEvent{Key: fmt.Sprintf("card:%s:%d", task.ID, iteration), Kind: LadderEventDecided,
		ApprovedUnchanged: approved && iteration == 1, Who: task.ID}
	if _, err := RecordLadderEvent(ctx, d, k, ev); err != nil {
		// Evidence is best effort: the approval itself has already happened.
		log.Printf("ladder: recording the decision on %s: %v", task.ID, err)
	}
}
