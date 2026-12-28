// Package executor provides a unified interface for AI coding agent executors.
// This enables AILANG to use multiple AI backends (Claude Code, Gemini CLI, etc.)
// through a common interface for directive execution and benchmarking.
package executor

import (
	"context"
	"fmt"
	"time"

	"github.com/sunholo-data/ailang/pkg/modelreg"
)

// Executor is the common interface for all AI coding agent executors.
// Each provider (Claude, Gemini, Codex) implements this interface.
type Executor interface {
	// Name returns the executor identifier (e.g., "claude", "gemini", "codex")
	Name() string

	// Execute runs a task and returns the result
	Execute(ctx context.Context, task *Task) (*Result, error)

	// ExecuteStreaming runs a task with real-time event callbacks
	ExecuteStreaming(ctx context.Context, task *Task, handler EventHandler) (*Result, error)

	// Capabilities returns the list of features this executor supports
	Capabilities() []Capability

	// CostModel returns pricing information for cost calculations
	CostModel() *CostModel

	// HealthCheck verifies the executor is configured and accessible
	HealthCheck(ctx context.Context) error

	// Close releases any resources held by the executor
	Close() error
}

// Task represents a coding task to execute
type Task struct {
	ID           string // Unique task identifier
	ParentTaskID string // Parent task ID for hierarchy tracking (M-TASK-HIERARCHY)
	Directive    string // The instruction/prompt
	SystemPrompt string // Optional system-level context

	// PersistentSystemPrompt asks the executor to deliver SystemPrompt via a
	// persistent system-prompt channel (re-applied to the model every turn)
	// rather than concatenating it into the first user message. A large teaching
	// prompt concatenated into turn 1 ages out of attention over a long agent
	// loop (16-54 turns), causing the model to drift back to its training-corpus
	// defaults. opencode honors this by writing SystemPrompt to <Workspace>/AGENTS.md,
	// which opencode auto-loads into the system context on every turn. Executors
	// without a persistent channel ignore this flag. Set by the eval harness; the
	// coordinator leaves it false so opencode keeps auto-loading the repo's CLAUDE.md.
	PersistentSystemPrompt bool

	// AppendSystemPrompt is system-role text added AFTER the harness's own
	// default system prompt, never replacing it (M-COUNTING-HOUSE-DISCIPLINE
	// M9: the shift-facts header). Honoured only by executors advertising
	// CapAppendSystemPrompt; a caller with text for another executor folds it
	// into the directive itself, so nothing is dropped silently.
	AppendSystemPrompt string

	Workspace    string        // Working directory (local path)
	Timeout      time.Duration // Hard ceiling execution timeout
	IdleTimeout  time.Duration // Kill if no events for this long after first event (0 = use default 3m)
	TTFTTimeout  time.Duration // Kill if no output before first event (prefill budget; 0 = use default 30s)
	AllowedTools []string      // Tools the agent can use (canonical names; nil = CLI default, empty = none)
	// PolicyPath is the AILANG program policy (agent-policy.toml) an
	// `ailang_only` run is gated by; forwarded to the pi tool as
	// AILANG_AGENT_POLICY and its digest banked on the Result.
	PolicyPath string

	// IsolateFromAmbientContext asks the harness NOT to auto-discover and load the
	// repository's standing agent-instruction files (AGENTS.md, CLAUDE.md and friends).
	//
	// pi loads them by default. For a mission stage that is a correctness problem, not a
	// convenience: the stage's contract is meant to be FROZEN, and a work item whose
	// behaviour depends on the current contents of AGENTS.md is not frozen. Measured
	// 2026-09-08 — a mission evaluator dispatched into a repo worktree inherited
	// AGENTS.md's "Read CLAUDE.md first - hard gate", "Work Routing (do not self-approve)"
	// and "Classify every task BEFORE touching code", none of which its contract mentions,
	// and one model correctly refused the job as a suspected prompt injection.
	//
	// Harnesses that cannot express this may ignore it; it is a request, not a guarantee.
	IsolateFromAmbientContext bool

	// IsolateFromProjectExtensions asks the harness NOT to load the repository's own
	// agent extensions (pi: `.pi/extensions/*.ts`), while keeping project-local skills.
	//
	// This is not tidiness — it repairs a DEADLOCK, measured 2026-09-14 on the
	// M-MISSION-ITERATION-RELIABILITY M4 canary. The repo's `session-protocol-gate.ts`
	// arms in every pi workspace and refuses `bash` until a `session_protocol_ack` tool
	// call. That is survivable for author roles: they run with no `--tools` allowlist, so
	// the ack tool is present and they ack and proceed (measured across this machine's pi
	// sessions: 14 of 16 gated sessions acked, ~2 refusals each).
	//
	// The EVALUATOR is the one stage that carries an allowlist — read/bash/grep/find/ls,
	// added to strip edit and write from a judge. That allowlist also removes
	// `session_protocol_ack`, so the gate arms with NO reachable disarm, and `bash` is
	// permanently confined to the gate's three start-anchored allow-regexes. Measured
	// refusals, all read-only: `pwd`; `git rev-parse HEAD`; `cd <dir> && git status`
	// (`cd` unlisted, and one non-matching segment sinks the whole compound);
	// `/usr/bin/git ... status` (absolute path fails `^git `); `git --no-pager -C <dir>
	// status` (flag before subcommand). The canary burned 51 of 63 bash calls on
	// refusals and died 1.1% over its immutable token budget with no verdict.
	//
	// Safe for a judge specifically because it holds no edit/write: the gate also carries
	// commit attribution in its tool_call handler, so extending this to a role that
	// COMMITS would silently drop `Co-Authored-By` until that is split out.
	IsolateFromProjectExtensions bool

	// EvalShellGuard bounds the agent's shell for an eval run: a per-command time limit and a
	// refusal of whole-disk `find` (pi: tools/pi-extensions/eval-shell-guard.ts). Set by the
	// eval harness only — a mission stage legitimately runs multi-minute commands.
	// Measured 2026-10-02: an unbounded `find /` from a pi gauntlet run outlived the run by
	// 33h. Harnesses that cannot express it may ignore it; the eval harness also reaps the
	// workspace on exit.
	EvalShellGuard bool

	// MinimalHarnessContext drops the harness's ambient context for a lean lane: pi gets a
	// short fixed system prompt (pi.LeanSystemPrompt) instead of its default, and skills,
	// extension, context-file and prompt-template discovery are off (explicit -e extensions
	// such as the eval shell guard still load). Set with tool profile "lean". Executors
	// without these controls ignore it. A fine-tuned model is trained on exactly this prefix.
	MinimalHarnessContext bool

	// EvalRun marks the child as an eval run: BuildEnvironment injects AILANG_EVAL_RUN=1
	// (harness-owned; a task cannot supply it through ExtraEnv). Attended-session guards
	// disarm on it — the pi session-protocol gate stops blocking write/edit/bash. Set by
	// the eval harness only. Measured 2026-11-06: with the gate armed, every pi eval had to
	// call session_protocol_ack before it could write; a fine-tune that never learned that
	// ritual scored 0/24 with every write refused.
	EvalRun bool

	// EvalContainment requests a mandatory trusted OS/native-tool boundary.
	// Nil preserves the existing executor payload.
	EvalContainment *EvalContainment

	Model    string            // Model to use (provider-specific)
	Metadata map[string]string // Provider-specific options

	// ExtraEnv are additional environment variables exported to the agent
	// subprocess, merged into the executor's process env by BuildEnvironment
	// with precedence over inherited and harness-injected values.
	// The eval harness sets these from a benchmark's `agent_env` (e.g.
	// MOTOKO_AST_AUTOREAD / MOTOKO_AST_READ_FULL) so multi-file reimplement
	// benchmarks receive dependency modules as compact interfaces. Applies
	// uniformly across every executor (the uniform executor contract).
	// Loader, routing, git, telemetry, proxy and harness-owned names are
	// refused (ValidateExtraEnv); the program policy travels as PolicyPath.
	// ExtraEnv sets values; it never unlocks inheritance of a host credential.
	ExtraEnv map[string]string

	// GitCredentialFile is a per-task git credential-store file (0600, in a
	// 0700 directory outside the workspace) the dispatcher wrote for this
	// task, and GitCredentialScopes the repository URLs it answers for
	// (M-EXECUTOR-ENV-HARDENING D2). BuildEnvironment points the child's git
	// at it through command-scope config; the fleet token itself never enters
	// the child's environment. Empty = no git credential for the child.
	GitCredentialFile   string
	GitCredentialScopes []string

	// MCPServers configures ephemeral stdio MCP servers for this task. Secret
	// values must never appear in this structure: EnvVars contains only names
	// to forward from ExtraEnv/the executor process environment.
	MCPServers []MCPServerConfig

	// Effort level (Claude Code 2.1.47+: "low", "medium", "high")
	Effort string

	// Plugin directories for Claude Code (M-CLOUD-PLUGIN-SKILLS, v0.9.1)
	// Each entry is a path to a plugin directory containing .claude-plugin/plugin.json.
	// Passed as --plugin-dir flags to Claude CLI.
	PluginDirs []string

	// Plugins specifies third-party plugins to install before execution (M-CLOUD-PLUGIN-SKILLS, v0.9.1).
	// Marketplaces are registered first, then plugins installed from those marketplaces.
	Plugins *PluginsConfig

	// Session continuity (M-TRANSCRIPT)
	Iteration       int    // Iteration number (1 = first run, 2+ = re-run with feedback)
	ResumeSessionID string // Previous session ID to resume (for Iteration > 1)

	// GCP override — when set, overrides GOOGLE_CLOUD_PROJECT/LOCATION env vars
	// for the subprocess. Populated from models.yml gcp_project / gcp_location fields.
	GCPProject  string
	GCPLocation string

	// Cost budget (M-EVAL-COST-AND-SPEED-BUDGETS, v0.15.1).
	// When set to a non-nil *CostBudget, executors call budget.Add(input, output)
	// at their natural token-tally event point and exit early with
	// Result.CostKilledAt > 0 if the budget is exceeded mid-stream.
	// Nil = legacy behaviour (wall-clock-only).
	Budget *CostBudget

	// Pricing carries the PER-MODEL rates from models.yml so an executor that
	// computes Result.CostUSD from token counts bills the model it actually ran.
	//
	// Without this, such an executor can only fall back to its own hardcoded
	// table, which names one model but is applied to every model the harness
	// routes through that CLI — e.g. every codex-run model was billed at
	// gpt-5-codex's $1.25/$10 per 1M regardless of its real price (found
	// 2026-07-30). Task.Budget already carried the correct per-model rates, so
	// the kill threshold and the banked cost were computed from two different
	// price tables and were not comparable.
	//
	// Deliberately separate from Budget: Budget exists only when cost
	// ENFORCEMENT is on (ResolvedMaxCostUSD() > 0), while pricing is needed for
	// REPORTING either way. Nil = no per-model rates supplied; executors fall
	// back to their own CostModel(). Zero rates are meaningful, not missing
	// (local Ollama models are genuinely free) — see ResolveCostModel.
	Pricing *CostModel

	// MaxTokensPerBench (M-EVAL-OS-LONGITUDINAL Phase 1, v0.23.0): hard token
	// ceiling per benchmark for thrash detection on free (pricing=0) local
	// models. When cumulative input+output tokens exceed this value mid-stream,
	// executors must terminate the subprocess and set Result.ThrashKilledAt to
	// the observed token count. 0 = unlimited (legacy behaviour). Distinct
	// from Budget (cost-based) because local Ollama runs have $0 cost and
	// would never trigger cost-based abort regardless of how much they thrash.
	MaxTokensPerBench int

	// MaxOutputTokens (M-OLLAMA-PER-MODEL-MAX-TOKENS) is the PER-REQUEST output
	// budget from the model registry's max_output_tokens — the model's declared
	// strength. 0 = unset (use the harness/provider default). Executors that drive
	// a separate runtime (e.g. motoko's ollama path) forward this so a reasoning
	// model isn't truncated mid-<think> by a small default. Distinct from
	// MaxTokensPerBench (a cumulative thrash ceiling).
	MaxOutputTokens int

	// ReasoningEffort is the registry's reasoning_effort dial ("off"|"low"|
	// "medium"|"high", plus pi's "minimal"/"xhigh"), forwarded to executors that
	// can express it. Empty = unset: send NO reasoning control and let the model
	// think at its provider default, which is NOT the same as "off" — an
	// explicit "off" is a request to disable thinking. Only executors
	// advertising a thinking dial honour it (today: pi via --thinking); the
	// others ignore it, so a non-empty value there is a declaration that does
	// not reach the wire.
	ReasoningEffort string

	// OpenRouterProvider is the provider routing block every AILANG caller of
	// this model sends (registry openrouter_provider plus the client's default
	// sort), for executors whose harness calls OpenRouter with its own client
	// and so must carry the same block in its own config (pi). Nil = none
	// declared.
	OpenRouterProvider map[string]any

	// RequiresEgress (M-GEMINI-REPO-MOUNT Phase 2) opts the task into an
	// egress-enabled sandbox so the hosted agent can reach the public network
	// (e.g. `git clone` the public AILANG repo at a target revision, then run
	// review / `ailang check` in-sandbox). Zero value false = today's behavior:
	// the request payload stays byte-identical to the pre-Phase-2 default. Only
	// an executor advertising CapNetworkEgress may honor it; setting it on any
	// other executor is a loud pre-dispatch error via ValidateTaskCapabilities
	// (no silent fallback). What the agent DOES with the egress (clone what,
	// checkout what) is caller-owned directive policy, not an executor input.
	RequiresEgress bool
}

