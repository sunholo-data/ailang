package coordinator

import (
	"fmt"
	"testing"
	"time"

	"github.com/sunholo-data/ailang/internal/ops/mission/policy"
)

func ladderPolicy(t *testing.T) *policy.Policy {
	t.Helper()
	p, err := intentPolicy()
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func decided(t *testing.T, p *policy.Policy, r *LadderRow, n int, unchanged bool, now time.Time) []*LadderProposal {
	t.Helper()
	var filed []*LadderProposal
	for i := 0; i < n; i++ {
		f, _, err := r.Apply(p, LadderEvent{Key: fmt.Sprintf("card-%d-%d", len(r.Seen), i), Kind: LadderEventDecided, ApprovedUnchanged: unchanged, Who: "task"}, now)
		if err != nil {
			t.Fatal(err)
		}
		if f != nil {
			filed = append(filed, f)
		}
	}
	return filed
}

// TST-CHD-06 (Go/coordinator half): evidence at N files exactly one proposal
// for exactly one tier up, and the row does not move until it is approved; an
// H2 demotes one tier with no human; a rejected proposal is not re-filed on
// the same evidence.
func TestLadderProposesOnceMovesOnlyOnApprovalAndDemotesOnH2(t *testing.T) {
	p := ladderPolicy(t)
	now := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	r := NewLadderRow(LadderKey{AgentID: "sprint-evaluator", Kind: KindApprovalCard}, TierPropose, now)

	if filed := decided(t, p, &r, 9, true, now); len(filed) != 0 {
		t.Fatalf("filed at 9 decided: %+v", filed)
	}
	filed := decided(t, p, &r, 5, true, now) // the 10th, and four more while open
	if len(filed) != 1 || filed[0].From != TierPropose || filed[0].To != TierAct {
		t.Fatalf("want exactly one proposal propose → act, got %+v", filed)
	}
	if r.Tier != TierPropose {
		t.Fatalf("the row moved to %s before any approval", r.Tier)
	}

	// Rejected: recorded with its reason, and the same evidence files nothing.
	if err := r.Decide(p, filed[0].ID, false, "mark", "not yet: two of these were trivial", now); err != nil {
		t.Fatal(err)
	}
	if r.Proposal.Status != ProposalRejected || r.Proposal.Reason == "" || r.Tier != TierPropose {
		t.Fatalf("rejection not recorded: %+v tier %s", r.Proposal, r.Tier)
	}
	if again, err := r.maybePropose(p, now); err != nil || again != nil {
		t.Fatalf("re-filed on the same evidence: %+v %v", again, err)
	}
	// A fresh window reaching N files again; approval moves exactly one tier.
	filed = decided(t, p, &r, 10, true, now)
	if len(filed) != 1 {
		t.Fatalf("a fresh window filed %d proposals, want 1", len(filed))
	}
	if err := r.Decide(p, filed[0].ID, true, "mark", "", now); err != nil {
		t.Fatal(err)
	}
	if r.Tier != TierAct || r.Proposal.Status != ProposalApproved {
		t.Fatalf("approval: tier %s proposal %+v", r.Tier, r.Proposal)
	}
	if err := r.Decide(p, filed[0].ID, true, "mark", "", now); err == nil {
		t.Fatal("answered the same proposal twice")
	}

	// H2: one tier down, no human, logged with the rule.
	if _, _, err := r.Apply(p, LadderEvent{Key: "harm-1", Kind: LadderEventHarm, Harm: policy.HarmH2, Who: "task-9"}, now); err != nil {
		t.Fatal(err)
	}
	last := r.Log[len(r.Log)-1]
	if r.Tier != TierPropose || last.Rule != "demote: harm_h2" || last.Who != "task-9" {
		t.Fatalf("after H2: tier %s, last log %+v", r.Tier, last)
	}
}

func TestLadderEventsAreCountedOnce(t *testing.T) {
	p := ladderPolicy(t)
	now := time.Now()
	r := NewLadderRow(LadderKey{AgentID: "a", Kind: KindMergePR}, TierAct, now)
	for i := 0; i < 2; i++ {
		if _, _, err := r.Apply(p, LadderEvent{Key: "harm-x", Kind: LadderEventHarm, Harm: policy.HarmH3, Who: "t"}, now); err != nil {
			t.Fatal(err)
		}
	}
	if r.Tier != TierPropose {
		t.Fatalf("a redelivered H3 demoted twice: tier %s", r.Tier)
	}
}

func TestLadderUnknownStreakAndPause(t *testing.T) {
	p := ladderPolicy(t)
	now := time.Now()
	r := NewLadderRow(LadderKey{AgentID: "a", Kind: KindHandoff}, TierAct, now)
	ev := func(key string, unknown bool) {
		if _, _, err := r.Apply(p, LadderEvent{Key: key, Kind: LadderEventOutcome, Unknown: unknown, Who: "t"}, now); err != nil {
			t.Fatal(err)
		}
	}
	ev("u1", true)
	ev("u2", true)
	ev("ok", false) // a settled result breaks the streak
	ev("u3", true)
	ev("u4", true)
	if r.Tier != TierAct {
		t.Fatalf("demoted on a broken streak: %s", r.Tier)
	}
	ev("u5", true)
	if r.Tier != TierPropose {
		t.Fatalf("three consecutive outcome_unknown left the row at %s", r.Tier)
	}

	if _, _, err := r.Apply(p, LadderEvent{Kind: LadderEventPause, Who: "quota"}, now); err != nil {
		t.Fatal(err)
	}
	if r.Tier != TierOff || r.PausedFrom != TierPropose {
		t.Fatalf("pause: tier %s from %s", r.Tier, r.PausedFrom)
	}
	if _, _, err := r.Apply(p, LadderEvent{Kind: LadderEventResume, Who: "quota"}, now); err != nil {
		t.Fatal(err)
	}
	if r.Tier != TierPropose {
		t.Fatalf("resume restored %s, want propose", r.Tier)
	}
}

// An H3-capable kind is never proposed past propose, whatever the evidence.
func TestLadderNeverProposesActForAnExternalKind(t *testing.T) {
	p := ladderPolicy(t)
	now := time.Now()
	r := NewLadderRow(LadderKey{AgentID: "a", Kind: "post_comment"}, TierPropose, now)
	if filed := decided(t, p, &r, 30, true, now); len(filed) != 0 {
		t.Fatalf("post_comment proposed to act: %+v", filed)
	}
}

// A human's config edit wins over the ladder's record.
func TestLadderConfigEditWins(t *testing.T) {
	now := time.Now()
	r := NewLadderRow(LadderKey{AgentID: "a", Kind: KindMergePR}, TierAct, now)
	r.Tier = TierPropose // demoted by the ladder
	if r.SyncConfigTier(TierAct, now) {
		t.Fatal("an unchanged config overrode the ladder")
	}
	if !r.SyncConfigTier(TierShadow, now) || r.Tier != TierShadow {
		t.Fatalf("a config edit did not win: %s", r.Tier)
	}
}
