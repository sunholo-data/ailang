package eval_analysis

import (
	"testing"

	"github.com/sunholo-data/ailang/pkg/evalsuite/eval_harness"
)

// TestComputeEfficiency_BasicSuccess verifies the standard happy path:
// 3 successful runs with assorted speed metrics produce sensible medians.
func TestComputeEfficiency_BasicSuccess(t *testing.T) {
	results := []*BenchmarkResult{
		{
			RunMetrics: eval_harness.RunMetrics{
				CompileOk:      true,
				RuntimeOk:      true,
				StdoutOk:       true,
				FirstAttemptMs: 1000,
				SuccessAtMs:    5000,
				DurationMs:     5500,
				AgentTurns:     2,
				TokensPerSec:   50.0,
				CostUSD:        0.01,
			},
		},
		{
			RunMetrics: eval_harness.RunMetrics{
				CompileOk:      true,
				RuntimeOk:      true,
				StdoutOk:       true,
				FirstAttemptMs: 2000,
				SuccessAtMs:    6000,
				DurationMs:     6500,
				AgentTurns:     3,
				TokensPerSec:   60.0,
				CostUSD:        0.02,
			},
		},
		{
			RunMetrics: eval_harness.RunMetrics{
				CompileOk:      true,
				RuntimeOk:      true,
				StdoutOk:       true,
				FirstAttemptMs: 3000,
				SuccessAtMs:    7000,
				DurationMs:     7500,
				AgentTurns:     4,
				TokensPerSec:   70.0,
				CostUSD:        0.03,
			},
		},
	}
	eff := ComputeEfficiency(results)

	if eff.MedianTimeToFirstAttemptMs != 2000 {
		t.Errorf("MedianTimeToFirstAttemptMs = %v, want 2000", eff.MedianTimeToFirstAttemptMs)
	}
	if eff.MedianTimeToSuccessMs != 6000 {
		t.Errorf("MedianTimeToSuccessMs = %v, want 6000", eff.MedianTimeToSuccessMs)
	}
	if eff.MedianTurnsToSuccess != 3 {
		t.Errorf("MedianTurnsToSuccess = %v, want 3", eff.MedianTurnsToSuccess)
	}
	if eff.MedianTokensPerSec != 60.0 {
		t.Errorf("MedianTokensPerSec = %v, want 60", eff.MedianTokensPerSec)
	}
	// success_rate = 1.0, ttsSeconds = 6, score = 1.0 / (1 + 6/60) = 1.0/1.1 ≈ 0.909
	wantScore := 1.0 / (1.0 + 6.0/60.0)
	if !approxEq(eff.SpeedEfficiencyScore, wantScore, 1e-6) {
		t.Errorf("SpeedEfficiencyScore = %v, want %v", eff.SpeedEfficiencyScore, wantScore)
	}
}

// TestComputeEfficiency_FallbackToDuration ensures executors that don't
// populate SuccessAtMs (gemini, etc.) still get a median TTS via DurationMs.
func TestComputeEfficiency_FallbackToDuration(t *testing.T) {
	results := []*BenchmarkResult{
		{RunMetrics: eval_harness.RunMetrics{CompileOk: true, RuntimeOk: true, StdoutOk: true, SuccessAtMs: 0, DurationMs: 5000, CostUSD: 0.01}}, // SuccessAtMs not measured
		{RunMetrics: eval_harness.RunMetrics{CompileOk: true, RuntimeOk: true, StdoutOk: true, SuccessAtMs: 0, DurationMs: 7000, CostUSD: 0.02}},
	}
	eff := ComputeEfficiency(results)
	if eff.MedianTimeToSuccessMs != 6000 {
		t.Errorf("MedianTimeToSuccessMs = %v, want 6000 (fallback to DurationMs)", eff.MedianTimeToSuccessMs)
	}
}

