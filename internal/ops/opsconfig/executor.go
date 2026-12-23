package opsconfig

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"
)

// Executor selection and the per-executor knobs (claude, codex, motoko).
const (
	EnvExecutor              = "AILANG_EXECUTOR"
	EnvAuthMode              = "AILANG_AUTH_MODE"
	EnvClaudeConfigDir       = "CLAUDE_CONFIG_DIR"
	EnvMotokoRepo            = "MOTOKO_REPO"
	EnvMotokoSystemRole      = "AILANG_MOTOKO_SYSTEM_ROLE"
	EnvMotokoAgentSystemFile = "AILANG_MOTOKO_AGENT_SYSTEM_FILE"
	// M-EXECUTOR-ENV-HARDENING: the operator's extra inherit grants for agent
	// children, and how a cloud job hands the child git credentials.
	EnvExecutorEnvInherit  = "AILANG_EXECUTOR_ENV_INHERIT"
	EnvChildGitCredentials = "AILANG_CHILD_GIT_CREDENTIALS"
	// M-COUNTING-HOUSE-DISCIPLINE M5 (D3): the read-only token a child gets in
	// `read` mode. A separate secret, never GITHUB_TOKEN.
	EnvChildGitReadToken = "AILANG_CHILD_GIT_READ_TOKEN"
	// The read-only GitHub App that mints a per-task, per-repository
	// contents:read token in `read` mode (preferred to the static token).
	EnvChildGitAppID  = "AILANG_CHILD_GIT_APP_ID"
	EnvChildGitAppKey = "AILANG_CHILD_GIT_APP_KEY"
	// M-AGY-EXECUTOR: where the agy executor keeps one HOME per auth route.
	EnvAgyHomeRoot = "AILANG_AGY_HOME_ROOT"
	// The fine-tune harness's extra pi extensions (tools/finetune/run_g2c.sh).
	EnvPiExtraExt = "AILANG_PI_EXTRA_EXT"
)

// Child git credential modes (AILANG_CHILD_GIT_CREDENTIALS).
//
// none (the default) gives the child nothing: the wrapper clones, pushes and
// opens the PR, and its push is the only write path (D3). read gives the child
// a read-only token for the task's repository, for agents whose work needs to
// fetch it. repo, the old default, hands the child the fleet's push-capable
// token scoped by URL; it stays selectable as the rollback lever until read is
// rolled out, and is deleted after.
const (
	ChildGitCredentialsNone = "none"
	ChildGitCredentialsRead = "read"
	ChildGitCredentialsRepo = "repo"
)

var executorVars = []Var{
	{EnvExecutor, "", AreaExecutor, "Executor name that overrides the config file's default_executor."},
	{EnvAuthMode, "", AreaExecutor, "apikey makes the claude executor use ANTHROPIC_API_KEY (billed; set only on the guarded claude-credit jobs, where the key is a task-scoped gateway capability); anything else writes the OAuth credentials file from CLAUDE_CODE_OAUTH_TOKEN (subscription)."},
	{EnvClaudeConfigDir, "", AreaExecutor, "Claude Code's config dir; when set the executor also writes credentials there (never under /artifacts). The cloud job sets it to a local per-task dir whose projects/ links to the artifacts bucket."},
	{EnvMotokoRepo, "", AreaExecutor, "motoko_agent checkout whose .motoko/logfile holds session JSONL; MOTOKO.md says which one evals use."},
	{EnvMotokoSystemRole, "1", AreaExecutor, "0 stops motoko receiving the teaching prompt in the system role (the default sends it there; reverting to gated is a known regression)."},
	{EnvMotokoAgentSystemFile, "", AreaExecutor, "File whose content becomes motoko's system-role prompt for an A/B, keeping the teaching in the user message."},
	{EnvExecutorEnvInherit, "", AreaExecutor, "Comma-separated variable names an agent child may inherit beyond its default-deny profile (M-EXECUTOR-ENV-HARDENING), credentials included; an operator grant, never read from a task. The rollback lever when a lane needs a variable the profile drops."},
	{EnvAgyHomeRoot, "", AreaExecutor, "Directory holding the agy executor's isolated HOMEs, one per auth route (subscription/, apikey/); empty means ~/.ailang/state/agy. The subscription HOME is where `make agy-signin` signs the dedicated Google account in."},
	{EnvPiExtraExt, "", AreaExecutor, "Comma-separated pi extension paths added to every pi run as `-e <path>` after the standard extensions; empty adds none. Set by the fine-tune harness (tools/finetune/run_g2c.sh) to load its auto-check extension."},
	{EnvChildGitCredentials, ChildGitCredentialsNone, AreaExecutor, "How a cloud job gives the agent child git credentials: none = nothing (the child cannot authenticate git; the wrapper's push is the only write path, M-COUNTING-HOUSE-DISCIPLINE D3); read = a per-task 0600 credential file, scoped by URL to the task's repository, holding a read-only token: minted per task by the GitHub App AILANG_CHILD_GIT_APP_ID when set, else AILANG_CHILD_GIT_READ_TOKEN (read with neither, or a failed mint, refuses the dispatch, ineligible_child_credential); repo = the same file holding GITHUB_TOKEN, the rollback lever, deleted once read is rolled out. GITHUB_TOKEN never enters the child's environment in any mode."},
	{EnvChildGitReadToken, "", AreaExecutor, "Read-only GitHub token (contents:read) a cloud job's agent child gets when AILANG_CHILD_GIT_CREDENTIALS=read and no AILANG_CHILD_GIT_APP_ID is set; a separate secret from GITHUB_TOKEN, which is never used in its place."},
	{EnvChildGitAppID, "", AreaExecutor, "App ID (or Client ID) of a GitHub App holding contents:read and nothing else. When set, AILANG_CHILD_GIT_CREDENTIALS=read mints the child a token per task, scoped to the task's repository and contents:read, expiring within the hour; a failed mint refuses the dispatch and never falls back to AILANG_CHILD_GIT_READ_TOKEN or GITHUB_TOKEN. Never the fleet's read/write app: the job holds its key."},
	{EnvChildGitAppKey, "", AreaExecutor, "PEM private key of the AILANG_CHILD_GIT_APP_ID app (a Secret Manager secret). Credential-shaped, so the agent child never inherits it."},
}

