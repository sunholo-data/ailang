package opsconfig

import "strings"

// Variables the cloud dispatcher sets on a Cloud Run Job (`ailang coordinator
// execute-job`). They describe ONE task; nothing outside the job reads them.
const (
	// Supplied by Cloud Run itself: required for auditable credential ownership.
	EnvCloudRunExecution       = "CLOUD_RUN_EXECUTION"
	EnvClaudeCreditAccount     = "AILANG_CLAUDE_CREDIT_ACCOUNT"
	EnvAgentID                 = "AILANG_AGENT_ID"
	EnvMaxCostUSD              = "AILANG_MAX_COST_USD"
	EnvCascadeRootPackage      = "AILANG_CASCADE_ROOT_PACKAGE"
	EnvCascadeChangeClass      = "AILANG_CASCADE_CHANGE_CLASS"
	EnvCascadeToVersion        = "AILANG_CASCADE_TO_VERSION"
	EnvDirective               = "AILANG_DIRECTIVE"
	EnvDirectiveSource         = "AILANG_DIRECTIVE_SOURCE"
	EnvAutoMerge               = "AILANG_AUTO_MERGE"
	EnvAutoMergeCode           = "AILANG_AUTO_MERGE_CODE"
	EnvAutoMergeRequiredChecks = "AILANG_AUTO_MERGE_REQUIRED_CHECKS"
	EnvApproverSecret          = "AILANG_APPROVER_SECRET"
	EnvApproverIdentity        = "AILANG_APPROVER_IDENTITY"
	EnvArtifactPatterns        = "AILANG_ARTIFACT_PATTERNS"
	EnvTaskTitle               = "AILANG_TASK_TITLE"
	EnvPRLabels                = "AILANG_PR_LABELS"
	EnvMergeStarts             = "AILANG_MERGE_STARTS"
	EnvImageProvider           = "AILANG_IMAGE_PROVIDER"
	EnvProvider                = "AILANG_PROVIDER"
	EnvBranch                  = "AILANG_BRANCH"
	EnvPushBranch              = "AILANG_PUSH_BRANCH"
	EnvPluginRepo              = "AILANG_PLUGIN_REPO"
	EnvModel                   = "AILANG_MODEL"
	EnvTimeout                 = "AILANG_TIMEOUT"
	EnvIdleTimeout             = "AILANG_IDLE_TIMEOUT"
	EnvAcknowledgeOnly         = "AILANG_ACKNOWLEDGE_ONLY"
	EnvTaskShadow              = "AILANG_TASK_SHADOW"
	EnvShiftFacts              = "AILANG_SHIFT_FACTS"
	EnvShiftFactsVersion       = "AILANG_SHIFT_FACTS_VERSION"
	EnvJobMode                 = "AILANG_JOB_MODE"
	EnvShadowParent            = "AILANG_SHADOW_PARENT"
	EnvShadowPhase             = "AILANG_SHADOW_PHASE"
	EnvSubdirectory            = "AILANG_SUBDIRECTORY"
	EnvGitMode                 = "AILANG_GIT_MODE"
	EnvTaskInputs              = "AILANG_TASK_INPUTS"
	EnvSiteSlug                = "AILANG_SITE_SLUG"
	EnvBriefID                 = "AILANG_BRIEF_ID"
	EnvGitAuthorName           = "AILANG_GIT_AUTHOR_NAME"
	EnvGitAuthorEmail          = "AILANG_GIT_AUTHOR_EMAIL"
	EnvSSHKeySecret            = "AILANG_SSH_KEY_SECRET"
	// M-AGENT-AILANG-ONLY-EXECUTION: the tool-policy lane and its program
	// policy, delivered to a Cloud Run Job by CONTENT (the container cannot see
	// the coordinator's filesystem). execute-job materialises the TOML read-only
	// outside the workspace and exports AILANG_AGENT_POLICY for the pi tool.
	EnvToolPolicy      = "AILANG_TOOL_POLICY"
	EnvAgentPolicyTOML = "AILANG_AGENT_POLICY_TOML"
	// EnvAgentPolicy is the materialised policy PATH the pi tools and
	// `ailang policy-tool` read (M-EXECUTOR-POLICY-HARDENING M4): set by the
	// launcher (execute-job / the coordinator), never by the model.
	EnvAgentPolicy  = "AILANG_AGENT_POLICY"
	EnvSSHHostAlias = "AILANG_SSH_HOST_ALIAS"
)

