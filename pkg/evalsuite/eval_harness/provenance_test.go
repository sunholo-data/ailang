package eval_harness

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/pkg/executor"
)

// A failed or diagnostic row keeps its provenance (M-PI-HARNESS-UPGRADE M1,
// M-AGENT-AILANG-ONLY-EXECUTION M1): the first A/B row banked on 2026-09-16
// was an executor failure with executor_version and tool_policy both null,
// because the failure builders started from a blank row.
func TestWithProvenance_FailedRowKeepsHarnessAndLane(t *testing.T) {
	res := &executor.Result{Success: false, Error: "pi idle for 3m", ExecutorVersion: "pi@0.85.1", ToolPolicy: []string{"Read", "AilangRun"}, PolicyDigest: "d1", EvalExtras: "none"}
	row := withProvenance(&AgentBenchmarkResult{BenchmarkID: "x", Executor: "pi"}, res)
	if row.ExecutorVersion != "pi@0.85.1" || row.PolicyDigest != "d1" || row.EvalExtras != "none" || !reflect.DeepEqual(row.ToolPolicy, []string{"Read", "AilangRun"}) {
		t.Fatalf("provenance dropped on a failed row: %+v", row)
	}
	if got := withProvenance(&AgentBenchmarkResult{BenchmarkID: "x"}, nil); got.ExecutorVersion != "" {
		t.Fatalf("nil result must leave provenance absent (unmeasured), got %q", got.ExecutorVersion)
	}
}

// A failed row keeps the executor's typed finish reason, and the categoriser
// reads it ahead of the error string. pi reports a token WORK-gate kill as
// FinishThrashAborted; before the reason rode along, the caller saw only
// "token budget exceeded ..." and banked api_error (7 rotation rows, 2026-10-02).
func TestWithProvenance_FailedRowKeepsFinishReasonForCategoriser(t *testing.T) {
	res := &executor.Result{Success: false, FinishReason: executor.FinishThrashAborted,
		Error: "token budget exceeded (3072394 > 3000000) — pi exited with error: signal: killed"}
	row := withProvenance(&AgentBenchmarkResult{BenchmarkID: "x", Executor: "pi"}, res)
	if row.FinishReason != executor.FinishThrashAborted {
		t.Fatalf("finish reason dropped on a failed row: %q", row.FinishReason)
	}
	err := errors.New(`executor "pi" failed for model "ollama-rig/qwen3.8:27b-mxfp8": ` + res.Error)
	if got := CategorizeAgentError(err, row.FinishReason); got != ErrorCategoryThrashAborted {
		t.Fatalf("CategorizeAgentError = %q, want %q", got, ErrorCategoryThrashAborted)
	}
}

// TestWithProvenance_MotokoStep0AndContextLimit pins the boundary between
// executor.Result.ProviderData and AgentBenchmarkResult so motoko main's step-0
// profile, extensions, and context_limit (including observed 0 vs absent nil)
// survive onto both normal and failed/diagnostic rows (Motoko Mission Row 22a).
func TestWithProvenance_MotokoStep0AndContextLimit(t *testing.T) {
	t.Run("observed zero context_limit stays non-nil 0", func(t *testing.T) {
		res := &executor.Result{
			Success: false,
			Error:   "compaction failed",
			ProviderData: map[string]any{
				"resolved_profile":     "cloud",
				"resolved_extensions":  "empty_stop_guard,compaction_ai",
				"context_limit":        0,
				"context_limit_source": "unknown (profile_miss=profile_key_absent, catalogue_miss=catalogue_absent)",
			},
		}
		row := withProvenance(&AgentBenchmarkResult{BenchmarkID: "b1", Executor: "motoko"}, res)
		if row.ResolvedProfile != "cloud" {
			t.Errorf("ResolvedProfile = %q, want %q", row.ResolvedProfile, "cloud")
		}
		if row.ResolvedExtensions != "empty_stop_guard,compaction_ai" {
			t.Errorf("ResolvedExtensions = %q, want %q", row.ResolvedExtensions, "empty_stop_guard,compaction_ai")
		}
		if row.ResolvedContextLimit == nil || *row.ResolvedContextLimit != 0 {
			t.Fatalf("ResolvedContextLimit = %v, want non-nil 0", row.ResolvedContextLimit)
		}
		if !strings.Contains(row.ResolvedContextLimitSource, "profile_key_absent") {
			t.Errorf("ResolvedContextLimitSource = %q, want profile_key_absent", row.ResolvedContextLimitSource)
		}
	})

	t.Run("positive context_limit propagated cleanly", func(t *testing.T) {
		res := &executor.Result{
			ProviderData: map[string]any{
				"context_limit":        262144,
				"context_limit_source": "profile (origin=ollama_microrag)",
			},
		}
		limit, src := resolvedContextLimitFromResult(res)
		if limit == nil || *limit != 262144 {
			t.Fatalf("resolvedContextLimitFromResult limit = %v, want 262144", limit)
		}
		if src != "profile (origin=ollama_microrag)" {
			t.Errorf("resolvedContextLimitFromResult source = %q", src)
		}
	})

	t.Run("absent context_limit stays nil", func(t *testing.T) {
		res := &executor.Result{ProviderData: map[string]any{"system_md": "set"}}
		limit, src := resolvedContextLimitFromResult(res)
		if limit != nil || src != "" {
			t.Fatalf("resolvedContextLimitFromResult = (%v, %q), want (nil, \"\")", limit, src)
		}
	})
}
