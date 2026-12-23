package eval_analysis

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/sunholo-data/ailang/pkg/evalsuite/eval_harness"
)

type fakeChainSummaryReader struct {
	byID     map[string][]*BenchmarkResult
	latestID string
}

func (f fakeChainSummaryReader) LoadResultsFromChain(_ context.Context, chainID string) ([]*BenchmarkResult, error) {
	return f.byID[chainID], nil
}

func (f fakeChainSummaryReader) LoadResultsFromLatestEvalChain(_ context.Context) ([]*BenchmarkResult, string, error) {
	return f.byID[f.latestID], f.latestID, nil
}

func (f fakeChainSummaryReader) LoadResultsFromEvalChainsSince(_ context.Context, _ time.Time) ([]*BenchmarkResult, error) {
	return f.byID[f.latestID], nil
}

func TestLoadResultsFromChain_NoReaderFailsLoud(t *testing.T) {
	RegisterChainSummaryReader(nil)
	t.Cleanup(func() { RegisterChainSummaryReader(nil) })

	if _, err := LoadResultsFromChain("chain-1"); err == nil || !strings.Contains(err.Error(), "no chain summary reader registered") {
		t.Fatalf("expected loud error with nil reader, got %v", err)
	}
	if _, _, err := LoadResultsFromLatestEvalChain(); err == nil || !strings.Contains(err.Error(), "no chain summary reader registered") {
		t.Fatalf("expected loud error with nil reader, got %v", err)
	}
	if _, err := LoadResultsFromEvalChainsSince(time.Time{}); err == nil || !strings.Contains(err.Error(), "no chain summary reader registered") {
		t.Fatalf("expected loud error with nil reader, got %v", err)
	}
}

func TestLoadResultsFromChain_DelegatesToRegisteredReader(t *testing.T) {
	want := []*BenchmarkResult{{RunMetrics: eval_harness.RunMetrics{ID: "fizzbuzz", Lang: "ailang", StdoutOk: true}}}
	RegisterChainSummaryReader(fakeChainSummaryReader{
		byID:     map[string][]*BenchmarkResult{"c1": want},
		latestID: "c1",
	})
	t.Cleanup(func() { RegisterChainSummaryReader(nil) })

	got, err := LoadResultsFromChain("c1")
	if err != nil || len(got) != 1 || got[0].ID != "fizzbuzz" {
		t.Fatalf("LoadResultsFromChain = (%v, %v), want fizzbuzz", got, err)
	}
	gotLatest, id, err := LoadResultsFromLatestEvalChain()
	if err != nil || id != "c1" || len(gotLatest) != 1 {
		t.Fatalf("LoadResultsFromLatestEvalChain = (%v, %q, %v), want c1", gotLatest, id, err)
	}
	gotSince, err := LoadResultsFromEvalChainsSince(time.Time{})
	if err != nil || len(gotSince) != 1 {
		t.Fatalf("LoadResultsFromEvalChainsSince = (%v, %v), want 1 result", gotSince, err)
	}
}
