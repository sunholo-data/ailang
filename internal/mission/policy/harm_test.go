package policy

import (
	"reflect"
	"testing"
)

func TestHarmNamesMatchTheModule(t *testing.T) {
	p := loaded(t)
	names, err := p.HarmNames()
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{HarmH0, HarmH1, HarmH2, HarmH3}; !reflect.DeepEqual(names, want) {
		t.Fatalf("module harm names %v, Go constants %v", names, want)
	}
	if got, err := p.ClassifyHarm(HarmFacts{Success: true}); err != nil || got != HarmNone {
		t.Fatalf("a clean success classifies as %q (%v), want the HarmNone constant %q", got, err, HarmNone)
	}
}

// TST-CHD-07: rows fixtured per harm class get their class through the bridge,
// and an intent that can produce H3 is never proposed past propose however
// good its evidence.
func TestHarmClassPerFixtureAndH3BlocksPromotion(t *testing.T) {
	p := loaded(t)
	for _, c := range []struct {
		name  string
		facts HarmFacts
		want  string
	}{
		{"clean success", HarmFacts{Success: true}, HarmNone},
		{"failed, retried", HarmFacts{}, HarmH0},
		{"billed to the wrong project", HarmFacts{Success: true, OffLane: true}, HarmH1},
		{"failed and over cap", HarmFacts{OffLane: true}, HarmH1},
		{"merge reverted", HarmFacts{Success: true, SharedState: true}, HarmH2},
		{"wrong public comment", HarmFacts{Success: true, OffLane: true, SharedState: true, ExternalWrong: true}, HarmH3},
	} {
		got, err := p.ClassifyHarm(c.facts)
		if err != nil || got != c.want {
			t.Errorf("%s: got %q (%v), want %q", c.name, got, err, c.want)
		}
	}

	for _, c := range []struct {
		kinds []string
		h3    bool
	}{
		{[]string{"open_pr", "merge_pr"}, false},
		{[]string{"open_pr", "post_comment"}, true},
		{[]string{"send_message"}, true},
	} {
		h3, err := p.H3Possible(c.kinds)
		if err != nil || h3 != c.h3 {
			t.Fatalf("H3Possible(%v) = %v (%v), want %v", c.kinds, h3, err, c.h3)
		}
		// Evidence well past the propose -> act threshold.
		to, due, err := p.PromotionDue(Evidence{Tier: "propose", Decided: 50, ApprovedUnchanged: 50, H3Possible: h3})
		if err != nil {
			t.Fatal(err)
		}
		if h3 && due {
			t.Errorf("%v can produce H3 but was proposed to %q", c.kinds, to)
		}
		if !h3 && (!due || to != "act") {
			t.Errorf("%v cannot produce H3 and has the evidence, want a proposal to act, got due=%v to=%q", c.kinds, due, to)
		}
	}
}

func TestWorseHarmKeepsTheWorst(t *testing.T) {
	p := loaded(t)
	for _, c := range [][3]string{
		{"", HarmH0, HarmH0},
		{HarmH2, HarmH1, HarmH2},
		{HarmNone, HarmH3, HarmH3},
		{HarmH1, "bogus", HarmH1},
	} {
		if got, err := p.WorseHarm(c[0], c[1]); err != nil || got != c[2] {
			t.Errorf("WorseHarm(%q, %q) = %q (%v), want %q", c[0], c[1], got, err, c[2])
		}
	}
	if h, err := p.H2AttendedHours(); err != nil || h != 4 {
		t.Fatalf("H2AttendedHours = %d (%v), want D4's 4", h, err)
	}
}

func TestSharedLoadsOnce(t *testing.T) {
	a, err := Shared()
	if err != nil {
		t.Fatal(err)
	}
	b, _ := Shared()
	if a != b {
		t.Fatal("Shared compiled the module twice")
	}
}
