package eval_harness

import (
	"time"

	"github.com/sunholo-data/ailang/pkg/evalsuite/browser"
)

// AgentBenchmarkConfig configures agent-based evaluation
type AgentBenchmarkConfig struct {
	// NOTE: MaxConcurrent (formerly the -agent-parallel flag) was removed
	// 2026-05-23. It was never actually read for dispatch control; the real
	// semaphore is the -parallel flag handled in cmd/ailang/eval_parallel.go.
	// Keeping the field caused recurring user confusion (passing -agent-parallel 1
	// expecting serial execution and getting -parallel=10 oversubscription).
	RequestsPerSecond int // API rate limit
	TimeoutSeconds    int // Timeout per benchmark
	// MinTimeoutSeconds floors the per-run agent wall clock. Set ONLY from an
	// explicitly passed --agent-timeout (0 = no floor); see EffectiveAgentTimeoutSecs.
	MinTimeoutSeconds int
	WorkspaceDir      string   // Base workspace directory
	AllowedTools      []string // Tools agent can use
	ClaudePath        string   // Path to claude CLI
	ClaudeModel       string   // Claude model to use (haiku, sonnet, opus, or full name)
	Verify            bool     // Enable contract verification (M-CONTRACT-EVAL)
	// VerifyTimeout is the per-function Z3 timeout handed to `ailang ai-check`
	// (M4a-3 / BF-3). Before this field, --verify-timeout reached only the
	// standard-mode repair runner while the agent path hardcoded 5s — and the M4a
	// cohort manifest records verify_timeout, so the artifact would have documented
	// a timeout the run never used. Zero resolves to DefaultVerifyTimeout.
	VerifyTimeout      time.Duration
	DevtoolsPrompt     string // Devtools prompt content to append to system prompt (M-CONTRACT-EVAL)
	AgentPromptContent string // Agent coding prompt content (replaces teaching prompt when UseAgentPrompt condition is active)
	// PromptVersion selects the AILANG teaching prompt for agent runs, exactly as
	// --prompt-version already did for standard mode ("" = the active version).
	// Agent mode used to hard-code "", so fine-tune arms with a slim or no prompt
	// could not be expressed (m-eval-finetuning-data-pipeline, 2026-11-05).
	PromptVersion string
	Condition     EvalCondition // Experimental condition (overrides Verify/DevtoolsPrompt when set)
	MicroragMode  MicroragMode  // μRAG subprocess env mode (M-BRAIN-MICRORAG): on/off/auto
	// FmtHook (M-EVAL-FMT-WEAKMODEL-AB): on/off toggle for the LANDED
	// scripts/hooks/format_ail.sh PostToolUse fmt hook. ON wires it into the
	// agent workspace via .claude/settings.json + --settings; OFF is
	// byte-identical to today's path. The ONLY per-arm difference in the fmt A/B.
	FmtHook FmtHookMode
	// Browser is optional. Empty Provider leaves agent evaluation unchanged.
	Browser BrowserSessionConfig

	// MaxTokensPerBench (M-EVAL-OS-LONGITUDINAL Phase 1, v0.23.0): hard
	// token-budget ceiling per benchmark for thrash detection on $0 local
	// models. 0 = unlimited (legacy behaviour). Plumbs through to
	// executor.Task.MaxTokensPerBench. Set via the -max-tokens-per-bench CLI
	// flag in cmd/ailang/eval_suite.go.
	MaxTokensPerBench int

	// ToolPolicy / PolicyPath (M-AGENT-AILANG-ONLY-EXECUTION M5, D5): the
	// `ailang_only` eval LANE. ToolPolicy is a profile or canonical list
	// (executor.ProfileTools); empty = the executor's own defaults, i.e. the
	// lane every row before this field was banked on. PolicyPath is the program
	// policy the lane's `ailang_run` is gated by, forwarded as
	// AILANG_AGENT_POLICY. Both are banked on the row (tool_policy,
	// policy_digest), so this lane never pools with the bash lane silently.
	ToolPolicy string
	PolicyPath string
}

