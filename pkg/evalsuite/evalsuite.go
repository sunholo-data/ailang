package evalsuite

import (
	"time"

	"github.com/sunholo-data/ailang/internal/prompt"
	"github.com/sunholo-data/ailang/pkg/evalsuite/eval_analysis"
	"github.com/sunholo-data/ailang/pkg/evalsuite/eval_harness"
)

// Harness spec and prompt rendering types/functions.
type (
	BenchmarkSpec        = eval_harness.BenchmarkSpec
	AgentBenchmarkConfig = eval_harness.AgentBenchmarkConfig
	RunMetrics           = eval_harness.RunMetrics
)

// LoadSpec parses a benchmark YAML specification file.
func LoadSpec(path string) (*BenchmarkSpec, error) {
	return eval_harness.LoadSpec(path)
}

// GenerateAgentPromptsWithSystemPrompt renders the exact system and user task
// prompt used for agent-mode benchmark runs.
func GenerateAgentPromptsWithSystemPrompt(spec *BenchmarkSpec, cfg AgentBenchmarkConfig, lang, promptVersion, solutionPath string) (string, string, string, error) {
	return eval_harness.GenerateAgentPromptsWithSystemPrompt(spec, cfg, lang, promptVersion, solutionPath)
}

// Analysis, comparison, paired KPI, and chain-summary types/functions.
type (
	BenchmarkResult    = eval_analysis.BenchmarkResult
	DashboardJSON      = eval_analysis.DashboardJSON
	PerformanceMatrix  = eval_analysis.PerformanceMatrix
	ComparisonReport   = eval_analysis.ComparisonReport
	ChainSummaryReader = eval_analysis.ChainSummaryReader
	PairedResult       = eval_analysis.PairedResult
	Pair               = eval_analysis.Pair
	McNemarResult      = eval_analysis.McNemarResult
	Headroom           = eval_analysis.Headroom
	HarnessKPIConfig   = eval_analysis.HarnessKPIConfig
	HarnessKPIDefect   = eval_analysis.HarnessKPIDefect
	HarnessArmSummary  = eval_analysis.HarnessArmSummary
	HarnessKPIReport   = eval_analysis.HarnessKPIReport
)

// Headline KPI keys and default local rotation harness model IDs.
const (
	HeadlineKpiCostPerVerifiedSuccess  = eval_analysis.HeadlineKpiCostPerVerifiedSuccess
	HeadlineKpiMotokoHarnessComparison = eval_analysis.HeadlineKpiMotokoHarnessComparison
	HarnessMotoko                      = eval_analysis.HarnessMotoko
	HarnessPi                          = eval_analysis.HarnessPi
	HarnessOpenCode                    = eval_analysis.HarnessOpenCode
	DefaultLocalMotokoModel            = eval_analysis.DefaultLocalMotokoModel
	DefaultLocalPiModel                = eval_analysis.DefaultLocalPiModel
	DefaultLocalOpenCodeModel          = eval_analysis.DefaultLocalOpenCodeModel
	DefaultHeadroomCeiling             = eval_analysis.DefaultHeadroomCeiling
)

// RegisterChainSummaryReader installs the process-wide ChainSummaryReader
// (wired by ailang-ops for Observatory reads).
func RegisterChainSummaryReader(r ChainSummaryReader) {
	eval_analysis.RegisterChainSummaryReader(r)
}

// LoadResults loads all JSON benchmark result files from dir.
func LoadResults(dir string) ([]*BenchmarkResult, error) {
	return eval_analysis.LoadResults(dir)
}

// LoadResultsFromChain loads benchmark results from a chain ID via the
// registered ChainSummaryReader.
func LoadResultsFromChain(chainID string) ([]*BenchmarkResult, error) {
	return eval_analysis.LoadResultsFromChain(chainID)
}

