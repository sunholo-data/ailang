package eval_analysis

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/sunholo-data/ailang/pkg/evalsuite/eval_harness"
)

// writeResult drops one result JSON into dir.
func writeResult(t *testing.T, dir, name string, r BenchmarkResult) {
	t.Helper()
	data, err := json.Marshal(r)
	if err != nil {
		t.Fatalf("marshal %s: %v", name, err)
	}
	if err := os.WriteFile(filepath.Join(dir, name+".json"), data, 0o644); err != nil {
		t.Fatalf("write %s: %v", name, err)
	}
}

// TestLoadResults_ExcludesInvalidByDefault is the behaviour that makes the
// measurement contract stick: excluding non-measurements must be what you get
// WITHOUT thinking about it. If callers had to opt in, the next analysis
// written in a hurry would silently include the garbage again.
func TestLoadResults_ExcludesInvalidByDefault(t *testing.T) {
	dir := t.TempDir()
	writeResult(t, dir, "legacy", BenchmarkResult{RunMetrics: eval_harness.RunMetrics{ID: "legacy", Lang: "ailang", Model: "m", CompileOk: true, RuntimeOk: true, StdoutOk: true}})
	writeResult(t, dir, "good", BenchmarkResult{RunMetrics: eval_harness.RunMetrics{ID: "good", Lang: "ailang", Model: "m", CompileOk: true, RuntimeOk: true, StdoutOk: true, Validity: eval_harness.MarkValid()}})
	writeResult(t, dir, "dead", BenchmarkResult{RunMetrics: eval_harness.RunMetrics{ID: "dead", Lang: "ailang", Model: "m", Validity: eval_harness.MarkInvalid(eval_harness.ReasonCanaryFailed)}})

	results, err := LoadResults(dir)
	if err != nil {
		t.Fatalf("LoadResults: %v", err)
	}

	if len(results) != 2 {
		ids := []string{}
		for _, r := range results {
			ids = append(ids, r.ID)
		}
		t.Fatalf("LoadResults returned %d rows %v, want 2 (legacy + good); invalid rows must be excluded by default", len(results), ids)
	}
	for _, r := range results {
		if r.ID == "dead" {
			t.Error("canary-failed row must not appear in a default load")
		}
	}
}

// TestLoadResultsIncludingInvalid_OptsBackIn covers the --include-invalid
// escape hatch: the data is quarantined, never deleted, so it must remain
// reachable for anyone investigating the bug itself.
func TestLoadResultsIncludingInvalid_OptsBackIn(t *testing.T) {
	dir := t.TempDir()
	writeResult(t, dir, "good", BenchmarkResult{RunMetrics: eval_harness.RunMetrics{ID: "good", Lang: "ailang", Model: "m", CompileOk: true, RuntimeOk: true, StdoutOk: true}})
	writeResult(t, dir, "dead", BenchmarkResult{RunMetrics: eval_harness.RunMetrics{ID: "dead", Lang: "ailang", Model: "m", Validity: eval_harness.MarkInvalid(eval_harness.ReasonZeroPassAll)}})

	results, err := LoadResultsIncludingInvalid(dir)
	if err != nil {
		t.Fatalf("LoadResultsIncludingInvalid: %v", err)
	}
	if len(results) != 2 {
		t.Fatalf("got %d rows, want both (quarantined data must stay reachable)", len(results))
	}
}

// TestFilterValidResults_DropsModeIncompatibleSkipRow is the aggregation half
// of M-EVAL-STANDARD-MODE-INPUT-FILES-GAP: the dispatch-time guard banks a
// skip row (error_category "skipped_mode_incompatible", Validity invalid with
// reason "mode_incompatible") whenever a grade_entrypoint benchmark reaches
// runSingleBenchmark in standard mode. The model was never invoked, so the row
// is a "we failed to measure the subject" record, not a measurement — it must
// be dropped by FilterValidResults, and therefore by LoadResults, which is what
// eval-elo's fitLang, the confidence-gating ratings, and every capability/success-rate
// statistic load through. The row itself stays on disk (quarantined, never
// deleted) and CountInvalid keeps it inspectable under exactly the banked reason.
func TestFilterValidResults_DropsModeIncompatibleSkipRow(t *testing.T) {
	results := []*BenchmarkResult{
		{RunMetrics: eval_harness.RunMetrics{ID: "good", Lang: "ailang", Model: "m", CompileOk: true, RuntimeOk: true, StdoutOk: true}},
		{
			RunMetrics: eval_harness.RunMetrics{
				ID:            "markdown_reimplement",
				Lang:          "ailang",
				Model:         "m",
				ErrorCategory: "skipped_mode_incompatible",
				Validity:      eval_harness.MarkInvalid(eval_harness.ReasonModeIncompatible),
			},
		},
	}

	filtered := FilterValidResults(results)
	if len(filtered) != 1 || filtered[0].ID != "good" {
		t.Fatalf("FilterValidResults kept %d row(s), want exactly the 1 valid row — mode_incompatible skip rows are not measurements", len(filtered))
	}

	counts := CountInvalid(results)
	if counts[eval_harness.ReasonModeIncompatible] != 1 {
		t.Errorf("CountInvalid[mode_incompatible] = %d, want 1 — the skip row must stay inspectable under the reason the guard banked", counts[eval_harness.ReasonModeIncompatible])
	}
}

