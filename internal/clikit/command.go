package clikit

import (
	"io"
	"strings"

	"github.com/sunholo-data/ailang/internal/pkg"
	"github.com/sunholo-data/ailang/internal/pkgmsg"
)

// Command is one route through the CLI dispatch table.
type Command struct {
	Name      string
	Aliases   []string
	Group     string
	Language  bool
	Hidden    bool
	Removed   bool
	Summary   string
	Run       func(args []string) error
	Authority []pkg.Authority
}

// CLI dispatch groups (drawers for `ailang --help`, not renames).
const (
	GroupDev  = "dev"
	GroupOps  = "ops"
	GroupEval = "eval"
	GroupPkg  = "pkg"
)

// FoldedNamespace describes one legacy top-level command folded into `chains`.
type FoldedNamespace struct {
	Sub     string
	Legacy  string
	Summary string
	Run     func()
	Help    func()
}

// OpsHooks bridges cmd/ailang's dispatcher and registration seams into
// internal/ops/cli so internal/ops/cli never imports cmd/ailang.
type OpsHooks struct {
	RunAsName           func(name string, run func([]string) error, args []string) error
	RunAsTopLevel       func(c *Command, args []string) error
	LookupGroupMember   func(group, sub string) *Command
	PrintGroupHelp      func(w io.Writer, group string)
	PrintCommandHelp    func(w io.Writer, c *Command)
	IsHelpFallback      func(name string) bool
	SetProbeObservatory func(func())
	SetPkgEmitPublish   func(func(manifest *pkg.PackageManifest, cwd, contentHash, interfaceHash string, signatures []string))
	SetPkgSendUpgrade   func(func(env *pkgmsg.PackageMessageEnvelope) error)
	SetPkgCheckRatchet  func(func(changed []pkg.ResolvedPackage, prevVersions map[string]string))
	PolicyCheckCommand  func()
}

// NoArgs adapts commands that parse flag.Args() themselves and take no tail.
func NoArgs(run func()) func([]string) error {
	return func([]string) error {
		run()
		return nil
	}
}

// WantsHelp reports whether the argument tail is a bare help request.
func WantsHelp(args []string) bool {
	return len(args) > 0 && (args[0] == "--help" || args[0] == "-h")
}

// HelpPad returns the spaces that pad s to width, with a single space minimum.
func HelpPad(s string, width int) string {
	if len(s) >= width {
		return " "
	}
	return strings.Repeat(" ", width-len(s))
}
