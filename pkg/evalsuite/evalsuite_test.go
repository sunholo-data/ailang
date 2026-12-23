package evalsuite_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/sunholo-data/ailang/pkg/evalsuite"
)

type stubChainReader struct {
	results []*evalsuite.BenchmarkResult
	chainID string
}

func (s stubChainReader) LoadResultsFromChain(_ context.Context, _ string) ([]*evalsuite.BenchmarkResult, error) {
	return s.results, nil
}

func (s stubChainReader) LoadResultsFromLatestEvalChain(_ context.Context) ([]*evalsuite.BenchmarkResult, string, error) {
	return s.results, s.chainID, nil
}

func (s stubChainReader) LoadResultsFromEvalChainsSince(_ context.Context, _ time.Time) ([]*evalsuite.BenchmarkResult, error) {
	return s.results, nil
}

func TestChainSummaryReaderRegistration(t *testing.T) {
	evalsuite.RegisterChainSummaryReader(nil)
	t.Cleanup(func() { evalsuite.RegisterChainSummaryReader(nil) })

	if _, err := evalsuite.LoadResultsFromChain("chain-1"); err == nil || !strings.Contains(err.Error(), "no chain summary reader registered") {
		t.Fatalf("expected loud error with nil reader, got %v", err)
	}

	want := []*evalsuite.BenchmarkResult{{RunMetrics: evalsuite.RunMetrics{ID: "fizzbuzz", StdoutOk: true}}}
	evalsuite.RegisterChainSummaryReader(stubChainReader{results: want, chainID: "chain-latest"})

	got, err := evalsuite.LoadResultsFromChain("chain-1")
	if err != nil || len(got) != 1 || got[0].ID != "fizzbuzz" {
		t.Fatalf("LoadResultsFromChain = (%v, %v), want fizzbuzz", got, err)
	}
	gotLatest, id, err := evalsuite.LoadResultsFromLatestEvalChain()
	if err != nil || id != "chain-latest" || len(gotLatest) != 1 {
		t.Fatalf("LoadResultsFromLatestEvalChain = (%v, %q, %v), want chain-latest", gotLatest, id, err)
	}
}

func TestAttachHeadlineKpi(t *testing.T) {
	d := &evalsuite.DashboardJSON{Version: "v1.6.0"}
	if err := evalsuite.AttachHeadlineKpi(d, map[string]any{"available": true, "costPerVerifiedSuccessUsd": 0.25}); err != nil {
		t.Fatalf("AttachHeadlineKpi: %v", err)
	}
	if _, ok := d.HeadlineKpis[evalsuite.HeadlineKpiCostPerVerifiedSuccess]; !ok {
		t.Fatalf("missing %s key in headlineKpis", evalsuite.HeadlineKpiCostPerVerifiedSuccess)
	}
}