// TestLoadResults_LegacyRowsSurvive re-asserts the back-compat guarantee at the
// LOADER level, not just on the struct: a directory of pre-v0.31.0 results must
// load completely.
func TestLoadResults_LegacyRowsSurvive(t *testing.T) {
	dir := t.TempDir()
	for _, id := range []string{"a", "b", "c"} {
		writeResult(t, dir, id, BenchmarkResult{RunMetrics: eval_harness.RunMetrics{ID: id, Lang: "ailang", Model: "m", CompileOk: true, RuntimeOk: true, StdoutOk: true}})
	}

	results, err := LoadResults(dir)
	if err != nil {
		t.Fatalf("LoadResults: %v", err)
	}
	if len(results) != 3 {
		t.Fatalf("got %d legacy rows, want 3 — absent validity must never drop a row", len(results))
	}
}

// --- dedup key semantics (2026-07-29: Trial added to the key) --------------

// TestDedup_PreservesTrials: both trials of a benchmark share
// (model, id, lang, seed, mode). Before Trial joined the key a --trials 2 run
// collapsed to its newest trial per slot, so every multi-trial rate was
// computed from HALF the data. This is the guard against re-breaking it.
func TestDedup_PreservesTrials(t *testing.T) {
	dir := t.TempDir()
	writeResult(t, dir, "t1", BenchmarkResult{RunMetrics: eval_harness.RunMetrics{ID: "bench", Lang: "ailang", Model: "m", Seed: 42, Trial: 1, CompileOk: true, RuntimeOk: true, StdoutOk: true}})
	writeResult(t, dir, "t2", BenchmarkResult{RunMetrics: eval_harness.RunMetrics{ID: "bench", Lang: "ailang", Model: "m", Seed: 42, Trial: 2, CompileOk: true, RuntimeOk: true, StdoutOk: true}})

	results, err := LoadResults(dir)
	if err != nil {
		t.Fatalf("LoadResults: %v", err)
	}
	if len(results) != 2 {
		t.Fatalf("got %d rows, want 2 — both trials are distinct observations, not re-runs", len(results))
	}
}

// TestDedup_StillCollapsesGenuineReruns: the dedup must keep doing its job.
// A repeat of the SAME trial (e.g. a debug run followed by a clean suite run)
// is a re-run, and only the newest should count.
func TestDedup_StillCollapsesGenuineReruns(t *testing.T) {
	dir := t.TempDir()
	older := time.Now().Add(-time.Hour)
	newer := time.Now()
	writeResult(t, dir, "old", BenchmarkResult{RunMetrics: eval_harness.RunMetrics{ID: "bench", Lang: "ailang", Model: "m", Seed: 42, Trial: 1, Timestamp: older}})
	writeResult(t, dir, "new", BenchmarkResult{RunMetrics: eval_harness.RunMetrics{ID: "bench", Lang: "ailang", Model: "m", Seed: 42, Trial: 1, StdoutOk: true, CompileOk: true, RuntimeOk: true, Timestamp: newer}})

	results, err := LoadResults(dir)
	if err != nil {
		t.Fatalf("LoadResults: %v", err)
	}
	if len(results) != 1 {
		t.Fatalf("got %d rows, want 1 — same trial re-run must still collapse", len(results))
	}
	if !results[0].StdoutOk {
		t.Error("dedup kept the OLDER re-run; newest must win")
	}
}

// TestDedup_LegacyRowsUnaffected: pre-trial-field data has Trial=0 across the
// board, so its dedup behaviour must be byte-identical to before.
func TestDedup_LegacyRowsUnaffected(t *testing.T) {
	dir := t.TempDir()
	writeResult(t, dir, "a", BenchmarkResult{RunMetrics: eval_harness.RunMetrics{ID: "bench", Lang: "ailang", Model: "m", Seed: 42, Timestamp: time.Now().Add(-time.Hour)}})
	writeResult(t, dir, "b", BenchmarkResult{RunMetrics: eval_harness.RunMetrics{ID: "bench", Lang: "ailang", Model: "m", Seed: 42, Timestamp: time.Now()}})

	results, err := LoadResults(dir)
	if err != nil {
		t.Fatalf("LoadResults: %v", err)
	}
	if len(results) != 1 {
		t.Fatalf("got %d legacy rows, want 1 — legacy dedup behaviour must be unchanged", len(results))
	}
}

func TestGenerateMatrixExcludesInvalidMeasurements(t *testing.T) {
	invalid := &BenchmarkResult{}
	invalid.Validity = eval_harness.MarkInvalid(eval_harness.ReasonModeIncompatible)
	matrix, err := GenerateMatrix([]*BenchmarkResult{{}, invalid}, "test")
	if err != nil {
		t.Fatal(err)
	}
	if matrix.TotalRuns != 1 {
		t.Errorf("got %d runs, want only the legacy valid row", matrix.TotalRuns)
	}
	if _, err := GenerateMatrixWithBaselines([]*BenchmarkResult{invalid}, "test", nil); err == nil {
		t.Error("expected an empty dataset error for all-invalid input")
	}
}
