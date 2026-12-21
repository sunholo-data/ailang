package coordinator

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
	"time"

	"github.com/sunholo-data/ailang/internal/ops/mission/policy"
)

// The autonomy ladder (M-COUNTING-HOUSE-DISCIPLINE W2, D1; M7).
//
// A LadderRow is the live state of one intent row: its tier now, the evidence
// gathered at that tier, any promotion proposal, and the log of every change
// ("who, under which rule"). The rules are the policy module's: PromotionDue
// decides when a proposal is FILED, ApplyApproval what an answer does, Demote
// what an event does. This file only keeps the record.
//
//   - Promotion moves the row only when Mark approves a proposal (D1). One
//     proposal at a time; a rejected one is recorded with its reason, and the
//     evidence it was filed on is spent: the rule files again only after a
//     fresh window reaches the threshold ("re-armed by evidence").
//   - Demotion is automatic and needs no human: an H2/H3 attributed to the
//     row, k consecutive outcome_unknown, or the quota PAUSE.
//   - Every tier change starts a fresh evidence window, so "no H2/H3 in the
//     window" means since the row last moved.
//
// v1 tracks the agent-wide rows (Intent == IntentAny): those are the ones
// whose tier the decisions read (flags derived from rows, handoffTier).
// pkg.bump.* rows are chosen per message by AdjustAutonomyForChangeClass and
// are not yet laddered.

// LadderKey names one row.
type LadderKey struct {
	AgentID string `json:"agent_id"`
	Intent  string `json:"intent,omitempty"`
	Kind    string `json:"kind"`
	Target  string `json:"target,omitempty"`
}

// ID is the row's store key. "/" is escaped so it is a valid Firestore
// document ID.
func (k LadderKey) ID() string {
	return strings.ReplaceAll(strings.Join([]string{k.AgentID, k.Intent, k.Kind, k.Target}, "|"), "/", "%2F")
}

func (k LadderKey) String() string {
	s := k.AgentID + " " + k.Kind
	if k.Target != "" {
		s += "→" + k.Target
	}
	if k.Intent != "" {
		s += " (" + k.Intent + ")"
	}
	return s
}

// LadderEvidence is what the row did at its current tier.
type LadderEvidence struct {
	ShadowRuns        int `json:"shadow_runs,omitempty"` // comparisons where both sides were graded
	ShadowPasses      int `json:"shadow_passes,omitempty"`
	PrimaryPasses     int `json:"primary_passes,omitempty"`
	Decided           int `json:"decided,omitempty"` // proposals (approval cards) answered
	ApprovedUnchanged int `json:"approved_unchanged,omitempty"`
	HarmH2H3          int `json:"harm_h2_h3,omitempty"`
}

func perMille(n, of int) int {
	if of == 0 {
		return 0
	}
	return n * 1000 / of
}

// Proposal states.
const (
	ProposalOpen      = "open"
	ProposalApproved  = "approved"
	ProposalRejected  = "rejected"
	ProposalWithdrawn = "withdrawn" // the row moved before anyone answered
)

// LadderProposal is one promotion proposal.
type LadderProposal struct {
	ID        string         `json:"id"`
	From      string         `json:"from"`
	To        string         `json:"to"`
	Evidence  LadderEvidence `json:"evidence"`
	Status    string         `json:"status"`
	Reason    string         `json:"reason,omitempty"`
	FiledAt   time.Time      `json:"filed_at"`
	DecidedAt *time.Time     `json:"decided_at,omitempty"`
	DecidedBy string         `json:"decided_by,omitempty"`
}

// LadderChange is one line of the row's log: a tier move or a decision.
type LadderChange struct {
	At   time.Time `json:"at"`
	From string    `json:"from"`
	To   string    `json:"to"`
	Rule string    `json:"rule"`
	Who  string    `json:"who"`
}

// LadderRow is one row's live state.
type LadderRow struct {
	Key LadderKey `json:"key"`
	// Tier is the row's tier now. ConfigTier is what the config declared when
	// the ladder last took the row over: if the config later says something
	// else, a human edited it, and the config wins (SyncConfigTier).
	Tier          string          `json:"tier"`
	ConfigTier    string          `json:"config_tier"`
	Evidence      LadderEvidence  `json:"evidence"`
	UnknownStreak int             `json:"unknown_streak,omitempty"`
	PausedFrom    string          `json:"paused_from,omitempty"`
	Proposal      *LadderProposal `json:"proposal,omitempty"` // the open one, or the last answered
	Log           []LadderChange  `json:"log,omitempty"`
	// Seen holds the keys of recent events, so a redelivered event (a replayed
	// completion, a re-run sweep) is counted once.
	Seen      []string  `json:"seen,omitempty"`
	UpdatedAt time.Time `json:"updated_at"`
}