// MCPServerConfig is provider-neutral per-task stdio MCP configuration.
// It is intentionally safe to serialize and log.
type MCPServerConfig struct {
	Name     string
	Command  string
	Args     []string
	EnvVars  []string
	Required bool
}

// PluginsConfig specifies third-party plugins to install before execution.
// This is a copy of coordinator.PluginsConfig to avoid circular imports.
type PluginsConfig struct {
	Marketplaces []string // Marketplaces to register (e.g., "anthropics/claude-code")
	Install      []string // Plugins to install (e.g., "frontend-design@anthropics-claude-code")
}

// Result is the normalized execution result
type Result struct {
	// UsageEvidence is source-preserving parser evidence; nil means unavailable.
	UsageEvidence *UsageEvidence
	Success       bool   // Overall success
	Output        string // Final text output from agent
	Error         string // Error message if failed

	// Metrics
	DurationMS    int // Total execution time in milliseconds
	NumTurns      int // Conversation turns
	ToolCallCount int // Number of tool invocations (file edits, bash, etc.)
	// ToolCalls is the per-tool-name invocation histogram (e.g. {"bash":5,"edit":2}).
	// Nil when the executor did not capture names — ToolCallCount stays the scalar
	// source of truth. Motivating question: is the agent actually reaching for a
	// discoverable tool like `ailang fmt`, which the scalar count can't answer.
	ToolCalls map[string]int
	CostUSD   float64 // Total cost in USD
	// CostProvenance says whether CostUSD is money anyone was charged.
	// Empty means the executor did not classify it — read as "unknown",
	// never as "metered". See executor.ResolveCostProvenance.
	CostProvenance CostProvenance

	// Token usage
	InputTokens              int
	OutputTokens             int
	CacheReadInputTokens     int
	CacheCreationInputTokens int

	// ReasonTokens are hidden reasoning/thinking tokens, billed upstream at the
	// output rate but reported separately (or not at all) by each agent CLI.
	// 0 means "not reported by this executor", NOT "the model did not think" —
	// only opencode and managed_agents surface a count today.
	//
	// Must stay DISJOINT from OutputTokens: executors that receive a merged
	// figure have to subtract it out, or agent-mode totals double-count.
	// Recorded because a run truncated mid-thought and a run that genuinely
	// failed are indistinguishable without it (v0.30.0 baseline CAVEATS.md).
	ReasonTokens int

	// ExecutorVersion is the harness identity the CLI itself REPORTED, as
	// "<cli>@<version>" (e.g. "pi@0.85.1"). It is what `--version` printed, never
	// what the build believed it installed. Empty means UNMEASURED — the
	// executor could not probe, or predates this field — and must never be read
	// as "the current one". M-PI-HARNESS-UPGRADE M1: three un-annotated ollama
	// boundaries and a rig/cloud pi split were invisible in the banked corpus
	// because nothing recorded this.
	ExecutorVersion string

	// ToolPolicy is the EFFECTIVE tool list the executor passed to its CLI,
	// or [ToolPolicyCLIDefault] when the caller left Task.AllowedTools nil and
	// the CLI's own defaults applied. An empty non-nil list means "no tools"
	// (--no-tools). nil means unmeasured. PolicyDigest is the sha256 of the
	// AILANG program policy file the run was gated by (Task.PolicyPath), empty
	// when none. M-AGENT-AILANG-ONLY-EXECUTION M1: banked BEFORE any policy
	// changes so the boundary is visible in the data.
	ToolPolicy   []string
	PolicyDigest string

	// EnvNamesDigest is the sha256 over the sorted NAMES of the environment
	// the agent child was launched with (M-EXECUTOR-ENV-HARDENING D6) —
	// never values. Empty means unmeasured. It makes the env boundary visible
	// in the banked data: a lane whose digest changes inherited a new name.
	EnvNamesDigest string

	// EvalExtras is what an isolated eval run had switched back on from the
	// machine's own setup (AILANG_EVAL_EXTRAS), or EvalExtrasNone. Empty means
	// unmeasured: not an eval, or a harness that is not isolated yet.
	EvalExtras string

	// Session info
	SessionID  string // Provider's session identifier
	Transcript string // Full conversation log

	// Artifacts
	FilesCreated  []string // Files created in workspace
	FilesModified []string // Files modified

	// Provider-specific data
	ProviderData map[string]any // Raw provider response data

	// Cost-and-speed budget metrics (M-EVAL-COST-AND-SPEED-BUDGETS, v0.15.1).
	// Populated by executors that wire Task.Budget. Zero values mean "not measured".
	CostKilledAt   float64 // > 0 if execution stopped because cost budget exceeded; 0 otherwise
	FirstAttemptMs int64   // ms from task start to first solution submission (-1 = never)
	SuccessAtMs    int64   // ms from task start to first passing solution (-1 = never)
	TokensPerSec   float64 // OutputTokens / generation_seconds (0 if duration not measured)

	// Thrash abort metric (M-EVAL-OS-LONGITUDINAL Phase 1, v0.23.0).
	// > 0 if execution stopped because cumulative tokens exceeded Task.MaxTokensPerBench.
	// 0 means either the limit wasn't reached or no limit was set.
	ThrashKilledAt int

	// Context-compaction telemetry (M-AILANG-SEMANTIC-CONTEXT, v0.26.0).
	// Populated by agent executors that compact their context mid-run (motoko
	// today). A high compaction rate is a leading indicator of convergence
	// thrash — the loop erasing its own working memory and re-doing work.
	// All zero = no compaction fired (or executor doesn't compact).
	CompactionCount     int // Number of context-compaction events of any kind
	CompactionFirstStep int // Step index of the first compaction event (0 = none)
	CompactionMaxLevel  int // Highest structural compaction level/threshold seen (0 = none)

	// FinishReason (M-EVAL-SWEET-SPOT, v0.19.0) is the structured executor
	// stop signal — see the Finish* constants below for the canonical
	// vocabulary. The eval harness consumes this via CategorizeAgentError to
	// promote ambiguous api_error rows into typed buckets.
	//
	// IMPORTANT (precedence): CategorizeAgentError trusts FinishReason OVER
	// the Error string. An executor must therefore report how the run ACTUALLY
	// ended, not merely echo the last stop reason it saw on the wire. A run
	// killed for cost/thrash/timeout whose final stream event happened to say
	// "stop" must report the kill, or the kill is misclassified as a clean
	// finish. See the terminal-precedence ladder in the pi/opencode/codex
	// executors for the reference implementation.
	FinishReason string
}

