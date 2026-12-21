package coordinator

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	"github.com/sunholo-data/ailang/internal/ops/messaging"
)

// InvokeConfig specifies how an agent should be invoked.
// Supports four types:
//   - "skill": Invoke a Claude Code skill (e.g., "/design-doc-creator")
//   - "agent": Send message to another agent (e.g., "sprint-planner")
//   - "prompt": Use custom prompt template with variable substitution
//   - "script": Execute a shell script with JSON payload as environment variables (v0.6.4+)
type InvokeConfig struct {
	Type         string `yaml:"type" json:"type"`                   // "skill", "agent", "prompt", or "script"
	Name         string `yaml:"name" json:"name"`                   // Skill/agent name (for skill/agent types)
	Template     string `yaml:"template" json:"template"`           // Custom template (for prompt type) - inline
	TemplateFile string `yaml:"template_file" json:"template_file"` // Path to template file (for prompt type) - v0.6.7+

	// TemplateByMessageType maps inbound message_type → template file path (M-PKG-FEEDBACK-LOOP).
	// When set, ResolveTemplateForType picks the template matching the message's Kind/MessageType
	// (e.g. "feedback" → pkg-feedback.md) and falls back to TemplateFile when no entry matches.
	// Lets one agent serve multiple workflows from a single InvokeConfig instead of fanning out
	// per-message-type agent IDs.
	TemplateByMessageType map[string]string `yaml:"template_by_message_type" json:"template_by_message_type,omitempty"`

	// Script-specific fields (v0.6.4+)
	// Used when Type == "script" for deterministic workflow execution
	Command        string `yaml:"command" json:"command,omitempty"`                   // Script path or inline command
	Shell          string `yaml:"shell" json:"shell,omitempty"`                       // Shell to use (default: /bin/sh)
	EnvFromPayload bool   `yaml:"env_from_payload" json:"env_from_payload,omitempty"` // Parse JSON payload as env vars
	Timeout        string `yaml:"timeout" json:"timeout,omitempty"`                   // Execution timeout (e.g., "30m", "2h")
	WorkingDir     string `yaml:"working_dir" json:"working_dir,omitempty"`           // Working directory (supports {{.Workspace}})
}

// ResolveTemplate returns the template content, loading from file if template_file is set.
// Priority: template_file > template (inline)
// Supports:
//   - Absolute paths: /path/to/template.md
//   - Home directory: ~/.ailang/templates/design-doc.md
//   - Relative to workspace: templates/design-doc.md (requires workspace param)
func (ic *InvokeConfig) ResolveTemplate(workspace string) (string, error) {
	return ic.ResolveTemplateForType(workspace, "")
}

// ResolveTemplateForType returns the template content for a specific message type.
// Priority: template_by_message_type[messageType] > template_file > template (inline).
// messageType=="" means "no type-specific override", same as ResolveTemplate.
func (ic *InvokeConfig) ResolveTemplateForType(workspace, messageType string) (string, error) {
	if messageType != "" {
		if tplPath, ok := ic.TemplateByMessageType[messageType]; ok && tplPath != "" {
			return loadTemplateFile(workspace, tplPath)
		}
	}

	if ic.TemplateFile != "" {
		return loadTemplateFile(workspace, ic.TemplateFile)
	}

	return ic.Template, nil
}

// loadTemplateFile reads a template file, resolving ~ and workspace-relative paths.
func loadTemplateFile(workspace, path string) (string, error) {
	original := path

	if strings.HasPrefix(path, "~/") {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", fmt.Errorf("failed to get home directory: %w", err)
		}
		path = filepath.Join(home, path[2:])
	}

	if !filepath.IsAbs(path) && workspace != "" {
		path = filepath.Join(workspace, path)
	}

	content, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("failed to read template file %q: %w", original, err)
	}
	return string(content), nil
}

// ApprovalConfig specifies the approval workflow for an agent.
// Controls GitHub labels and comment templates for human-in-the-loop approval.
type ApprovalConfig struct {
	NeedsLabel            string `yaml:"needs_label" json:"needs_label"`                         // Label to add when awaiting approval (e.g., "needs-design-approval")
	ApprovedLabel         string `yaml:"approved_label" json:"approved_label"`                   // Label that triggers next stage (e.g., "design-approved")
	GithubCommentTemplate string `yaml:"github_comment_template" json:"github_comment_template"` // Template for GitHub comment on completion
}

