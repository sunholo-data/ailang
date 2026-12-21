package codex

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/sunholo-data/ailang/internal/ops/executor"
)

// Codex has no per-tool allowlist: it always exposes a shell, and what that
// shell may do is set by the sandbox mode. So Task.AllowedTools reaches Codex
// as a sandbox decision, made here once for every launch path (exec argv in
// buildCodexArgs, the daemon's thread/start in daemonExecution).
//
//	nil                        → the CLI default: danger-full-access with the
//	                             bypass flag on exec (unchanged behaviour)
//	only read-only names       → --sandbox read-only, approval_policy "never",
//	                             NO bypass flag; WebFetch/WebSearch turn on
//	                             Codex's hosted web_search, otherwise it is off
//	anything else, or []       → refused, naming the tools Codex cannot express
//
// workspace-write is deliberately NOT used: it would give a list without Bash a
// shell that can write, and a list with Bash a shell narrower than Bash means
// elsewhere (no network, writes only under the workspace). Neither is exact, and
// a silently different surface is the thing this file exists to stop.

const (
	sandboxFullAccess  = "danger-full-access"
	sandboxReadOnly    = "read-only"
	approvalNever      = "never"
	webSearchLive      = "live"
	webSearchDisabled  = "disabled"
	bypassApprovalFlag = "--dangerously-bypass-approvals-and-sandbox"
)

// codexReadOnlyTools are the canonical names (executor.CanonicalTools) whose
// whole capability is a local read, so a read-only sandbox loses nothing they
// grant. The read-only sandbox can read the whole host, which is wider than
// AilangRead's policy root: it cannot write, reach the network, or escalate.
var codexReadOnlyTools = map[string]bool{
	"Read": true, "Grep": true, "Glob": true,
	"AilangRead": true, "AilangCheck": true,
	"BuiltinsSearch": true, "ExamplesSearch": true,
}

// codexWebTools map to Codex's hosted web_search tool. It runs on the
// provider's side, not in the local sandbox, so it works under read-only and
// gives the shell no network. "live" fetches current pages, which is what
// WebFetch asks for; Codex has no separate fetch tool.
var codexWebTools = map[string]bool{"WebFetch": true, "WebSearch": true}

// codexPermissions is how one task's tool policy is launched on Codex.
type codexPermissions struct {
	Sandbox        string // danger-full-access | read-only
	ApprovalPolicy string // always never: nobody is there to approve
	Bypass         bool   // exec only: pass bypassApprovalFlag instead of a sandbox
	WebSearch      string // "" leaves Codex's default; live | disabled
}

// resolveCodexPermissions is the one place a Codex launch decides its sandbox.
// It returns an error, never a wider surface, when the allowlist names a tool
// the read-only sandbox cannot express.
func resolveCodexPermissions(allowed []string) (codexPermissions, error) {
	if allowed == nil {
		return codexPermissions{Sandbox: sandboxFullAccess, ApprovalPolicy: approvalNever, Bypass: true}, nil
	}
	if len(allowed) == 0 {
		return codexPermissions{}, fmt.Errorf("codex cannot honour this task's tool policy: it allows no tools, but Codex always exposes a shell. Refusing rather than running with wider tools than asked")
	}
	perms := codexPermissions{Sandbox: sandboxReadOnly, ApprovalPolicy: approvalNever, WebSearch: webSearchDisabled}
	var refused []string
	for _, t := range allowed {
		switch {
		case codexReadOnlyTools[t]:
		case codexWebTools[t]:
			perms.WebSearch = webSearchLive
		default:
			refused = append(refused, t)
		}
	}
	if len(refused) > 0 {
		return codexPermissions{}, fmt.Errorf("codex cannot honour this task's tool policy: %s cannot be expressed by Codex's read-only sandbox, and its writable sandboxes are not an exact match (allowed: %s). Refusing rather than running with wider tools than asked. Use an executor that maps these tools (pi, claude), or clear tool_policy for a full-access Codex run",
			strings.Join(refused, ", "), strings.Join(allowed, ", "))
	}
	return perms, nil
}

// execArgs is the codex exec argv fragment for these permissions.
func (p codexPermissions) execArgs() []string {
	if p.Bypass {
		return []string{bypassApprovalFlag}
	}
	args := []string{"--sandbox", p.Sandbox, "-c", "approval_policy=" + tomlString(p.ApprovalPolicy)}
	if p.WebSearch != "" {
		args = append(args, "-c", "web_search="+tomlString(p.WebSearch))
	}
	return args
}

// daemonConfig adds the config keys the daemon's thread/start cannot carry as
// top-level fields (sandbox and approval policy travel as their own fields).
func (p codexPermissions) daemonConfig(cfg map[string]any) {
	if p.WebSearch != "" {
		cfg["web_search"] = p.WebSearch
	}
}

// toolPolicy is what Result.ToolPolicy banks for a Codex run.
func (p codexPermissions) toolPolicy() []string {
	if p.Bypass {
		return []string{executor.ToolPolicyCLIDefault}
	}
	out := []string{"sandbox:" + p.Sandbox, "approval:" + p.ApprovalPolicy}
	if p.WebSearch != "" {
		out = append(out, "web_search:"+p.WebSearch)
	}
	return out
}

func tomlString(s string) string { return strconv.Quote(s) }