// DefaultJobBranch is the branch a job clones when AILANG_BRANCH is unset.
const DefaultJobBranch = "dev"

var jobVars = []Var{
	{EnvClaudeCreditAccount, "", AreaJob, "Explicit guarded Claude API-credit lane; anthropic-api-credits requires a gateway capability, HTTPS origin, pinned Haiku 5.5 and finite positive task budget at most $2."},
	{EnvTaskInputs, "", AreaJob, "JSON task inputs fetched by the cloud job parent before the executor; malformed values fail the task."},
	{EnvCloudRunExecution, "", AreaJob, "Cloud Run execution identity supplied by the runtime; required for exclusive subscription credential ownership."},
	{EnvAgentID, "", AreaJob, "Agent the job runs as; recorded on spans and completions."},
	{EnvMaxCostUSD, "", AreaJob, "Per-task cost budget in USD; the guarded Claude credit lane rejects unset/malformed/nonpositive budgets and caps tasks at $2; legacy lanes log and ignore malformed values."},
	{EnvCascadeRootPackage, "", AreaJob, "Root package of a package cascade; when set the job tries the deterministic bump first and the PR is labelled and titled as a cascade."},
	{EnvCascadeChangeClass, "", AreaJob, "Change class of the cascade (A content-only, B additive, ...); decides whether the deterministic path applies."},
	{EnvCascadeToVersion, "", AreaJob, "Version the cascade bumps the dependency to."},
	{EnvDirective, "", AreaJob, "Inline task directive; read only when AILANG_DIRECTIVE_SOURCE is unset (a coordinator older than the Firestore hand-off). Cloud Run caps it at 32,768 bytes."},
	{EnvDirectiveSource, "", AreaJob, "Where the job reads its directive: \"firestore\" = task_directives/<AILANG_TASK_ID>, and a missing document fails the task. Unset = AILANG_DIRECTIVE."},
	{EnvAutoMerge, "0", AreaJob, "1 lets the job enable native auto-merge on scoped PRs; code requires a separate opt-in."},
	{EnvAutoMergeCode, "0", AreaJob, "1 opts in to scoped code auto-merge with required checks and a non-author approver."},
	{EnvAutoMergeRequiredChecks, "", AreaJob, "Newline-separated check names required by the target ruleset and verified on base HEAD."},
	{EnvApproverSecret, "", AreaJob, "Secret Manager name holding the non-author token; never token material."},
	{EnvApproverIdentity, "", AreaJob, "Expected non-author GitHub login."},
	{EnvArtifactPatterns, "", AreaJob, "Newline-separated path patterns the dispatcher declared as the task's artifacts; the auto-merge scope guard."},
	{EnvTaskTitle, "", AreaJob, "Human-written task title used as the message subject; unset derives one from the directive."},
	{EnvPRLabels, "", AreaJob, "Comma-separated labels the job adds to its PR besides agent-task (the agent's needs-*-approval label)."},
	{EnvMergeStarts, "", AreaJob, "Comma-separated agents that approving this task hands off to; the PR says merging starts them."},
	{EnvImageProvider, "", AreaJob, "Which provider image the job believes it runs in; verified against AILANG_PROVIDER and printed by preflight diagnostics."},
	{EnvProvider, "", AreaJob, "Provider the dispatcher requested for the task; deliberately not defaulted, the job resolves and verifies it against the image."},
	{EnvBranch, DefaultJobBranch, AreaJob, "Branch the job clones and branches from."},
	{EnvPushBranch, "", AreaJob, "Branch the job commits to and pushes directly (skip_approval agents); set, it also replaces the clone branch."},
	{EnvPluginRepo, "", AreaJob, "Repository of shared skills cloned into the job's plugin directory."},
	{EnvModel, "", AreaJob, "Model the executor runs; there is no default (an empty value fails at the point of use), and it names the commit co-author."},
	{EnvTimeout, "", AreaJob, "Executor wall-clock as a Go duration; unset means the coordinator's default task timeout (2h)."},
	{EnvIdleTimeout, "", AreaJob, "Max silence BETWEEN executor output events as a Go duration, distinct from the wall-clock ceiling; unset means the executor default (3m). Set by the dispatcher from the agent's idle_timeout — before 2026-09-22 it did not travel, so every cloud task ran at 3m whatever the registry declared."},
	{EnvAcknowledgeOnly, "false", AreaJob, "Exactly true declares the task acknowledge-only (no file changes expected); anything else means changes were expected, so an older dispatcher fails loud rather than lenient."},
	{EnvJobMode, "", AreaJob, "What execute-job does: unset runs the agent on the task; shadow_grade runs the mechanical grade of a shadow comparison (AILANG gates only, under the agent's policy, no agent, no push) and writes the result to Firestore."},
	{EnvShadowParent, "", AreaJob, "The primary task whose shadow comparison a shadow_grade job grades."},
	{EnvShadowPhase, "mechanical", AreaJob, "Which shadow_grade phase the job runs: mechanical (AILANG gates on each diff), merged_tests (the merged PR's *_test.ail files on each diff) or review (the off-Anthropic reviewer, model from AILANG_MODEL, capped by AILANG_MAX_COST_USD)."},
	{EnvShiftFacts, "", AreaJob, "The shift-facts header (M-COUNTING-HOUSE-DISCIPLINE M9), set by the dispatcher from the agent's intent rows: delivered in the agent's system role (appended to the harness's own system prompt where the executor can, else ahead of the directive). Empty = no header."},
	{EnvShiftFactsVersion, "", AreaJob, "The version of AILANG_SHIFT_FACTS's wording, banked on the completion as header_version so a change of wording is visible in the data."},
	{EnvTaskShadow, "false", AreaJob, "Exactly true marks a shadow run (M-AILANG-LANE-EXECUTOR-SHADOW): the job keeps its diff and artifacts but skips the deploy-key preflight, the push and the PR, and gives the agent no git credential."},
	{EnvSubdirectory, "", AreaJob, "Monorepo subdirectory the executor is scoped to, relative to the clone."},
	{EnvGitMode, "", AreaJob, "Git mode the executor's children run under; unset, the job exports guardrails before starting the executor."},
	{EnvSiteSlug, "", AreaJob, "Site slug that turns the job's commit into a structured Build: <slug> message."},
	{EnvBriefID, "", AreaJob, "Brief id appended to the structured commit subject when AILANG_SITE_SLUG is set."},
	{EnvGitAuthorName, "", AreaJob, "git user.name for the job's commits; applied only together with AILANG_GIT_AUTHOR_EMAIL, since a half-configured identity is worse than the container default."},
	{EnvGitAuthorEmail, "", AreaJob, "git user.email for the job's commits; see AILANG_GIT_AUTHOR_NAME."},
	{EnvSSHKeySecret, "", AreaJob, "Secret Manager secret NAME holding a deploy key (never the key itself); set means the job installs it."},
	{EnvSSHHostAlias, "agent-repo", AreaJob, "SSH host alias the deploy key is installed under."},
	{EnvToolPolicy, "", AreaJob, "Tool-policy profile for the executor (full | ailang_only | canonical list); unset = the CLI's own defaults. Banked as tool_policy on the row."},
	{EnvAgentPolicyTOML, "", AreaJob, "Program policy (agent-policy.toml CONTENT) an ailang_only job's ailang_run is gated by; materialised read-only by execute-job. Unset = ailang_run refuses (default-deny)."},
	{EnvAgentPolicy, "", AreaJob, "Materialised program-policy PATH the ailang_only lane's tools (ailang_run, ailang_cli, ailang_read/write/edit via `ailang policy-tool`) are gated by; exported by the launcher, never set by the model. Unset = the tools refuse (default-deny). policy-tool pins it on every CLI child; set, `ailang examples` ignores working-directory examples/ dirs."},
}