// AgentConfig represents a configured agent in the coordinator system.
// Each agent has an inbox, workspace, and capabilities for task execution.
type AgentConfig struct {
	// InputsAllow is trusted repo authority; empty denies all external inputs.
	InputsAllow []string `yaml:"inputs_allow" json:"inputs_allow,omitempty"`
	ID          string   `yaml:"id" json:"id"`
	Label       string   `yaml:"label" json:"label"`
	Inbox       string   `yaml:"inbox" json:"inbox"`         // Message inbox to watch
	Workspace   string   `yaml:"workspace" json:"workspace"` // Base directory for worktrees

	// ExecutionLane declares WHERE this agent's work runs: "cloud" (a Cloud Run
	// Job that clones Repo) or "local" (a bare-metal worker using Workspace as a
	// checkout). Empty means infer — see ResolveLane, which defaults to cloud.
	// M-MESSAGE-PLANE-FAIL-LOUD M3 / decision D3.
	ExecutionLane ExecutionLane `yaml:"execution_lane" json:"execution_lane,omitempty"`

	// Repo is the GitHub coordinate (org/repo) to clone for cloud execution.
	// Separated from Workspace so one field stops meaning two things; see
	// ResolveRepo for the back-compatible fallback.
	Repo string `yaml:"repo" json:"repo,omitempty"`

	Capabilities        []string `yaml:"capabilities" json:"capabilities"`                   // e.g., ["code", "research", "docs"]
	TriggerOnComplete   []string `yaml:"trigger_on_complete" json:"trigger_on_complete"`     // Agent IDs to trigger when this agent completes
	AutoApproveHandoffs bool     `yaml:"auto_approve_handoffs" json:"auto_approve_handoffs"` // Skip approval for agent-to-agent handoffs

	// AutoApproveHandoffTo lists SPECIFIC targets whose handoff skips approval
	// even while AutoApproveHandoffs is false (M-PIPELINE-RECONCILIATION M2,
	// D1(b)). The motivating edge is executor→evaluator: the evaluator is
	// read-only — it assesses the pushed branch and merges nothing — so gating
	// that edge behind the human would run evaluation only AFTER approval,
	// which defeats its purpose as a pre-filter.
	AutoApproveHandoffTo []string `yaml:"auto_approve_handoff_to" json:"auto_approve_handoff_to,omitempty"`

	// Role names this agent's function in the pipeline (designer, planner,
	// executor, evaluator) for model routing (M-PIPELINE-RECONCILIATION M5,
	// D3): an agent with a Role and no explicit Model resolves through the
	// coordinator config's model_routing table.
	Role string `yaml:"role" json:"role,omitempty"`

	// WorkTier is the permission tier this agent's dispatches run under
	// (M-COORDINATOR-EXECUTION-TRUST M1a). Trusted: it lives in the
	// coordinator's own registry, which a message sender cannot write. Unset
	// or unrecognised means tier 2 — see ResolveWorkTier, which is the only
	// place this field may be read from.
	WorkTier WorkTier `yaml:"work_tier" json:"work_tier,omitempty"`

	// AcknowledgeOnly marks an agent whose dispatches are NOT expected to change
	// files — probes and acknowledgement tasks (M-COORDINATOR-EXECUTION-TRUST
	// M2). Default false: a dispatched task is normally meant to do something,
	// so a no-diff run is reported as no_changes rather than as success. Like
	// WorkTier this lives in the trusted registry, not in message content.
	AcknowledgeOnly bool `yaml:"acknowledge_only" json:"acknowledge_only,omitempty"`

	// EvaluatesParent marks an agent whose completions carry an
	// EVALUATION_VERDICT: line to be attached to the PARENT task's pending
	// approval (M2). Set on sprint-evaluator only.
	EvaluatesParent           bool     `yaml:"evaluates_parent" json:"evaluates_parent,omitempty"`
	AutoMergeCode             bool     `yaml:"auto_merge_code" json:"auto_merge_code"`                           // Opt in to scoped code PRs.
	AutoMergeRequiredChecks   []string `yaml:"auto_merge_required_checks" json:"auto_merge_required_checks"`     // Base check names.
	AutoMergeApproverSecret   string   `yaml:"auto_merge_approver_secret" json:"auto_merge_approver_secret"`     // Secret name only.
	AutoMergeApproverIdentity string   `yaml:"auto_merge_approver_identity" json:"auto_merge_approver_identity"` // Expected login.
	AutoMerge                 bool     `yaml:"auto_merge" json:"auto_merge"`                                     // Automatically merge approved work
	SkipApproval              bool     `yaml:"skip_approval" json:"skip_approval"`                               // Skip approval workflow entirely (for script agents)
	// Intents is the agent's autonomy as intent rows (M-COUNTING-HOUSE-DISCIPLINE
	// W2); the five flags above are derived from it for one release. See
	// agent_registry_intents.go.
	Intents []IntentRow `yaml:"intents,omitempty" json:"intents,omitempty"`
	// configIntents is Intents as the config declared them, before the ladder
	// moved any row (intent_ladder_apply.go). Set by ResolveIntentRows.
	configIntents []IntentRow
	Provider      string `yaml:"provider" json:"provider"` // "claude" or "gemini"
	// ToolPolicy: what this agent may DO — "full" (the CLI's defaults; the
	// coordinator's default, D6), "ailang_only" (read/edit/write + the
	// AILANG gate, no shell), or an explicit canonical list. Resolved into
	// Task.AllowedTools; pi refuses a name it cannot map (D7). PolicyPath is
	// the operator program policy an ailang_only agent's `ailang_run` is
	// gated by (deployment config, forwarded as AILANG_AGENT_POLICY).
	// M-AGENT-AILANG-ONLY-EXECUTION M4.
	ToolPolicy         string `yaml:"tool_policy" json:"tool_policy,omitempty"`
	PolicyPath         string `yaml:"policy_path" json:"policy_path,omitempty"`
	MergeBranch        string `yaml:"merge_branch" json:"merge_branch"`                 // Target branch for merges (e.g., "dev", "main")
	MaxConcurrentTasks int    `yaml:"max_concurrent_tasks" json:"max_concurrent_tasks"` // 0 = unlimited
	SessionContinuity  bool   `yaml:"session_continuity" json:"session_continuity"`     // Use --resume for Claude Code / --conversation-id for Gemini

	// Generic workflow configuration (v0.6.3+)
	Invoke           *InvokeConfig `yaml:"invoke" json:"invoke,omitempty"`                       // How to invoke this agent
	OutputMarkers    []string      `yaml:"output_markers" json:"output_markers,omitempty"`       // Markers to extract from output (e.g., "DESIGN_DOC_PATH:")
	ArtifactPatterns []string      `yaml:"artifact_patterns" json:"artifact_patterns,omitempty"` // File patterns for artifacts (e.g., "*.md", "design_docs/**")

	// GitIdentity is who this agent's commits are AUTHORED by. Distinct from
	// the push credential: git separates authorship from the token that moves
	// the bytes, and only the first is a statement about who did the work.
	//
	// Unset inherits the container's identity, which resolves to the fleet bot —
	// so before this, every agent's commits in every repo read
	// "Voight-Kampff (bot)", including an agent working inside another
	// identity's own memory repo.
	GitIdentity *GitIdentity `yaml:"git_identity" json:"git_identity,omitempty"`

	// SSHKeySecret names a Secret Manager secret holding a per-repo SSH deploy
	// key. Set it when the fleet token is deliberately read-only on this agent's
	// workspace. Only the NAME lives here and in the job env — the key material
	// is fetched by the job's own service account, so it never enters the Cloud
	// Run execution spec, which project viewers can read.
	//
	// A deploy key cannot use the GitHub API, so an agent with one cannot open a
	// PR or enable auto-merge: pair it with push_branch.
	SSHKeySecret string `yaml:"ssh_key_secret" json:"ssh_key_secret,omitempty"`

	// SSHHostAlias is the ssh_config Host the key is bound to. The alias IS the
	// bound: with IdentitiesOnly yes, a push to git@github.com has no identity
	// and fails, so the agent cannot reach any other repository.
	SSHHostAlias string          `yaml:"ssh_host_alias" json:"ssh_host_alias,omitempty"`
	Approval     *ApprovalConfig `yaml:"approval" json:"approval,omitempty"` // Approval workflow configuration

	// Per-agent system prompt (v0.8.0+)
	// Appended to the global meta-prompt for agent-specific instructions.
	SystemPrompt string `yaml:"system_prompt" json:"system_prompt,omitempty"`

	// Per-agent model override (v0.8.0+)
	// Controls which Claude model is used for this agent's tasks.
	// Examples: "opus", "sonnet", "haiku", "claude-opus-4-5-20251101"
	// If empty, falls back to the executor's default (currently "haiku").
	Model string `yaml:"model" json:"model,omitempty"`

	// Per-agent execution timeout (v0.8.1+)
	// Go duration string (e.g., "15m", "30m", "1h"). Default: 60m (hard ceiling).
	Timeout string `yaml:"timeout" json:"timeout,omitempty"`

	// Per-agent idle timeout (v0.8.1+)
	// Kill if no streaming events for this long. Default: 3m.
	// Distinguishes "agent is stuck" from "agent is working but slow".
	IdleTimeout string `yaml:"idle_timeout" json:"idle_timeout,omitempty"`

	// Per-agent effort level (Claude Code 2.1.47+: "low", "medium", "high")
	// Controls how much effort Claude puts into the task. Default: unset (Claude's default).
	Effort string `yaml:"effort" json:"effort,omitempty"`

	// Per-agent plugin directories (M-CLOUD-PLUGIN-SKILLS, v0.9.1).
	// Local paths to Claude Code plugin directories containing .claude-plugin/plugin.json.
	// Passed as --plugin-dir flags. Complementary to coordinator-level PluginRepo (for cloud).
	PluginDirs []string `yaml:"plugin_dirs" json:"plugin_dirs,omitempty"`

	// Per-agent third-party plugin configuration (M-CLOUD-PLUGIN-SKILLS, v0.9.1).
	// Installs marketplace and custom plugins before task execution.
	Plugins *PluginsConfig `yaml:"plugins" json:"plugins,omitempty"`

	// Per-agent auth mode (M-CLOUD-DUAL-AUTH, v0.9.2). "oauth" (default), or
	// "apikey" together with credit_account for the guarded Claude credit lane.
	// The *-apikey jobs and per-request API keys were retired 2026-11-10; the
	// cloud dispatcher refuses "apikey" without credit_account.
	AuthMode          string `yaml:"auth_mode" json:"auth_mode,omitempty"`
	CreditAccount     string `yaml:"credit_account" json:"credit_account,omitempty"`
	CreditGatewayURL  string `yaml:"credit_gateway_url" json:"credit_gateway_url,omitempty"`
	CreditJobIdentity string `yaml:"credit_job_identity" json:"credit_job_identity,omitempty"`
	// CreditMaxCostUSD is required for the guarded API-credit lane. It never
	// inherits or changes the legacy provider/global task budget.
	CreditMaxCostUSD float64 `yaml:"credit_max_cost_usd" json:"credit_max_cost_usd,omitempty"`

	// Per-agent Docker image variant (M-EXECUTOR-VARIANTS, v1.1.0).
	// Selects which pre-built agent image to use for Cloud Run Job execution.
	// Known values: "", "default", "go", "codex", "codex-go", "agy", "agy-go", "pi", "pi-go", "motoko",
	// "opencode", "eval", "eval-go". Omitting defaults to "default" (agent:latest).
	// "gemini"/"gemini-go" are retired (see RetiredVariantError).
	ExecutorVariant string        `yaml:"executor_variant" json:"executor_variant,omitempty"`
	Shadow          *ShadowConfig `yaml:"shadow" json:"shadow,omitempty"` // shadow_config.go

	// Per-agent git mode (M-GIT-GUARDRAILS, v0.9.2).
	// Controls how the PreToolUse git_guard.sh hook restricts git operations:
	// "guardrails" (default) — reads + commits allowed, push only to expected branch
	// "strict" — all git write operations blocked (read-only)
	// "permissive" — all allowed except force-push and reset --hard
	GitMode string `yaml:"git_mode" json:"git_mode,omitempty"`

	// Subdirectory within the workspace for monorepo support (M-PKG-AUTONOMOUS-UPDATES, v0.10.0).
	// When set, the agent's working directory is scoped to this path within the worktree.
	// Used for package agents that operate on a specific package within a monorepo.
	// Example: "packages/auth" for a package agent in the ailang-packages monorepo.
	Subdirectory string `yaml:"subdirectory" json:"subdirectory,omitempty"`

	// WorkerTags advertise what this agent on this host can serve, used by
	// the Pub/Sub adapter for tag-subset routing (M-COORD-MULTI-HOST-WORKERS, v0.22.0).
	// Examples: "ollama:gemma4-26b-ailang", "gpu:m4-max-40core", "local-models".
	// Empty (default) = match-all (no routing constraint, original behavior).
	// NOT to be confused with `--caps` (AILANG effect-system capabilities).
	WorkerTags []string `yaml:"worker_tags" json:"worker_tags,omitempty"`

	// WorkerHostID identifies which physical/virtual host this agent runs on
	// for capability-aware dispatch (M-COORD-MULTI-HOST-WORKERS, v0.22.0).
	// Empty (default) = os.Hostname(). Set explicitly for tests or to override
	// the inferred name (e.g. "studio.eval-rig" instead of "Voights-Mac-Studio.local").
	WorkerHostID string `yaml:"worker_host_id" json:"worker_host_id,omitempty"`
}

