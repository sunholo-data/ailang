package eval_analysis

import (
	"context"
	"fmt"
	"sort"
	"time"

	"github.com/sunholo-data/ailang/internal/ops/eval_harness"
	"github.com/sunholo-data/ailang/internal/ops/observatory"
)

// LoadResultsFromChain loads all benchmark results from a chain's stages,
// converting EvalAssessment data into BenchmarkResult format.
// This allows the entire downstream pipeline (GenerateMatrix, ExportBenchmarkJSON,
// FormatComparison) to work unchanged.
func LoadResultsFromChain(chainID string) ([]*BenchmarkResult, error) {
	store, err := observatory.OpenDefaultStore()
	if err != nil {
		return nil, fmt.Errorf("failed to open observatory: %w", err)
	}

	ctx := context.Background()
	stages, err := store.QueryEvalResults(ctx, observatory.EvalQueryOptions{
		ChainID: chainID,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to query eval results: %w", err)
	}

	if len(stages) == 0 {
		return nil, fmt.Errorf("no eval stages found in chain %s", chainID)
	}

	var results []*BenchmarkResult
	for _, stage := range stages {
		if stage.EvalAssessment == nil {
			continue
		}
		results = append(results, stageToResult(stage))
	}

	// Sort by timestamp (newest first)
	sort.Slice(results, func(i, j int) bool {
		return results[i].Timestamp.After(results[j].Timestamp)
	})

	return results, nil
}

// LoadResultsFromLatestEvalChain finds the most recent eval_suite chain
// and loads its results.
func LoadResultsFromLatestEvalChain() ([]*BenchmarkResult, string, error) {
	store, err := observatory.OpenDefaultStore()
	if err != nil {
		return nil, "", fmt.Errorf("failed to open observatory: %w", err)
	}

	ctx := context.Background()
	chains, err := store.ListEvalChains(ctx, 1)
	if err != nil {
		return nil, "", fmt.Errorf("failed to list eval chains: %w", err)
	}
	if len(chains) == 0 {
		return nil, "", fmt.Errorf("no eval chains found")
	}

	chain := chains[0]
	results, err := LoadResultsFromChain(chain.ID)
	if err != nil {
		return nil, "", err
	}

	return results, chain.ID, nil
}

// stageToResult converts a ChainStage with EvalAssessment to a BenchmarkResult.
func stageToResult(stage *observatory.ChainStage) *BenchmarkResult {
	a := stage.EvalAssessment

	timestamp := time.Now()
	if stage.CompletedAt != nil {
		timestamp = *stage.CompletedAt
	} else if stage.StartedAt != nil {
		timestamp = *stage.StartedAt
	}

	return &BenchmarkResult{
		RunMetrics: eval_harness.RunMetrics{
			ID:             a.BenchmarkID,
			Lang:           a.Language,
			Model:          a.Model,
			Executor:       a.Executor,
			Seed:           a.Seed,
			CompileOk:      a.CompileOk,
			RuntimeOk:      a.RuntimeOk,
			StdoutOk:       a.StdoutOk,
			ErrorCategory:  a.ErrorCategory,
			FirstAttemptOk: a.FirstAttemptOk,
			RepairUsed:     a.RepairUsed,
			RepairOk:       a.RepairOk,
			ErrCode:        a.ErrCode,
			PromptVersion:  a.PromptVersion,
			Code:           a.Code,
			Stderr:         a.Stderr,
			Timestamp:      timestamp,
			// Metrics from chain stage (denormalized)
			CostUSD:      stage.Cost,
			InputTokens:  stage.TokensIn,
			OutputTokens: stage.TokensOut,
			TotalTokens:  stage.TokensIn + stage.TokensOut,
			DurationMs:   stage.DurationMs,
			// Agent metrics
			EvalMode:       a.EvalMode,
			AgentTurns:     stage.Turns,
			AgentToolCalls: stage.ToolCalls,
		},
	}
}

// LoadResultsFromEvalChainsSince loads every eval-suite result recorded in a
// chain created after `after`, across all chains and models. It is the
// backfill source for the cloud-rolling bank: cloud placements are run one
// model at a time and land in chains, not in a release baseline directory.
//
// Rows are returned as recorded; callers write them to disk and load them back
// through LoadResultsFromDirs, which drops non-measurements (api_error) and
// keeps the newest result per (model, id, lang, mode) slot.
func LoadResultsFromEvalChainsSince(after time.Time) ([]*BenchmarkResult, error) {
	store, err := observatory.OpenDefaultStore()
	if err != nil {
		return nil, fmt.Errorf("failed to open observatory: %w", err)
	}

	stages, err := store.QueryEvalResults(context.Background(), observatory.EvalQueryOptions{
		SourceRefPrefix: "eval-",
		CreatedAfter:    &after,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to query eval results: %w", err)
	}

	results := make([]*BenchmarkResult, 0, len(stages))
	for _, stage := range stages {
		if stage.EvalAssessment == nil || stage.EvalAssessment.BenchmarkID == "" {
			continue
		}
		results = append(results, stageToResult(stage))
	}
	return results, nil
}
