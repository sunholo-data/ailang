package eval_analysis

import (
	"sort"
)

// Model recommendations: the "which model should I use" block at the top of the
// benchmark page. Computed from the banked results on every publish, so the
// advice moves when the data does.
//
// Rules, kept deliberately simple so a reader can check them against the tables:
//   - Only runs on the CURRENT version of each mode take part (the AILANG
//     version of the newest run in that mode). A model measured on an older
//     release is listed as excluded, not compared on stale numbers.
//   - Harness failures (api_error and the like) never reach this code: the row
//     loader drops non-measurements by contract (eval_harness.LoadOptions).
//   - A model needs MinRuns runs in the use case to be compared. Fewer is listed
//     as excluded with the reason.
//   - Local models (cost basis free-local) are not compared here; they have
//     their own leaderboard. Nor are models measured only on the frontier
//     tasks (flagships, curation doc D3): they are in the frontier panel.
//   - Strongest = highest pass rate. Best value = lowest cost per solved task
//     among models within ValueBandPP of the strongest. Fastest (agent use
//     cases) = lowest median time to a pass within the same band.

// ValueBandPP is how far below the strongest pass rate a model may be and
// still be picked for value or speed.
const ValueBandPP = 0.05

// RecommendationUseCase is one row of advice.
type RecommendationUseCase struct {
	ID        string               `json:"id"`
	Title     string               `json:"title"`
	RealWork  string               `json:"realWork"`
	Mode      string               `json:"mode"`
	Lang      string               `json:"lang"`
	Tiers     []string             `json:"tiers"`
	MinRuns   int                  `json:"minRuns"`
	Version   string               `json:"version"`
	Strongest *RecommendationPick  `json:"strongest,omitempty"`
	Value     *RecommendationPick  `json:"value,omitempty"`
	Fastest   *RecommendationPick  `json:"fastest,omitempty"`
	Compared  []RecommendationPick `json:"compared"`
	Excluded  []RecommendationSkip `json:"excluded"`
}

// RecommendationPick is one model's numbers within a use case.
type RecommendationPick struct {
	Model          string   `json:"model"`
	Harness        string   `json:"harness"`
	Runs           int      `json:"runs"`
	Passes         int      `json:"passes"`
	PassRate       float64  `json:"passRate"`
	CostPerSuccess *float64 `json:"costPerSuccessUsd"`
	CostBasis      string   `json:"costBasis"`
	MedianMs       *int64   `json:"medianMsToPass,omitempty"`
	MedianTurns    *int     `json:"medianTurns,omitempty"`
}

// RecommendationSkip names a model left out of a use case, and why.
type RecommendationSkip struct {
	Model   string `json:"model"`
	Harness string `json:"harness"`
	Reason  string `json:"reason"`
}

// Recommendations is the block published as latest.json `recommendations`.
type Recommendations struct {
	Rules    string                  `json:"rules"`
	UseCases []RecommendationUseCase `json:"useCases"`
	Tiers    []TierRealWork          `json:"tiers"`
}

// TierRealWork says what kind of real AILANG work a benchmark tier stands for.
type TierRealWork struct {
	Tier     string `json:"tier"`
	RealWork string `json:"realWork"`
	Examples string `json:"examples"`
}

var recommendationUseCases = []RecommendationUseCase{
	{ID: "agent-ailang", Title: "Coding agent writing AILANG", Mode: "agent", Lang: "ailang",
		RealWork: "An agent with a shell that writes, runs and fixes AILANG until it works: CLI tools, parsers, data pipelines, feature work.",
		MinRuns:  20},
	{ID: "agent-ailang-hard", Title: "Hard AILANG work, with an agent", Mode: "agent", Lang: "ailang",
		Tiers:    []string{"stretch", "frontier", "long-frontier"},
		RealWork: "Library-grade components and long exact specifications: interpreters, resolvers, multi-file parser rewrites, spec conformance.",
		MinRuns:  10},
	{ID: "single-ailang", Title: "AILANG in one call (no tools)", Mode: "standard", Lang: "ailang",
		RealWork: "Generating a function or small program in a single reply: chat answers, code completion, codegen inside an application.",
		MinRuns:  20},
	{ID: "single-python", Title: "Python in one call (reference)", Mode: "standard", Lang: "python",
		RealWork: "The same tasks in Python, for comparison with AILANG.",
		MinRuns:  20},
}

