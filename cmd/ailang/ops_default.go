//go:build !ailang_lang

package main

import (
	"context"
	"io"
	"time"

	opscli "github.com/sunholo-data/ailang/internal/ops/cli"
	opsclikit "github.com/sunholo-data/ailang/internal/ops/opskit/clikit"
	"github.com/sunholo-data/ailang/internal/pkg"
	"github.com/sunholo-data/ailang/pkg/ai"
	"github.com/sunholo-data/ailang/pkg/executor"
	"github.com/sunholo-data/ailang/pkg/pkgmsg"
)

// ops_default.go is the SOLE file in cmd/ailang that imports internal/ops/cli
// (M-PLATFORM-SPLIT M3b). Excluded in -tags ailang_lang builds, where
// ops_absent.go delegates ops invocations to the companion ailang-ops binary.

func toMainCommand(c opsclikit.Command) Command {
	return Command{
		Name:      c.Name,
		Aliases:   c.Aliases,
		Group:     c.Group,
		Language:  c.Language,
		Hidden:    c.Hidden,
		Removed:   c.Removed,
		Summary:   c.Summary,
		Run:       c.Run,
		Authority: c.Authority,
	}
}

func toOpsCommand(c *Command) *opsclikit.Command {
	if c == nil {
		return nil
	}
	return &opsclikit.Command{
		Name:      c.Name,
		Aliases:   c.Aliases,
		Group:     c.Group,
		Language:  c.Language,
		Hidden:    c.Hidden,
		Removed:   c.Removed,
		Summary:   c.Summary,
		Run:       c.Run,
		Authority: c.Authority,
	}
}

func toMainCommands(in []opsclikit.Command) []Command {
	out := make([]Command, len(in))
	for i, c := range in {
		out[i] = toMainCommand(c)
	}
	return out
}

func toMainFolded(f *opsclikit.FoldedNamespace) *foldedNamespace {
	if f == nil {
		return nil
	}
	return &foldedNamespace{
		Sub:     f.Sub,
		Legacy:  f.Legacy,
		Summary: f.Summary,
		Run:     f.Run,
		Help:    f.Help,
	}
}

func registerOpsHooks() {
	doctorManagedAgentsHook = opscli.RunDoctorManagedAgents
	opscli.Register(opsclikit.OpsHooks{
		RunAsName: runAsName,
		RunAsTopLevel: func(c *opsclikit.Command, args []string) error {
			mc := toMainCommand(*c)
			return runAsTopLevel(&mc, args)
		},
		LookupGroupMember: func(group, sub string) *opsclikit.Command {
			return toOpsCommand(lookupGroupMember(group, sub))
		},
		PrintGroupHelp: printGroupHelp,
		PrintCommandHelp: func(w io.Writer, c *opsclikit.Command) {
			mc := toMainCommand(*c)
			printCommandHelp(w, &mc)
		},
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

func opsPlatformCommands() []Command { return toMainCommands(opscli.PlatformCommands()) }
func evalCommands() []Command        { return toMainCommands(opscli.EvalCommands()) }
func foldedNamespaces() []foldedNamespace {
	in := opscli.FoldedNamespaces()
	out := make([]foldedNamespace, len(in))
	for i := range in {
		out[i] = *toMainFolded(&in[i])
	}
	return out
}
func lookupFoldedNamespace(s string) *foldedNamespace {
	return toMainFolded(opscli.LookupFoldedNamespace(s))
}
func printFoldedNamespaces(w io.Writer) { opscli.PrintFoldedNamespaces(w) }
func executeAPI(ctx context.Context, provider, directive, model, systemPrompt string, timeout time.Duration, streamJSON bool, routing *ai.AIRoutingPolicy) (*executor.Result, error) {
	return opscli.ExecuteAPI(ctx, provider, directive, model, systemPrompt, timeout, streamJSON, routing)
}
func runAccessApprovals(args []string, stdin io.Reader, stdout io.Writer) error {
	return opscli.RunAccessApprovals(args, stdin, stdout)
}
func isAccessApprovalsInvocation(a []string) bool { return opscli.IsAccessApprovalsInvocation(a) }
