package coordinator

import (
	"crypto/sha256"
	"encoding/hex"
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

var updateShiftGolden = flag.Bool("update-shift-golden", false, "rewrite testdata/shift_facts_*.golden.txt")

func shiftFixtureAgent() *AgentConfig {
	return &AgentConfig{ID: "pkg-sunholo-ailang-parse", Inbox: "pkg:sunholo/ailang-parse",
		TriggerOnComplete: []string{"sprint-evaluator"}, Shadow: &ShadowConfig{Enabled: true}}
}

func checkShiftGolden(t *testing.T, name, got string) {
	t.Helper()
	path := filepath.Join("testdata", "shift_facts_"+name+".golden.txt")
	if *updateShiftGolden {
		if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("%v (run with -update-shift-golden)", err)
	}
	if got != string(want) {
		t.Fatalf("%s header differs from %s:\n%s", name, path, got)
	}
}

// D5: the primary and the shadow get the same header except for one line,
// the shadow's "will not land".
func TestShiftFactsGoldenPrimaryAndShadowDifferOnlyInWillNotLand(t *testing.T) {
	caps := ShiftCaps{Timeout: "1h", MaxCostUSD: 3}
	primary, v1 := HeaderFor(shiftFixtureAgent(), false, caps)
	shadow, v2 := HeaderFor(shiftFixtureAgent(), true, caps)
	if v1 != ShiftFactsVersion || v2 != ShiftFactsVersion {
		t.Fatalf("versions %q %q", v1, v2)
	}
	checkShiftGolden(t, "primary", primary)
	checkShiftGolden(t, "shadow", shadow)

	p, s := strings.Split(primary, "\n"), strings.Split(shadow, "\n")
	var extra []string
	i := 0
	for _, line := range s {
		if i < len(p) && line == p[i] {
			i++
			continue
		}
		extra = append(extra, line)
	}
	if i != len(p) || len(extra) != 1 || extra[0] != shiftFactsWillNotLand {
		t.Fatalf("the shadow header differs by %q (matched %d/%d primary lines), want only the will-not-land line", extra, i, len(p))
	}
	if strings.Contains(primary, "will not land") {
		t.Fatal("the primary was told its output will not land")
	}
}

// An agent nobody shadows is not told about comparison at all.
func TestShiftFactsUnshadowedAgentHasNoComparisonLine(t *testing.T) {
	a := shiftFixtureAgent()
	a.Shadow = nil
	text, _ := HeaderFor(a, false, ShiftCaps{})
	if strings.Contains(text, "compared") {
		t.Fatalf("unshadowed agent told about comparison:\n%s", text)
	}
	if !strings.Contains(text, "you are a proposer") {
		t.Fatalf("a propose-tier agent is not told it proposes:\n%s", text)
	}
	a.SkipApproval, a.AutoMerge, a.Intents = true, true, nil
	if text, _ := HeaderFor(a, false, ShiftCaps{}); !strings.Contains(text, "may merge automatically") {
		t.Fatalf("an act-tier merge agent is not told so:\n%s", text)
	}
}

// The version pins the wording: change the text and this fails until
// ShiftFactsVersion is bumped and its hash recorded here.
func TestShiftFactsVersionPinsTheText(t *testing.T) {
	known := map[string]string{
		"sf-1": "f1c72cffe374eac8",
	}
	text, v := HeaderFor(shiftFixtureAgent(), true, ShiftCaps{Timeout: "1h", MaxCostUSD: 3})
	sum := sha256.Sum256([]byte(text))
	got := hex.EncodeToString(sum[:8])
	want, ok := known[v]
	if !ok || want != got {
		t.Fatalf("header %s renders hash %s; known %q. If you changed the wording, bump ShiftFactsVersion and record its hash", v, got, want)
	}
}
