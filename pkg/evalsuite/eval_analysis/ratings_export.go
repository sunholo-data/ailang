package eval_analysis

import (
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/sunholo-data/ailang/pkg/evalsuite/eval_harness"
)

// graderArtifactFlags marks benchmarks whose difficulty is a benchmark/grader
// artifact rather than genuine hardness (M-EVAL-DASHBOARD-REDESIGN guardrail), so
// the dashboard can badge them "measurement artifact — fix pending" instead of
// reading them as real difficulty. The bool-casing/numeric cases were fixed by
// M-EVAL-OUTPUT-NORMALIZE; these two remain.
var graderArtifactFlags = map[string]string{
	"contract_sorted_merge":  "set-repr",              // Python set {} vs expected list []
	"decision_block_capture": "free-text-exact-match", // free-text justification graded by exact match
}

// buildRatingsBlock fits per-mode ELO ratings over the run's results and returns
// the `ratings` block for latest.json: a model capability leaderboard and a
// benchmark difficulty list (with band, saturation, pass-rate, and grader flag)
// per mode. Mode-separated because standard and agent saturate differently.
func buildRatingsBlock(standard, agent []*BenchmarkResult) map[string]interface{} {
	out := map[string]interface{}{}
	// Standard mode uses the PLACEMENT fit (anchored to the frozen panel,
	// M-EVAL-ROLLING-ELO M1) so this projection matches the persisted DB fit.
	// Agent mode has no anchor yet and stays unanchored.
	if m := ratingsForMode(standard, true); m != nil {
		out["standard"] = m
	}
	if m := ratingsForMode(agent, false); m != nil {
		out["agent"] = m
	}
	// One provenance-bearing constant for provisional gating: Go and the site
	// must not drift again (was 50% in the CLI vs 90% on the site).
	out["provisionalCoverageFraction"] = eval_harness.DefaultCoverageThreshold
	// Like-for-like agent uplift (M-EVAL-VALIDITY-DISCIPLINE W3): standard→agent
	// delta over ONLY shared benchmarks + matching model identity. Attached so the
	// dashboard can show a VALID uplift instead of ad-hoc cross-cohort subtraction.
	if up := ComputeUplift(standard, agent); len(up) > 0 {
		out["uplift"] = up
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// ratingsForMode fits the combined (all-language) leaderboard for a mode and
// also attaches a per-language "byLang" sub-map so consumers can read the
// AILANG-vs-Python story separately. The top-level models/benchmarks/saturation
// keys stay unchanged (both languages blended) for backward compatibility.
func ratingsForMode(results []*BenchmarkResult, anchored bool) map[string]interface{} {
	if len(results) == 0 {
		return nil
	}
	block := fitLeaderboard(results, anchored)

	// Per-language fits: group by .Lang and fit each language independently so a
	// benchmark's difficulty and a model's capability are measured against a
	// single language, not a python+ailang blend.
	byLangResults := map[string][]*BenchmarkResult{}
	for _, r := range results {
		byLangResults[r.Lang] = append(byLangResults[r.Lang], r)
	}
	byLang := map[string]interface{}{}
	for lang, rs := range byLangResults {
		if lang == "" {
			continue
		}
		if lb := fitLeaderboard(rs, anchored); lb != nil {
			byLang[lang] = lb
		}
	}
	if len(byLang) > 0 {
		block["byLang"] = byLang
	}
	return block
}

// fitLeaderboard fits ELO over the given results and returns the leaderboard
// block: {models, benchmarks, saturation}. A trial Pass = CompileOk && RuntimeOk
// && StdoutOk. This is the reusable body shared by the combined fit and each
// per-language fit in ratingsForMode.
func fitLeaderboard(results []*BenchmarkResult, anchored bool) map[string]interface{} {
	if len(results) == 0 {
		return nil
	}
	trials := make([]eval_harness.Trial, 0, len(results))
	pass := map[string][2]int{}                  // benchmark -> [passed, total]
	modelBenches := map[string]map[string]bool{} // model -> distinct benchmark ids
	lastRun := map[string]time.Time{}            // model -> newest result timestamp
	lastVersion := map[string]string{}           // model -> ailang release of that newest result
	wins, runs := map[string]int{}, map[string]int{}
	for _, r := range results {
		runs[r.Model]++
		if r.Passed() {
			wins[r.Model]++
		}
		if r.Timestamp.After(lastRun[r.Model]) {
			lastRun[r.Model] = r.Timestamp
			lastVersion[r.Model] = r.AilangVersion
		}
		ok := r.Passed()
		trials = append(trials, eval_harness.Trial{Model: r.Model, Bench: r.ID, Pass: ok})
		v := pass[r.ID]
		v[1]++
		if ok {
			v[0]++
		}
		pass[r.ID] = v
		if modelBenches[r.Model] == nil {
			modelBenches[r.Model] = map[string]bool{}
		}
		modelBenches[r.Model][r.ID] = true
	}
	var modelRatings, benchRatings map[string]float64
	if anchored {
		modelRatings, benchRatings = eval_harness.FitFromTrialsAnchored(trials, eval_harness.AnchorPanelV1, nil)
	} else {
		modelRatings, benchRatings = eval_harness.FitFromTrials(trials)
	}

	// Coverage: how many distinct benchmarks each model actually ran. ELO across
	// models that played DIFFERENT benchmark sets is not comparable, so we surface
	// per-model coverage + the max so consumers can gate/annotate under-covered
	// models (a 6-benchmark ELO must not read as a headline next to a 55-benchmark
	// one). See M-EVAL-VALIDITY-DISCIPLINE.
	// Ranking gate (Mark, 2026-10-08): a model is RANKED once it has run every
	// core-tier benchmark in this block's mode and language; until then it is
	// listed as provisional. Core is curated (CURATION.md §5) so that "ran core"
	// keeps meaning the same thing. The rating itself still uses every result —
	// a core-only fit would leave the top models undefeated and unratable.
	core := coreBenchmarkSet()
	maxCoverage := 0
	for _, bs := range modelBenches {
		if len(bs) > maxCoverage {
			maxCoverage = len(bs)
		}
	}
	models := make([]map[string]interface{}, 0, len(modelRatings))
	for id, elo := range modelRatings {
		// Same rule as attachRatingsToHistoryEntry: in an ANCHORED placement fit
		// the benchmark side is fixed, so a winless or undefeated model has no
		// finite rating (Bradley-Terry degeneracy) and its number is an artifact
		// of the epoch count. A rolling bank makes this common — a model with a
		// handful of rows can easily pass all of them.
		if anchored && (wins[id] == 0 || wins[id] == runs[id]) {
			continue
		}
		row := map[string]interface{}{
			"id": id, "elo": round1(elo), "band": eval_harness.Band(elo),
			"benchmarks": len(modelBenches[id]),
		}
		if len(core) > 0 {
			n := 0
			for b := range modelBenches[id] {
				if core[b] {
					n++
				}
			}
			row["core"] = n
		}
		// Rolling publication: models are measured at different times, so each
		// row says when its newest result was recorded (additive field).
		if t := lastRun[id]; !t.IsZero() {
			row["lastRun"] = t.UTC().Format("2006-01-02")
		}
		if v := lastVersion[id]; v != "" {
			row["lastVersion"] = v
		}
		models = append(models, row)
	}
	sort.Slice(models, func(i, j int) bool { return models[i]["elo"].(float64) > models[j]["elo"].(float64) })

	benches := make([]map[string]interface{}, 0, len(benchRatings))
	saturated := 0
	for id, elo := range benchRatings {
		band := eval_harness.Band(elo)
		isSat := band == "Trivial"
		if isSat {
			saturated++
		}
		entry := map[string]interface{}{
			"id": id, "elo": round1(elo), "band": band, "saturated": isSat,
			"passRate": passRate(pass[id]),
		}
		if flag, ok := graderArtifactFlags[id]; ok {
			entry["graderFlag"] = flag
		}
		benches = append(benches, entry)
	}
	sort.Slice(benches, func(i, j int) bool { return benches[i]["elo"].(float64) > benches[j]["elo"].(float64) })

	block := map[string]interface{}{
		"models":      models,
		"benchmarks":  benches,
		"maxCoverage": maxCoverage, // most benchmarks any model ran — gate/annotate the rest against this
		"saturation": map[string]interface{}{
			"saturated":      saturated,
			"discriminating": len(benchRatings) - saturated,
			"total":          len(benchRatings),
		},
	}
	if len(core) > 0 {
		block["coreTotal"] = len(core) // rows with core < coreTotal are provisional
	}
	return block
}

func passRate(v [2]int) float64 {
	if v[1] == 0 {
		return 0
	}
	return round1(float64(v[0]) / float64(v[1]) * 100)
}

func round1(x float64) float64 {
	return float64(int(x*10+0.5)) / 10
}

// coreBenchmarkSet returns the ids of the core-tier benchmarks under
// ./benchmarks (eval-report runs from the repo root), using the same rule as
// `eval-suite --tier core`: a spec with no tier field is core. Nil when the
// directory is unavailable, in which case no ranking gate is published.
func coreBenchmarkSet() map[string]bool {
	coreOnce.Do(func() {
		paths, _ := filepath.Glob(filepath.Join("benchmarks", "*.yml"))
		for _, p := range paths {
			spec, err := eval_harness.LoadSpec(p)
			if err != nil {
				continue
			}
			if spec.Tier == "" || spec.Tier == "core" {
				if coreSet == nil {
					coreSet = map[string]bool{}
				}
				// Keyed by file name, as eval-suite resolves ids (<id>.yml).
				coreSet[strings.TrimSuffix(filepath.Base(p), ".yml")] = true
			}
		}
	})
	return coreSet
}

var (
	coreOnce sync.Once
	coreSet  map[string]bool
)