// DefaultAgentConfig returns sensible defaults.
//
// ClaudeModel is deliberately EMPTY (M-V1-SIMPLIFY-S4 M1). It used to be
// "haiku", and cmd/ailang/eval_benchmark_agent.go treats a non-empty
// ClaudeModel as an explicit --agent-model override that SKIPS the models.yml
// lookup — so the default was not a fallback, it was a silent override of the
// benchmark's configured model, with the weakest model in the family. No
// production caller used this constructor, which is the only reason it never
// banked a row; an empty value routes through the registry like every real
// run and, per M-MODEL-REGISTRY-SINGLE-SOURCE M6 D2(a), fails loudly at the
// point of use if nothing resolves. No env var replaces it: the model is a
// per-benchmark registry decision, and an ambient default would reintroduce
// exactly this override.
func DefaultAgentConfig() AgentBenchmarkConfig {
	return AgentBenchmarkConfig{
		RequestsPerSecond: 1, // Conservative for API quotas
		TimeoutSeconds:    300,
		WorkspaceDir:      "/tmp/ailang_eval",
		AllowedTools:      []string{"Bash", "Read", "Write", "Edit", "Grep"},
		ClaudePath:        "claude", // Use PATH
		VerifyTimeout:     DefaultVerifyTimeout,
	}
}

// ResolvedVerifyTimeout returns the per-function Z3 timeout to hand `ailang
// ai-check`. A zero value (a hand-built config) resolves to the SAME named
// default the --verify-timeout flag uses, so ai-check is never invoked with
// `--timeout 0s` and the value the cohort manifest records is the value used.
func (c AgentBenchmarkConfig) ResolvedVerifyTimeout() time.Duration {
	if c.VerifyTimeout > 0 {
		return c.VerifyTimeout
	}
	return DefaultVerifyTimeout
}