// LoadResultsFromLatestEvalChain loads benchmark results from the most recent
// eval chain via the registered ChainSummaryReader.
func LoadResultsFromLatestEvalChain() ([]*BenchmarkResult, string, error) {
	return eval_analysis.LoadResultsFromLatestEvalChain()
}

// LoadResultsFromEvalChainsSince loads eval-suite results recorded after `after`
// via the registered ChainSummaryReader.
func LoadResultsFromEvalChainsSince(after time.Time) ([]*BenchmarkResult, error) {
	return eval_analysis.LoadResultsFromEvalChainsSince(after)
}

// AttachHeadlineKpi attaches a JSON-serializable KPI object to dashboard.
func AttachHeadlineKpi(dashboard *DashboardJSON, res any) error {
	return eval_analysis.AttachHeadlineKpi(dashboard, res)
}

// AttachMotokoHarnessKpi attaches a paired cross-harness KPI report to dashboard.
func AttachMotokoHarnessKpi(dashboard *DashboardJSON, res *HarnessKPIReport) error {
	return eval_analysis.AttachMotokoHarnessKpi(dashboard, res)
}

// LocalQwen38HarnessKPIConfig returns the standard local GPU-rotation KPI config.
func LocalQwen38HarnessKPIConfig(since time.Time) HarnessKPIConfig {
	return eval_analysis.LocalQwen38HarnessKPIConfig(since)
}

// LoadAndAnalyzeHarnessKPI loads raw results from dirs and computes the 3-way
// paired cross-harness KPI (motoko vs pi vs opencode).
func LoadAndAnalyzeHarnessKPI(dirs []string, cfg HarnessKPIConfig) (*HarnessKPIReport, error) {
	return eval_analysis.LoadAndAnalyzeHarnessKPI(dirs, cfg)
}

// AnalyzeHarnessKPI computes the 3-way paired cross-harness KPI over loaded rows.
func AnalyzeHarnessKPI(rows []*BenchmarkResult, cfg HarnessKPIConfig) (*HarnessKPIReport, error) {
	return eval_analysis.AnalyzeHarnessKPI(rows, cfg)
}

// FormatHarnessKPI formats a HarnessKPIReport as human-readable Markdown.
func FormatHarnessKPI(rep *HarnessKPIReport) string {
	return eval_analysis.FormatHarnessKPI(rep)
}

// LoadArmForPairing loads one A/B arm directory preserving every trial.
func LoadArmForPairing(dir string) ([]*BenchmarkResult, error) {
	return eval_analysis.LoadArmForPairing(dir)
}

// PairArms performs paired benchmark+lang+trial comparison with McNemar and headroom checks.
func PairArms(on, off []*BenchmarkResult) *PairedResult {
	return eval_analysis.PairArms(on, off)
}

// GenerateMatrix aggregates benchmark results into a PerformanceMatrix.
func GenerateMatrix(results []*BenchmarkResult, version string) (*PerformanceMatrix, error) {
	return eval_analysis.GenerateMatrix(results, version)
}

// Compare computes a ComparisonReport between baseline and newResults.
func Compare(baseline, newResults []*BenchmarkResult, baselineLabel, newLabel string) (*ComparisonReport, error) {
	return eval_analysis.Compare(baseline, newResults, baselineLabel, newLabel)
}

// FormatComparison formats a ComparisonReport as human-readable text.
func FormatComparison(report *ComparisonReport, useColor bool) string {
	return eval_analysis.FormatComparison(report, useColor)
}

// LoadDevToolsPrompt loads the named AILANG devtools prompt version.
func LoadDevToolsPrompt(version string) (string, error) {
	return prompt.DevTools.LoadPrompt(version)
}

// LoadAgentPrompt loads the named AILANG agent coding prompt version.
func LoadAgentPrompt(version string) (string, error) {
	return prompt.Agent.LoadPrompt(version)
}

// FormatJSON formats a PerformanceMatrix as indented JSON.
func FormatJSON(matrix *PerformanceMatrix) (string, error) {
	return eval_analysis.FormatJSON(matrix)
}