// Executor returns AILANG_EXECUTOR, "" when unset.
func Executor() string { return get(EnvExecutor) }

// AuthMode returns AILANG_AUTH_MODE, "" when unset.
func AuthMode() string { return get(EnvAuthMode) }

// ClaudeConfigDir returns CLAUDE_CONFIG_DIR, "" when unset.
func ClaudeConfigDir() string { return get(EnvClaudeConfigDir) }

// MotokoRepo returns MOTOKO_REPO, "" when unset.
func MotokoRepo() string { return get(EnvMotokoRepo) }

// MotokoSystemRole reports whether the teaching goes in motoko's system
// role: anything but AILANG_MOTOKO_SYSTEM_ROLE=0.
func MotokoSystemRole() bool { return getOr(EnvMotokoSystemRole) != "0" }

// MotokoAgentSystemFile returns AILANG_MOTOKO_AGENT_SYSTEM_FILE, "" when unset.
func MotokoAgentSystemFile() string { return get(EnvMotokoAgentSystemFile) }

// ExecutorEnvInherit returns the AILANG_EXECUTOR_ENV_INHERIT names, trimmed
// and sorted; nil when unset.
func ExecutorEnvInherit() []string {
	var out []string
	for _, n := range strings.Split(get(EnvExecutorEnvInherit), ",") {
		if n = strings.TrimSpace(n); n != "" {
			out = append(out, n)
		}
	}
	sort.Strings(out)
	return out
}

// AgyHomeRoot returns AILANG_AGY_HOME_ROOT, "" when unset (the executor
// then uses ~/.ailang/state/agy).
func AgyHomeRoot() string { return get(EnvAgyHomeRoot) }

// PiExtraExt returns the extra pi extension paths from AILANG_PI_EXTRA_EXT,
// trimmed, with empty entries dropped; nil when unset.
func PiExtraExt() []string {
	var out []string
	for _, p := range strings.Split(get(EnvPiExtraExt), ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// AgyHomeRootFor is the agy executor's HOME root for an operator home:
// AILANG_AGY_HOME_ROOT, else <home>/.ailang/state/agy. The ONE definition the
// executor (which runs agy there) and the quota observer (which reads the
// subscription's quota there) share, so they cannot look in different places.
func AgyHomeRootFor(home string) string {
	if r := AgyHomeRoot(); r != "" {
		return r
	}
	return filepath.Join(home, ".ailang", "state", "agy")
}

// AgyBinFor is where the agy executor's PINNED binary lives for an operator home:
// <agy HOME root>/bin/agy (tools/agy/install.sh puts it there). Deliberately NOT
// ~/.local/bin/agy: that path belongs to interactive agy, which updates itself
// whenever it runs without AGY_CLI_DISABLE_AUTO_UPDATE. Measured 2026-11-24: an
// interactive session started 08:52:32 replaced the shared binary 1.5.15 -> 1.5.16
// at 08:52:37, and executor runs carried on, unpinned, on the new version.
func AgyBinFor(home string) string { return filepath.Join(AgyHomeRootFor(home), "bin", "agy") }

// ChildGitCredentials returns the AILANG_CHILD_GIT_CREDENTIALS mode, or an
// error naming the variable for a value that is neither mode (no silent
// fallback to either).
func ChildGitCredentials() (string, error) {
	switch v := strings.TrimSpace(getOr(EnvChildGitCredentials)); v {
	case ChildGitCredentialsNone, ChildGitCredentialsRead, ChildGitCredentialsRepo:
		return v, nil
	default:
		return "", fmt.Errorf("%s=%q: want %q, %q or %q", EnvChildGitCredentials, v, ChildGitCredentialsNone, ChildGitCredentialsRead, ChildGitCredentialsRepo)
	}
}

// ChildGitReadToken returns AILANG_CHILD_GIT_READ_TOKEN, trimmed (Secret
// Manager values can carry a trailing newline); "" when unset.
func ChildGitReadToken() string { return strings.TrimSpace(get(EnvChildGitReadToken)) }

// ChildGitAppID returns AILANG_CHILD_GIT_APP_ID, trimmed; "" when unset.
func ChildGitAppID() string { return strings.TrimSpace(get(EnvChildGitAppID)) }

// ChildGitAppKey returns AILANG_CHILD_GIT_APP_KEY (PEM), "" when unset.
func ChildGitAppKey() string { return get(EnvChildGitAppKey) }