// TestComputeEfficiency_EmptySlice returns zero-value aggregate without
// panicking on empty input.
func TestComputeEfficiency_EmptySlice(t *testing.T) {
	eff := ComputeEfficiency(nil)
	if eff.MedianTimeToSuccessMs != 0 || eff.SpeedEfficiencyScore != 0 {
		t.Errorf("empty slice should produce zero-value: got %+v", eff)
	}
}

// TestComputeEfficiency_AllFailed reports CostKilledCount but zero
// success-derived metrics when no runs passed.
func TestComputeEfficiency_AllFailed(t *testing.T) {
	results := []*BenchmarkResult{
		{RunMetrics: eval_harness.RunMetrics{CompileOk: true, RuntimeOk: true, StdoutOk: false, CostKilledAt: 0.55, ErrorCategory: "cost_killed"}},
		{RunMetrics: eval_harness.RunMetrics{CompileOk: true, RuntimeOk: true, StdoutOk: false, ErrorCategory: "logic_error"}},
		{RunMetrics: eval_harness.RunMetrics{CompileOk: true, RuntimeOk: true, StdoutOk: false, CostKilledAt: 0.60, ErrorCategory: "cost_killed"}},
	}
	eff := ComputeEfficiency(results)
	if eff.CostKilledCount != 2 {
		t.Errorf("CostKilledCount = %v, want 2", eff.CostKilledCount)
	}
	if eff.MedianTimeToSuccessMs != 0 {
		t.Errorf("MedianTimeToSuccessMs = %v, want 0 (no successes)", eff.MedianTimeToSuccessMs)
	}
	if eff.SpeedEfficiencyScore != 0 {
		t.Errorf("SpeedEfficiencyScore = %v, want 0 (no successes)", eff.SpeedEfficiencyScore)
	}
}

// TestComputeEfficiency_P90Cost validates the percentile statistic on
// cost-per-success.
func TestComputeEfficiency_P90Cost(t *testing.T) {
	results := []*BenchmarkResult{}
	// 10 successful runs, costs 0.01..0.10
	for i := 1; i <= 10; i++ {
		results = append(results, &BenchmarkResult{
			RunMetrics: eval_harness.RunMetrics{
				CompileOk: true,
				RuntimeOk: true,
				StdoutOk:  true,
				CostUSD:   float64(i) / 100.0,
			},
		})
	}
	eff := ComputeEfficiency(results)
	// Sorted: [0.01, 0.02, ..., 0.10]; p90 → idx int(10 * 0.9) = 9 → xs[9] = 0.10
	if !approxEq(eff.P90CostPerSuccess, 0.10, 1e-9) {
		t.Errorf("P90CostPerSuccess = %v, want 0.10", eff.P90CostPerSuccess)
	}
}

// TestCountCostKilled counts only runs with CostKilledAt > 0.
func TestCountCostKilled(t *testing.T) {
	results := []*BenchmarkResult{
		{RunMetrics: eval_harness.RunMetrics{CostKilledAt: 0.5}},
		{RunMetrics: eval_harness.RunMetrics{CostKilledAt: 0}},
		{RunMetrics: eval_harness.RunMetrics{CostKilledAt: 0.3}},
		{RunMetrics: eval_harness.RunMetrics{CostKilledAt: 0}},
		{RunMetrics: eval_harness.RunMetrics{CostKilledAt: 1.0}},
	}
	if got := CountCostKilled(results); got != 3 {
		t.Errorf("CountCostKilled = %v, want 3", got)
	}
}

