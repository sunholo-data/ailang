package eval_analysis

import (
	"sort"
)

// EfficiencyAggregates captures per-model speed-and-cost efficiency
// observables (M-EVAL-COST-AND-SPEED-BUDGETS, v0.15.1).
//
// All fields are summary statistics over the runs that succeeded
// (RunMetrics.Passed() == true). Fields default to 0 when:
//   - No runs succeeded
//   - The underlying speed metric was never measured (executor pre-v0.15.1)
type EfficiencyAggregates struct {
	// Time-to-first-attempt: ms from task start to first solution submission.
	// Median across successful runs.
	MedianTimeToFirstAttemptMs float64 `json:"median_time_to_first_attempt_ms"`

	// Time-to-success: ms from task start to passing solution. Only counted
	// when SuccessAtMs > 0 (some executors leave it at -1, in which case
	// DurationMs is the fallback).
	MedianTimeToSuccessMs float64 `json:"median_time_to_success_ms"`

	// Median agent-mode turns to success (0 if not agent mode).
	MedianTurnsToSuccess float64 `json:"median_turns_to_success"`

	// Median tokens-per-second generation rate.
	MedianTokensPerSec float64 `json:"median_tokens_per_sec"`

	// 90th-percentile cost per success — flags expensive outliers.
	P90CostPerSuccess float64 `json:"p90_cost_per_success"`

	// Speed-efficiency score: dimensionless [0..1]. Higher = better
	// success-rate-per-second. Used as the y-axis on the Pareto frontier
	// chart. Computed as success_rate / (1 + median_TTS_seconds / 60).
	SpeedEfficiencyScore float64 `json:"speed_efficiency_score"`

	// CostKilledCount is the number of runs aborted because the cost
	// budget was exceeded. Distinct from api_error/timeout/logic_error.
	CostKilledCount int `json:"cost_killed_count"`

	// Cohort-relative bounded efficiency scores [0..1] (M-EVAL-FRONTIER-DISCRIMINATION).
	// Normalized per (benchmark, lang) against the fastest/leanest passing model
	// in the same mode cohort so harder, naturally slower tasks are not penalized.
	// Fail = 0.0; Pass is bounded in [floor, 1.0] so a pass always dominates a fail.
	// 0 when the underlying metric was not measured in this cohort.
	RelSpeedScore float64 `json:"rel_speed_score,omitempty"`
	RelTurnScore  float64 `json:"rel_turn_score,omitempty"`
	RelTokenScore float64 `json:"rel_token_score,omitempty"`

	// Head-to-head pairwise win rates [0..1] across shared (benchmark, lang) pairs
	// in the same mode cohort (pass > fail; on mutual pass, >15% faster or fewer
	// turns wins). 0 when fewer than 2 models share measured benchmarks.
	PairwiseSpeedWinRate float64 `json:"pairwise_speed_win_rate,omitempty"`
	PairwiseTurnWinRate  float64 `json:"pairwise_turn_win_rate,omitempty"`
}

// ComputeEfficiency builds the per-model EfficiencyAggregates from a slice
// of result rows. The slice should already be filtered to one model — the
// caller is responsible for grouping.
//
// Returns the aggregate even when len(results) == 0; downstream callers
// can decide whether to omit it (we keep it present so dashboard JSONs
// remain shape-stable across versions).
func ComputeEfficiency(results []*BenchmarkResult) EfficiencyAggregates {
	if len(results) == 0 {
		return EfficiencyAggregates{}
	}

	// Collect per-success timing samples
	var ttfa, tts, turns, tps []float64
	var costPerSuccess []float64
	successCount := 0
	costKilled := 0

	for _, r := range results {
		if r.CostKilledAt > 0 {
			costKilled++
		}

		if !r.Passed() {
			continue
		}
		successCount++

		if r.FirstAttemptMs > 0 {
			ttfa = append(ttfa, float64(r.FirstAttemptMs))
		}
		// Prefer SuccessAtMs when measured; fall back to DurationMs
		// (post-hoc total) for executors that don't track it.
		switch {
		case r.SuccessAtMs > 0:
			tts = append(tts, float64(r.SuccessAtMs))
		case r.DurationMs > 0:
			tts = append(tts, float64(r.DurationMs))
		}
		if r.AgentTurns > 0 {
			turns = append(turns, float64(r.AgentTurns))
		}
		if r.TokensPerSec > 0 {
			tps = append(tps, r.TokensPerSec)
		}
		if r.CostUSD > 0 {
			costPerSuccess = append(costPerSuccess, r.CostUSD)
		}
	}

	successRate := float64(successCount) / float64(len(results))
	medianTTS := median(tts)
	speedScore := 0.0
	if successRate > 0 {
		// success_rate / (1 + median_TTS_seconds / 60)
		// 60s baseline so 1-minute solutions get score = success_rate / 2
		ttsSeconds := medianTTS / 1000.0
		speedScore = successRate / (1.0 + ttsSeconds/60.0)
	}

	return EfficiencyAggregates{
		MedianTimeToFirstAttemptMs: median(ttfa),
		MedianTimeToSuccessMs:      medianTTS,
		MedianTurnsToSuccess:       median(turns),
		MedianTokensPerSec:         median(tps),
		P90CostPerSuccess:          percentile(costPerSuccess, 0.9),
		SpeedEfficiencyScore:       speedScore,
		CostKilledCount:            costKilled,
	}
}