// PluginsConfig specifies third-party plugins to install for an agent.
// Marketplaces are registered first, then plugins are installed from those marketplaces.
// This runs before task execution and is complementary to PluginDirs (static plugin paths).
type PluginsConfig struct {
	// Marketplaces to register (e.g., "anthropics/claude-code", "anthropics/skills")
	Marketplaces []string `yaml:"marketplaces" json:"marketplaces,omitempty"`
	// Plugins to install from registered marketplaces (e.g., "frontend-design@anthropics-claude-code")
	Install []string `yaml:"install" json:"install,omitempty"`
}

// AgentRegistry manages the set of configured agents.
// It provides thread-safe lookup by ID or inbox.
type AgentRegistry struct {
	mu      sync.RWMutex
	agents  map[string]*AgentConfig // key: agent ID
	byInbox map[string]*AgentConfig // key: exact inbox name
	// wildcards holds trailing-`*` inbox patterns, sorted by prefix length
	// DESC so the first prefix match is always the most specific one.
	// M-COORDINATOR-INBOX-WILDCARDS: without these, every package in a family
	// needs its own config entry, and a missing entry silently produced a task
	// with an empty AgentID (see resolveInboxAgent in daemon_tasks_polling.go).
	wildcards []wildcardEntry
	// triageOnly holds inboxes that are DELIBERATELY unserved by any agent
	// because a human triages them (M-MESSAGE-PLANE-FAIL-LOUD M2, decision D2).
	//
	// Without this, "no agent" and "agent forgotten" are the same state. On
	// 2026-08-26 that ambiguity sent a triage session chasing a phantom routing
	// gap on public-feedback and filing an issue (#900) for behaviour that was
	// deliberate: anonymous input is not handed to something that acts on it,
	// and Discord is the routing (verified delivering the same day).
	triageOnly map[string]bool

	// packageTemplate is the `package_agent_template` config section
	// (M-PKG-QUALITY-LADDER M6); nil = no derivation.
	packageTemplate *AgentConfig
}