// ToolPolicy returns AILANG_TOOL_POLICY, "" when unset.
func ToolPolicy() string { return strings.TrimSpace(get(EnvToolPolicy)) }

// AgentPolicyTOML returns AILANG_AGENT_POLICY_TOML verbatim, "" when unset.
func AgentPolicyTOML() string { return get(EnvAgentPolicyTOML) }

// AgentPolicy returns the materialised policy path (AILANG_AGENT_POLICY), "" when unset.
func AgentPolicy() string { return strings.TrimSpace(get(EnvAgentPolicy)) }

// AgentID returns AILANG_AGENT_ID, "" when unset.
func AgentID() string { return get(EnvAgentID) }

// CascadeChangeClass returns AILANG_CASCADE_CHANGE_CLASS, "" when unset.
func CascadeChangeClass() string { return get(EnvCascadeChangeClass) }

// CascadeToVersion returns AILANG_CASCADE_TO_VERSION, "" when unset.
func CascadeToVersion() string { return get(EnvCascadeToVersion) }

// Provider returns AILANG_PROVIDER, "" when unset.
func Provider() string { return get(EnvProvider) }

// Branch returns AILANG_BRANCH, default dev.
func Branch() string { return getOr(EnvBranch) }

// PushBranch returns AILANG_PUSH_BRANCH, "" when unset.
func PushBranch() string { return get(EnvPushBranch) }

