package cli

import (
	"errors"
	"flag"
	"io"

	"github.com/sunholo-data/ailang/internal/ai"
	"github.com/sunholo-data/ailang/internal/builtins"
	"github.com/sunholo-data/ailang/internal/clikit"
	"github.com/sunholo-data/ailang/internal/pkgmsg"
	"github.com/sunholo-data/ailang/internal/version"
)

// Package-local aliases for shared CLI primitives from internal/clikit,
// internal/version, and internal/pkgmsg (M-PLATFORM-SPLIT M3b).
type (
	Command         = clikit.Command
	foldedNamespace = clikit.FoldedNamespace
	multiFlag       = clikit.MultiFlag
	routingFlagSet  = clikit.RoutingFlagSet
)

const (
	groupDev       = clikit.GroupDev
	groupOps       = clikit.GroupOps
	groupEval      = clikit.GroupEval
	groupPkg       = clikit.GroupPkg
	cgroupFraction = clikit.CgroupFraction
)

var (
	Version   = version.Version
	Commit    = version.Commit
	BuildTime = version.BuildTime

	green   = clikit.Green
	red     = clikit.Red
	yellow  = clikit.Yellow
	cyan    = clikit.Cyan
	blue    = clikit.Blue
	magenta = clikit.Magenta
	bold    = clikit.Bold
)

func dim(s string) string                    { return clikit.Dim(s) }
func noArgs(run func()) func([]string) error { return clikit.NoArgs(run) }
func wantsHelp(args []string) bool           { return clikit.WantsHelp(args) }
func helpPad(s string, width int) string     { return clikit.HelpPad(s, width) }
func parseNormalizedFlags(fs *flag.FlagSet, a []string) error {
	return clikit.ParseNormalizedFlags(fs, a)
}
func normalizeArgsForFlags(a []string, fs *flag.FlagSet) ([]string, error) {
	return clikit.NormalizeArgsForFlags(a, fs)
}
func registerJSONOnlyOutputFlags(fs *flag.FlagSet) func() bool {
	return clikit.RegisterJSONOnlyOutputFlags(fs)
}
func aliasStringFlag(fs *flag.FlagSet, target *string, alias, usage string) {
	clikit.AliasStringFlag(fs, target, alias, usage)
}
func orDash(s string) string { return clikit.OrDash(s) }
func parseInterleaved(fs *flag.FlagSet, args []string) ([]string, error) {
	return clikit.ParseInterleaved(fs, args)
}
func deriveShortName(pkgRef string) string { return clikit.DeriveShortName(pkgRef) }
func stripVersion(pkgRef string) string    { return clikit.StripVersion(pkgRef) }
func sortedCopy(in []string) []string      { return clikit.SortedCopy(in) }
func splitCSV(s string) []string           { return clikit.SplitCSV(s) }
func emitJSON(v any)                       { clikit.EmitJSON(v) }
func policyCheckCommand()                  { hostHooks.PolicyCheckCommand() }
func guardEvalRemoteRead(cmd string, args []string, w io.Writer) error {
	return clikit.GuardEvalRemoteRead(cmd, args, w)
}

func resolveMemoryLimit(f string) (int64, string, error)    { return clikit.ResolveMemoryLimit(f) }
func cgroupMemoryLimitFrom(r string) (int64, string, error) { return clikit.CgroupMemoryLimitFrom(r) }
func registerRoutingFlags(fs *flag.FlagSet) *routingFlagSet { return clikit.RegisterRoutingFlags(fs) }
func buildRoutingPolicy(provider, fallback, require, prefer, maxPrice string, allowRouting bool) (*ai.AIRoutingPolicy, error) {
	return clikit.BuildRoutingPolicy(provider, fallback, require, prefer, maxPrice, allowRouting)
}
func LookupConfigDrivenProvider(name string) ai.Provider {
	return clikit.LookupConfigDrivenProvider(name)
}

func mapChangeClassToSchema(localClass string, oldInfo, newInfo pkgmsg.PackageVersionInfo) string {
	return pkgmsg.MapChangeClassToSchema(localClass, oldInfo, newInfo)
}
func effectsWidened(oldEffects, newEffects []string) bool {
	return pkgmsg.EffectsWidened(oldEffects, newEffects)
}

func formatBuiltinSignature(spec *builtins.BuiltinSpec) string {
	t := spec.Type()
	if t == nil {
		return spec.Name + ": <unknown type>"
	}
	return spec.Name + ": " + t.String()
}

// Package messaging store mode (used by ops_pkg_hooks.go).
type msgStoreMode int

const (
	msgStoreWrite msgStoreMode = iota
	msgStoreBestEffort
)

var errSkippedConfined = errors.New("messaging store skipped (confined)")

// Dispatcher callbacks wired by cmd/ailang via Register(clikit.OpsHooks).
var hostHooks clikit.OpsHooks

func runAsName(name string, run func([]string) error, args []string) error {
	return hostHooks.RunAsName(name, run, args)
}
func runAsTopLevel(c *Command, args []string) error {
	return hostHooks.RunAsTopLevel(c, args)
}
func lookupGroupMember(group, sub string) *Command {
	return hostHooks.LookupGroupMember(group, sub)
}
func printGroupHelp(w io.Writer, group string) {
	hostHooks.PrintGroupHelp(w, group)
}
func printCommandHelp(w io.Writer, c *Command) {
	hostHooks.PrintCommandHelp(w, c)
}
func isHelpFallback(name string) bool {
	if hostHooks.IsHelpFallback == nil {
		return false
	}
	return hostHooks.IsHelpFallback(name)
}
