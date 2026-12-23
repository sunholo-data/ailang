package eval_analysis

import (
	"fmt"
	"testing"
	"time"

	"github.com/sunholo-data/ailang/pkg/evalsuite/eval_harness"
)

func recRow(model, mode, exec, lang, version, prov string, i int, pass bool, cost float64, ms int64, ts time.Time) *BenchmarkResult {
	return &BenchmarkResult{RunMetrics: eval_harness.RunMetrics{
		ID: fmt.Sprintf("b%02d", i), Model: model, EvalMode: mode, Executor: exec, Lang: lang,
		AilangVersion: version, CostProvenance: prov, CostUSD: cost, DurationMs: ms,
		CompileOk: pass, RuntimeOk: pass, StdoutOk: pass, AgentTurns: 4, Timestamp: ts,
	}}
}

// n agent runs for one model; the first `fail` of them fail.
func recModel(model, exec, version, prov string, n, fail int, cost float64, ms int64, ts time.Time) []*BenchmarkResult {
	var out []*BenchmarkResult
	for i := 0; i < n; i++ {
		out = append(out, recRow(model, "agent", exec, "ailang", version, prov, i, i >= fail, cost, ms, ts))
	}
	return out
}

func TestRecommendationsPickStrongestValueFastest(t *testing.T) {
	now := time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)
	var rs []*BenchmarkResult
	rs = append(rs, recModel("strong-dear", "agy", "v1", "list-price-equivalent", 40, 0, 0.20, 40000, now)...)    // 100%, $0.20, 40 s
	rs = append(rs, recModel("near-cheap", "claude", "v1", "list-price-equivalent", 40, 1, 0.01, 12000, now)...)  // 97.5%, cheapest, fastest
	rs = append(rs, recModel("weak-cheaper", "codex", "v1", "list-price-equivalent", 40, 8, 0.001, 5000, now)...) // 80%: out of the band
	rs = append(rs, recModel("old-release", "codex", "v0", "list-price-equivalent", 40, 0, 0.001, 1000, now.Add(-time.Hour))...)
	rs = append(rs, recModel("local", "pi", "v1", "free-local", 40, 0, 0, 1000, now)...)
	rs = append(rs, recModel("few-runs", "claude", "v1", "metered", 3, 0, 0.5, 1000, now)...)

	uc := buildRecommendations(rs, map[string]string{}).UseCases[0]
	if uc.ID != "agent-ailang" || uc.Version != "v1" {
		t.Fatalf("first use case = %s on %s, want agent-ailang on v1", uc.ID, uc.Version)
	}
	if uc.Strongest == nil || uc.Strongest.Model != "strong-dear" {
		t.Errorf("strongest = %+v, want strong-dear", uc.Strongest)
	}
	// weak-cheaper is cheaper and faster but 20 points down: it must not win value or speed.
	if uc.Value == nil || uc.Value.Model != "near-cheap" {
		t.Errorf("value = %+v, want near-cheap (cheapest within 5 points)", uc.Value)
	}
	if uc.Fastest == nil || uc.Fastest.Model != "near-cheap" {
		t.Errorf("fastest = %+v, want near-cheap", uc.Fastest)
	}
	for _, c := range uc.Compared {
		if c.Model == "old-release" {
			t.Error("a model measured only on an older release was compared")
		}
	}
	reasons := map[string]string{}
	for _, x := range uc.Excluded {
		reasons[x.Model] = x.Reason
	}
	if reasons["local"] == "" || reasons["few-runs"] == "" {
		t.Errorf("excluded = %v, want local and few-runs listed with reasons", reasons)
	}
}

// A row with no cost label still carries its cost; it must not erase the model's cost.
func TestRecommendationsUnlabelledCostRowKeepsTheModelsBasis(t *testing.T) {
	now := time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)
	rs := recModel("m", "claude", "v1", "list-price-equivalent", 30, 0, 0.01, 1000, now)
	rs[0].CostProvenance = ""
	p := buildRecommendations(rs, map[string]string{}).UseCases[0].Compared[0]
	if p.CostBasis != "list-price-equivalent" || p.CostPerSuccess == nil {
		t.Fatalf("basis %q cost %v, want list-price-equivalent with a cost", p.CostBasis, p.CostPerSuccess)
	}
	if got := *p.CostPerSuccess; got < 0.0099 || got > 0.0101 {
		t.Errorf("cost per success = %v, want 0.01", got)
	}
}

func TestRecommendationsTierFilter(t *testing.T) {
	now := time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)
	rs := recModel("m", "claude", "v1", "metered", 30, 0, 0.01, 1000, now)
	tiers := map[string]string{}
	for i, r := range rs {
		tiers[r.ID] = map[bool]string{true: "core", false: "stretch"}[i < 18]
	}
	for _, uc := range buildRecommendations(rs, tiers).UseCases {
		if uc.ID == "agent-ailang-hard" {
			if len(uc.Compared) != 1 || uc.Compared[0].Runs != 12 {
				t.Errorf("hard use case compared %+v, want 12 stretch runs", uc.Compared)
			}
		}
	}
}
