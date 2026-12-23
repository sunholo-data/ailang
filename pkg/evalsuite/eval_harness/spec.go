package eval_harness

import (
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/sunholo-data/ailang/internal/ops/executor"
	"github.com/sunholo-data/ailang/pkg/evalsuite/eval_harness/langreg"
	"gopkg.in/yaml.v3"
)

// unknownTagWarner is the writer used for unknown-tag warnings.
// Package-level so tests can capture warnings by swapping it.
var unknownTagWarner io.Writer = os.Stderr

// BenchmarkSpec defines a single benchmark task
type BenchmarkSpec struct {
	ID           string            `yaml:"id"`
	Description  string            `yaml:"description"`
	Languages    []string          `yaml:"languages"`
	Entrypoint   string            `yaml:"entrypoint"`
	Caps         []string          `yaml:"caps"`
	Prompt       string            `yaml:"prompt"`        // Inline prompt text (language-agnostic)
	PromptFiles  map[string]string `yaml:"prompt_files"`  // Language-specific prompt files: {ailang: "prompts/v0.3.0.md"}
	TaskPrompt   string            `yaml:"task_prompt"`   // Task-specific prompt appended after base prompt
	ContractSpec string            `yaml:"contract_spec"` // Optional: AILANG contract specification for Z3 verification
	Z3Hints      string            `yaml:"z3_hints"`      // Optional: Pre-computed Z3 counterexample descriptions for known traps
	ExpectedOut  string            `yaml:"expected_stdout"`
	Difficulty   string            `yaml:"difficulty"`
	ExpectedGain string            `yaml:"expected_gain"`
	Timeout      int               `yaml:"timeout"` // Agent timeout in seconds (default: 60)

	// Test infrastructure: stdin, CLI args, and input files
	Stdin      string            `yaml:"stdin,omitempty"`       // Stdin data to pipe to the program
	CliArgs    []string          `yaml:"cli_args,omitempty"`    // CLI arguments to pass after the script
	InputFiles map[string]string `yaml:"input_files,omitempty"` // Files to create in workspace: {filename: content}

	// AgentEnv: extra env vars exported to the agent CLI subprocess (agent mode only).
	// Lets a multi-file/reimplement benchmark drive harness features the standard
	// single-file suite doesn't use — e.g. MOTOKO_AST_AUTOREAD / MOTOKO_AST_READ_FULL
	// (serve dependency modules as compact interfaces) and SYSTEM_MD (point at a seeded
	// reference file). Values support ${WORKSPACE} expansion to the agent's workspace root.
	AgentEnv map[string]string `yaml:"agent_env,omitempty"`

	// M-EVAL-RELIABLE-GRADING: workspace grading for multi-file reimplement benchmarks.
	// When GradeEntrypoint is set (agent mode, ailang), the harness grades the agent's
	// PRESERVED workspace by running this probe file (e.g. "main.ail") against the modules
	// the agent implemented — instead of re-stubbing a fresh workspace and running solution.ail
	// in isolation (which discards the agent's implementation). SolutionFiles are the file(s)
	// the agent implements (e.g. the stubbed parser); they keep the agent's version at grade
	// time while every other input_file is re-seeded to its canonical form (so the probe and
	// fixed deps can't be tampered with). Unset → legacy single-file solution.ail grading.
	//
	// M-EVAL-STANDARD-MODE-INPUT-FILES-GAP: setting grade_entrypoint implies the
	// benchmark is AGENT-MODE-ONLY. Standard mode never honours it — the standard
	// prompt never includes input_files content, and execution always runs a fixed
	// single solution.ail — so such benchmarks are excluded from standard-mode
	// scheduling and, if forced through anyway, short-circuited at dispatch.
	// See RequiresAgentWorkspace below.
	GradeEntrypoint string `yaml:"grade_entrypoint,omitempty"`
	// GradeCmd runs an external grader command (agent mode only) against the preserved
	// workspace after re-seeding every input_file except solution_files. Supports
	// ${WORKSPACE} and ${LANG} expansion in arguments. Exit code 0 = pass (plus
	// expected_stdout check when set). Enables third-party blind gates (e.g. Tessera).
	GradeCmd      []string `yaml:"grade_cmd,omitempty"`
	SolutionFiles []string `yaml:"solution_files,omitempty"`

	// M-EVAL-NETWORK-MOCK-FIXTURE: when true, the harness runs the solution with
	// --net-allow-http and --net-allow-localhost so generated code can reach the
	// local deterministic HTTP mock (see httpmock.go). Required because AILANG's Net
	// effect blocks plain http:// and loopback (SSRF protection) by default.
	NetAllowLocalhost bool `yaml:"net_allow_localhost,omitempty"`

	// Eval suite classification (M-EVAL-SUITE-PREP, v0.14.0)
	Tier string   `yaml:"tier,omitempty"` // One of: smoke|core|stretch|frontier|vision|experimental. Missing defaults to "core".
	Tags []string `yaml:"tags,omitempty"` // 1-3 tags from ValidTagTaxonomy. May be empty during migration.

	// Optional source-level constraints checked BEFORE execution (standard mode).
	// Unlocks constrained-construction benchmarks — see source_constraints.go.
	SourceConstraints *SourceConstraints `yaml:"source_constraints,omitempty"`

	// Grading mode. "" (default) compares stdout against expected_stdout.
	// "quine": stdout must equal the SUBMITTED SOURCE itself (both sides
	// normalized: LF endings, trailing newlines stripped) — no fixed
	// expected_stdout can grade a quine. Standard (0-shot) mode only.
	// "prefix_line": STRUCTURAL grading for outputs that mix fixed lines with a
	// free-text line whose CONTENT must not be graded verbatim (fixes the
	// decision_block_capture anti-pattern — grading a justification sentence by
	// exact string match measures verbatim copying, not capability). Each line
	// of expected_stdout is matched exactly EXCEPT a line of the form
	// "PREFIX: " (an all-caps token, colon, single space, then END-OF-LINE — an
	// empty placeholder), which instead requires the actual output to contain a
	// line "PREFIX: <non-empty>". The fixed lines still grade exactly; only the
	// placeholder line is graded structurally. See GradeStdout.
	Grading string `yaml:"grading,omitempty"`

	// M-EVAL-HIDDEN-TESTS: held-out tests, graded after the visible test passes and
	// never rendered into a prompt or workspace (expected_stdout IS rendered, so it
	// is a sample, not an oracle). HiddenTestsDir is relative to the spec file and
	// holds <name>.in / <name>.out pairs; LoadSpec fills HiddenTests from it.
	HiddenTestsDir string       `yaml:"hidden_tests_dir,omitempty"`
	HiddenTests    []HiddenTest `yaml:"-"`

	// ExecTimeout (seconds) bounds each execution of the candidate in EVERY lane —
	// standard mode's --timeout and agent mode's per-language validation limits
	// alike — so a perf-sensitive benchmark has one declared budget for every
	// language. 0 = each lane's default.
	ExecTimeout int `yaml:"exec_timeout,omitempty"`
}

