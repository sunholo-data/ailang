package eval_analysis

import "sort"

// Frontier panel: every model measured on the current release, task by task, on
// the hardest tiers. Flagships run only these tasks (curation doc D3, ruled
// 2026-12-03: "flagships in a separate frontier panel, never merged into
// per-model aggregates"), so they are reported here and marked frontierOnly; the
// page keeps them out of its ranked tables and picks. Computed each publish from
// the same rows as the recommendations block.

// frontierPanelTiers are the tiers a panel covers, per mode. Agent mode adds the
// long-frontier tier, whose tasks only run with an agent.
var frontierPanelTiers = map[string][]string{
	"standard": {"frontier"},
	"agent":    {"frontier", "long-frontier"},
}

// FrontierPanel is one mode's panel.
type FrontierPanel struct {
	Mode       string          `json:"mode"`
	Version    string          `json:"version"`
	Tiers      []string        `json:"tiers"`
	Benchmarks []string        `json:"benchmarks"`
	Models     []FrontierModel `json:"models"`
}

// FrontierModel is one model (and harness) in a panel.
type FrontierModel struct {
	Model   string `json:"model"`
	Harness string `json:"harness"`
	// FrontierOnly: every run this model has on the current release in this mode
	// is on the panel's tiers. Its pass rate elsewhere is not measured.
	FrontierOnly bool `json:"frontierOnly"`
	// Cells: benchmark -> language -> runs and passes.
	Cells map[string]map[string]FrontierCell `json:"cells"`
	// Lower: AILANG runs and passes on the current release on every other tier.
	Lower FrontierCell `json:"lower"`
}

// FrontierCell counts runs and passes.
type FrontierCell struct {
	Runs   int `json:"runs"`
	Passes int `json:"passes"`
}

func modeHarness(r *BenchmarkResult) (string, string) {
	if r.EvalMode == "agent" {
		return "agent", r.Executor
	}
	return "standard", "direct_api"
}

// buildFrontierPanels computes one panel per mode that has panel-tier runs on its
// current release. tiers maps a benchmark id to its tier.
func buildFrontierPanels(results []*BenchmarkResult, tiers map[string]string) []FrontierPanel {
	current := currentVersionByMode(results)
	var out []FrontierPanel
	for _, mode := range []string{"standard", "agent"} {
		p := FrontierPanel{Mode: mode, Version: current[mode], Tiers: frontierPanelTiers[mode], Benchmarks: []string{}, Models: []FrontierModel{}}
		if p.Version == "" {
			continue
		}
		models := map[string]*FrontierModel{}
		other := map[string]bool{} // has a current-release run outside the panel tiers
		local := map[string]bool{}
		benches := map[string]bool{}
		for _, r := range results {
			m, harness := modeHarness(r)
			if m != mode || r.AilangVersion != p.Version {
				continue
			}
			key := r.Model + "\x00" + harness
			fm := models[key]
			if fm == nil {
				fm = &FrontierModel{Model: r.Model, Harness: harness, Cells: map[string]map[string]FrontierCell{}}
				models[key] = fm
			}
			if r.CostProvenance == "free-local" {
				local[key] = true
			}
			if !containsString(p.Tiers, tiers[r.ID]) {
				other[key] = true
				if r.Lang == "ailang" {
					fm.Lower.Runs++
					if r.Passed() {
						fm.Lower.Passes++
					}
				}
				continue
			}
			benches[r.ID] = true
			if fm.Cells[r.ID] == nil {
				fm.Cells[r.ID] = map[string]FrontierCell{}
			}
			c := fm.Cells[r.ID][r.Lang]
			c.Runs++
			if r.Passed() {
				c.Passes++
			}
			fm.Cells[r.ID][r.Lang] = c
		}
		for b := range benches {
			p.Benchmarks = append(p.Benchmarks, b)
		}
		sort.Strings(p.Benchmarks)
		for key, fm := range models {
			// Local models have their own leaderboard; a model with no panel runs is not in the panel.
			if local[key] || len(fm.Cells) == 0 {
				continue
			}
			fm.FrontierOnly = !other[key]
			p.Models = append(p.Models, *fm)
		}
		if len(p.Models) == 0 {
			continue
		}
		sort.Slice(p.Models, func(i, j int) bool {
			a, b := p.Models[i].ailangPasses(), p.Models[j].ailangPasses()
			if a != b {
				return a > b
			}
			if p.Models[i].Model != p.Models[j].Model {
				return p.Models[i].Model < p.Models[j].Model
			}
			return p.Models[i].Harness < p.Models[j].Harness
		})
		out = append(out, p)
	}
	return out
}

func (m FrontierModel) ailangPasses() int {
	n := 0
	for _, langs := range m.Cells {
		n += langs["ailang"].Passes
	}
	return n
}

// frontierOnlyKeys is the set of model+harness keys, per mode, marked frontierOnly.
func frontierOnlyKeys(panels []FrontierPanel) map[string]map[string]bool {
	out := map[string]map[string]bool{}
	for _, p := range panels {
		out[p.Mode] = map[string]bool{}
		for _, m := range p.Models {
			if m.FrontierOnly {
				out[p.Mode][m.Model+"\x00"+m.Harness] = true
			}
		}
	}
	return out
}