// Canonical Result.FinishReason vocabulary. Executors normalize their
// harness-native stop reason into these values; an unrecognized native value
// is passed through verbatim rather than dropped, so it stays visible in the
// banked JSON (CategorizeAgentError falls through to its error-string path for
// anything it doesn't recognize, so pass-through is safe).
const (
	// FinishStop is normal completion — the model finished its turn.
	FinishStop = "stop"
	// FinishLength means output was truncated at the token cap.
	FinishLength = "length"
	// FinishToolCalls means the model stopped to call tools. Normally an
	// INTERMEDIATE stop; terminal only if the harness loop ended mid-tool.
	FinishToolCalls = "tool_calls"
	// FinishContentFilter means a provider content filter stopped generation.
	FinishContentFilter = "content_filter"
	// FinishCostExhausted means a cost budget killed the run.
	FinishCostExhausted = "cost_exhausted"
	// FinishStepExhausted means the agent ran out of turns/steps.
	FinishStepExhausted = "step_exhausted"
	// FinishThrashAborted means a cumulative-token thrash guard killed the run.
	FinishThrashAborted = "thrash_aborted"
	// FinishTimeout means a hard/idle/prefill timeout killed the run.
	FinishTimeout = "timeout"
	// FinishIdleKilled means the executor's own idle watchdog killed the run:
	// its session log stopped growing. That is a harness verdict, not a model
	// outcome — on the buffered ollama path the log is silent for a whole
	// generation, and 9 of 39 v0.54.9 rig runs were killed mid-call that way —
	// so the eval harness banks it as invalid (charged to us, retried) with the
	// spend it really incurred, never as a model failure.
	FinishIdleKilled = "idle_killed"
	// FinishError means the run terminated abnormally (non-zero exit, crash,
	// cancellation).
	FinishError = "error"
	// FinishWireDrift means the harness CLI's wire format lacked a field a
	// banked metric depends on (e.g. an assistant message_end with no usage).
	// The run may have completed; its RECORD is untrustworthy, and a wrong
	// number is worse than no number. M-PI-HARNESS-UPGRADE D4.
	FinishWireDrift = "wire_drift"
	// FinishExternalKill means the CLI was terminated by a signal the harness
	// did not send. Every harness kill (timeouts, caps, cancellation) is a
	// SIGKILL through proctree, so a SIGTERM death came from outside — on the
	// rig, a sibling eval agent's `pkill -f "ailang run"` (2026-10-27/28). The
	// run measured nothing about the model; it is banked invalid and retried.
	FinishExternalKill = "external_kill"
)