var tierRealWork = []TierRealWork{
	{Tier: "smoke", RealWork: "The floor: can the model write AILANG at all.",
		Examples: "records, ADTs, folds, JSON in and out, FizzBuzz"},
	{Tier: "core", RealWork: "Everyday programs: scripts and service glue.",
		Examples: "read a file or stdin, parse CSV/JSON/config, call an HTTP API, state machines, Result error handling, effects in signatures"},
	{Tier: "stretch", RealWork: "Substantial single modules with traps: library-grade components.",
		Examples: "a bytecode VM, a precedence parser, a backtracking dependency resolver, an LFU cache, type unification, contest problems"},
	{Tier: "frontier", RealWork: "Multi-pass or multi-file work in an existing codebase.",
		Examples: "an SSA constant-folding optimiser, reimplementing the markdown and DOCX parsers across several files"},
	{Tier: "long-frontier", RealWork: "Long exact specifications where one slip fails the task.",
		Examples: "CommonMark emphasis rules, a legal-obligation reasoner, a ten-part exact-output gauntlet, a quine"},
}

type recAcc struct {
	model, harness string
	runs, passes   int
	cost           float64
	bases          map[string]bool
	passMs         []int64
	passTurns      []int
}

// buildRecommendations computes the recommendations block. tiers maps a
// benchmark id to its tier.
func buildRecommendations(results []*BenchmarkResult, tiers map[string]string) *Recommendations {
	current := currentVersionByMode(results)
	frontierOnly := frontierOnlyKeys(buildFrontierPanels(results, tiers))
	out := &Recommendations{
		Rules: "Current release only; runs that failed for harness reasons are not measurements and are not counted; strongest = highest pass rate; best value = cheapest per solved task within 5 points of the strongest; local models are on their own leaderboard.",
		Tiers: tierRealWork,
	}
	for _, uc := range recommendationUseCases {
		uc.Version = current[uc.Mode]
		accs := map[string]*recAcc{}
		var order []string
		for _, r := range results {
			mode, harness := "standard", "direct_api"
			if r.EvalMode == "agent" {
				mode, harness = "agent", r.Executor
			}
			if mode != uc.Mode || r.Lang != uc.Lang || r.AilangVersion != uc.Version {
				continue
			}
			if len(uc.Tiers) > 0 && !containsString(uc.Tiers, tiers[r.ID]) {
				continue
			}
			key := r.Model + "\x00" + harness
			a := accs[key]
			if a == nil {
				a = &recAcc{model: r.Model, harness: harness, bases: map[string]bool{}}
				accs[key] = a
				order = append(order, key)
			}
			a.runs++
			a.cost += r.CostUSD
			basis := r.CostProvenance
			if basis == "" {
				basis = "unknown"
			}
			a.bases[basis] = true
			if r.Passed() {
				a.passes++
				if r.DurationMs > 0 {
					a.passMs = append(a.passMs, r.DurationMs)
				}
				if r.AgentTurns > 0 {
					a.passTurns = append(a.passTurns, r.AgentTurns)
				}
			}
		}
		sort.Strings(order)
		uc.Compared, uc.Excluded = []RecommendationPick{}, []RecommendationSkip{}
		for _, key := range order {
			a := accs[key]
			switch {
			case a.bases["free-local"]:
				uc.Excluded = append(uc.Excluded, RecommendationSkip{a.model, a.harness, "local model: see the local-model leaderboard"})
			case frontierOnly[uc.Mode][key]:
				// D3: flagships run only the frontier tasks; a pass rate over them is not comparable.
				uc.Excluded = append(uc.Excluded, RecommendationSkip{a.model, a.harness, "frontier tasks only: see the frontier panel"})
			case a.runs < uc.MinRuns:
				uc.Excluded = append(uc.Excluded, RecommendationSkip{a.model, a.harness, "too few runs on this release"})
			default:
				uc.Compared = append(uc.Compared, a.pick(uc.Mode == "agent"))
			}
		}
		pickRecommendations(&uc)
		out.UseCases = append(out.UseCases, uc)
	}
	return out
}

