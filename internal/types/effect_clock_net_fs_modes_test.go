package types

import (
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/ast"
)

// M-EFFECT-CLOCK-NET-FS-MODES (Phase 5): regression tests for Clock, FS, and
// Net mode schemas, default-mode desugaring, unification invariance, validation
// subsumption, and Net[scope=public] coexistence with Net[mode=...].

func TestClockNetFSModes_SchemaAndDefaults(t *testing.T) {
	t.Run("legal schema matrix", func(t *testing.T) {
		legal := []struct {
			name string
			anns []ast.EffectAnnotation
		}{
			{"Clock[mode=wall]", ann("Clock", "mode", "wall")},
			{"Clock[mode=pinned]", ann("Clock", "mode", "pinned")},
			{"bare Clock", []ast.EffectAnnotation{{Name: "Clock"}}},
			{"FS[mode=real]", ann("FS", "mode", "real")},
			{"FS[mode=fixture]", ann("FS", "mode", "fixture")},
			{"bare FS", []ast.EffectAnnotation{{Name: "FS"}}},
			{"Net[mode=live]", ann("Net", "mode", "live")},
			{"Net[mode=recorded]", ann("Net", "mode", "recorded")},
			{"Net[scope=public]", ann("Net", "scope", "public")},
			{"Net[mode=live, scope=public]", []ast.EffectAnnotation{
				{Name: "Net", Params: []ast.EffectParam{
					{Key: "mode", Value: "live"},
					{Key: "scope", Value: "public"},
				}},
			}},
			{"Net[mode=recorded, scope=public]", []ast.EffectAnnotation{
				{Name: "Net", Params: []ast.EffectParam{
					{Key: "mode", Value: "recorded"},
					{Key: "scope", Value: "public"},
				}},
			}},
			{"bare Net", []ast.EffectAnnotation{{Name: "Net"}}},
		}
		for _, tc := range legal {
			t.Run(tc.name, func(t *testing.T) {
				if _, err := ElaborateEffectRowWithBudgets(tc.anns); err != nil {
					t.Fatalf("%s should elaborate clean, got: %v", tc.name, err)
				}
			})
		}
	})

	t.Run("default modes registered", func(t *testing.T) {
		want := map[string]string{
			"Clock": "wall",
			"FS":    "real",
			"Net":   "live",
		}
		for eff, mode := range want {
			k, v, ok := DefaultModeFor(eff)
			if !ok || k != "mode" || v != mode {
				t.Errorf("DefaultModeFor(%q) = (%q, %q, %v), want (\"mode\", %q, true)", eff, k, v, ok, mode)
			}
			if !IsLegalEffectMode(eff, mode) {
				t.Errorf("IsLegalEffectMode(%q, %q) = false, want true", eff, mode)
			}
		}
		for _, pair := range [][2]string{{"Clock", "pinned"}, {"FS", "fixture"}, {"Net", "recorded"}} {
			if !IsLegalEffectMode(pair[0], pair[1]) {
				t.Errorf("IsLegalEffectMode(%q, %q) = false, want true", pair[0], pair[1])
			}
		}
	})

	t.Run("unknown mode values rejected", func(t *testing.T) {
		cases := []struct {
			eff      string
			val      string
			wantSubs []string
		}{
			{"Clock", "sim", []string{"EFF_UNKNOWN_MODE", "pinned", "wall"}},
			{"FS", "virtual", []string{"EFF_UNKNOWN_MODE", "fixture", "real"}},
			{"Net", "offline", []string{"EFF_UNKNOWN_MODE", "live", "recorded"}},
		}
		for _, tc := range cases {
			_, err := ElaborateEffectRowWithBudgets(ann(tc.eff, "mode", tc.val))
			if err == nil {
				t.Fatalf("%s[mode=%s]: expected error, got nil", tc.eff, tc.val)
			}
			for _, sub := range tc.wantSubs {
				if !strings.Contains(err.Error(), sub) {
					t.Errorf("%s[mode=%s]: error %q missing %q", tc.eff, tc.val, err.Error(), sub)
				}
			}
		}
	})
}