// RequiresAgentWorkspace reports whether this benchmark can only be graded in
// agent mode: a grade_entrypoint benchmark grades the agent's preserved
// multi-file workspace, which standard mode never constructs (its prompt omits
// input_files content and its execution runs a fixed single solution.ail).
// Scheduling (standard-mode auto-discovery) and dispatch (runSingleBenchmark's
// standard-mode path) both test this predicate to keep such benchmarks out of
// standard mode — see the GradeEntrypoint doc comment above.
// (M-EVAL-STANDARD-MODE-INPUT-FILES-GAP.)
func (s *BenchmarkSpec) RequiresAgentWorkspace() bool {
	return s.GradeEntrypoint != "" || len(s.GradeCmd) > 0
}

// ValidTiers lists the allowed values for BenchmarkSpec.Tier.
// Tier structure is defined in design_docs/planned/v0_13_0/m-benchmark-suite-tiers.md.
// "frontier" (added M-EVAL-FRONTIER-TIER, v0.29.0) sits above stretch on the
// difficulty ladder: frontier-defeating benchmarks where at least one frontier
// model fails — they exist to keep the suite discriminating at the top end.
// "experimental" is reserved for diagnostic-purpose probes (expected_gain: "diagnostic")
// that measure language gaps rather than score language capability — they are excluded
// from the smoke/core/stretch/vision/frontier distribution targets.
// "long-frontier" (2026-10-06) holds benchmarks whose agent runs routinely exceed
// the 1h wall clock on local models — they bought timeouts, not signal, in the
// unattended rotation. No scheduled job lists the tier, so they run only when an
// attended eval asks for them by tier or by name.
var ValidTiers = []string{"smoke", "core", "stretch", "frontier", TierLongFrontier, "vision", "experimental"}