// ToolPolicyCLIDefault is the Result.ToolPolicy sentinel for "the caller did
// not restrict tools and the CLI's own default set applied". Distinct from an
// empty list (no tools) and from nil (unmeasured).
const ToolPolicyCLIDefault = "<cli default>"

// TokenUsage captures token metrics
type TokenUsage struct {
	InputTokens              int
	OutputTokens             int
	CacheReadInputTokens     int
	CacheCreationInputTokens int
}

// Capability flags for feature detection
type Capability string

const (
	CapStreaming         Capability = "streaming"
	CapToolControl       Capability = "tool_control"
	CapSessionResume     Capability = "session_resume"
	CapApprovalFlow      Capability = "approval_flow"
	CapGitHubIntegration Capability = "github_integration"
	CapLocalWorkspace    Capability = "local_workspace"
	CapStructuredOutput  Capability = "structured_output"
	// CapMCP means the executor honors Task.MCPServers as per-task MCP
	// configuration. Executors without it must fail loudly rather than ignore
	// a requested browser/tool surface.
	CapMCP Capability = "mcp"

	// CapAppendSystemPrompt means the executor honors Task.AppendSystemPrompt:
	// text added to the end of the harness's default system prompt.
	CapAppendSystemPrompt Capability = "append_system_prompt"

	// CapRemoteSandbox means the executor runs the agent in an isolated
	// environment that does NOT share the caller's filesystem (e.g.
	// Vertex Managed Agents API runs the agent in a Google-hosted Linux
	// sandbox). Callers that need to receive file artifacts from the agent
	// must either:
	//   (a) Provide an upload/download channel out-of-band (e.g. GCS), or
	//   (b) Instruct the agent to emit final artifacts in its text response
	//       and parse them from Result.Output.
	// The eval harness handles this by appending a "dump code as fenced
	// block" instruction to the system prompt and extracting from Output
	// after the run. Other backend callers can ignore this capability if
	// they don't need file bridging.
	CapRemoteSandbox Capability = "remote_sandbox"

	// CapNetworkEgress (M-GEMINI-REPO-MOUNT Phase 2) means the executor can run
	// the agent in a sandbox with opt-in outbound network access, honoring
	// Task.RequiresEgress. Currently only managed_agents advertises this. A task
	// that sets RequiresEgress on an executor lacking this capability is rejected
	// loudly by ValidateTaskCapabilities before any network I/O (no silent
	// fallback).
	CapNetworkEgress Capability = "network_egress"
)

