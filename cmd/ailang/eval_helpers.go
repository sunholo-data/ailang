//go:build !ailang_lang

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/sunholo-data/ailang/internal/ai"
	"github.com/sunholo-data/ailang/internal/config"
	"github.com/sunholo-data/ailang/internal/ops/eval_harness"
)

// evalBenchmarkDir is the directory containing benchmark YAML files.
// Set by --benchmark-dir flag; defaults to "benchmarks" (CWD-relative).
var evalBenchmarkDir = "benchmarks"

// evalVerifyFlag enables contract verification during eval.
var evalVerifyFlag bool

// evalVerifyTimeout is the per-function Z3 timeout for contract verification.
var evalVerifyTimeout = eval_harness.DefaultVerifyTimeout

// evalDevtoolsPromptFlag appends the devtools prompt to agent system prompts.
var evalDevtoolsPromptFlag bool

// evalMicroragMode controls AILANG_MICRORAG_ENABLED in subprocess env (M-BRAIN-MICRORAG).
// Default auto: respect inherited environment. on/off force the value.
var evalMicroragMode = eval_harness.MicroragModeAuto

// evalFmtHookMode controls whether the LANDED format_ail.sh PostToolUse fmt hook
// is wired into agent workspaces (M-EVAL-FMT-WEAKMODEL-AB). Default off preserves
// today's behaviour; on is the treatment arm of the fmt A/B.
var evalFmtHookMode = eval_harness.FmtHookModeOff

// discoverBenchmarks finds all .yml files in the benchmark directory
func discoverBenchmarks() []string {
	entries, err := os.ReadDir(evalBenchmarkDir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Warning: Could not read benchmarks directory: %v\n", err)
		return nil
	}

	var benchmarks []string
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		if isBenchmarkMetaFile(entry.Name()) {
			continue
		}
		if strings.HasSuffix(entry.Name(), ".yml") || strings.HasSuffix(entry.Name(), ".yaml") {
			// Remove extension to get benchmark ID
			name := strings.TrimSuffix(entry.Name(), ".yml")
			name = strings.TrimSuffix(name, ".yaml")
			benchmarks = append(benchmarks, name)
		}
	}
	return benchmarks
}

// isBenchmarkMetaFile reports whether a YAML under benchmarks/ is a
// non-spec meta-file (suite-change log, etc.) that the benchmark scanner
// must skip. Keep this list short — prefer renaming over growing it.
func isBenchmarkMetaFile(name string) bool {
	switch name {
	case "events.yml":
		return true
	}
	return false
}

// filterStandardModeBenchmarks drops agent-workspace-only benchmarks from a
// standard-mode scheduling list (M-EVAL-STANDARD-MODE-INPUT-FILES-GAP).
//
// A benchmark setting grade_entrypoint grades the agent's preserved multi-file
// workspace — something standard mode never constructs (its prompt omits
// input_files content and its execution runs a fixed single solution.ail), so
// scheduling it here can only burn API budget on a run that cannot pass and
// bank a misleading compile/runtime failure. Excluded IDs are named on stderr
// rather than dropped silently.
//
// Agent-mode scheduling never passes through here: it requires an explicit
// --benchmarks list (eval_suite.go), which stays unfiltered. Benchmarks whose
// spec cannot be loaded are left in place so the run's own spec load surfaces
// the problem exactly as before.
func filterStandardModeBenchmarks(ids []string) []string {
	var out, excluded []string
	for _, id := range ids {
		spec, err := eval_harness.LoadSpec(filepath.Join(evalBenchmarkDir, id+".yml"))
		if err != nil {
			out = append(out, id)
			continue
		}
		if spec.RequiresAgentWorkspace() {
			excluded = append(excluded, id)
			continue
		}
		out = append(out, id)
	}
	if len(excluded) > 0 {
		fmt.Fprintf(os.Stderr, "%s Excluded %d agent-workspace-only benchmark(s) from standard mode (grade_entrypoint set): %s\n",
			yellow("⚠️"), len(excluded), strings.Join(excluded, ", "))
	}
	return out
}

// parseTierList splits a comma-separated --tier argument and validates each entry
// against eval_harness.ValidTiers. Whitespace is trimmed; empty input returns nil.
func parseTierList(raw string) ([]string, error) {
	if strings.TrimSpace(raw) == "" {
		return nil, nil
	}
	validTiers := map[string]bool{}
	for _, t := range eval_harness.ValidTiers {
		validTiers[t] = true
	}
	var tiers []string
	for _, t := range strings.Split(raw, ",") {
		t = strings.TrimSpace(t)
		if t == "" {
			continue
		}
		if !validTiers[t] {
			return nil, fmt.Errorf("unknown tier %q (valid: %v)", t, eval_harness.ValidTiers)
		}
		tiers = append(tiers, t)
	}
	return tiers, nil
}

