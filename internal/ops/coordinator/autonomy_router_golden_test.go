package coordinator

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/sunholo-data/ailang/internal/ops/messaging"
)

// autonomyFlags is the five autonomy flags an intent row set replaces
// (M-COUNTING-HOUSE-DISCIPLINE W2). work_tier is a different axis and stays.
type autonomyFlags struct {
	AutoApproveHandoffs  bool     `json:"auto_approve_handoffs"`
	AutoApproveHandoffTo []string `json:"auto_approve_handoff_to"`
	AutoMerge            bool     `json:"auto_merge"`
	AutoMergeCode        bool     `json:"auto_merge_code"`
	SkipApproval         bool     `json:"skip_approval"`
}

func flagsOf(a *AgentConfig) autonomyFlags {
	to := append([]string{}, a.AutoApproveHandoffTo...)
	return autonomyFlags{a.AutoApproveHandoffs, to, a.AutoMerge, a.AutoMergeCode, a.SkipApproval}
}

// routerGoldenBases is every live flag combination (V20) plus the shapes no
// live agent uses today but the fields allow.
func routerGoldenBases() map[string]AgentConfig {
	return map[string]AgentConfig{
		"none":                    {ID: "a"},
		"auto_approve_handoffs":   {ID: "a", AutoApproveHandoffs: true},
		"auto_merge":              {ID: "a", AutoMerge: true},
		"skip_approval":           {ID: "a", SkipApproval: true},
		"handoff_to_evaluator":    {ID: "a", AutoApproveHandoffTo: []string{"sprint-evaluator"}},
		"handoff_to_pkg_consumer": {ID: "a", AutoApproveHandoffTo: []string{"pkg-sunholo-test-pkg-consumer"}},
		"auto_merge_code":         {ID: "a", AutoMergeCode: true},
		"all":                     {ID: "a", AutoApproveHandoffs: true, AutoApproveHandoffTo: []string{"x"}, AutoMerge: true, AutoMergeCode: true, SkipApproval: true},
	}
}

// One package message per change class, plus a non-package message.
func routerGoldenMessages() map[string]string {
	return map[string]string{
		"A":    `{"schema":"ailang.package-message/v1","kind":"upgrade-available","from":"registry","to":["pkg:sunholo/auth"],"timestamp":"2026-01-01T00:00:00Z","package":{"name":"sunholo/auth","to_version":"0.2.0","change_class":"patch"}}`,
		"B":    `{"schema":"ailang.package-message/v1","kind":"interface-change-notice","from":"registry","to":["pkg:sunholo/auth"],"timestamp":"2026-01-01T00:00:00Z","package":{"name":"sunholo/auth","to_version":"0.2.0","change_class":"minor","from_interface_hash":"abc","to_interface_hash":"def"}}`,
		"C":    `{"schema":"ailang.package-message/v1","kind":"effect-widening-warning","from":"registry","to":["pkg:sunholo/auth"],"timestamp":"2026-01-01T00:00:00Z","package":{"name":"sunholo/auth","to_version":"0.2.0","prev_effect_ceiling":["Net"],"new_effect_ceiling":["Net","FS"]}}`,
		"none": "a plain text message, not a package envelope",
	}
}

// TST-CHD-05 (router half): the change-class router's output for every flag
// combination and class equals what it returned BEFORE intent rows existed.
// The golden was generated from the pre-rows router (git history:
// testdata/autonomy_router_golden.json, M-COUNTING-HOUSE-DISCIPLINE M2).
func TestAutonomyRouterMatchesPreRowsGolden(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("testdata", "autonomy_router_golden.json"))
	if err != nil {
		t.Fatal(err)
	}
	var want map[string]map[string]autonomyFlags
	if err := json.Unmarshal(data, &want); err != nil {
		t.Fatal(err)
	}
	bases := routerGoldenBases()
	if len(want) != len(bases) {
		t.Fatalf("golden has %d bases, test has %d", len(want), len(bases))
	}
	for name, base := range bases {
		for class, payload := range routerGoldenMessages() {
			b := base
			got := flagsOf(AdjustAutonomyForChangeClass(&b, &messaging.InboxMessage{Payload: payload}))
			if !reflect.DeepEqual(got, want[name][class]) {
				t.Errorf("%s / class %s: got %+v, want %+v", name, class, got, want[name][class])
			}
		}
	}
}