// ValidateTaskCapabilities is the single, grep-able pre-dispatch gate that
// enforces typed capability requirements on a task before it is handed to an
// executor. CLI (executeCLI) and eval-bridge dispatch paths call it before
// Execute/ExecuteStreaming.
//
// Rules: if task.RequiresEgress is true, the resolved executor MUST advertise
// CapNetworkEgress (a non-egress executor can no longer silently ignore an
// egress request); MCP servers need CapMCP; and Task.ExtraEnv must pass
// ValidateExtraEnv (M-EXECUTOR-ENV-HARDENING D3).
func ValidateTaskCapabilities(task *Task, exec Executor) error {
	if task == nil || exec == nil {
		return nil
	}
	if task.EvalContainment != nil && exec.Name() != "pi" {
		return fmt.Errorf("executor %q cannot honor mandatory eval containment", exec.Name())
	}
	if task.RequiresEgress && !hasCapability(exec.Capabilities(), CapNetworkEgress) {
		return fmt.Errorf(
			"task requires network egress but executor %q does not advertise capability %q "+
				"(only egress-capable executors like managed_agents may honor RequiresEgress)",
			exec.Name(), CapNetworkEgress,
		)
	}
	if len(task.MCPServers) > 0 && !hasCapability(exec.Capabilities(), CapMCP) {
		return fmt.Errorf(
			"task configures MCP servers but executor %q does not advertise capability %q",
			exec.Name(), CapMCP,
		)
	}
	// M-EXECUTOR-ENV-HARDENING D3: refuse a deny-listed ExtraEnv name before
	// dispatch. BuildEnvironment enforces the same rule on every path; this
	// is the early, pre-dispatch copy for the paths that call this gate.
	if err := ValidateExtraEnv(task.ExtraEnv); err != nil {
		return err
	}
	return nil
}

