package eval_analysis

import (
	"context"
	"fmt"
	"sync"
	"time"
)

// ChainSummaryReader loads eval benchmark results from an external execution
// chain store (e.g., Observatory in ailang-ops). Registered via
// RegisterChainSummaryReader so eval_analysis stays decoupled from
// internal/ops/observatory (M-PLATFORM-SPLIT Phase 3 D8).
type ChainSummaryReader interface {
	LoadResultsFromChain(ctx context.Context, chainID string) ([]*BenchmarkResult, error)
	LoadResultsFromLatestEvalChain(ctx context.Context) ([]*BenchmarkResult, string, error)
	LoadResultsFromEvalChainsSince(ctx context.Context, after time.Time) ([]*BenchmarkResult, error)
}

var (
	chainReaderMu sync.RWMutex
	chainReader   ChainSummaryReader
)

// RegisterChainSummaryReader installs the process-wide ChainSummaryReader
// (typically wired by ailang-ops at init). Passing nil clears the reader.
func RegisterChainSummaryReader(r ChainSummaryReader) {
	chainReaderMu.Lock()
	chainReader = r
	chainReaderMu.Unlock()
}

func currentChainSummaryReader() (ChainSummaryReader, error) {
	chainReaderMu.RLock()
	r := chainReader
	chainReaderMu.RUnlock()
	if r == nil {
		return nil, fmt.Errorf("no chain summary reader registered (observatory chain reads require ailang-ops)")
	}
	return r, nil
}

// LoadResultsFromChain loads all benchmark results from a chain's stages using
// the registered ChainSummaryReader.
func LoadResultsFromChain(chainID string) ([]*BenchmarkResult, error) {
	r, err := currentChainSummaryReader()
	if err != nil {
		return nil, err
	}
	return r.LoadResultsFromChain(context.Background(), chainID)
}

// LoadResultsFromLatestEvalChain finds the most recent eval_suite chain and
// loads its results using the registered ChainSummaryReader.
func LoadResultsFromLatestEvalChain() ([]*BenchmarkResult, string, error) {
	r, err := currentChainSummaryReader()
	if err != nil {
		return nil, "", err
	}
	return r.LoadResultsFromLatestEvalChain(context.Background())
}

// LoadResultsFromEvalChainsSince loads every eval-suite result recorded in a
// chain created after `after` using the registered ChainSummaryReader.
func LoadResultsFromEvalChainsSince(after time.Time) ([]*BenchmarkResult, error) {
	r, err := currentChainSummaryReader()
	if err != nil {
		return nil, err
	}
	return r.LoadResultsFromEvalChainsSince(context.Background(), after)
}