// wildcardEntry is one trailing-`*` inbox pattern and the agent serving it.
type wildcardEntry struct {
	prefix string // pattern with the trailing "*" removed
	agent  *AgentConfig
}

// isWildcardInbox reports whether an inbox name is a pattern rather than a
// literal address. Only a trailing `*` is supported — full glob syntax is a
// documented non-goal, since `?`/`[abc]` buy nothing for `pkg:vendor/family_*`.
func isWildcardInbox(inbox string) bool {
	return strings.HasSuffix(inbox, "*")
}

// NewAgentRegistry creates an empty agent registry.
func NewAgentRegistry() *AgentRegistry {
	return &AgentRegistry{
		agents:     make(map[string]*AgentConfig),
		byInbox:    make(map[string]*AgentConfig),
		triageOnly: make(map[string]bool),
	}
}

// Register adds an agent to the registry.
// Returns an error if an agent with the same ID or inbox already exists.
func (r *AgentRegistry) Register(agent *AgentConfig) error {
	if agent == nil {
		return fmt.Errorf("agent config is nil")
	}
	if agent.ID == "" {
		return fmt.Errorf("agent ID is required")
	}
	if agent.Inbox == "" {
		return fmt.Errorf("agent inbox is required")
	}
	if err := ResolveIntentRows(agent); err != nil {
		return err
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	if _, exists := r.agents[agent.ID]; exists {
		return fmt.Errorf("agent with ID %q already registered", agent.ID)
	}
	if _, exists := r.byInbox[agent.Inbox]; exists {
		return fmt.Errorf("agent with inbox %q already registered", agent.Inbox)
	}
	if isWildcardInbox(agent.Inbox) {
		for _, w := range r.wildcards {
			if w.prefix == strings.TrimSuffix(agent.Inbox, "*") {
				return fmt.Errorf("agent with inbox %q already registered", agent.Inbox)
			}
		}
	}

	r.agents[agent.ID] = agent
	if isWildcardInbox(agent.Inbox) {
		r.wildcards = append(r.wildcards, wildcardEntry{
			prefix: strings.TrimSuffix(agent.Inbox, "*"),
			agent:  agent,
		})
		// Longest prefix first, so GetAgentForInbox can return the first match.
		sort.SliceStable(r.wildcards, func(i, j int) bool {
			return len(r.wildcards[i].prefix) > len(r.wildcards[j].prefix)
		})
	} else {
		r.byInbox[agent.Inbox] = agent
	}
	return nil
}

// GetAgentByID returns an agent by its ID.
// Returns nil if not found.
func (r *AgentRegistry) GetAgentByID(id string) *AgentConfig {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.agents[id]
}

// InboxForAgent resolves the inbox an agent actually watches, given its agent ID,
// reporting false when the agent is not registered.
//
// Agent ID and inbox name are NOT interchangeable, though they coincide for simple
// agents like "sprint-executor" and that coincidence hid a routing bug for months.
// Package agents are registered as ID "pkg-sunholo-auth" watching inbox
// "pkg:sunholo/auth". Completion handlers addressed notifications to task.AgentID,
// so replies to package feedback were posted to a literal inbox named
// "pkg-sunholo-auth" that no agent watches and no reader thinks to query. Prod on
// 2026-08-25 held both spellings side by side with unread messages in each — the
// original feedback under the colon form, the completion under the dash form.
//
// Callers keep the agent ID as their fallback: for ID == Inbox agents that is
// already correct, and an unknown agent is better served by the existing behaviour
// than by an empty inbox.
func (r *AgentRegistry) InboxForAgent(agentID string) (string, bool) {
	if r == nil {
		return "", false
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	agent := r.agents[agentID]
	if agent == nil || agent.Inbox == "" {
		return "", false
	}
	return agent.Inbox, true
}

// GetAgentForInbox returns the agent configured to watch the given inbox.
// Returns nil if no agent watches that inbox.
func (r *AgentRegistry) GetAgentForInbox(inbox string) *AgentConfig {
	r.mu.RLock()
	defer r.mu.RUnlock()

	// Exact registration always wins over any pattern, so a family glob can be
	// added without disturbing the packages that already name their own agent.
	if agent, ok := r.byInbox[inbox]; ok {
		return agent
	}
	// wildcards is sorted longest-prefix-first, so the first hit is the most
	// specific pattern: `pkg:sunholo/motoko_ext_*` beats a `pkg:*` catch-all.
	for _, w := range r.wildcards {
		if strings.HasPrefix(inbox, w.prefix) {
			return w.agent
		}
	}
	return nil
}

// ListAgents returns all registered agents.
func (r *AgentRegistry) ListAgents() []*AgentConfig {
	r.mu.RLock()
	defer r.mu.RUnlock()

	agents := make([]*AgentConfig, 0, len(r.agents))
	for _, agent := range r.agents {
		agents = append(agents, agent)
	}
	return agents
}

// ListInboxes returns all registered inbox names.
func (r *AgentRegistry) ListInboxes() []string {
	r.mu.RLock()
	defer r.mu.RUnlock()

	inboxes := make([]string, 0, len(r.byInbox)+len(r.wildcards))
	for inbox := range r.byInbox {
		inboxes = append(inboxes, inbox)
	}
	// Patterns are part of the routing table; omitting them would make a
	// wildcard-routed family look unrouted to anything auditing coverage.
	for _, w := range r.wildcards {
		inboxes = append(inboxes, w.prefix+"*")
	}
	return inboxes
}

// Count returns the number of registered agents.
func (r *AgentRegistry) Count() int {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return len(r.agents)
}

// Clear removes all registered agents.
func (r *AgentRegistry) Clear() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.agents = make(map[string]*AgentConfig)
	r.byInbox = make(map[string]*AgentConfig)
	r.wildcards = nil
}

// Unregister removes an agent by ID.
// Returns an error if the agent is not found.
func (r *AgentRegistry) Unregister(id string) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	agent, exists := r.agents[id]
	if !exists {
		return fmt.Errorf("agent %q not found", id)
	}

	delete(r.agents, id)
	if isWildcardInbox(agent.Inbox) {
		prefix := strings.TrimSuffix(agent.Inbox, "*")
		kept := r.wildcards[:0]
		for _, w := range r.wildcards {
			if w.prefix != prefix {
				kept = append(kept, w)
			}
		}
		r.wildcards = kept
	} else {
		delete(r.byInbox, agent.Inbox)
	}
	return nil
}