func (a *recAcc) pick(agent bool) RecommendationPick {
	p := RecommendationPick{Model: a.model, Harness: a.harness, Runs: a.runs, Passes: a.passes}
	if a.runs > 0 {
		p.PassRate = float64(a.passes) / float64(a.runs)
	}
	// A row with no cost label still has its cost_usd, priced at the model's
	// rates: the label is what is missing, not the cost (a claude timeout row
	// banks cost but no provenance). So the basis is the one KNOWN label the
	// model's runs carry; two different known labels cannot be added up.
	known := ""
	for b := range a.bases {
		if b == "unknown" {
			continue
		}
		if known != "" {
			known = "mixed"
			break
		}
		known = b
	}
	if known != "" && known != "mixed" && a.passes > 0 {
		p.CostBasis = known
		c := a.cost / float64(a.passes)
		p.CostPerSuccess = &c
	} else {
		p.CostBasis = "unknown"
	}
	if agent && len(a.passMs) > 0 {
		m := medianInt64(a.passMs)
		p.MedianMs = &m
	}
	if agent && len(a.passTurns) > 0 {
		t := medianInt(a.passTurns)
		p.MedianTurns = &t
	}
	return p
}

func pickRecommendations(uc *RecommendationUseCase) {
	c := uc.Compared
	if len(c) == 0 {
		return
	}
	sort.SliceStable(c, func(i, j int) bool {
		if c[i].PassRate != c[j].PassRate {
			return c[i].PassRate > c[j].PassRate
		}
		return costLess(c[i], c[j])
	})
	uc.Strongest = &c[0]
	floor := c[0].PassRate - ValueBandPP
	for i := range c {
		if c[i].PassRate < floor {
			continue
		}
		if c[i].CostPerSuccess != nil && (uc.Value == nil || *c[i].CostPerSuccess < *uc.Value.CostPerSuccess) {
			uc.Value = &c[i]
		}
		if c[i].MedianMs != nil && (uc.Fastest == nil || *c[i].MedianMs < *uc.Fastest.MedianMs) {
			uc.Fastest = &c[i]
		}
	}
}

func costLess(a, b RecommendationPick) bool {
	switch {
	case a.CostPerSuccess == nil:
		return false
	case b.CostPerSuccess == nil:
		return true
	default:
		return *a.CostPerSuccess < *b.CostPerSuccess
	}
}

// currentVersionByMode is the AILANG version of the newest run in each mode.
func currentVersionByMode(results []*BenchmarkResult) map[string]string {
	out := map[string]string{}
	latest := map[string]*BenchmarkResult{}
	for _, r := range results {
		mode := "standard"
		if r.EvalMode == "agent" {
			mode = "agent"
		}
		if r.AilangVersion == "" || r.Timestamp.IsZero() {
			continue
		}
		if l := latest[mode]; l == nil || r.Timestamp.After(l.Timestamp) {
			latest[mode] = r
		}
	}
	for mode, r := range latest {
		out[mode] = r.AilangVersion
	}
	return out
}

func containsString(xs []string, s string) bool {
	for _, x := range xs {
		if x == s {
			return true
		}
	}
	return false
}

func medianInt64(xs []int64) int64 {
	s := append([]int64(nil), xs...)
	sort.Slice(s, func(i, j int) bool { return s[i] < s[j] })
	return s[len(s)/2]
}

func medianInt(xs []int) int {
	s := append([]int(nil), xs...)
	sort.Ints(s)
	return s[len(s)/2]
}
