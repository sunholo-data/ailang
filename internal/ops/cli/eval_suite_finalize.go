package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/sunholo-data/ailang/pkg/evalsuite/eval_harness"
	"github.com/sunholo-data/ailang/internal/ops/messaging"
	"github.com/sunholo-data/ailang/internal/ops/observatory"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	oteltrace "go.opentelemetry.io/otel/trace"
)

// suiteSummaryParams groups the parameters needed for finalizeSuiteRun.
type suiteSummaryParams struct {
	ctx         context.Context
	results     []SuiteResult
	outputDir   string
	totalRuns   int
	trialsToRun int
	taskID      string
	evalStore   messaging.MessageStore
	evalChain   *EvalChainContext
	suiteSpan   oteltrace.Span
	duration    time.Duration
	// cohortManifest is non-nil only for a --baseline freeze run (M4a-2). Its
	// run_window.completed_at is filled in here, at the end of the run.
	cohortManifest *CohortManifest
}

var (
	completeEvalTaskFn   = completeEvalTask
	broadcastEvalEventFn = func(msg *messaging.InboxMessage) { go broadcastEvalEvent(msg) }
)

// formatInvalidReasons renders a deterministic "reason=count, ..." summary.
func formatInvalidReasons(byReason map[string]int) string {
	keys := make([]string, 0, len(byReason))
	for k := range byReason {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, fmt.Sprintf("%s=%d", k, byReason[k]))
	}
	return strings.Join(parts, ", ")
}

