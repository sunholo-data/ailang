package policy

import (
	"testing"
	"time"
)

func TestAwaitRulesThroughTheBridge(t *testing.T) {
	p := loaded(t)
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	until, err := p.AwaitDeadline(AwaitCIGreen, now)
	if err != nil || until.Sub(now) != 2*time.Hour {
		t.Fatalf("ci_green default deadline %v (%v), want 2h", until.Sub(now), err)
	}
	if _, err := p.AwaitDeadline("deploy", now); err == nil {
		t.Fatal("an unknown wait got a deadline")
	}
	for _, c := range []struct {
		await string
		until time.Time
		want  string
	}{
		{"", time.Time{}, ""},
		{AwaitCIGreen, now.Add(2 * time.Hour), ""},
		{AwaitCIGreen, time.Time{}, "await_missing_deadline"},
		{AwaitCIGreen, now.Add(25 * time.Hour), "await_missing_deadline"},
	} {
		if got, err := p.AwaitIntake(c.await, c.until, now); err != nil || got != c.want {
			t.Errorf("intake(%q, %v) = %q (%v), want %q", c.await, c.until, got, err, c.want)
		}
	}
	settled, outcome, reason, err := p.AwaitSettle("", true)
	if err != nil || !settled || outcome != "await_deadline_exceeded" || reason != "await_deadline_exceeded" {
		t.Fatalf("past deadline: %v %q %q %v", settled, outcome, reason, err)
	}
	if q, err := p.Route(reason); err != nil || q != QueueSystem {
		t.Fatalf("%s routes to %q, want system", reason, q)
	}
	if settled, _, _, _ := p.AwaitSettle("", false); settled {
		t.Fatal("an open wait before its deadline settled")
	}
}