// HasAgent returns true if an agent with the given ID is registered.
func (r *AgentRegistry) HasAgent(id string) bool {
	r.mu.RLock()
	defer r.mu.RUnlock()
	_, exists := r.agents[id]
	return exists
}

// HasInbox returns true if an agent is registered for the given inbox.
func (r *AgentRegistry) HasInbox(inbox string) bool {
	r.mu.RLock()
	defer r.mu.RUnlock()
	if _, exists := r.byInbox[inbox]; exists {
		return true
	}
	// Must agree with GetAgentForInbox: a wildcard-served inbox IS routed, and
	// reporting otherwise would let a caller refuse mail the dispatcher accepts.
	for _, w := range r.wildcards {
		if strings.HasPrefix(inbox, w.prefix) {
			return true
		}
	}
	return false
}

// Validate checks that the registry is internally consistent.
// Returns a list of issues found.
func (r *AgentRegistry) Validate() []string {
	r.mu.RLock()
	defer r.mu.RUnlock()

	var issues []string

	for id, agent := range r.agents {
		if agent.ID != id {
			issues = append(issues, fmt.Sprintf("agent ID mismatch: key=%q, agent.ID=%q", id, agent.ID))
		}
		if agent.Workspace == "" {
			issues = append(issues, fmt.Sprintf("agent %q has no workspace configured", id))
		}
		if len(agent.Capabilities) == 0 {
			issues = append(issues, fmt.Sprintf("agent %q has no capabilities configured", id))
		}
		if err := agent.ValidateAutoMergeCode(); err != nil {
			issues = append(issues, fmt.Sprintf("agent %q: %v", id, err))
		}
		for _, repo := range agent.InputsAllow {
			if err := messaging.ValidateInputRepo(repo); err != nil {
				issues = append(issues, fmt.Sprintf("agent %q inputs_allow: %v", id, err))
			}
		}
		// Validate trigger_on_complete references
		for _, targetID := range agent.TriggerOnComplete {
			if _, exists := r.agents[targetID]; !exists {
				issues = append(issues, fmt.Sprintf("agent %q triggers unknown agent %q", id, targetID))
			}
		}
	}

	return issues
}