// AgentBenchmarkResult captures agent evaluation outcome
type AgentBenchmarkResult struct {
	Engine      string // engine of the graded AILANG run (RunMetrics.Engine)
	BenchmarkID string
	Executor    string // Executor used: "claude", "gemini", etc.
	Success     bool
	Iterations  int     // Number of agent turns
	Cost        float64 // Total cost in USD
	// CostProvenance says whether Cost is money anyone was charged
	// (metered | list-price-equivalent | free-local | unknown). Empty means
	// the executor did not classify it; read as unknown, never as metered.
	CostProvenance string
	DurationMS     int // Total time in milliseconds
	NumTurns       int // Conversation turns
	ToolCallCount  int // Number of tool invocations (validates agentic behavior)
	// ToolCalls is the per-tool-name histogram (nil if the executor didn't capture
	// names). Answers "did the agent actually invoke `ailang fmt`" — which the
	// scalar ToolCallCount cannot.
	ToolCalls map[string]int
	Error     string // Error message if failed
	SessionID string // Session ID from executor
	Result    string // Final result text from agent

	// Token usage details
	Usage      TokenUsage            `json:"usage"`
	ModelUsage map[string]ModelStats `json:"modelUsage"`

	// Solution and session log for inspection
	SolutionCode  string `json:"solution_code,omitempty"`  // Generated solution code
	SessionLog    string `json:"session_log,omitempty"`    // Full Claude session log
	PromptVersion string `json:"prompt_version,omitempty"` // Version of teaching prompt used

	// Validation flags (match standard eval format for downstream compatibility)
	CompileOk bool   `json:"compile_ok"` // Did solution parse/compile?
	RuntimeOk bool   `json:"runtime_ok"` // Did solution run without error?
	StdoutOk  bool   `json:"stdout_ok"`  // Did output match expected?
	Stdout    string `json:"stdout,omitempty"`
	Stderr    string `json:"stderr,omitempty"`

	// Hidden is the M-EVAL-HIDDEN-TESTS verdict (Total == 0: the benchmark has none).
	Hidden HiddenResult `json:"-"`

	// Timing breakdown
	TTFTSeconds float64 `json:"ttft_seconds,omitempty"` // Time to first token in seconds

	// Cross-harness grouping
	ModelFamily string `json:"model_family,omitempty"` // Logical model family (e.g. "claude-sonnet-4-6"); empty = no grouping

	// ResolvedProfile is the profile the SUBJECT reports it actually loaded,
	// read from its step-0 broadcast — not the one we asked for. Asserted
	// against the models.yml claim at bank time so a run that silently used a
	// different profile is quarantined rather than counted (M4). Empty means
	// the executor does not broadcast one, which is not an error.
	ResolvedProfile string `json:"resolved_profile,omitempty"`
	// ResolvedExtensions is the comma-separated list of extension ids the
	// subject reports it actually LOADED. Treatment-integrity evidence for any
	// experiment whose treatment IS an extension.
	ResolvedExtensions string `json:"resolved_extensions,omitempty"`
	// ResolvedContextLimit is the context window size (tokens) the subject
	// reports it resolved at step 0 (motoko main `context_limit_resolved`,
	// Motoko Mission Row 22a). Pointer so absent (nil) stays distinct from an
	// observed 0 (compaction/budget ran blind).
	ResolvedContextLimit *int `json:"resolved_context_limit,omitempty"`
	// ResolvedContextLimitSource explains where ResolvedContextLimit came from
	// (e.g. "profile (origin=ollama_microrag)" or "unknown (profile_miss=...)").
	ResolvedContextLimitSource string `json:"resolved_context_limit_source,omitempty"`
	// ExecutorVersion is what the harness CLI reported for --version
	// ("pi@0.85.1"). Absent => unmeasured. See executor.Result.ExecutorVersion.
	ExecutorVersion string `json:"executor_version,omitempty"`
	// ToolPolicy / PolicyDigest: the effective tool list and program-policy
	// digest the run had. Absent => unmeasured. See executor.Result.
	ToolPolicy   []string `json:"tool_policy,omitempty"`
	PolicyDigest string   `json:"policy_digest,omitempty"`
	// EnvNamesDigest: sha256 of the agent child's env NAME set (never
	// values). Absent => unmeasured. See executor.Result.EnvNamesDigest.
	EnvNamesDigest string `json:"env_names_digest,omitempty"`
	// EvalExtras: help switched back on from the machine's own setup, or "none".
	// Absent => unmeasured. See executor.Result.EvalExtras.
	EvalExtras string `json:"eval_extras,omitempty"`

	// SessionJSONLPath is the executor's own session log — the only record of
	// what the agent was actually TOLD. The banked agent_transcript holds tool
	// CALLS; tool RESULTS (compiler diagnostics, `ailang fmt` advice) live only
	// here. Set by the motoko executor; empty for executors that keep no such
	// log. eval_benchmark.go feeds it to observatory.ImportMotokoSession so the
	// eval chain carries results, not just calls.
	SessionJSONLPath string `json:"session_jsonl_path,omitempty"`

	// Contract verification results (M-CONTRACT-EVAL)
	VerifyOk        bool `json:"verify_ok"`             // All contracts verified
	VerifyVerified  int  `json:"verify_verified"`       // Count of verified functions
	VerifyCounterex int  `json:"verify_counterexample"` // Count of counterexamples
	// VerifyInconclusive counts bounded-unrolling sats: attempted, undecided —
	// neither a violation nor a proof.
	VerifyInconclusive int    `json:"verify_inconclusive"`
	VerifySkipped      int    `json:"verify_skipped"`        // Count of skipped functions
	VerifyErrors       int    `json:"verify_errors"`         // Count of Z3 errors
	VerifyJSON         string `json:"verify_json,omitempty"` // Full ai-check JSON output

	// Cost-and-speed budget metrics (M-EVAL-COST-AND-SPEED-BUDGETS, v0.15.1).
	// Populated from executor.Result. Zero values mean "not measured".
	CostKilledAt   float64 `json:"cost_killed_at,omitempty"`   // > 0 if execution stopped because cost budget exceeded
	FirstAttemptMs int64   `json:"first_attempt_ms,omitempty"` // ms from task start to first solution submission
	SuccessAtMs    int64   `json:"success_at_ms,omitempty"`    // ms from task start to first passing solution (-1 = never)
	TokensPerSec   float64 `json:"tokens_per_sec,omitempty"`   // OutputTokens / generation_seconds

	// FinishReason (M-EVAL-SWEET-SPOT, v0.19.0) — passed through from
	// executor.Result.FinishReason. Drives typed error_category classification
	// via CategorizeAgentError.
	FinishReason string `json:"finish_reason,omitempty"`

	// Context-compaction telemetry (M-AILANG-SEMANTIC-CONTEXT, v0.26.0) — passed
	// through from executor.Result. Leading indicator of convergence thrash.
	CompactionCount     int `json:"compaction_count,omitempty"`
	CompactionFirstStep int `json:"first_compaction_step,omitempty"`
	CompactionMaxLevel  int `json:"compaction_level_max,omitempty"`

	// Fmt-hook A/B fields (M-EVAL-FMT-WEAKMODEL-AB).
	// FmtHook is the resolved arm ("on"|"off") for config-diff review.
	FmtHook string `json:"fmt_hook,omitempty"`
	// FmtHookEvents is the per-turn hook-reality capture: each PostToolUse fmt
	// invocation observed in the stream, classified exit-0 / defer(3) / error.
	// Powers M3's treatment-integrity metric (was the ON arm actually treated?).
	FmtHookEvents []FmtHookEvent `json:"fmt_hook_events,omitempty"`

	// Browser is present only for provider-neutral browser-enabled runs. Its
	// type deliberately has no connection/auth fields.
	Browser *browser.BrowserRunManifest `json:"browser,omitempty"`
}