// TierLongFrontier is the attended-only tier. Tier-filtered jobs exclude it by not
// listing it; automatic selection that ignores tiers (--benchmarks-by-confidence)
// must skip it explicitly.
const TierLongFrontier = "long-frontier"

// ValidTagTaxonomy lists the 12-tag taxonomy for BenchmarkSpec.Tags.
// Tag definitions are in design_docs/planned/v0_13_0/m-eval-category-analysis.md §Component 1.
var ValidTagTaxonomy = []string{
	"adt_pattern_match", // ADT construction + pattern matching
	"recursion",         // Recursive algorithms, tree traversal
	"effects_io",        // IO, FS, environment effects
	"contracts",         // requires/ensures, invariant checking
	"data_transform",    // JSON, CSV, config parsing/encoding
	"records",           // Record creation, update, access
	"functional",        // HOFs, fold, pipeline, lambda
	"type_safety",       // Type-level correctness, unification
	"string_algo",       // String processing, encoding
	"state_machine",     // Stateful computation, threading
	"algorithmic",       // General algorithms, sorting, search
	"error_handling",    // Option types, Result, error recovery
}

// defaultTier is returned when a benchmark YAML omits the tier field.
// Back-compat per m-benchmark-suite-tiers.md §Implementation Plan Phase 1.
const defaultTier = "core"

// isValidTier reports whether t is one of ValidTiers.
func isValidTier(t string) bool {
	for _, v := range ValidTiers {
		if v == t {
			return true
		}
	}
	return false
}

// isKnownTag reports whether tag is in ValidTagTaxonomy.
func isKnownTag(tag string) bool {
	for _, v := range ValidTagTaxonomy {
		if v == tag {
			return true
		}
	}
	return false
}

