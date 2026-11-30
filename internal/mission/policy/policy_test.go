package policy

import (
	"os"
	"strings"
	"sync"
	"testing"
)

var (
	sharedOnce sync.Once
	shared     *Policy
	sharedErr  error
)

// loaded compiles the policy once for the package's tests, from outside the
// repo: the test changes into a temp dir first, so a pass proves the embedded
// copy is what loads, not the source tree.
func loaded(t *testing.T) *Policy {
	t.Helper()
	sharedOnce.Do(func() {
		wd, err := os.Getwd()
		if err != nil {
			sharedErr = err
			return
		}
		elsewhere, err := os.MkdirTemp("", "policy-cwd-")
		if err != nil {
			sharedErr = err
			return
		}
		if err := os.Chdir(elsewhere); err != nil {
			sharedErr = err
			return
		}
		shared, sharedErr = Load()
		if err := os.Chdir(wd); err != nil && sharedErr == nil {
			sharedErr = err
		}
	})
	if sharedErr != nil {
		t.Fatalf("Load: %v", sharedErr)
	}
	return shared
}

func TestLoadWorksOutsideRepo(t *testing.T) {
	p := loaded(t)
	kinds, err := p.Kinds()
	if err != nil {
		t.Fatal(err)
	}
	if len(kinds) != 8 {
		t.Fatalf("want 8 write-intent kinds, got %d: %v", len(kinds), kinds)
	}
}

// TST-CHD-04
func TestUnroutedReasonCodeFailsToLoad(t *testing.T) {
	src := string(intentsSource)
	marker := "  | Declined(string)"
	if !strings.Contains(src, marker) {
		t.Fatalf("ReasonCode marker %q not found; update the test with the ADT", marker)
	}
	broken := strings.Replace(src, marker, "  | Unrouted\n"+marker, 1)
	p, err := loadSource(t.TempDir(), []byte(broken))
	if err == nil {
		_ = p.Close()
		t.Fatal("a ReasonCode with no route arm loaded; the exhaustiveness check did not fire")
	}
	if !strings.Contains(err.Error(), "Unrouted") {
		t.Fatalf("load failed, but not on the unrouted constructor: %v", err)
	}
}

func TestBrokenModuleFailsLoudly(t *testing.T) {
	p, err := loadSource(t.TempDir(), []byte("module internal/mission/policy/intents\nthis is not ailang\n"))
	if err == nil {
		_ = p.Close()
		t.Fatal("a corrupt policy module loaded")
	}
}

func TestEveryReasonCodeRoutes(t *testing.T) {
	p := loaded(t)
	codes, err := p.ReasonCodes()
	if err != nil {
		t.Fatal(err)
	}
	if len(codes) < 15 {
		t.Fatalf("closed set shrank to %d codes: %v", len(codes), codes)
	}
	for _, c := range codes {
		q, err := p.Route(c)
		if err != nil {
			t.Errorf("%s: %v", c, err)
			continue
		}
		if q != QueueHardNo && q != QueueMaybe && q != QueueSystem {
			t.Errorf("%s routed to unknown queue %q", c, q)
		}
	}
	if _, err := p.Route("not_a_code"); err == nil {
		t.Error("an unknown code routed instead of erroring")
	}
}

func TestDecide(t *testing.T) {
	p := loaded(t)
	cases := []struct {
		tier    string
		caps    bool
		verdict string
		reason  string
	}{
		{"act", true, VerdictApprove, ""},
		{"act", false, VerdictRefuse, "cap_exceeded"},
		{"propose", true, VerdictHold, ""},
		{"shadow", true, VerdictRecordOnly, ""},
		{"off", true, VerdictRefuse, "tier_off"},
		{"assist", true, VerdictRefuse, "intent_malformed"},
	}
	for _, c := range cases {
		d, err := p.Decide(c.tier, c.caps)
		if err != nil {
			t.Fatal(err)
		}
		if d.Verdict != c.verdict || d.Reason != c.reason {
			t.Errorf("Decide(%s, %v) = %+v, want %s/%q", c.tier, c.caps, d, c.verdict, c.reason)
		}
	}
}

// TST-CHD-06
func TestLadderThroughBridge(t *testing.T) {
	p := loaded(t)
	under := Evidence{Tier: "shadow", ShadowRuns: 9, ShadowPassPerMille: 900, PrimaryPassPerMille: 800}
	if _, due, err := p.PromotionDue(under); err != nil || due {
		t.Fatalf("N-1 shadow runs: due=%v err=%v, want no proposal", due, err)
	}
	over := under
	over.ShadowRuns = 10
	to, due, err := p.PromotionDue(over)
	if err != nil || !due || to != "propose" {
		t.Fatalf("N shadow runs: to=%q due=%v err=%v, want one proposal for propose", to, due, err)
	}
	harmed := over
	harmed.HarmH2H3 = 1
	if _, due, _ := p.PromotionDue(harmed); due {
		t.Fatal("an H2/H3 in the window still filed a proposal")
	}
	h3 := Evidence{Tier: "propose", Decided: 20, ApprovedUnchanged: 20, H3Possible: true}
	if _, due, _ := p.PromotionDue(h3); due {
		t.Fatal("an H3-capable intent was proposed past propose (D4)")
	}

	// Never up without an approval; never a skip.
	for _, c := range []struct {
		cur, prop string
		ok        bool
		want      string
	}{
		{"shadow", "propose", false, "shadow"},
		{"shadow", "propose", true, "propose"},
		{"shadow", "act", true, "shadow"},
		{"off", "act", true, "off"},
	} {
		got, err := p.ApplyApproval(c.cur, c.prop, c.ok)
		if err != nil || got != c.want {
			t.Errorf("ApplyApproval(%s, %s, %v) = %q, %v; want %q", c.cur, c.prop, c.ok, got, err, c.want)
		}
	}

	// Automatic demotion: one tier on harm or a k-streak, off on pause.
	for _, c := range []struct {
		tier, event string
		streak      int
		want        string
	}{
		{"act", "harm_h2", 0, "propose"},
		{"propose", "harm_h3", 0, "shadow"},
		{"act", "outcome_unknown", 2, "act"},
		{"act", "outcome_unknown", 3, "propose"},
		{"act", "pause", 0, "off"},
		{"off", "harm_h2", 0, "off"},
	} {
		got, err := p.Demote(c.tier, c.event, c.streak)
		if err != nil || got != c.want {
			t.Errorf("Demote(%s, %s, %d) = %q, %v; want %q", c.tier, c.event, c.streak, got, err, c.want)
		}
	}
}