// FmtHookEvent is one observed run of the format_ail.sh PostToolUse hook
// (M-EVAL-FMT-WEAKMODEL-AB hook-reality metric). The hook is non-blocking and
// always exits 0 to the CLI, surfacing its real status via stderr
// ("✓ Formatted <file>") or hookSpecificOutput.additionalContext (failure). We
// classify each observed event so M3 can compute the treatment-delivery rate and
// compare it to the ~8% fail-closed refusal baseline.
type FmtHookEvent struct {
	Turn   int    `json:"turn"`             // Agent turn the hook fired on
	Status string `json:"status"`           // "formatted" (exit 0) | "deferred" (unparseable, exit 3) | "error" (fmt failed / refusal)
	File   string `json:"file,omitempty"`   // .ail file the hook targeted, if identifiable
	Detail string `json:"detail,omitempty"` // additionalContext / stderr excerpt for error/deferred cases
}

// TokenUsage captures detailed token metrics
type TokenUsage struct {
	InputTokens              int `json:"input_tokens"`
	CacheCreationInputTokens int `json:"cache_creation_input_tokens"`
	CacheReadInputTokens     int `json:"cache_read_input_tokens"`
	OutputTokens             int `json:"output_tokens"`
	// ReasonTokens are hidden reasoning tokens, disjoint from OutputTokens.
	// 0 means the executor does not report a count (see executor.Result).
	ReasonTokens int `json:"reason_tokens,omitempty"`
}

// ModelStats captures per-model statistics
type ModelStats struct {
	InputTokens              int     `json:"inputTokens"`
	OutputTokens             int     `json:"outputTokens"`
	CacheReadInputTokens     int     `json:"cacheReadInputTokens"`
	CacheCreationInputTokens int     `json:"cacheCreationInputTokens"`
	WebSearchRequests        int     `json:"webSearchRequests"`
	CostUSD                  float64 `json:"costUSD"`
	ContextWindow            int     `json:"contextWindow"`
}

// NOTE (M4a-3 / BF-1): the legacy RunAgentBenchmark() Claude-headless runner was
// DELETED here. It had no caller — cmd/ailang/eval_benchmark.go always uses
// RunAgentBenchmarkWithExecutor (agent_runner_multi.go) because the legacy runner
// hardcoded Claude — yet it held the ONLY agent-mode contract-verification call.
// That is why no agent run had ever banked verify_verified > 0 and the
// cost-per-verified-success KPI was permanently zero_denominator. Verification now
// lives in exactly one place: applyAgentVerification (verify.go), called from the
// live multi-executor path. Do not reintroduce a second copy.
//
// The Claude-headless helpers that lived alongside it (checkClaudeCLI,
// runHeadlessSession, determineSuccess, getErrorMessage, getSolutionFilename,
// ClaudeHeadlessResult, RunHeadlessSessionStreaming) were deleted in
// M-V1-SIMPLIFY-S1 M4 — zero callers since the ailang-agent deprecation
// (8fd71b4cf, 2026-01-03). The live Claude result type is
// internal/executor/claude (claudeHeadlessResult).

// ValidationResult holds detailed validation results for agent benchmarks
type ValidationResult struct {
	CompileOk bool
	RuntimeOk bool
	StdoutOk  bool
	Stdout    string
	Stderr    string
	TimedOut  bool         // the run hit its exec timeout (M-EVAL-HIDDEN-TESTS fail-fast)
	Hidden    HiddenResult // hidden-test outcome; Total == 0 when the spec declares none
	Engine    string       // RunResult.Engine of the graded run
}
