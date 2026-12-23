package cli

import (
	"context"
	"strings"

	"github.com/sunholo-data/ailang/pkg/evalsuite/eval_harness"
	"github.com/sunholo-data/ailang/internal/ops/observatory"
)

// evalTracer is the OpenTelemetry tracer for eval harness instrumentation.
// Declared in eval_suite.go (kept there to avoid init-order issues with the
// suite span that uses it directly).

// SuiteResult captures the result of a single benchmark run in the suite
type SuiteResult struct {
	BenchmarkID string
	Language    string
	Model       string
	Success     bool
	Error       error
	// Validity carries the banked RunMetrics.Validity marker (nil or Valid:true =
	// valid measurement; Valid:false = non-measurement such as mode_incompatible,
	// harness_error, config_mismatch, treatment_unproven). Excluded from suite
	// pass/fail aggregates so unmeasured trials never land as model failures or passes.
	Validity *eval_harness.Validity
}

// IsValid reports whether this trial is a valid measurement that counts toward
// suite pass/fail aggregates. Mirrors eval_harness.RunMetrics.IsValid: nil
// Validity means valid.
func (r SuiteResult) IsValid() bool {
	return r.Validity == nil || r.Validity.Valid
}

// InvalidReason returns Validity.Reason when the result is invalid, or "" when valid.
func (r SuiteResult) InvalidReason() string {
	if r.IsValid() {
		return ""
	}
	if r.Validity.Reason == "" {
		return eval_harness.ReasonHarnessError
	}
	return r.Validity.Reason
}

type trialValiditySinkKey struct{}

// withTrialValiditySink attaches a per-trial Validity sink to ctx so
// runSingleBenchmark and runSingleBenchmarkAgent can report the banked row's
// post-backstop Validity to runBenchmarksParallel without changing
// runSingleBenchmarkFn's signature.
func withTrialValiditySink(ctx context.Context, dst **eval_harness.Validity) context.Context {
	return context.WithValue(ctx, trialValiditySinkKey{}, dst)
}

// recordTrialValidity stores a defensive copy of v into the trial's Validity
// sink on ctx, if one is attached.
func recordTrialValidity(ctx context.Context, v *eval_harness.Validity) {
	if ctx == nil || v == nil {
		return
	}
	dst, ok := ctx.Value(trialValiditySinkKey{}).(**eval_harness.Validity)
	if !ok || dst == nil {
		return
	}
	cp := *v
	*dst = &cp
}

// Job represents a single benchmark task
type Job struct {
	Model     string
	Benchmark string
	Language  string
	Condition string // Experimental condition: "baseline", "contract", "z3_guided", "full", or "" for legacy
	Trial     int    // M-EVAL-OS-LONGITUDINAL Phase 3: 1 = default single-trial; 2+ when --trials N > 1
}

// EvalChainContext holds observatory chain state for agent eval runs.
// When non-nil, benchmark results are stored as chain stages in observatory.db.
type EvalChainContext struct {
	Store   *observatory.Store
	ChainID string
}

// modelSuiteResolvers maps a `--models` SUITE TOKEN to its accessor on
// ModelsConfig. This is the SINGLE source of truth for "which tokens name a
// suite", shared by:
//   - expandModelSuite        — resolves the token to its members
//   - isModelSuiteToken       — records the token in the M4a cohort manifest
//
// One table, so a suite cannot become resolvable but unrecorded in the manifest
// (which would make a frozen cohort's provenance silently incomplete).
var modelSuiteResolvers = map[string]func(*eval_harness.ModelsConfig) []string{
	"agent_suite":        func(c *eval_harness.ModelsConfig) []string { return c.AgentSuite },
	"benchmark_suite":    func(c *eval_harness.ModelsConfig) []string { return c.BenchmarkSuite },
	"extended_suite":     func(c *eval_harness.ModelsConfig) []string { return c.ExtendedSuite },
	"dev_models":         func(c *eval_harness.ModelsConfig) []string { return c.DevModels },
	"ollama_suite":       func(c *eval_harness.ModelsConfig) []string { return c.OllamaSuite },
	"harness_suite":      func(c *eval_harness.ModelsConfig) []string { return c.HarnessSuite },
	"lang_harness_suite": func(c *eval_harness.ModelsConfig) []string { return c.LangHarnessSuite },
}

// isModelSuiteToken reports whether value is a known suite name.
func isModelSuiteToken(value string) bool {
	_, ok := modelSuiteResolvers[strings.TrimSpace(value)]
	return ok
}

// expandModelSuite resolves a --models argument. If the value is a single
// token matching a known suite name (e.g. "agent_suite", "benchmark_suite",
// "extended_suite", "dev_models"), it expands to the composite from
// models.yml. Otherwise the value is split on commas and trimmed.
func expandModelSuite(value string, cfg *eval_harness.ModelsConfig) []string {
	trimmed := strings.TrimSpace(value)
	if cfg != nil && !strings.Contains(trimmed, ",") {
		if resolve, ok := modelSuiteResolvers[trimmed]; ok {
			if members := resolve(cfg); len(members) > 0 {
				return members
			}
		}
	}

	parts := strings.Split(value, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if t := strings.TrimSpace(p); t != "" {
			out = append(out, t)
		}
	}
	return out
}
