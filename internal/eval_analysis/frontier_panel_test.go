package eval_analysis

import (
	"testing"
	"time"
)

// A flagship that ran only the frontier tasks is marked frontierOnly, is kept out of
// the picks with that reason, and is shown task by task next to fully measured models.
func TestFrontierPanelMarksFlagshipsAndKeepsThemOutOfPicks(t *testing.T) {
	now := time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)
	tiers := map[string]string{"f1": "frontier", "f2": "frontier"}
	var rs []*BenchmarkResult
	row := func(model, id, lang string, pass bool, ts time.Time, version string) {
		r := recRow(model, "standard", "", lang, version, "metered", 0, pass, 0.1, 0, ts)
		r.ID = id
		rs = append(rs, r)
	}
	// "full": 25 lower-tier AILANG runs plus both frontier tasks. "flag": frontier tasks only.
	for i := 0; i < 25; i++ {
		r := recRow("full", "standard", "", "ailang", "v1", "metered", i, i != 0, 0.01, 0, now)
		tiers[r.ID] = "core"
		rs = append(rs, r)
	}
	row("full", "f1", "ailang", true, now, "v1")
	row("full", "f2", "ailang", false, now, "v1")
	for i := 0; i < 25; i++ { // enough runs that only the frontierOnly rule can exclude it
		row("flag", "f1", "ailang", true, now, "v1")
	}
	row("flag", "f2", "ailang", true, now, "v1")
	row("flag", "f2", "python", false, now, "v1")
	row("flag", "f1", "ailang", false, now.Add(-time.Hour), "v0") // an older release: not in the panel

	panels := buildFrontierPanels(rs, tiers)
	if len(panels) != 1 || panels[0].Mode != "standard" || panels[0].Version != "v1" {
		t.Fatalf("panels = %+v, want one standard panel on v1", panels)
	}
	p := panels[0]
	if len(p.Benchmarks) != 2 {
		t.Errorf("benchmarks = %v, want the 2 frontier tasks only", p.Benchmarks)
	}
	by := map[string]FrontierModel{}
	for _, m := range p.Models {
		by[m.Model] = m
	}
	if !by["flag"].FrontierOnly || by["full"].FrontierOnly {
		t.Errorf("frontierOnly: flag=%v full=%v, want true/false", by["flag"].FrontierOnly, by["full"].FrontierOnly)
	}
	if c := by["flag"].Cells["f1"]["ailang"]; c.Runs != 25 || c.Passes != 25 {
		t.Errorf("flag f1 ailang = %+v, want 25/25 (the v0 failure is another release)", c)
	}
	if c := by["flag"].Cells["f2"]["python"]; c.Runs != 1 || c.Passes != 0 {
		t.Errorf("flag f2 python = %+v, want 0/1", c)
	}
	if l := by["full"].Lower; l.Runs != 25 || l.Passes != 24 {
		t.Errorf("full lower = %+v, want 24/25", l)
	}
	if p.Models[0].Model != "flag" {
		t.Errorf("first model = %s, want the one with most AILANG passes", p.Models[0].Model)
	}

	uc := buildRecommendations(rs, tiers).UseCases[2] // single-ailang
	if uc.ID != "single-ailang" {
		t.Fatalf("use case 2 = %s", uc.ID)
	}
	for _, c := range uc.Compared {
		if c.Model == "flag" {
			t.Error("a frontier-only flagship was compared in the picks")
		}
	}
	found := false
	for _, x := range uc.Excluded {
		if x.Model == "flag" && x.Reason == "frontier tasks only: see the frontier panel" {
			found = true
		}
	}
	if !found {
		t.Errorf("excluded = %+v, want flag with the frontier-only reason", uc.Excluded)
	}
}