const ladderSeenMax = 200

// NewLadderRow starts tracking a row at the tier its config declares.
func NewLadderRow(k LadderKey, configTier string, now time.Time) LadderRow {
	return LadderRow{Key: k, Tier: configTier, ConfigTier: configTier, UpdatedAt: now}
}

// Ladder event kinds.
const (
	LadderEventShadowRun = "shadow_run" // a graded shadow comparison
	LadderEventDecided   = "decided"    // an approval card for the row was answered
	LadderEventHarm      = "harm"       // an H2/H3 attributed to the row
	LadderEventOutcome   = "outcome"    // an intent's result: outcome_unknown or settled
	LadderEventPause     = "pause"      // the quota PAUSE began
	LadderEventResume    = "resume"     // the quota PAUSE ended
)

// LadderEvent is one thing that happened to a row.
type LadderEvent struct {
	Key               string // idempotency key; "" = always counted
	Kind              string
	ShadowPass        bool
	PrimaryPass       bool
	ApprovedUnchanged bool
	Harm              string // H2 | H3
	Unknown           bool
	Who               string // what reported it (a task id, "coordinator", a person)
	// At is when the evidence happened, when the source knows. Evidence from
	// before the row's last move belongs to another tier's window and is not
	// counted.
	At time.Time
}

// Apply records one event, demotes when the policy says so, and files a
// promotion proposal when one is due. It returns the proposal it filed, or
// nil. changed is false when the event was a duplicate.
func (r *LadderRow) Apply(p *policy.Policy, ev LadderEvent, now time.Time) (filed *LadderProposal, changed bool, err error) {
	if ev.Key != "" && r.seen(ev.Key) {
		return nil, false, nil
	}
	if !ev.At.IsZero() && ev.At.Before(r.WindowStart()) {
		return nil, false, nil
	}
	if err := r.record(p, ev, now); err != nil {
		return nil, false, err
	}
	if ev.Key != "" {
		r.Seen = append(r.Seen, ev.Key)
		if len(r.Seen) > ladderSeenMax {
			r.Seen = r.Seen[len(r.Seen)-ladderSeenMax:]
		}
	}
	r.UpdatedAt = now
	filed, err = r.maybePropose(p, now)
	return filed, true, err
}

func (r *LadderRow) seen(key string) bool {
	for _, k := range r.Seen {
		if k == key {
			return true
		}
	}
	return false
}

func (r *LadderRow) record(p *policy.Policy, ev LadderEvent, now time.Time) error {
	switch ev.Kind {
	case LadderEventShadowRun:
		r.Evidence.ShadowRuns++
		if ev.ShadowPass {
			r.Evidence.ShadowPasses++
		}
		if ev.PrimaryPass {
			r.Evidence.PrimaryPasses++
		}
	case LadderEventDecided:
		r.Evidence.Decided++
		if ev.ApprovedUnchanged {
			r.Evidence.ApprovedUnchanged++
		}
	case LadderEventHarm:
		if ev.Harm != policy.HarmH2 && ev.Harm != policy.HarmH3 {
			return fmt.Errorf("ladder: harm event %q: only H2 and H3 demote", ev.Harm)
		}
		r.Evidence.HarmH2H3++
		return r.demote(p, "harm_"+strings.ToLower(ev.Harm), 0, ev.Who, now)
	case LadderEventOutcome:
		if !ev.Unknown {
			r.UnknownStreak = 0
			return nil
		}
		r.UnknownStreak++
		return r.demote(p, "outcome_unknown", r.UnknownStreak, ev.Who, now)
	case LadderEventPause:
		if r.Tier == TierOff {
			return nil
		}
		from := r.Tier
		if err := r.demote(p, "pause", 0, ev.Who, now); err != nil {
			return err
		}
		r.PausedFrom = from
	case LadderEventResume:
		if r.PausedFrom == "" {
			return nil
		}
		to := r.PausedFrom
		r.PausedFrom = ""
		r.move(to, "resume: the quota PAUSE ended", ev.Who, now)
	default:
		return fmt.Errorf("ladder: unknown event kind %q", ev.Kind)
	}
	return nil
}

// demote asks the policy where the row goes after event, and moves it there.
func (r *LadderRow) demote(p *policy.Policy, event string, streak int, who string, now time.Time) error {
	to, err := p.Demote(r.Tier, event, streak)
	if err != nil {
		return err
	}
	if to != r.Tier {
		r.move(to, "demote: "+event, who, now)
	}
	return nil
}