// =============================================================================
// Default Configs (Backwards Compatibility for AILANG Workflow)
// =============================================================================
// These functions provide legacy defaults for agents without explicit config.
// New agents should use explicit Invoke, OutputMarkers, and Approval config in YAML.
// These defaults are used by GetEffective*() methods when YAML config is not set.

// DefaultInvokeConfig returns the default invoke config for known AILANG agent IDs.
// Returns nil for unknown agents (no default behavior).
// Used by GetEffectiveInvokeConfig() when agent has no explicit YAML config.
func DefaultInvokeConfig(agentID string) *InvokeConfig {
	switch agentID {
	case "design-doc-creator":
		return &InvokeConfig{
			Type: "skill",
			Name: "design-doc-creator",
		}
	case "sprint-planner":
		return &InvokeConfig{
			Type: "skill",
			Name: "sprint-planner",
		}
	case "sprint-executor":
		return &InvokeConfig{
			Type: "skill",
			Name: "sprint-executor",
		}
	case "sprint-evaluator":
		return &InvokeConfig{
			Type: "skill",
			Name: "sprint-evaluator",
		}
	default:
		return nil
	}
}

// DefaultOutputMarkers returns the default output markers for known AILANG agent IDs.
// Returns nil for unknown agents (no markers expected).
// Used by GetEffectiveOutputMarkers() when agent has no explicit YAML config.
// Consider using ArtifactPatterns + git diff instead for deterministic artifact discovery.
func DefaultOutputMarkers(agentID string) []string {
	switch agentID {
	case "design-doc-creator":
		return []string{"DESIGN_DOC_PATH:"}
	case "sprint-planner":
		return []string{"SPRINT_PLAN_PATH:", "SPRINT_JSON_PATH:"}
	case "sprint-executor":
		return []string{"IMPLEMENTATION_COMPLETE:", "BRANCH_NAME:", "FILES_CREATED:", "FILES_MODIFIED:"}
	case "sprint-evaluator":
		// EVALUATION_VERDICT: is the one the coordinator parses (evaluation_verdict.go).
		return []string{"EVALUATION_SCORE:", "EVALUATION_ROUND:", "EVALUATION_REPORT_PATH:", "FEEDBACK_SUMMARY:", EvaluationVerdictMarker}
	default:
		return nil
	}
}