// PluginRepo returns AILANG_PLUGIN_REPO, "" when unset.
func PluginRepo() string { return get(EnvPluginRepo) }

// Model returns AILANG_MODEL, "" when unset.
func Model() string { return get(EnvModel) }

// Timeout returns AILANG_TIMEOUT verbatim, "" when unset; the job applies
// the coordinator's default and parses it.
func Timeout() string { return get(EnvTimeout) }

// IdleTimeout returns AILANG_IDLE_TIMEOUT verbatim, "" when unset; the job
// parses it and falls back to the executor default.
func IdleTimeout() string { return get(EnvIdleTimeout) }

// AcknowledgeOnly reports AILANG_ACKNOWLEDGE_ONLY=true exactly.
func AcknowledgeOnly() bool { return get(EnvAcknowledgeOnly) == "true" }

// JobModeShadowGrade is the AILANG_JOB_MODE that grades a shadow comparison.
const JobModeShadowGrade = "shadow_grade"

// JobMode returns AILANG_JOB_MODE, "" when unset (run the agent).
func JobMode() string { return get(EnvJobMode) }

// ShadowParent returns AILANG_SHADOW_PARENT, "" when unset.
func ShadowParent() string { return get(EnvShadowParent) }

// Shadow grade phases (AILANG_SHADOW_PHASE).
const (
	ShadowPhaseMechanical  = "mechanical"
	ShadowPhaseMergedTests = "merged_tests"
	ShadowPhaseReview      = "review"
)

// ShadowPhase returns AILANG_SHADOW_PHASE, "mechanical" when unset.
func ShadowPhase() string {
	if p := get(EnvShadowPhase); p != "" {
		return p
	}
	return ShadowPhaseMechanical
}

// TaskShadow reports AILANG_TASK_SHADOW=true exactly: a shadow run, which must
// write nothing outside its run directory.
func TaskShadow() bool { return get(EnvTaskShadow) == "true" }

// ShiftFacts returns AILANG_SHIFT_FACTS, "" when unset.
func ShiftFacts() string { return get(EnvShiftFacts) }

// ShiftFactsVersion returns AILANG_SHIFT_FACTS_VERSION, "" when unset.
func ShiftFactsVersion() string { return get(EnvShiftFactsVersion) }

// Subdirectory returns AILANG_SUBDIRECTORY, "" when unset.
func Subdirectory() string { return get(EnvSubdirectory) }

// GitModeSet reports whether AILANG_GIT_MODE is set to anything.
func GitModeSet() bool { return get(EnvGitMode) != "" }

// SiteSlug returns AILANG_SITE_SLUG, "" when unset.
func SiteSlug() string { return get(EnvSiteSlug) }

// BriefID returns AILANG_BRIEF_ID, "" when unset.
func BriefID() string { return get(EnvBriefID) }