// LoadSpec loads a benchmark spec from a YAML file
func LoadSpec(path string) (*BenchmarkSpec, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("failed to read spec file: %w", err)
	}

	var spec BenchmarkSpec
	if err := yaml.Unmarshal(data, &spec); err != nil {
		return nil, fmt.Errorf("failed to parse YAML: %w", err)
	}

	// Validate required fields
	if spec.ID == "" {
		return nil, fmt.Errorf("spec missing required field: id")
	}
	if len(spec.Languages) == 0 {
		return nil, fmt.Errorf("spec missing required field: languages")
	}

	// Tier + Tags validation (M-EVAL-SUITE-PREP)
	if spec.Tier == "" {
		spec.Tier = defaultTier
	} else if !isValidTier(spec.Tier) {
		return nil, fmt.Errorf("spec %q: invalid tier %q (must be one of %v)", spec.ID, spec.Tier, ValidTiers)
	}
	// Tag-count cap: standard benchmarks limited to 1-3 canonical taxonomy tags.
	// Experimental-tier diagnostic probes are exempt — they carry extra meta-tags
	// (e.g. "programbench_probe", "argv", "fs_read") that aren't in the canonical
	// 12-tag taxonomy but identify probe semantics. Cap is loosened to 5 for these,
	// still bounded to prevent unbounded tag sprawl.
	maxTags := 3
	if spec.Tier == "experimental" {
		maxTags = 5
	}
	if len(spec.Tags) > maxTags {
		return nil, fmt.Errorf("spec %q: too many tags (%d); max %d per benchmark", spec.ID, len(spec.Tags), maxTags)
	}
	for _, tag := range spec.Tags {
		if !isKnownTag(tag) {
			fmt.Fprintf(unknownTagWarner, "warning: benchmark %q uses unknown tag %q (not in ValidTagTaxonomy)\n", spec.ID, tag)
		}
	}

	// No backward compatibility - benchmarks must use prompt_files

	// Note: We don't load prompts here anymore - they're loaded per-language in PromptForLanguage()
	// This allows each language to have its own base prompt file

	if spec.SourceConstraints != nil {
		if err := spec.SourceConstraints.Validate(); err != nil {
			return nil, fmt.Errorf("spec %q: %w", spec.ID, err)
		}
	}

	// agent_env is semi-trusted data that reaches the agent child with the
	// highest env precedence; refuse loader/routing/harness names at load
	// time with the same verdict the executor's env builder enforces.
	if err := executor.ValidateExtraEnv(spec.AgentEnv); err != nil {
		return nil, fmt.Errorf("spec %q: agent_env: %w", spec.ID, err)
	}

	if spec.Grading != "" && spec.Grading != "quine" && spec.Grading != "prefix_line" {
		return nil, fmt.Errorf("spec %q: invalid grading %q (must be empty, \"quine\", or \"prefix_line\")", spec.ID, spec.Grading)
	}

	if spec.ExecTimeout < 0 {
		return nil, fmt.Errorf("spec %q: exec_timeout must be >= 0, got %d", spec.ID, spec.ExecTimeout)
	}
	if spec.HiddenTestsDir != "" {
		// A quine has no fixed expected output, and the multi-file probe grades a
		// harness-owned entrypoint: neither has a stdin/stdout pair to hold out.
		if spec.Grading == "quine" || spec.GradeEntrypoint != "" {
			return nil, fmt.Errorf("spec %q: hidden_tests_dir cannot be combined with grading: quine or grade_entrypoint", spec.ID)
		}
		if err := loadHiddenTests(&spec, filepath.Dir(path)); err != nil {
			return nil, fmt.Errorf("spec %q: %w", spec.ID, err)
		}
	}

	return &spec, nil
}

// SupportsLanguage checks if the benchmark supports a given language
func (s *BenchmarkSpec) SupportsLanguage(lang string) bool {
	for _, l := range s.Languages {
		if l == lang {
			return true
		}
	}
	return false
}

// PromptForLanguage returns the prompt with language-specific base prompt + task prompt.
//
// Defined as the concatenation of PromptPartsForLanguage so the split form and
// the joined form cannot drift: any change to prompt assembly lands in one
// place. Callers that want prompt caching should use the parts version and pass
// the base as ai.Request.CachedPrefix (M-ANTHROPIC-CACHE-HIT-RATE).
func (s *BenchmarkSpec) PromptForLanguage(lang string) string {
	base, task := s.PromptPartsForLanguage(lang)
	return base + task
}

