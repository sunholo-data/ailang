//go:build !ailang_lang

package main

import (
	"context"
	"io"
	"time"

	"github.com/sunholo-data/ailang/internal/ai"
	"github.com/sunholo-data/ailang/internal/clikit"
	opscli "github.com/sunholo-data/ailang/internal/ops/cli"
	"github.com/sunholo-data/ailang/internal/ops/executor"
	"github.com/sunholo-data/ailang/internal/pkg"
	"github.com/sunholo-data/ailang/internal/pkgmsg"
)

// ops_default.go is the SOLE file in cmd/ailang that imports internal/ops/cli
// (M-PLATFORM-SPLIT M3b). Excluded in -tags ailang_lang builds, where
// ops_absent.go delegates ops invocations to the companion ailang-ops binary.

func registerOpsHooks() {
	opscli.Register(clikit.OpsHooks{
		RunAsName:         runAsName,
		RunAsTopLevel:     runAsTopLevel,
		LookupGroupMember: lookupGroupMember,
		PrintGroupHelp:    printGroupHelp,
		PrintCommandHelp:  printCommandHelp,
		IsHelpFallback: func(name string) bool {
			return helpFallbackCommands[name]
		},
		SetProbeObservatory: func(fn func()) {
			probeObservatoryHealth = fn
		},
		SetPkgEmitPublish: func(fn func(manifest *pkg.PackageManifest, cwd, contentHash, interfaceHash string, signatures []string)) {
			pkgEmitPublishMessagesHook = fn
		},
		SetPkgSendUpgrade: func(fn func(env *pkgmsg.PackageMessageEnvelope) error) {
			pkgSendUpgradeEnvelopeHook = fn
		},
		SetPkgCheckRatchet: func(fn func(changed []pkg.ResolvedPackage, prevVersions map[string]string)) {
			pkgCheckRatchetInboxHook = fn
		},
		PolicyCheckCommand: policyCheckCommand,
	})
}

func checkOpsAbsent(string, []string) bool      { return false }
func checkOpsAbsentGroup(string, []string) bool { return false }
func checkOpsAbsentHelp([]string) bool          { return false }
func opsBinaryVersionLine() string              { return "" }

func opsPlatformCommands() []Command                  { return opscli.PlatformCommands() }
func evalCommands() []Command                         { return opscli.EvalCommands() }
func opsLanguageCommands() []Command                  { return opscli.OpsLanguageCommands() }
func foldedNamespaces() []foldedNamespace             { return opscli.FoldedNamespaces() }
func lookupFoldedNamespace(s string) *foldedNamespace { return opscli.LookupFoldedNamespace(s) }
func printFoldedNamespaces(w io.Writer)               { opscli.PrintFoldedNamespaces(w) }
func executeAPI(ctx context.Context, provider, directive, model, systemPrompt string, timeout time.Duration, streamJSON bool, routing *ai.AIRoutingPolicy) (*executor.Result, error) {
	return opscli.ExecuteAPI(ctx, provider, directive, model, systemPrompt, timeout, streamJSON, routing)
}
func runAccessApprovals(args []string, stdin io.Reader, stdout io.Writer) error {
	return opscli.RunAccessApprovals(args, stdin, stdout)
}
func isAccessApprovalsInvocation(a []string) bool { return opscli.IsAccessApprovalsInvocation(a) }