// TestComputeEfficiency_BackCompatPreV016 ensures pre-v0.16.0 result rows
// (no FirstAttemptMs / SuccessAtMs / TokensPerSec) produce sensible
// fallbacks instead of panicking or emitting NaN.
func TestComputeEfficiency_BackCompatPreV016(t *testing.T) {
	results := []*BenchmarkResult{
		{RunMetrics: eval_harness.RunMetrics{CompileOk: true, RuntimeOk: true, StdoutOk: true, DurationMs: 3000, AgentTurns: 2, CostUSD: 0.01}},
		{RunMetrics: eval_harness.RunMetrics{CompileOk: true, RuntimeOk: true, StdoutOk: true, DurationMs: 5000, AgentTurns: 3, CostUSD: 0.02}},
	}
	eff := ComputeEfficiency(results)
	// FirstAttempt + TokensPerSec missing → 0 medians is OK
	if eff.MedianTimeToFirstAttemptMs != 0 {
		t.Errorf("MedianTimeToFirstAttemptMs should be 0 when not measured, got %v", eff.MedianTimeToFirstAttemptMs)
	}
	if eff.MedianTokensPerSec != 0 {
		t.Errorf("MedianTokensPerSec should be 0 when not measured, got %v", eff.MedianTokensPerSec)
	}
	// TTS falls back to DurationMs
	if eff.MedianTimeToSuccessMs != 4000 {
		t.Errorf("MedianTimeToSuccessMs fallback = %v, want 4000", eff.MedianTimeToSuccessMs)
	}
	// SpeedEfficiencyScore should still compute
	if eff.SpeedEfficiencyScore <= 0 {
		t.Errorf("SpeedEfficiencyScore should be > 0 with successes, got %v", eff.SpeedEfficiencyScore)
	}
}

func approxEq(a, b, tol float64) bool {
	d := a - b
	if d < 0 {
		d = -d
	}
	return d < tol
}

// TestComputeCohortEfficiency_AgentMode verifies bounded per-benchmark relative
// speed/turn scores and pairwise win rates in an agent-mode cohort where both
// models pass the same benchmarks at different speeds and turn counts.
func TestComputeCohortEfficiency_AgentMode(t *testing.T) {
	cohort := []*BenchmarkResult{
		// Benchmark b1: fast passes in 10s / 4 turns; slow passes in 20s / 8 turns.
		{RunMetrics: eval_harness.RunMetrics{ID: "b1", Lang: "ailang", Model: "fast", EvalMode: "agent", CompileOk: true, RuntimeOk: true, StdoutOk: true, DurationMs: 10000, AgentTurns: 4, OutputTokens: 500}},
		{RunMetrics: eval_harness.RunMetrics{ID: "b1", Lang: "ailang", Model: "slow", EvalMode: "agent", CompileOk: true, RuntimeOk: true, StdoutOk: true, DurationMs: 20000, AgentTurns: 8, OutputTokens: 1000}},
		// Benchmark b2: fast passes in 10s / 4 turns; slow fails.
		{RunMetrics: eval_harness.RunMetrics{ID: "b2", Lang: "ailang", Model: "fast", EvalMode: "agent", CompileOk: true, RuntimeOk: true, StdoutOk: true, DurationMs: 10000, AgentTurns: 4, OutputTokens: 500}},
		{RunMetrics: eval_harness.RunMetrics{ID: "b2", Lang: "ailang", Model: "slow", EvalMode: "agent", CompileOk: true, RuntimeOk: true, StdoutOk: false, DurationMs: 5000, AgentTurns: 2, OutputTokens: 200}},
	}
	res := ComputeCohortEfficiency(cohort)
	fast := res["fast"]
	slow := res["slow"]

	// fast was the fastest/leanest passing model on both benchmarks -> 1.0
	if !approxEq(fast.RelSpeedScore, 1.0, 1e-6) {
		t.Errorf("fast.RelSpeedScore = %v, want 1.0", fast.RelSpeedScore)
	}
	if !approxEq(fast.RelTurnScore, 1.0, 1e-6) {
		t.Errorf("fast.RelTurnScore = %v, want 1.0", fast.RelTurnScore)
	}
	// slow: b1 = 0.70 + 0.30*(10/20) = 0.85, b2 = 0.0 -> avg = 0.425
	if !approxEq(slow.RelSpeedScore, 0.425, 1e-6) {
		t.Errorf("slow.RelSpeedScore = %v, want 0.425", slow.RelSpeedScore)
	}
	if !approxEq(slow.RelTurnScore, 0.425, 1e-6) {
		t.Errorf("slow.RelTurnScore = %v, want 0.425", slow.RelTurnScore)
	}
	// Pairwise: fast wins b1 (2x faster, fewer turns) and b2 (pass vs fail) -> 1.0 vs 0.0
	if !approxEq(fast.PairwiseSpeedWinRate, 1.0, 1e-6) || !approxEq(slow.PairwiseSpeedWinRate, 0.0, 1e-6) {
		t.Errorf("pairwise speed = (%v, %v), want (1.0, 0.0)", fast.PairwiseSpeedWinRate, slow.PairwiseSpeedWinRate)
	}
	if !approxEq(fast.PairwiseTurnWinRate, 1.0, 1e-6) || !approxEq(slow.PairwiseTurnWinRate, 0.0, 1e-6) {
		t.Errorf("pairwise turns = (%v, %v), want (1.0, 0.0)", fast.PairwiseTurnWinRate, slow.PairwiseTurnWinRate)
	}
}