// filterBenchmarksByTier narrows a benchmark ID list to those whose YAML tier
// is in `tiers`. Missing tier fields default to "core" (per M1 back-compat
// rule). Benchmarks that fail to load are dropped with a stderr warning.
// benchmarkTier returns the tier declared by benchmark id's spec, or "" when the
// spec cannot be loaded (e.g. a ratings row for a retired benchmark).
func benchmarkTier(id string) string {
	spec, err := eval_harness.LoadSpec(filepath.Join(evalBenchmarkDir, id+".yml"))
	if err != nil {
		return ""
	}
	return spec.Tier
}

func filterBenchmarksByTier(benchmarks []string, tiers []string) []string {
	if len(tiers) == 0 {
		return benchmarks
	}
	keep := map[string]bool{}
	for _, t := range tiers {
		keep[t] = true
	}
	var out []string
	for _, id := range benchmarks {
		specPath := filepath.Join(evalBenchmarkDir, id+".yml")
		spec, err := eval_harness.LoadSpec(specPath)
		if err != nil {
			fmt.Fprintf(os.Stderr, "%s %s: %v\n", yellow("⚠️"), id, err)
			continue
		}
		if keep[spec.Tier] {
			out = append(out, id)
		}
	}
	return out
}

// checkAPIKeys validates that required API keys are set
func checkAPIKeys(models []string) {
	warnings := []string{}

	for _, model := range models {
		switch {
		case strings.Contains(model, "gpt"):
			if config.OpenAIAPIKey() == "" {
				warnings = append(warnings, fmt.Sprintf("%s OPENAI_API_KEY not set (needed for %s)", yellow("⚠️"), model))
			}
		case strings.Contains(model, "claude"):
			// EITHER lane authenticates: a metered API key or an OAuth access
			// token on a Claude subscription. Warning about a missing
			// ANTHROPIC_API_KEY while a perfectly good ANTHROPIC_AUTH_TOKEN is
			// set would be a false alarm — and a stale "key not set" line is
			// exactly what makes a reader conclude the run cannot work.
			if _, err := ai.ResolveAnthropicCredential(); err != nil {
				warnings = append(warnings, fmt.Sprintf("%s no Anthropic credential set — need ANTHROPIC_API_KEY (metered) or ANTHROPIC_AUTH_TOKEN (subscription) for %s", yellow("⚠️"), model))
			}
		case strings.Contains(model, "gemini"):
			if config.GoogleAPIKey() == "" {
				warnings = append(warnings, fmt.Sprintf("%s GOOGLE_API_KEY not set (needed for %s)", yellow("⚠️"), model))
			}
		}
	}

	if len(warnings) > 0 {
		for _, w := range warnings {
			fmt.Println(w)
		}
		fmt.Println()
		fmt.Println("Set API keys to run with real models:")
		fmt.Println("  export OPENAI_API_KEY='sk-...'")
		fmt.Println("  export ANTHROPIC_API_KEY='sk-ant-...'      # metered")
		fmt.Println("  export ANTHROPIC_AUTH_TOKEN='...'          # OR: Claude subscription (OAuth)")
		fmt.Println("  export GOOGLE_API_KEY='...'")
		fmt.Println()
	}
}

// preservedEvalArtifacts are files in the output dir that are RUN METADATA, not
// per-benchmark results, and so must survive cleanResults.
//
// cleanResults globs "*.json", which used to mean "delete everything". That
// silently destroyed cohort_manifest.json: M4a writes it at freeze time (before
// the run loop, so it records the resolved cohort and chain_id) and cleanResults
// runs a few lines later, so the artifact the run had just printed as release
// evidence pointed at a deleted file on every non---skip-existing run.
// summary.json has the same shape (aggregate, not a result) and is listed for the
// same reason.
var preservedEvalArtifacts = map[string]bool{
	cohortManifestFilename: true,
	"summary.json":         true,
}

// cleanResults removes old per-benchmark result files, preserving run metadata.
func cleanResults(outputDir string) {
	// Remove result JSON files but keep directory structure and run metadata
	pattern := filepath.Join(outputDir, "*.json")
	files, _ := filepath.Glob(pattern)
	for _, f := range files {
		if preservedEvalArtifacts[filepath.Base(f)] {
			continue
		}
		_ = os.Remove(f)
	}
}