// PromptPartsForLanguage returns the prompt split at the boundary between the
// stable teaching prompt and the per-benchmark task.
//
// The split point matters: the base is identical across every benchmark for a
// given language (~16K tokens for AILANG), while the task differs per
// benchmark. That is exactly the shape prompt caching needs — a long stable
// prefix followed by a short volatile suffix. Concatenating base+task must
// reproduce PromptForLanguage byte-for-byte, which is what keeps eval baselines
// comparable across the caching change.
func (s *BenchmarkSpec) PromptPartsForLanguage(lang string) (base, task string) {
	var basePrompt string
	var taskDescription string

	// For AILANG: ALWAYS use teaching prompt as base, treat s.Prompt as task description
	// This ensures the model always has AILANG syntax reference
	if lang == "ailang" {
		// Always load the teaching prompt for AILANG
		basePrompt = getDefaultPrompt("ailang")

		// The inline prompt field is the task description for AILANG
		if s.TaskPrompt != "" {
			taskDescription = s.TaskPrompt
		} else if s.Prompt != "" {
			taskDescription = s.Prompt
		}
	} else {
		// For other languages: use the FULL teaching prompt as base (same shape
		// as AILANG), and the benchmark's prompt field as the task description.
		//
		// Before 2026-05-21, this path only used the short DefaultPrompt() — which
		// silently worked for Python/MoonBit (LLM has training data) but broke
		// completely for peer languages outside the model's training set (Aver,
		// Vera, etc.). The harness must deliver the full teaching prompt for
		// every language uniformly, since "the LLM has prior knowledge of X"
		// is the variable being measured, not a precondition we can rely on.

		// 1. Explicit PromptFiles override (per-language file path on the spec).
		if s.PromptFiles != nil {
			if promptFile, ok := s.PromptFiles[lang]; ok {
				data, err := os.ReadFile(promptFile)
				if err == nil {
					basePrompt = string(data)
				}
			}
		}

		// 2. Load full teaching prompt via the language registry (the same path
		//    AILANG uses via getDefaultPrompt("ailang") -> langreg ->
		//    LoadSyntaxRef -> prompts/<lang>.md).
		if basePrompt == "" {
			if l, err := langreg.Get(lang); err == nil {
				content, _, refErr := l.LoadSyntaxRef("")
				if refErr == nil && content != "" {
					basePrompt = content
				}
			}
		}

		// 3. Final fallback: short DefaultPrompt() (~30 tokens). Last resort
		//    only — every supported language should reach step 2.
		if basePrompt == "" {
			basePrompt = getDefaultPrompt(lang)
		}

		// The inline prompt field is the task description (same as AILANG path)
		if s.TaskPrompt != "" {
			taskDescription = s.TaskPrompt
		} else if s.Prompt != "" {
			taskDescription = s.Prompt
		}
	}

	// Build the task section separately from the base so the two can be handed
	// to a provider as a cacheable prefix + volatile suffix. Joined, they are
	// byte-identical to the pre-split single string.
	taskSection := ""
	if taskDescription != "" {
		taskSection = "\n\n## Task\n\n" + taskDescription
	}

	// Normalize language names for <LANG> placeholder
	langName := lang
	if l, err := langreg.Get(lang); err == nil {
		langName = l.DisplayName()
	}

	// Replace <LANG> placeholder in BOTH parts. Doing it per-part rather than on
	// the joined string is equivalent here because the placeholder never spans
	// the boundary — the boundary is a literal "\n\n## Task\n\n" we just built.
	return substituteRuntimePlaceholders(replaceAll(basePrompt, "<LANG>", langName)),
		substituteRuntimePlaceholders(replaceAll(taskSection, "<LANG>", langName))
}

// getDefaultPrompt returns a minimal default prompt for a language
func getDefaultPrompt(lang string) string {
	l, err := langreg.Get(lang)
	if err != nil {
		return "Write clean, idiomatic code in the specified language."
	}
	return l.DefaultPrompt()
}

// FormatContractSpec returns a formatted contract specification block for prompt injection.
// When verify is true and the spec has a ContractSpec, returns a formatted block.
// Otherwise returns empty string (backward compatible).
func (s *BenchmarkSpec) FormatContractSpec(verify bool) string {
	if !verify || s.ContractSpec == "" {
		return ""
	}
	return fmt.Sprintf(`FORMAL SPECIFICATION (your solution MUST satisfy these contracts):
`+"```ailang"+`
%s
`+"```"+`
Run `+"`ailang ai-check solution.ail`"+` to verify your solution against these contracts.`, s.ContractSpec)
}