// median returns the median of a float64 slice. Returns 0 for an empty
// slice. Modifies the slice ordering — caller should pass a copy if
// preserving order matters.
func median(xs []float64) float64 {
	if len(xs) == 0 {
		return 0
	}
	sort.Float64s(xs)
	n := len(xs)
	if n%2 == 1 {
		return xs[n/2]
	}
	return (xs[n/2-1] + xs[n/2]) / 2.0
}

// percentile returns the p-th percentile of a float64 slice (p in [0..1]).
// Uses nearest-rank method. Returns 0 for an empty slice.
func percentile(xs []float64, p float64) float64 {
	if len(xs) == 0 {
		return 0
	}
	sort.Float64s(xs)
	n := len(xs)
	idx := int(float64(n) * p)
	if idx >= n {
		idx = n - 1
	}
	return xs[idx]
}

// EfficiencyByModel groups results by Model and returns per-model efficiency
// aggregates. Extracted from export_json.go so the CLI (FormatMatrix, eval-
// sweet-spot) and the dashboard exporter share one definition.
//
// Returns a map keyed by model name. An entry is present even if the model
// has zero successful runs (the aggregate fields default to 0) — keeps
// downstream code from special-casing empty slices.
func EfficiencyByModel(results []*BenchmarkResult) map[string]EfficiencyAggregates {
	byModel := map[string][]*BenchmarkResult{}
	for _, r := range results {
		byModel[r.Model] = append(byModel[r.Model], r)
	}
	out := make(map[string]EfficiencyAggregates, len(byModel))
	for m, rs := range byModel {
		out[m] = ComputeEfficiency(rs)
	}
	return out
}

// CountCostKilled returns the count of cost-killed runs in the slice.
// Used to populate the "Top Error Codes" table (cost_killed becomes a
// distinct category).
func CountCostKilled(results []*BenchmarkResult) int {
	n := 0
	for _, r := range results {
		if r.CostKilledAt > 0 {
			n++
		}
	}
	return n
}

const (
	relSpeedFloor       = 0.70
	relTurnFloor        = 0.70
	relTokenFloor       = 0.75
	relTokenRepairScale = 0.70
	pairwiseSpeedBand   = 1.15 // 15% deadband on wall-clock jitter
)

type cohortTaskKey struct {
	benchID string
	lang    string
}

type cohortTaskMins struct {
	minSpeed float64
	minTurns float64
	minTok   float64
}

type modelTaskSummary struct {
	passed   bool
	speedMs  float64
	turns    float64
	hasSpeed bool
	hasTurns bool
}

// effectiveSpeedMs returns the model-generation / agent-solve wall time in ms.
// In standard mode, DurationMs is local compile+execute time (~50ms), NOT LLM
// latency — so standard rows only return LLMWallMs when measured (>0).
func effectiveSpeedMs(r *BenchmarkResult) float64 {
	if r.EvalMode == "agent" {
		if r.SuccessAtMs > 0 {
			return float64(r.SuccessAtMs)
		}
		if r.DurationMs > 0 {
			return float64(r.DurationMs)
		}
		return 0
	}
	if r.LLMWallMs > 0 {
		return float64(r.LLMWallMs)
	}
	return 0
}