// DefaultArtifactPatterns returns the default file patterns for artifact discovery.
// These patterns are used with git diff to deterministically discover created/modified artifacts.
//
// For known AILANG agents, returns specific patterns for their typical outputs.
// For unknown agents, returns universal pattern "**/*" to discover ALL changed files.
// This ensures artifact discovery works for any agent without hardcoded configuration.
func DefaultArtifactPatterns(agentID string) []string {
	switch agentID {
	case "design-doc-creator":
		// Design docs only create .md files in design_docs/
		return []string{"design_docs/**/*.md"}
	case "sprint-planner":
		// Sprint planner creates design docs and JSON progress files
		return []string{"design_docs/**/*.md", ".ailang/state/sprints/*.json"}
	case "sprint-executor":
		// Sprint executor modifies many files - collect .go, .md, .json
		return []string{"**/*.go", "**/*.md", "**/*.json", "**/*.ail"}
	case "sprint-evaluator":
		// Sprint evaluator creates evaluation report JSON files
		return []string{".ailang/state/evaluations/*.json"}
	default:
		// Universal default: discover ALL changed files
		// No hardcoded agent IDs - works for any agent
		// GitHub comments will filter to .md files for human-readable summary
		return []string{"**/*"}
	}
}

// DefaultApprovalConfig returns the default approval config for known AILANG agent IDs.
// Returns nil for unknown agents (no approval workflow).
// Used by GetEffectiveApprovalConfig() when agent has no explicit YAML config.
func DefaultApprovalConfig(agentID string) *ApprovalConfig {
	switch agentID {
	case "design-doc-creator":
		return &ApprovalConfig{
			NeedsLabel:            "needs-design-approval",
			ApprovedLabel:         "design-approved",
			GithubCommentTemplate: "design_doc",
		}
	case "sprint-planner":
		return &ApprovalConfig{
			NeedsLabel:            "needs-sprint-approval",
			ApprovedLabel:         "sprint-approved",
			GithubCommentTemplate: "sprint_plan",
		}
	case "sprint-executor":
		return &ApprovalConfig{
			NeedsLabel:            "needs-implementation-approval",
			ApprovedLabel:         "implementation-approved",
			GithubCommentTemplate: "implementation",
		}
	case "sprint-evaluator":
		return &ApprovalConfig{
			NeedsLabel:            "needs-evaluation-approval",
			ApprovedLabel:         "evaluation-approved",
			GithubCommentTemplate: "evaluation",
		}
	default:
		return nil
	}
}