// FormatZ3Hints returns a formatted Z3 hints block for prompt injection.
// Only returns content when the spec has Z3Hints defined.
func (s *BenchmarkSpec) FormatZ3Hints() string {
	if s.Z3Hints == "" {
		return ""
	}
	return fmt.Sprintf(`KNOWN EDGE CASES (from formal verification analysis):

%s

These describe traps that a naive implementation would fall into.
Design your solution to handle these cases correctly from the start.`, s.Z3Hints)
}

// EvalCondition represents a named experimental condition that controls
// what information is included in the LLM prompt. Conditions are treated
// like languages — each creates a separate evaluation job.
type EvalCondition struct {
	Name                string // "baseline", "contract", "z3_guided", "full", "tool_aware", "agent_prompt", or "" for legacy
	IncludeContract     bool   // Include contract_spec in prompt
	IncludeZ3Hints      bool   // Include z3_hints in prompt
	IncludeDevtools     bool   // Append devtools prompt to system prompt
	IncludeToolGuidance bool   // Include general contract-writing + ai-check guidance (no spec given)
	EnableVerify        bool   // Enable Z3 verification (standard mode repair + post-hoc check)
	UseAgentPrompt      bool   // Use compact agent coding prompt instead of full teaching prompt
}

// ValidConditionNames lists all recognized condition names
var ValidConditionNames = []string{"baseline", "contract", "z3_guided", "full", "tool_aware", "agent_prompt"}

// ResolveCondition returns the settings for a named condition.
// If name is empty, returns legacy behavior using the explicit --verify/--devtools-prompt flags.
func ResolveCondition(name string, legacyVerify, legacyDevtools bool) EvalCondition {
	switch name {
	case "baseline":
		return EvalCondition{Name: "baseline"}
	case "contract":
		return EvalCondition{
			Name:            "contract",
			IncludeContract: true,
			EnableVerify:    true,
		}
	case "z3_guided":
		return EvalCondition{
			Name:            "z3_guided",
			IncludeContract: true,
			IncludeZ3Hints:  true,
			EnableVerify:    true,
		}
	case "full":
		return EvalCondition{
			Name:            "full",
			IncludeContract: true,
			IncludeZ3Hints:  true,
			IncludeDevtools: true,
			EnableVerify:    true,
		}
	case "tool_aware":
		return EvalCondition{
			Name:                "tool_aware",
			IncludeToolGuidance: true,
			EnableVerify:        true,
		}
	case "agent_prompt":
		// Uses compact agent coding prompt (~180 lines) instead of full teaching prompt (~1600 lines)
		return EvalCondition{
			Name:           "agent_prompt",
			UseAgentPrompt: true,
		}
	default:
		// Legacy mode: use explicit flag values
		return EvalCondition{
			Name:            "",
			IncludeContract: legacyVerify,
			EnableVerify:    legacyVerify,
			IncludeDevtools: legacyDevtools,
		}
	}
}

// replaceAll is a simple string replacement function
func replaceAll(s, old, new string) string {
	result := ""
	for {
		idx := findSubstring(s, old)
		if idx == -1 {
			result += s
			break
		}
		result += s[:idx] + new
		s = s[idx+len(old):]
	}
	return result
}

// findSubstring finds the index of the first occurrence of substr in s
func findSubstring(s, substr string) int {
	if len(substr) == 0 {
		return 0
	}
	if len(substr) > len(s) {
		return -1
	}
	for i := 0; i <= len(s)-len(substr); i++ {
		match := true
		for j := 0; j < len(substr); j++ {
			if s[i+j] != substr[j] {
				match = false
				break
			}
		}
		if match {
			return i
		}
	}
	return -1
}