func hasCapability(caps []Capability, want Capability) bool {
	for _, c := range caps {
		if c == want {
			return true
		}
	}
	return false
}

// EventHandler receives streaming events during execution
type EventHandler interface {
	OnTurnStart(turnNum int)
	OnText(text string)
	OnToolUse(toolName string, input string)
	OnToolResult(toolName string, output string)
	OnTurnEnd(turnNum int)
	OnError(err error)
}

// ContextAwareHandler is an optional interface for handlers that need
// the executor's trace context for proper span hierarchy.
// When implemented, the executor calls SetContext after creating its span,
// so child spans created by the handler are properly nested.
type ContextAwareHandler interface {
	EventHandler
	SetContext(ctx context.Context)
}

// RawStreamLineHandler is an optional interface for handlers that need to inspect
// the raw NDJSON stream lines an executor reads, not just the parsed high-level
// events (turn/text/tool). It exists for out-of-band signals that ride along in
// the stream but are not modeled as tool results — notably PostToolUse hook
// output (M-EVAL-FMT-WEAKMODEL-AB), where a workspace hook surfaces its status
// via stderr/additionalContext that the CLI echoes into the stream-json. When a
// handler implements this, an executor forwards each raw stdout line to it. Not
// every executor emits raw lines; handlers must not depend on it firing.
type RawStreamLineHandler interface {
	EventHandler
	OnRawStreamLine(line string)
}