// PRApprovalLabel is the label a PR from this agent carries while it waits for a
// human: the agent's own NeedsLabel (needs-design-approval, needs-sprint-approval,
// ...), else needs-merge-approval. "" when the agent skips approval — nothing is
// waiting, so a "needs" label would be false.
func PRApprovalLabel(a *AgentConfig) string {
	if a == nil || a.SkipApproval {
		return ""
	}
	if cfg := a.GetEffectiveApprovalConfig(); cfg != nil && cfg.NeedsLabel != "" {
		return cfg.NeedsLabel
	}
	return "needs-merge-approval"
}

// GetEffectiveApprovalConfig returns the agent's approval config, or defaults for known agents.
func (a *AgentConfig) GetEffectiveApprovalConfig() *ApprovalConfig {
	if a.Approval != nil {
		return a.Approval
	}
	return DefaultApprovalConfig(a.ID)
}

// SetTriageOnlyInboxes declares which inboxes are deliberately human-triaged and
// therefore intentionally have no agent. Replaces any previous declaration.
func (r *AgentRegistry) SetTriageOnlyInboxes(inboxes []string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.triageOnly = make(map[string]bool, len(inboxes))
	for _, in := range inboxes {
		if in != "" {
			r.triageOnly[in] = true
		}
	}
}

// IsTriageOnly reports whether an inbox is declared human-triaged.
//
// This never changes dispatch behaviour — a triage-only inbox resolves to no
// agent exactly as before, and resolveInboxAgent still refuses it. It changes
// only whether the refusal is EXPECTED or a config gap worth reporting.
func (r *AgentRegistry) IsTriageOnly(inbox string) bool {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.triageOnly[inbox]
}

// TriageInboxes lists the inboxes declared human-triage, sorted.
//
// The declaration is the only thing that distinguishes "unrouted on purpose"
// from "unrouted by accident", so it has to be listable, not just queryable.
func (r *AgentRegistry) TriageInboxes() []string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]string, 0, len(r.triageOnly))
	for in := range r.triageOnly {
		out = append(out, in)
	}
	sort.Strings(out)
	return out
}

// IsUndeclaredUnrouted reports an inbox that has neither an agent nor a
// triage_only declaration — i.e. the third state D2 exists to eliminate.
//
// Every inbox should be one of: served by an agent, or declared human-triaged.
// Anything else is a config gap, and saying so is the difference between the
// operator learning about it now and rediscovering it during an incident.
func (r *AgentRegistry) IsUndeclaredUnrouted(inbox string) bool {
	if r.GetAgentForInbox(inbox) != nil {
		return false
	}
	return !r.IsTriageOnly(inbox)
}
