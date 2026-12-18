package eval_harness

import (
	"math"
	"testing"

	"github.com/sunholo-data/ailang/internal/modelreg"
)

// Standard-mode rows are priced by bucket: fresh input, cache reads and cache
// writes each at their declared rate (Mark, 2026-12-03). InputTokens is
// cache-INCLUSIVE, so fresh = input - reads - writes.
func TestStandardRunCost_PricesCacheBuckets(t *testing.T) {
	saved := modelreg.GlobalModelsConfig
	t.Cleanup(func() { modelreg.GlobalModelsConfig = saved })
	// Opus 5.5 rates: $4 in, $20 out, $0.20 read, $5 write per 1M.
	modelreg.GlobalModelsConfig = &ModelsConfig{Models: map[string]ModelConfig{
		"opus":    {Pricing: Pricing{InputPer1K: 0.004, OutputPer1K: 0.020, CacheReadPer1K: 0.0002, CacheWritePer1K: 0.005}},
		"nocache": {Pricing: Pricing{InputPer1K: 0.004, OutputPer1K: 0.020}},
	}}

	tests := []struct {
		name                        string
		model                       string
		in, read, write, out, think int
		want                        float64
	}{
		// Cold call: 212 fresh, 36000 written, 594 out + 576 thinking.
		{"cache write priced at write rate", "opus", 36212, 0, 36000, 594, 576, 212*4e-6 + 36000*5e-6 + 1170*20e-6},
		// Warm call: 36000 read from cache.
		{"cache read priced at read rate", "opus", 36212, 36000, 0, 594, 576, 212*4e-6 + 36000*0.2e-6 + 1170*20e-6},
		// No cache activity reproduces the old uncached number exactly.
		{"no cache unchanged", "opus", 36212, 0, 0, 594, 576, 36212*4e-6 + 1170*20e-6},
		// Undeclared cache rates keep the full input rate (the old ceiling).
		{"undeclared rates bill full input", "nocache", 36212, 36000, 0, 594, 576, 36212*4e-6 + 1170*20e-6},
		// A fresh-only producer (input < reads+writes) must not lose tokens.
		{"disjoint producer still priced", "opus", 212, 36000, 0, 594, 576, 212*4e-6 + 36000*0.2e-6 + 1170*20e-6},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := &RunMetrics{Model: tt.model, InputTokens: tt.in, CacheReadInputTokens: tt.read,
				CacheCreationInputTokens: tt.write, OutputTokens: tt.out, ReasonTokens: tt.think}
			if got := standardRunCost(m); math.Abs(got-tt.want) > 1e-9 {
				t.Errorf("cost = %.6f, want %.6f", got, tt.want)
			}
		})
	}
}