func effectiveOutputTokens(r *BenchmarkResult) float64 {
	tok := r.OutputTokens + r.ReasonTokens
	if tok > 0 {
		return float64(tok)
	}
	return 0
}

// ComputeCohortEfficiency computes per-model EfficiencyAggregates for a
// same-mode cohort (e.g. all standard runs or all agent runs), populating
// both single-model medians (via ComputeEfficiency) and cohort-relative
// bounded scores + pairwise win rates (M-EVAL-FRONTIER-DISCRIMINATION).
func ComputeCohortEfficiency(cohort []*BenchmarkResult) map[string]EfficiencyAggregates {
	byModel := map[string][]*BenchmarkResult{}
	for _, r := range cohort {
		byModel[r.Model] = append(byModel[r.Model], r)
	}
	out := make(map[string]EfficiencyAggregates, len(byModel))
	for m, rs := range byModel {
		out[m] = ComputeEfficiency(rs)
	}
	if len(cohort) == 0 {
		return out
	}

	// Pass 1: find per-(benchmark, lang) best passing speed, turns, and tokens.
	mins := map[cohortTaskKey]*cohortTaskMins{}
	modelHasSpeed := map[string]bool{}
	modelHasTurns := map[string]bool{}
	cohortHasSpeed := false
	cohortHasTurns := false
	for _, r := range cohort {
		if !r.Passed() {
			continue
		}
		k := cohortTaskKey{benchID: r.ID, lang: r.Lang}
		tm := mins[k]
		if tm == nil {
			tm = &cohortTaskMins{}
			mins[k] = tm
		}
		if sp := effectiveSpeedMs(r); sp > 0 {
			cohortHasSpeed = true
			modelHasSpeed[r.Model] = true
			if tm.minSpeed == 0 || sp < tm.minSpeed {
				tm.minSpeed = sp
			}
		}
		if r.AgentTurns > 0 {
			cohortHasTurns = true
			modelHasTurns[r.Model] = true
			t := float64(r.AgentTurns)
			if tm.minTurns == 0 || t < tm.minTurns {
				tm.minTurns = t
			}
		}
		if tok := effectiveOutputTokens(r); tok > 0 {
			if tm.minTok == 0 || tok < tm.minTok {
				tm.minTok = tok
			}
		}
	}

	// Pass 2: compute bounded per-benchmark relative scores per model.
	for m, rs := range byModel {
		var speedSum, turnSum, tokSum float64
		var speedN, turnN, tokN int
		for _, r := range rs {
			k := cohortTaskKey{benchID: r.ID, lang: r.Lang}
			tm := mins[k]
			if tm == nil {
				continue
			}
			passed := r.Passed()

			if tm.minSpeed > 0 {
				if !passed {
					speedN++
				} else if sp := effectiveSpeedMs(r); sp > 0 {
					ratio := tm.minSpeed / sp
					if ratio > 1.0 {
						ratio = 1.0
					}
					speedSum += relSpeedFloor + (1.0-relSpeedFloor)*ratio
					speedN++
				}
			}
			if tm.minTurns > 0 {
				if !passed {
					turnN++
				} else if r.AgentTurns > 0 {
					ratio := tm.minTurns / float64(r.AgentTurns)
					if ratio > 1.0 {
						ratio = 1.0
					}
					turnSum += relTurnFloor + (1.0-relTurnFloor)*ratio
					turnN++
				}
			}
			if tm.minTok > 0 {
				if !passed {
					tokN++
				} else if tok := effectiveOutputTokens(r); tok > 0 {
					ratio := tm.minTok / tok
					if ratio > 1.0 {
						ratio = 1.0
					}
					base := relTokenFloor + (1.0-relTokenFloor)*ratio
					if r.EvalMode != "agent" && !r.FirstAttemptOk {
						base *= relTokenRepairScale
					}
					tokSum += base
					tokN++
				}
			}
		}
		eff := out[m]
		if speedN > 0 {
			eff.RelSpeedScore = speedSum / float64(speedN)
		}
		if turnN > 0 {
			eff.RelTurnScore = turnSum / float64(turnN)
		}
		if tokN > 0 {
			eff.RelTokenScore = tokSum / float64(tokN)
		}
		out[m] = eff
	}

	// Pass 3: pairwise head-to-head win rates across shared (benchmark, lang).
	if len(byModel) < 2 || (!cohortHasSpeed && !cohortHasTurns) {
		return out
	}

	// Aggregate multi-trial cells per (taskKey, model) using majority pass
	// and median speed/turns over passing trials.
	type cellAcc struct {
		passCount, total int
		speeds, turns    []float64
	}
	cells := map[cohortTaskKey]map[string]*cellAcc{}
	for _, r := range cohort {
		k := cohortTaskKey{benchID: r.ID, lang: r.Lang}
		if cells[k] == nil {
			cells[k] = map[string]*cellAcc{}
		}
		acc := cells[k][r.Model]
		if acc == nil {
			acc = &cellAcc{}
			cells[k][r.Model] = acc
		}
		acc.total++
		if r.Passed() {
			acc.passCount++
			if sp := effectiveSpeedMs(r); sp > 0 {
				acc.speeds = append(acc.speeds, sp)
			}
			if r.AgentTurns > 0 {
				acc.turns = append(acc.turns, float64(r.AgentTurns))
			}
		}
	}

	speedPts, speedGames := map[string]float64{}, map[string]int{}
	turnPts, turnGames := map[string]float64{}, map[string]int{}

	for _, byM := range cells {
		if len(byM) < 2 {
			continue
		}
		models := make([]string, 0, len(byM))
		summaries := make(map[string]modelTaskSummary, len(byM))
		for m, acc := range byM {
			models = append(models, m)
			s := modelTaskSummary{passed: acc.passCount*2 >= acc.total && acc.passCount > 0}
			if len(acc.speeds) > 0 {
				s.speedMs = median(acc.speeds)
				s.hasSpeed = true
			}
			if len(acc.turns) > 0 {
				s.turns = median(acc.turns)
				s.hasTurns = true
			}
			summaries[m] = s
		}
		sort.Strings(models)

		for i := 0; i < len(models); i++ {
			for j := i + 1; j < len(models); j++ {
				m1, m2 := models[i], models[j]
				s1, s2 := summaries[m1], summaries[m2]

				if cohortHasSpeed && modelHasSpeed[m1] && modelHasSpeed[m2] {
					if s1.passed && !s2.passed {
						speedPts[m1] += 1.0
						speedGames[m1]++
						speedGames[m2]++
					} else if s2.passed && !s1.passed {
						speedPts[m2] += 1.0
						speedGames[m1]++
						speedGames[m2]++
					} else if !s1.passed && !s2.passed {
						speedPts[m1] += 0.5
						speedPts[m2] += 0.5
						speedGames[m1]++
						speedGames[m2]++
					} else if s1.hasSpeed && s2.hasSpeed {
						hi, lo := s1.speedMs, s2.speedMs
						if lo > hi {
							hi, lo = lo, hi
						}
						if hi/lo <= pairwiseSpeedBand {
							speedPts[m1] += 0.5
							speedPts[m2] += 0.5
						} else if s1.speedMs < s2.speedMs {
							speedPts[m1] += 1.0
						} else {
							speedPts[m2] += 1.0
						}
						speedGames[m1]++
						speedGames[m2]++
					}
				}

				if cohortHasTurns && modelHasTurns[m1] && modelHasTurns[m2] {
					if s1.passed && !s2.passed {
						turnPts[m1] += 1.0
						turnGames[m1]++
						turnGames[m2]++
					} else if s2.passed && !s1.passed {
						turnPts[m2] += 1.0
						turnGames[m1]++
						turnGames[m2]++
					} else if !s1.passed && !s2.passed {
						turnPts[m1] += 0.5
						turnPts[m2] += 0.5
						turnGames[m1]++
						turnGames[m2]++
					} else if s1.hasTurns && s2.hasTurns {
						if s1.turns == s2.turns {
							turnPts[m1] += 0.5
							turnPts[m2] += 0.5
						} else if s1.turns < s2.turns {
							turnPts[m1] += 1.0
						} else {
							turnPts[m2] += 1.0
						}
						turnGames[m1]++
						turnGames[m2]++
					}
				}
			}
		}
	}

	for m, eff := range out {
		if g := speedGames[m]; g > 0 {
			eff.PairwiseSpeedWinRate = speedPts[m] / float64(g)
		}
		if g := turnGames[m]; g > 0 {
			eff.PairwiseTurnWinRate = turnPts[m] / float64(g)
		}
		out[m] = eff
	}

	return out
}