// GitAuthor returns the trimmed AILANG_GIT_AUTHOR_NAME and
// AILANG_GIT_AUTHOR_EMAIL, each "" when unset.
func GitAuthor() (name, email string) {
	return strings.TrimSpace(get(EnvGitAuthorName)), strings.TrimSpace(get(EnvGitAuthorEmail))
}

// MaxCostUSD returns AILANG_MAX_COST_USD verbatim, "" when unset; the job
// parses and reports a malformed value itself.
func MaxCostUSD() string { return get(EnvMaxCostUSD) }

// CascadeRootPackage returns AILANG_CASCADE_ROOT_PACKAGE, "" when unset.
func CascadeRootPackage() string { return get(EnvCascadeRootPackage) }

// Directive returns AILANG_DIRECTIVE, "" when unset.
func Directive() string { return get(EnvDirective) }

// DirectiveSourceFirestore is the AILANG_DIRECTIVE_SOURCE value naming the
// task_directives Firestore collection.
const DirectiveSourceFirestore = "firestore"

// DirectiveSource returns AILANG_DIRECTIVE_SOURCE, "" when unset.
func DirectiveSource() string { return get(EnvDirectiveSource) }

// PRLabels returns AILANG_PR_LABELS split on commas, empty entries dropped.
func PRLabels() []string { return splitCSV(get(EnvPRLabels)) }

// MergeStarts returns AILANG_MERGE_STARTS split on commas, empty entries dropped.
func MergeStarts() []string { return splitCSV(get(EnvMergeStarts)) }

func splitCSV(s string) []string {
	var out []string
	for _, p := range strings.Split(s, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// AutoMerge reports AILANG_AUTO_MERGE=1.
func AutoMerge() bool { return getOr(EnvAutoMerge) == "1" }

// ArtifactPatterns returns the trimmed AILANG_ARTIFACT_PATTERNS, "" when unset.
func ArtifactPatterns() string { return strings.TrimSpace(get(EnvArtifactPatterns)) }

// TaskTitle returns the trimmed AILANG_TASK_TITLE, "" when unset.
func TaskTitle() string { return strings.TrimSpace(get(EnvTaskTitle)) }

// ImageProvider returns the trimmed AILANG_IMAGE_PROVIDER, "" when unset.
func ImageProvider() string { return strings.TrimSpace(get(EnvImageProvider)) }

// SSHKeySecret returns the trimmed AILANG_SSH_KEY_SECRET, "" when unset.
func SSHKeySecret() string { return strings.TrimSpace(get(EnvSSHKeySecret)) }

// SSHHostAlias returns the trimmed AILANG_SSH_HOST_ALIAS, default agent-repo.
func SSHHostAlias() string {
	if v := strings.TrimSpace(get(EnvSSHHostAlias)); v != "" {
		return v
	}
	return defaultOf(EnvSSHHostAlias)
}

// AutoMergeCode reports the explicit code opt-in.
func AutoMergeCode() bool { return getOr(EnvAutoMergeCode) == "1" }

// AutoMergeRequiredChecks preserves commas within check names.
func AutoMergeRequiredChecks() []string {
	raw := strings.TrimSpace(get(EnvAutoMergeRequiredChecks))
	if raw == "" {
		return nil
	}
	out := strings.Split(raw, "\n")
	for i := range out {
		out[i] = strings.TrimSpace(out[i])
	}
	return out
}

// ApproverSecret returns a secret name, never its material.
func ApproverSecret() string { return strings.TrimSpace(get(EnvApproverSecret)) }

// ApproverIdentity returns the expected GitHub login.
func ApproverIdentity() string { return strings.TrimSpace(get(EnvApproverIdentity)) }

// TaskInputs returns task metadata verbatim; the job validates it before fetching.
func TaskInputs() string { return get(EnvTaskInputs) }

// CloudRunExecution returns the execution identity supplied by Cloud Run, empty outside a job.
func CloudRunExecution() string { return get(EnvCloudRunExecution) }

func ClaudeCreditAccount() string { return get(EnvClaudeCreditAccount) }