// MetricsHandler is an optional interface for handlers that want execution metrics.
// When implemented, the executor calls OnMetrics after parsing the final result,
// allowing the handler to broadcast cost/token data before the executor returns.
// This is used by the cloud event handler to publish cost data to Pub/Sub.
type MetricsHandler interface {
	EventHandler
	OnMetrics(metrics ExecutionMetrics)
}

// ExecutionMetrics contains cost and token data from the executor.
type ExecutionMetrics struct {
	NumTurns     int
	InputTokens  int
	OutputTokens int
	CostUSD      float64
	// CostProvenance labels CostUSD for live observers the same way
	// Result.CostProvenance does for banked rows — these metrics reach the
	// control plane and dashboard, which must not render subscription
	// arithmetic as metered spend.
	CostProvenance CostProvenance
	DurationMS     int
	SessionID      string
	Success        bool
}

// CostModel is a per-model rate card carried on Task.Pricing across the
// executor boundary. It is a thin ADAPTER over modelreg.Pricing
// (M-V1-SIMPLIFY-S3 M2): build it with CostModelFor (registry lookup by any
// wire name) or CostModelFromPricing (a registry row the caller already
// holds) — never from a literal dollar table. Until 2026-09-15 claude and
// codex each shipped one (Haiku's rates applied to every Claude model,
// gpt-5-codex's to every codex model) and this type had its own arithmetic
// that ignored cache writes; CalculateCost now delegates to
// modelreg.Pricing.Cost so there is exactly one formula.
//
// MinimumCharge was removed with the tables: no registry row and no
// production caller ever set one, only a test.
type CostModel struct {
	ProviderName    string
	Model           string  // registry key the rates came from; "" when built from a bare Pricing
	InputTokenCost  float64 // Cost per 1K input tokens
	OutputTokenCost float64 // Cost per 1K output tokens
	CacheReadCost   float64 // Cost per 1K cache read tokens (0 = undeclared → input rate)
	CacheWriteCost  float64 // Cost per 1K cache write tokens (0 = undeclared → input rate)
	// Unpriced is set by CostModelFor's fallback when the model is not in the
	// registry. CalculateCost then returns 0, but the caller can SEE why —
	// bank it with CostProvenanceUnknown, never as a metered $0.
	Unpriced bool
}

