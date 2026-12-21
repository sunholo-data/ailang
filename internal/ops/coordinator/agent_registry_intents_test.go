package coordinator

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"

	"github.com/sunholo-data/ailang/internal/ops/mission/policy"
)

// liveFlagsFixture is generated from ailang-multivac config/config.cloud.yaml:
// agent ids and the five autonomy flags only. Regenerate by parsing that file
// and keeping, per agent under coordinator.agents, `id` plus any of
// auto_approve_handoffs, auto_approve_handoff_to, auto_merge, auto_merge_code,
// skip_approval that are set (and the same for package_agent_template).
const liveFlagsFixture = "live_flags_20261125.yaml"

type liveFlagsFile struct {
	Source   string        `yaml:"source"`
	Agents   []AgentConfig `yaml:"agents"`
	Template *AgentConfig  `yaml:"package_agent_template"`
}

func loadLiveFlags(t *testing.T) liveFlagsFile {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", liveFlagsFixture))
	if err != nil {
		t.Fatal(err)
	}
	var f liveFlagsFile
	if err := yaml.Unmarshal(data, &f); err != nil {
		t.Fatal(err)
	}
	return f
}

// TST-CHD-05: for every live agent, rows derived from its flags give back
// exactly its flags, both when the registry derives the rows (flags-only config,
// today) and when the rows are declared as `intents:` (config after migration).
func TestIntentRowsLosslessOverLiveConfig(t *testing.T) {
	f := loadLiveFlags(t)
	if len(f.Agents) != 49 {
		t.Fatalf("fixture has %d agents, want the 49 measured in V20", len(f.Agents))
	}
	combos := map[string]int{}
	check := func(name string, a AgentConfig) {
		want := flagsOfAgent(&a)

		derived := a
		if err := ResolveIntentRows(&derived); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if got := flagsOfAgent(&derived); !got.equal(want) {
			t.Errorf("%s: flags-only resolve changed flags: got %+v want %+v", name, got, want)
		}

		declared := AgentConfig{ID: a.ID, Intents: RowsFromFlags(&a)}
		if err := ResolveIntentRows(&declared); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if got := flagsOfAgent(&declared); !got.equal(want) {
			t.Errorf("%s: declared rows derive %+v, want %+v", name, got, want)
		}
		combos[comboKey(want)]++
	}
	for _, a := range f.Agents {
		check(a.ID, a)
	}
	if f.Template != nil {
		check("package_agent_template", *f.Template)
	}
	// The measured shape: six distinct combinations (V20) over the 49 agents.
	if f.Template == nil && len(combos) != 6 {
		t.Errorf("fixture has %d flag combinations, V20 measured 6: %v", len(combos), combos)
	}
}

func comboKey(f derivedFlags) string {
	var b strings.Builder
	for _, x := range []bool{f.SkipApproval, f.AutoMerge, f.AutoMergeCode, f.AutoApproveHandoffs} {
		if x {
			b.WriteString("1")
		} else {
			b.WriteString("0")
		}
	}
	return b.String() + "|" + strings.Join(f.AutoApproveHandoffTo, ",")
}

// TST-CHD-05 (router half) for real agents: every live agent's (agent, class)
// answer equals the pre-rows golden for its flag shape.
func TestRouterOverLiveAgentsMatchesGolden(t *testing.T) {
	f := loadLiveFlags(t)
	// The router's answer depends only on the flag shape, so covering every
	// live shape in the golden covers every live agent.
	shapes := map[string]bool{}
	for _, base := range routerGoldenBases() {
		b := base
		shapes[comboKey(flagsOfAgent(&b))] = true
	}
	for _, a := range f.Agents {
		if !shapes[comboKey(flagsOfAgent(&a))] {
			t.Errorf("agent %s has a flag shape the router golden does not cover", a.ID)
		}
	}
}

func TestIntentsAndFlagsDisagreeIsALoadError(t *testing.T) {
	a := &AgentConfig{
		ID:           "both",
		Inbox:        "both",
		SkipApproval: true,
		Intents:      []IntentRow{{Kind: KindHandoff, Tier: TierAct}},
	}
	err := NewAgentRegistry().Register(a)
	if err == nil || !strings.Contains(err.Error(), `"both"`) {
		t.Fatalf("want a load error naming the agent, got %v", err)
	}
}

func TestIntentsAndFlagsThatAgreeLoad(t *testing.T) {
	a := &AgentConfig{
		ID:                  "agree",
		Inbox:               "agree",
		AutoApproveHandoffs: true,
		Intents:             []IntentRow{{Kind: KindHandoff, Tier: TierAct}},
	}
	if err := NewAgentRegistry().Register(a); err != nil {
		t.Fatal(err)
	}
}

func TestDeclaredIntentsDeriveFlags(t *testing.T) {
	a := &AgentConfig{
		ID:    "rows",
		Inbox: "rows",
		Intents: []IntentRow{
			{Kind: KindMergePR, Tier: TierAct},
			{Kind: KindHandoff, Target: "sprint-evaluator", Tier: TierAct},
			{Kind: KindHandoff, Tier: TierPropose},
		},
	}
	if err := NewAgentRegistry().Register(a); err != nil {
		t.Fatal(err)
	}
	if !a.AutoMerge || a.SkipApproval || a.AutoApproveHandoffs || len(a.AutoApproveHandoffTo) != 1 {
		t.Fatalf("derived flags wrong: %+v", flagsOfAgent(a))
	}
}

func TestUnknownTierIsALoadError(t *testing.T) {
	a := &AgentConfig{ID: "bad", Inbox: "bad", Intents: []IntentRow{{Kind: KindHandoff, Tier: "assist"}}}
	if err := NewAgentRegistry().Register(a); err == nil {
		t.Fatal("an unknown tier loaded")
	}
}

// An agent's own rows for a change-class intent replace the default table.
func TestOwnChangeClassRowsOverrideDefault(t *testing.T) {
	base := []IntentRow{
		{Kind: KindHandoff, Tier: TierAct},
		{Intent: IntentPkgBumpA, Kind: KindHandoff, Tier: TierPropose},
	}
	got := FlagsFromRows(rowsForIntent(base, IntentPkgBumpA))
	if got.SkipApproval || got.AutoMerge || got.AutoApproveHandoffs {
		t.Fatalf("own pkg.bump.A rows (handoff propose) should grant nothing: %+v", got)
	}
}

// The registry's tier and kind names are the policy module's wire names.
func TestIntentWireNamesMatchPolicy(t *testing.T) {
	p, err := policy.Load()
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	for _, tier := range []string{TierOff, TierShadow, TierPropose, TierAct} {
		d, err := p.Decide(tier, true)
		if err != nil {
			t.Fatal(err)
		}
		if d.Reason == "intent_malformed" {
			t.Errorf("tier %q is not a policy tier", tier)
		}
	}
	kinds, err := p.Kinds()
	if err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{KindApprovalCard, KindHandoff, KindMergePR} {
		found := false
		for _, pk := range kinds {
			found = found || pk == k
		}
		if !found {
			t.Errorf("kind %q is not a policy write-intent kind %v", k, kinds)
		}
	}
}