func TestClockNetFSModes_UnificationAndSubsumption(t *testing.T) {
	mkRow := func(t *testing.T, anns []ast.EffectAnnotation) *Row {
		t.Helper()
		r, err := ElaborateEffectRowWithBudgets(anns)
		if err != nil {
			t.Fatalf("ElaborateEffectRowWithBudgets: %v", err)
		}
		return r
	}

	pairs := []struct {
		effect  string
		defMode string
		altMode string
	}{
		{"Clock", "wall", "pinned"},
		{"FS", "real", "fixture"},
		{"Net", "live", "recorded"},
	}

	for _, p := range pairs {
		t.Run(p.effect, func(t *testing.T) {
			bare := mkRow(t, []ast.EffectAnnotation{{Name: p.effect}})
			explicitDef := mkRow(t, ann(p.effect, "mode", p.defMode))
			explicitAlt := mkRow(t, ann(p.effect, "mode", p.altMode))
			nilParams := &Row{Kind: EffectRow, Labels: map[string]Type{p.effect: Unit()}}

			// Default-mode unification: bare == explicit default == nil-params row.
			if !effectParamsCompatible(bare, explicitDef, p.effect) {
				t.Errorf("bare %s must match explicit %s[mode=%s]", p.effect, p.effect, p.defMode)
			}
			if !effectParamsCompatible(nilParams, explicitDef, p.effect) {
				t.Errorf("nil-params %s must match explicit %s[mode=%s]", p.effect, p.effect, p.defMode)
			}
			// Function-value unification stays invariant between default and alt mode.
			if effectParamsCompatible(bare, explicitAlt, p.effect) {
				t.Errorf("bare %s must NOT unify with %s[mode=%s]", p.effect, p.effect, p.altMode)
			}

			// Validation subsumption: alt covers default (so moded funcs can call stdlib),
			// default never covers alt.
			if !SubsumeEffectRows(bare, explicitAlt) {
				t.Errorf("%s[mode=%s] must cover bare %s: %#v", p.effect, p.altMode, p.effect, DiffEffectRows(bare, explicitAlt))
			}
			if !SubsumeEffectRows(nilParams, explicitAlt) {
				t.Errorf("%s[mode=%s] must cover nil-params %s", p.effect, p.altMode, p.effect)
			}
			if SubsumeEffectRows(explicitAlt, bare) {
				t.Errorf("bare %s must NOT cover %s[mode=%s]", p.effect, p.effect, p.altMode)
			}
			if SubsumeEffectRows(explicitAlt, explicitDef) {
				t.Errorf("%s[mode=%s] must NOT cover %s[mode=%s]", p.effect, p.defMode, p.effect, p.altMode)
			}
		})
	}
}

func TestNetModeCoexistsWithNetScopePublic(t *testing.T) {
	bare := effectTestRow("Net", nil)
	live := effectTestRow("Net", map[string]string{"mode": "live"})
	recorded := effectTestRow("Net", map[string]string{"mode": "recorded"})
	public := effectTestRow("Net", map[string]string{"scope": "public"})
	recordedPublic := effectTestRow("Net", map[string]string{"mode": "recorded", "scope": "public"})

	// Net[scope=public] has effective mode=live, so it remains compatible in both
	// directions with bare Net and Net[mode=live].
	if mode, ok := EffectModeFor(public, "Net"); !ok || mode != "live" {
		t.Fatalf("EffectModeFor(Net[scope=public], Net) = (%q, %v), want (\"live\", true)", mode, ok)
	}
	if !SubsumeEffectRows(bare, public) {
		t.Errorf("Net[scope=public] must cover bare Net: %#v", DiffEffectRows(bare, public))
	}
	if !SubsumeEffectRows(public, bare) {
		t.Errorf("bare Net must cover Net[scope=public]: %#v", DiffEffectRows(public, bare))
	}
	if !SubsumeEffectRows(live, public) || !SubsumeEffectRows(public, live) {
		t.Errorf("Net[scope=public] and Net[mode=live] must mutually cover each other")
	}
	// Net[mode=recorded, scope=public] covers bare Net and Net[scope=public],
	// while bare Net / Net[scope=public] do NOT cover recorded.
	if !SubsumeEffectRows(bare, recordedPublic) {
		t.Errorf("Net[mode=recorded, scope=public] must cover bare Net: %#v", DiffEffectRows(bare, recordedPublic))
	}
	if !SubsumeEffectRows(public, recordedPublic) {
		t.Errorf("Net[mode=recorded, scope=public] must cover Net[scope=public]: %#v", DiffEffectRows(public, recordedPublic))
	}
	if SubsumeEffectRows(recorded, public) {
		t.Errorf("Net[scope=public] (mode=live) must NOT cover Net[mode=recorded]")
	}
	if SubsumeEffectRows(recordedPublic, bare) {
		t.Errorf("bare Net must NOT cover Net[mode=recorded, scope=public]")
	}
}
