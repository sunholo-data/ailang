package cli

import (
	"context"
	"fmt"
	"sort"
	"time"

	"github.com/sunholo-data/ailang/internal/ops/observatory"
	"github.com/sunholo-data/ailang/pkg/evalsuite/eval_analysis"
	"github.com/sunholo-data/ailang/pkg/evalsuite/eval_harness"
)

func init() {
	eval_analysis.RegisterChainSummaryReader(observatoryChainSummaryReader{})
}

type observatoryChainSummaryReader struct{}

func (observatoryChainSummaryReader) LoadResultsFromChain(ctx context.Context, chainID string) ([]*eval_analysis.BenchmarkResult, error) {
	store, err := observatory.OpenDefaultStore()
	if err != nil {
		return nil, fmt.Errorf("failed to open observatory: %w", err)
	}
	return loadResultsFromObservatoryStore(ctx, store, chainID)
}

func (observatoryChainSummaryReader) LoadResultsFromLatestEvalChain(ctx context.Context) ([]*eval_analysis.BenchmarkResult, string, error) {
	store, err := observatory.OpenDefaultStore()
	if err != nil {
		return nil, "", fmt.Errorf("failed to open observatory: %w", err)
	}
	chains, err := store.ListEvalChains(ctx, 1)
	if err != nil {
		return nil, "", fmt.Errorf("failed to list eval chains: %w", err)
	}
	if len(chains) == 0 {
		return nil, "", fmt.Errorf("no eval chains found")
	}
	chain := chains[0]
	results, err := loadResultsFromObservatoryStore(ctx, store, chain.ID)
	if err != nil {
		return nil, "", err
	}
	return results, chain.ID, nil
}

func (observatoryChainSummaryReader) LoadResultsFromEvalChainsSince(ctx context.Context, after time.Time) ([]*eval_analysis.BenchmarkResult, error) {
	store, err := observatory.OpenDefaultStore()
	if err != nil {
		return nil, fmt.Errorf("failed to open observatory: %w", err)
	}
	stages, err := store.QueryEvalResults(ctx, observatory.EvalQueryOptions{
		SourceRefPrefix: "eval-",
		CreatedAfter:    &after,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to query eval results: %w", err)
	}
	results := make([]*eval_analysis.BenchmarkResult, 0, len(stages))
	for _, stage := range stages {
		if stage.EvalAssessment == nil || stage.EvalAssessment.BenchmarkID == "" {
			continue
		}
		results = append(results, observatoryStageToEvalResult(stage))
	}
	return results, nil
}

func loadResultsFromObservatoryStore(ctx context.Context, store *observatory.Store, chainID string) ([]*eval_analysis.BenchmarkResult, error) {
	stages, err := store.QueryEvalResults(ctx, observatory.EvalQueryOptions{
		ChainID: chainID,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to query eval results: %w", err)
	}
	if len(stages) == 0 {
		return nil, fmt.Errorf("no eval stages found in chain %s", chainID)
	}
	var results []*eval_analysis.BenchmarkResult
	for _, stage := range stages {
		if stage.EvalAssessment == nil {
			continue
		}
		results = append(results, observatoryStageToEvalResult(stage))
	}
	sort.Slice(results, func(i, j int) bool {
		return results[i].Timestamp.After(results[j].Timestamp)
	})
	return results, nil
}

func observatoryStageToEvalResult(stage *observatory.ChainStage) *eval_analysis.BenchmarkResult {
	a := stage.EvalAssessment

	timestamp := time.Now()
	if stage.CompletedAt != nil {
		timestamp = *stage.CompletedAt
	} else if stage.StartedAt != nil {
		timestamp = *stage.StartedAt
	}

	return &eval_analysis.BenchmarkResult{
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
			CostUSD:        stage.Cost,
			InputTokens:    stage.TokensIn,
			OutputTokens:   stage.TokensOut,
			TotalTokens:    stage.TokensIn + stage.TokensOut,
			DurationMs:     stage.DurationMs,
			EvalMode:       a.EvalMode,
			AgentTurns:     stage.Turns,
			AgentToolCalls: stage.ToolCalls,
		},
	}
}