// finalizeSuiteRun reports results, emits completion events, updates Observatory
// chain metrics, and marks the eval task as complete. It is called after
// runBenchmarksParallel returns in the direct (non-queue) execution path.
func finalizeSuiteRun(p suiteSummaryParams) {
	successCount := 0
	failCount := 0
	invalidCount := 0
	invalidByReason := make(map[string]int)
	for _, r := range p.results {
		if !r.IsValid() {
			invalidCount++
			invalidByReason[r.InvalidReason()]++
			continue
		}
		if r.Success {
			successCount++
		} else {
			failCount++
		}
	}
	// ranCount is the valid-measurement denominator: Validity-invalid rows
	// (mode_incompatible, harness_error, config_mismatch, treatment_unproven,
	// etc.) were never valid measurements and must be excluded from every
	// pass/fail aggregate (M-EVAL-STANDARD-MODE-INPUT-FILES-GAP).
	ranCount := successCount + failCount
	passRate := 0.0
	if ranCount > 0 {
		passRate = float64(successCount) / float64(ranCount) * 100
	}
	allModeIncompatible := invalidCount > 0 && invalidByReason[eval_harness.ReasonModeIncompatible] == invalidCount
	harnessAllInvalid := ranCount == 0 && invalidCount > 0 && !allModeIncompatible
	reasonSummary := formatInvalidReasons(invalidByReason)

	// Record suite results on span
	p.suiteSpan.SetAttributes(
		attribute.Int("eval.success_count", successCount),
		attribute.Int("eval.fail_count", failCount),
		attribute.Int("eval.invalid_count", invalidCount),
		attribute.Int64("eval.duration_ms", p.duration.Milliseconds()),
		attribute.Float64("eval.success_rate", passRate),
	)
	switch {
	case failCount > 0:
		p.suiteSpan.SetStatus(codes.Error, fmt.Sprintf("%d/%d runs failed", failCount, ranCount))
	case harnessAllInvalid:
		p.suiteSpan.SetStatus(codes.Error, fmt.Sprintf("0 valid measurements (%d invalid: %s)", invalidCount, reasonSummary))
	case ranCount == 0 && allModeIncompatible:
		p.suiteSpan.SetStatus(codes.Ok, fmt.Sprintf("0 valid measurements (%d mode-incompatible skipped)", invalidCount))
	default:
		p.suiteSpan.SetStatus(codes.Ok, "all benchmarks passed")
	}

	fmt.Println()
	switch {
	case ranCount == 0 && invalidCount == 0:
		// No jobs executed (e.g. --skip-existing skipped every already-banked combo).
		// Not a failure — say so plainly instead of "Success: 0/1 (0.0%)".
		fmt.Printf("%s No new jobs — all combinations already banked (nothing to run)\n", green("✓"))
		fmt.Printf("Duration: %s\n", p.duration.Round(time.Second))
	case ranCount == 0 && allModeIncompatible:
		fmt.Printf("%s No valid measurements — %d skipped (%s)\n", yellow("⊘"), invalidCount, reasonSummary)
		fmt.Printf("Duration: %s\n", p.duration.Round(time.Second))
	case ranCount == 0:
		fmt.Printf("%s No valid measurements — %d invalid (%s)\n", red("✗"), invalidCount, reasonSummary)
		fmt.Printf("Duration: %s\n", p.duration.Round(time.Second))
	default:
		fmt.Printf("%s Benchmark suite complete!\n", green("✓"))
		fmt.Printf("Duration: %s\n", p.duration.Round(time.Second))
		fmt.Printf("Success: %d/%d (%.1f%%)\n", successCount, ranCount, passRate)
		fmt.Printf("Failed:  %d/%d\n", failCount, ranCount)
		if invalidCount > 0 {
			fmt.Printf("Invalid: %d excluded (%s)\n", invalidCount, reasonSummary)
		}
	}
	fmt.Println()

	// Cost tally, split by whether the dollars were actually charged. A single
	// grand total would be misleading here: agent-mode codex and claude run on
	// subscriptions, so their cost_usd is real arithmetic over real tokens that
	// nobody paid. Best-effort — a cost report must never fail a completed run.
	if tally, err := eval_harness.TallyCosts(p.outputDir); err == nil {
		if s := tally.Format(); s != "" {
			fmt.Print(s)
			fmt.Println()
		}
	}

	// M-EVAL-OS-LONGITUDINAL Phase 3: write summary.json that aggregates
	// per-(benchmark, model, lang, condition) pass rate and token distribution
	// across trials. Required for Phase 4 candidates command + Phase 5
	// publication. Best-effort — log on error but don't fail the suite.
	if rs, err := eval_harness.SummarizeRotation(p.outputDir); err != nil {
		fmt.Printf("Note: failed to write summary.json: %v\n", err)
	} else if p.trialsToRun > 1 {
		fmt.Printf("Summary: aggregated %d result files into %s/summary.json\n",
			rs.TotalResultFiles, p.outputDir)
	}

	// M4a-2: close out the frozen cohort's run window. Best-effort but NEVER
	// silent — the inverse of the freeze-time write, which is fatal. By this point
	// a metered run has completed and must not be discarded over a manifest
	// rewrite, but a reviewer must still be told the artifact is incomplete.
	if p.cohortManifest != nil {
		if path, err := finalizeCohortManifest(p.outputDir, p.cohortManifest, time.Now()); err != nil {
			fmt.Printf("Note: failed to close out the cohort manifest run window: %v\n", err)
			fmt.Printf("      The frozen cohort ran; its manifest is missing run_window.completed_at.\n")
		} else {
			fmt.Printf("Cohort: %s (hash %s)\n", p.cohortManifest.BaselineID, p.cohortManifest.CohortHash)
			fmt.Printf("  - Manifest: %s\n", path)
			fmt.Printf("  - KPI:      ailang chains stats --cost-per-verified-success --baseline %s --json --strict\n",
				p.cohortManifest.BaselineID)
		}
	}

	fmt.Println("Results:")
	fmt.Printf("  - JSON: %s/*.json\n", p.outputDir)
	fmt.Println()
	fmt.Println("Next steps:")
	fmt.Printf("  ailang eval-summary %s\n", p.outputDir)
	fmt.Printf("  ailang eval-matrix %s v0.3.0\n", p.outputDir)

	// Create "Suite Completed" message for event queue visibility.
	if p.evalStore != nil {
		// ranCount is the number of VALID measurements (successCount+failCount).
		// Validity-invalid rows are never counted in failed/total/success_rate, and
		// any excluded invalid rows are disclosed via invalid_excluded/invalid_reasons.
		// When ranCount==0:
		//   - invalidCount==0: --skip-existing skipped every already-banked combo ("no-op")
		//   - allModeIncompatible: direct --benchmarks hit mode guards ("skipped", no fake pass rate)
		//   - harnessAllInvalid: every trial failed to measure ("invalid", fail loudly, no fake pass rate)
		var status, title string
		var completePayload map[string]interface{}
		switch {
		case ranCount == 0 && invalidCount == 0:
			status = "no-op"
			title = "Eval Suite: no new jobs (all skipped — already banked)"
			completePayload = map[string]interface{}{
				"task_id":      p.taskID,
				"status":       status,
				"success":      0,
				"failed":       0,
				"total":        0,
				"skipped":      true,
				"duration_sec": p.duration.Seconds(),
			}
		case ranCount == 0 && allModeIncompatible:
			status = "skipped"
			title = fmt.Sprintf("Eval Suite skipped: 0 valid measurements (%d mode-incompatible excluded)", invalidCount)
			completePayload = map[string]interface{}{
				"task_id":          p.taskID,
				"status":           status,
				"success":          0,
				"failed":           0,
				"total":            0,
				"skipped":          true,
				"invalid_excluded": invalidCount,
				"invalid_reasons":  invalidByReason,
				"duration_sec":     p.duration.Seconds(),
			}
		case ranCount == 0:
			status = "invalid"
			title = fmt.Sprintf("Eval Suite invalid: 0 valid measurements (%d invalid excluded: %s)", invalidCount, reasonSummary)
			completePayload = map[string]interface{}{
				"task_id":          p.taskID,
				"status":           status,
				"success":          0,
				"failed":           0,
				"total":            0,
				"invalid_excluded": invalidCount,
				"invalid_reasons":  invalidByReason,
				"duration_sec":     p.duration.Seconds(),
			}
		default:
			status = "completed"
			if failCount > 0 {
				status = "partial"
			}
			if invalidCount > 0 {
				title = fmt.Sprintf("Eval Suite %s: %d/%d passed (%.1f%%, %d invalid excluded)", status, successCount, ranCount, passRate, invalidCount)
			} else {
				title = fmt.Sprintf("Eval Suite %s: %d/%d passed (%.1f%%)", status, successCount, ranCount, passRate)
			}
			completePayload = map[string]interface{}{
				"task_id":      p.taskID,
				"success":      successCount,
				"failed":       failCount,
				"total":        ranCount,
				"duration_sec": p.duration.Seconds(),
				"success_rate": passRate,
			}
			if invalidCount > 0 {
				completePayload["invalid_excluded"] = invalidCount
				completePayload["invalid_reasons"] = invalidByReason
			}
		}
		payloadBytes, _ := json.Marshal(completePayload)

		completeMsg := &messaging.InboxMessage{
			FromAgent:     "eval-suite",
			ToInbox:       "controlplane",
			MessageType:   messaging.InboxTypeNotification,
			Title:         title,
			Payload:       string(payloadBytes),
			Category:      "eval",
			CorrelationID: p.taskID,
		}
		if err := p.evalStore.InsertInboxMessageWithContext(p.ctx, completeMsg); err == nil {
			// Broadcast to dashboard via HTTP (non-blocking)
			broadcastEvalEventFn(completeMsg)
			// Emit span so event appears in ExecHierarchy (Milestone 12)
			emitEventSpan(p.ctx, "suite_completed", p.taskID, completeMsg)
		}
	}

	// Update task status: a suite with 0 valid failures succeeded unless every
	// trial died in the harness without producing a single valid measurement.
	suiteSucceeded := failCount == 0 && !harnessAllInvalid
	completeEvalTaskFn(p.taskID, suiteSucceeded)

	// M-EVAL-CHAINS: Finalize chain status and roll up metrics from stages
	if p.evalChain != nil {
		// Mixed valid results still mark the chain "completed" (stage assessments
		// carry the per-benchmark failures); 0 valid passes with valid failures
		// or 100% harness-invalid rows mark the chain "failed".
		chainStatus := observatory.ChainStatusCompleted
		if !suiteSucceeded && successCount == 0 {
			chainStatus = observatory.ChainStatusFailed
		}
		if err := p.evalChain.Store.UpdateChainStatus(p.ctx, p.evalChain.ChainID, chainStatus); err != nil {
			fmt.Fprintf(os.Stderr, "Warning: failed to update eval chain status: %v\n", err)
		}

		// Roll up cost/tokens/turns from stages to chain
		stages, stageErr := p.evalChain.Store.GetChainStages(p.ctx, p.evalChain.ChainID, observatory.ChainReadOptions{})
		if stageErr == nil {
			var totalCost float64
			var totalTokens, totalTurns int
			for _, st := range stages {
				totalCost += st.Cost
				totalTokens += st.TokensIn + st.TokensOut
				totalTurns += st.Turns
			}
			_ = p.evalChain.Store.UpdateChainMetrics(p.ctx, p.evalChain.ChainID, totalCost, totalTokens, totalTurns)
		}

		fmt.Printf("  Chain: ailang chains view %s\n", p.evalChain.ChainID[:8])
	}
}
