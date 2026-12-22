package cli

import (
	"context"
	"io"
	"time"

	"github.com/sunholo-data/ailang/internal/ai"
	"github.com/sunholo-data/ailang/internal/apiserver"
	"github.com/sunholo-data/ailang/internal/clikit"
	"github.com/sunholo-data/ailang/internal/ops/executor"
	"github.com/sunholo-data/ailang/internal/ops/observatory"
)

// Register installs cmd/ailang's dispatcher callbacks into internal/ops/cli
// and wires the S1 (observatory health probe), S7 (submit_feedback MCP tool),
// and S8 (package publish/upgrade/ratchet messaging) registration seams.
func Register(h clikit.OpsHooks) {
	hostHooks = h

	if h.SetProbeObservatory != nil {
		h.SetProbeObservatory(func() {
			observatory.CheckHealth(observatory.DefaultDatabasePath())
		})
	}

	apiserver.RegisterFeedbackTool(opsHandleSubmitFeedback)

	if h.SetPkgEmitPublish != nil {
		h.SetPkgEmitPublish(opsEmitPublishMessages)
	}
	if h.SetPkgSendUpgrade != nil {
		h.SetPkgSendUpgrade(opsSendUpgradeEnvelope)
	}
	if h.SetPkgCheckRatchet != nil {
		h.SetPkgCheckRatchet(opsCheckRatchetInbox)
	}
}

// PlatformCommands returns the Internal-tier and message-plane rows of the
// platform command table.
func PlatformCommands() []Command { return platformCommands() }

// EvalCommands returns the benchmark and eval-analysis command rows.
func EvalCommands() []Command { return evalCommands() }

// OpsLanguageCommands returns the two Internal-tier dev commands that live in
// the language-startup table (select-best, ast-edit).
func OpsLanguageCommands() []Command {
	return []Command{
		{
			Name:     "select-best",
			Group:    groupDev,
			Language: true,
			Summary:  "Pick the best candidate from generated variants",
			Run:      noArgs(runSelectBest),
		},
		{
			Name:     "ast-edit",
			Group:    groupDev,
			Language: true,
			Summary:  "Structural edit of an AILANG declaration",
			Run:      noArgs(runAstEdit),
		},
	}
}

// FoldedNamespaces returns the legacy top-level namespaces folded into chains.
func FoldedNamespaces() []foldedNamespace { return foldedNamespaces() }

// LookupFoldedNamespace resolves a folded namespace by its subcommand name.
func LookupFoldedNamespace(sub string) *foldedNamespace { return lookupFoldedNamespace(sub) }

// PrintFoldedNamespaces writes the folded namespaces summary block to w.
func PrintFoldedNamespaces(w io.Writer) { printFoldedNamespaces(w) }

// ExecuteAPI exposes executeAPI for cross-package CLI tests.
func ExecuteAPI(ctx context.Context, provider, directive, model, systemPrompt string, timeout time.Duration, streamJSON bool, routing *ai.AIRoutingPolicy) (*executor.Result, error) {
	return executeAPI(ctx, provider, directive, model, systemPrompt, timeout, streamJSON, routing)
}

// RunAccessApprovals exposes runAccessApprovals for cross-package CLI contract tests.
func RunAccessApprovals(args []string, stdin io.Reader, stdout io.Writer) error {
	return runAccessApprovals(args, stdin, stdout)
}

// IsAccessApprovalsInvocation reports whether args invoke the access-approvals
// machine protocol (which must remain quiet at startup).
func IsAccessApprovalsInvocation(args []string) bool { return isAccessApprovalsInvocation(args) }