// move changes the tier, logs it, withdraws an open proposal and starts a
// fresh evidence window.
func (r *LadderRow) move(to, rule, who string, now time.Time) {
	r.Log = append(r.Log, LadderChange{At: now, From: r.Tier, To: to, Rule: rule, Who: who})
	if r.Proposal != nil && r.Proposal.Status == ProposalOpen {
		r.Proposal.Status, r.Proposal.Reason, r.Proposal.DecidedAt = ProposalWithdrawn, "the row moved: "+rule, &now
	}
	r.Tier = to
	r.Evidence = LadderEvidence{}
	r.UnknownStreak = 0
}

// maybePropose files a proposal when the rule says one is due and none is open.
func (r *LadderRow) maybePropose(p *policy.Policy, now time.Time) (*LadderProposal, error) {
	if r.Proposal != nil && r.Proposal.Status == ProposalOpen {
		return nil, nil
	}
	h3, err := p.H3Possible([]string{r.Key.Kind})
	if err != nil {
		return nil, err
	}
	ev := r.Evidence
	to, due, err := p.PromotionDue(policy.Evidence{
		Tier:                r.Tier,
		ShadowRuns:          ev.ShadowRuns,
		ShadowPassPerMille:  perMille(ev.ShadowPasses, ev.ShadowRuns),
		PrimaryPassPerMille: perMille(ev.PrimaryPasses, ev.ShadowRuns),
		Decided:             ev.Decided,
		ApprovedUnchanged:   ev.ApprovedUnchanged,
		HarmH2H3:            ev.HarmH2H3,
		H3Possible:          h3,
	})
	if err != nil || !due {
		return nil, err
	}
	sum := sha256.Sum256([]byte(fmt.Sprintf("%s|%s|%s|%d", r.Key.ID(), r.Tier, to, now.UnixNano())))
	r.Proposal = &LadderProposal{ID: "promo-" + hex.EncodeToString(sum[:6]), From: r.Tier, To: to, Evidence: ev, Status: ProposalOpen, FiledAt: now}
	r.Log = append(r.Log, LadderChange{At: now, From: r.Tier, To: r.Tier, Rule: "proposal " + r.Proposal.ID + " filed: " + r.Tier + " → " + to, Who: "ladder"})
	return r.Proposal, nil
}

// Decide answers the open proposal. Approval moves the row exactly as the
// policy's applyApproval says (one step up); rejection records the reason and
// spends the evidence, so the rule files again only on a fresh window.
func (r *LadderRow) Decide(p *policy.Policy, proposalID string, approved bool, who, reason string, now time.Time) error {
	pr := r.Proposal
	if pr == nil || pr.ID != proposalID {
		return fmt.Errorf("ladder: %s has no proposal %s", r.Key, proposalID)
	}
	if pr.Status != ProposalOpen {
		return fmt.Errorf("ladder: proposal %s is already %s", proposalID, pr.Status)
	}
	if who == "" {
		return fmt.Errorf("ladder: a decision needs who made it")
	}
	pr.DecidedAt, pr.DecidedBy, pr.Reason = &now, who, reason
	r.UpdatedAt = now
	if !approved {
		pr.Status = ProposalRejected
		r.Log = append(r.Log, LadderChange{At: now, From: r.Tier, To: r.Tier, Rule: "proposal " + pr.ID + " rejected: " + reason, Who: who})
		r.Evidence = LadderEvidence{}
		return nil
	}
	to, err := p.ApplyApproval(r.Tier, pr.To, true)
	if err != nil {
		return err
	}
	pr.Status = ProposalApproved
	r.Proposal = nil // move() must not withdraw the proposal being approved
	r.move(to, "promote: proposal "+pr.ID+" approved", who, now)
	r.Proposal = pr
	return nil
}

// SyncConfigTier makes a human's config edit win: when the config now
// declares a different tier from the one the ladder took over, the row
// follows the config and says so.
func (r *LadderRow) SyncConfigTier(configTier string, now time.Time) bool {
	if configTier == r.ConfigTier {
		return false
	}
	r.ConfigTier = configTier
	if r.Tier != configTier {
		r.move(configTier, "config changed to "+configTier, "config", now)
	}
	r.UpdatedAt = now
	return true
}

// WindowStart is when the row last changed tier: evidence counts from here.
func (r *LadderRow) WindowStart() time.Time {
	for i := len(r.Log) - 1; i >= 0; i-- {
		if r.Log[i].From != r.Log[i].To {
			return r.Log[i].At
		}
	}
	return time.Time{}
}
