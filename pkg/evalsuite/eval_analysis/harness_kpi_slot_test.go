package eval_analysis

import (
	"testing"
	"time"

	"github.com/sunholo-data/ailang/pkg/evalsuite/eval_harness"
)

func TestHarnessKPIMatchesExactSlots(t *testing.T) {
	cfg := LocalQwen4HarnessKPIConfig(time.Time{})
	cfg.IncludePairItems = true
	row := func(model string, seed int64, pass bool) *BenchmarkResult {
		r := makeKPIRow("parse", model, 1, time.Time{}, pass, "", nil)
		r.Seed = seed
		return r
	}
	standard := row(cfg.MotokoModel, 1, true)
	standard.EvalMode = eval_harness.EvalModeStandard
	rows := []*BenchmarkResult{
		row(cfg.MotokoModel, 1, false),
		row(cfg.MotokoModel, 2, true),
		standard,
		row(cfg.PiModel, 1, true),
		row(cfg.OpenCodeModel, 2, false),
	}
	rep, err := AnalyzeHarnessKPI(rows, cfg)
	if err != nil {
		t.Fatal(err)
	}
	if rep.SharedBenchmarks != 0 {
		t.Errorf("no slot common to all three, got %d shared benchmarks", rep.SharedBenchmarks)
	}
	pi, oc := rep.MotokoVsPi, rep.MotokoVsOpenCode
	if len(pi.Pairs) != 1 || pi.Unpaired != 2 || pi.OnlyOffPassed != 1 || pi.OnlyOnPassed != 0 {
		t.Errorf("only pi wins on seed 1 in agent mode, got %+v", pi)
	}
	if len(oc.Pairs) != 1 || oc.Unpaired != 2 || oc.OnlyOnPassed != 1 || oc.OnlyOffPassed != 0 {
		t.Errorf("only motoko wins on seed 2 in agent mode, got %+v", oc)
	}

	// Both seeds now match. Count the benchmark once and preserve both outcomes.
	rows = append(rows, row(cfg.OpenCodeModel, 1, true), row(cfg.PiModel, 2, false))
	rep, err = AnalyzeHarnessKPI(rows, cfg)
	if err != nil {
		t.Fatal(err)
	}
	if rep.SharedBenchmarks != 1 {
		t.Errorf("got %d shared benchmarks, want 1", rep.SharedBenchmarks)
	}
	for _, p := range []*PairedResult{rep.MotokoVsPi, rep.MotokoVsOpenCode} {
		if len(p.Pairs) != 2 || p.Unpaired != 1 || p.OnlyOnPassed != 1 || p.OnlyOffPassed != 1 {
			t.Fatalf("want one win each and one unmatched standard run, got %+v", p)
		}
		if p.Pairs[0].Seed != 1 || p.Pairs[1].Seed != 2 || p.Pairs[0].Mode != eval_harness.EvalModeAgent {
			t.Errorf("missing or out-of-order slot details in %+v", p.Pairs)
		}
	}
}