// CostModelFor resolves a model name through the registry (friendly key,
// api_name, alias, dated/dotted variant) and returns its rate card. The
// error wraps modelreg.ErrUnknownModel when nothing matches.
func CostModelFor(model string) (*CostModel, error) {
	if modelreg.GlobalModelsConfig == nil {
		if err := modelreg.InitModelsConfig(); err != nil {
			return nil, err
		}
	}
	key, m, err := modelreg.GlobalModelsConfig.Resolve(model)
	if err != nil {
		return nil, err
	}
	return CostModelFromPricing(m.Provider, key, m.Pricing), nil
}

// CostModelFromPricing adapts a registry row's pricing. Callers that copy the
// four rates by hand have dropped one before (CacheReadCost until 2026-09-02,
// CacheWriteCost until this milestone); use this instead.
func CostModelFromPricing(provider, model string, p modelreg.Pricing) *CostModel {
	return &CostModel{
		ProviderName:    provider,
		Model:           model,
		InputTokenCost:  p.InputPer1K,
		OutputTokenCost: p.OutputPer1K,
		CacheReadCost:   p.CacheReadPer1K,
		CacheWriteCost:  p.CacheWritePer1K,
	}
}

// UnpricedCostModel is the explicit fallback an executor's CostModel() returns
// when its configured model is not in the registry: non-nil (the interface
// contract) but marked, so a caller that bills through it can tell "$0
// because free" from "$0 because nobody knows".
func UnpricedCostModel(provider, model string) *CostModel {
	return &CostModel{ProviderName: provider, Model: model, Unpriced: true}
}

// Pricing returns the registry-shaped rate card this adapter wraps.
func (c *CostModel) Pricing() modelreg.Pricing {
	return modelreg.Pricing{
		InputPer1K:      c.InputTokenCost,
		OutputPer1K:     c.OutputTokenCost,
		CacheReadPer1K:  c.CacheReadCost,
		CacheWritePer1K: c.CacheWriteCost,
	}
}

// CalculateCost prices token usage with modelreg.Pricing.Cost — the one
// formula. InputTokens must be FRESH input (disjoint from cache reads).
func (c *CostModel) CalculateCost(usage TokenUsage) float64 {
	if c.Unpriced {
		return 0
	}
	return c.Pricing().Cost(usage.InputTokens, usage.OutputTokens, usage.CacheReadInputTokens, usage.CacheCreationInputTokens)
}

// NoOpEventHandler is a no-op implementation of EventHandler
type NoOpEventHandler struct{}

func (h *NoOpEventHandler) OnTurnStart(turnNum int)                     {}
func (h *NoOpEventHandler) OnText(text string)                          {}
func (h *NoOpEventHandler) OnToolUse(toolName string, input string)     {}
func (h *NoOpEventHandler) OnToolResult(toolName string, output string) {}
func (h *NoOpEventHandler) OnTurnEnd(turnNum int)                       {}
func (h *NoOpEventHandler) OnError(err error)                           {}
