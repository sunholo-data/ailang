package eval_analysis

import (
	"fmt"
	"math"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sunholo-data/ailang/pkg/evalsuite/eval_harness"
)

// TestExportLanguageStats_CountsEveryPass pins that a benchmark's per-language
// success rate is passes/runs, whatever order the results arrive in. A running
// rate with a truncated count lost passes: the public file said 30/57 for
// contract_rle_roundtrip, where the runs themselves held 36/57.
func TestExportLanguageStats_CountsEveryPass(t *testing.T) {
	t.Chdir("../../..") // the exporter reads benchmarks/<id>.yml from the repo root
	patterns := map[string]func(i int) bool{
		"every other passes":    func(i int) bool { return i%2 == 0 },
		"one in three fails":    func(i int) bool { return i%3 != 0 },
		"passes, then a fail":   func(i int) bool { return i != 56 },
		"fails, then passes":    func(i int) bool { return i > 20 },
		"passes in long bursts": func(i int) bool { return i%11 < 7 },
	}
	for name, passes := range patterns {
		t.Run(name, func(t *testing.T) {
			for n := 48; n <= 60; n++ { // the old code first lost a pass at n=48
				var results []*BenchmarkResult
				want := 0
				for i := 0; i < n; i++ {
					ok := passes(i)
					if ok {
						want++
					}
					results = append(results, &BenchmarkResult{RunMetrics: eval_harness.RunMetrics{
						ID: "fizzbuzz", Lang: "ailang", Model: "m", EvalMode: "standard",
						CompileOk: ok, RuntimeOk: ok, StdoutOk: ok, Timestamp: time.Unix(int64(i), 0),
					}})
				}
				matrix, err := GenerateMatrix(results, "v0.test")
				if err != nil {
					t.Fatal(err)
				}
				out := filepath.Join(t.TempDir(), "dashboard.json")
				if _, err := ExportBenchmarkJSON(matrix, nil, results, out); err != nil {
					t.Fatal(err)
				}
				bench := readDashboard(t, out).Benchmarks["fizzbuzz"].(map[string]interface{})
				got := bench["languageStats"].(map[string]interface{})["ailang"].(map[string]interface{})["successRate"].(float64)
				if math.Abs(got*float64(n)-float64(want)) > 1e-9 {
					t.Fatalf("n=%d: successRate %v is %v passes, want %d", n, got, got*float64(n), want)
				}
			}
		})
	}
}

// TestFormatComparison_ShowsEveryPass: same truncation, in the text report.
func TestFormatComparison_ShowsEveryPass(t *testing.T) {
	for n := 1; n <= 120; n++ {
		for k := 0; k <= n; k++ {
			rate := float64(k) / float64(n)
			got := FormatComparison(&ComparisonReport{
				BaselineLabel: "old", NewLabel: "new",
				BaselineSuccessRate: rate, TotalBaselineBench: n,
				NewSuccessRate: rate, TotalNewBench: n,
			}, false)
			if c := strings.Count(got, fmt.Sprintf(" %d/%d ", k, n)); c != 2 {
				t.Fatalf("%d/%d shown %d times, want 2 in:\n%s", k, n, c, got)
			}
		}
	}
}