// TestComputeCohortEfficiency_StandardModeNoLLMWall verifies that standard-mode
// runs without LLMWallMs do NOT treat local compile+exec DurationMs as model speed,
// while still computing RelTokenScore with 0-shot vs repair scaling.
func TestComputeCohortEfficiency_StandardModeNoLLMWall(t *testing.T) {
	cohort := []*BenchmarkResult{
		{RunMetrics: eval_harness.RunMetrics{ID: "b1", Lang: "ailang", Model: "lean", EvalMode: "standard", CompileOk: true, RuntimeOk: true, StdoutOk: true, FirstAttemptOk: true, DurationMs: 55, OutputTokens: 300, ReasonTokens: 200}},
		{RunMetrics: eval_harness.RunMetrics{ID: "b1", Lang: "ailang", Model: "verbose", EvalMode: "standard", CompileOk: true, RuntimeOk: true, StdoutOk: true, FirstAttemptOk: true, DurationMs: 45, OutputTokens: 500, ReasonTokens: 1500}},
		{RunMetrics: eval_harness.RunMetrics{ID: "b1", Lang: "ailang", Model: "repaired", EvalMode: "standard", CompileOk: true, RuntimeOk: true, StdoutOk: true, FirstAttemptOk: false, DurationMs: 50, OutputTokens: 300, ReasonTokens: 200}},
	}
	res := ComputeCohortEfficiency(cohort)

	// No LLMWallMs -> RelSpeedScore and PairwiseSpeedWinRate must stay 0 (unmeasured).
	for _, m := range []string{"lean", "verbose", "repaired"} {
		if res[m].RelSpeedScore != 0 {
			t.Errorf("%s.RelSpeedScore = %v, want 0 (unmeasured LLMWallMs)", m, res[m].RelSpeedScore)
		}
		if res[m].PairwiseSpeedWinRate != 0 {
			t.Errorf("%s.PairwiseSpeedWinRate = %v, want 0", m, res[m].PairwiseSpeedWinRate)
		}
	}
	// lean: 500 tok, 0-shot -> 1.0
	if !approxEq(res["lean"].RelTokenScore, 1.0, 1e-6) {
		t.Errorf("lean.RelTokenScore = %v, want 1.0", res["lean"].RelTokenScore)
	}
	// verbose: 2000 tok (min=500), 0-shot -> 0.75 + 0.25*(500/2000) = 0.8125
	if !approxEq(res["verbose"].RelTokenScore, 0.8125, 1e-6) {
		t.Errorf("verbose.RelTokenScore = %v, want 0.8125", res["verbose"].RelTokenScore)
	}
	// repaired: 500 tok, repair -> 1.0 * 0.70 = 0.70
	if !approxEq(res["repaired"].RelTokenScore, 0.70, 1e-6) {
		t.Errorf("repaired.RelTokenScore = %v, want 0.70", res["repaired"].RelTokenScore)
	}
}
