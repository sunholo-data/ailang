// Command ailang-ops is the standalone AILANG fleet, coordinator, observatory,
// messaging, and benchmark-suite operations binary (M-PLATFORM-SPLIT Stage 3A).
//
// It imports zero language-compiler internal/* packages; language commands
// (run, check, fmt, test, repl, prompt, lsp, init, doctor, cache, ast-edit,
// select-best, micro-rag, serve-api, etc.) are transparently delegated to the
// companion `ailang` binary with a strict 1-hop AILANG_DELEGATED_FROM guard.
package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"

	opscli "github.com/sunholo-data/ailang/internal/ops/cli"
	opsconfig "github.com/sunholo-data/ailang/internal/ops/opsconfig"
	"github.com/sunholo-data/ailang/internal/ops/opskit/clikit"
	"github.com/sunholo-data/ailang/pkg/serveapicli"
	"github.com/sunholo-data/ailang/pkg/version"
)

var (
	allOpsCommands []clikit.Command
	opsByName      map[string]*clikit.Command
	opsByGroup     map[string][]*clikit.Command
)

func initOpsRegistry() {
	allOpsCommands = nil
	allOpsCommands = append(allOpsCommands, opscli.PlatformCommands()...)
	allOpsCommands = append(allOpsCommands, opscli.EvalCommands()...)
	// Hosted serve-api runs in-process inside ailang-ops so opscli.Register's
	// pkg/feedbackhook handler keeps submit_feedback enabled on Cloud Run MCP
	// endpoints (M-PLATFORM-SPLIT D6 / Stage 3B).
	allOpsCommands = append(allOpsCommands, clikit.Command{
		Name:    "serve-api",
		Group:   clikit.GroupOps,
		Summary: "Start hosted HTTP/MCP/A2A API server (with submit_feedback enabled)",
		Run:     serveapicli.Run,
	})

	opsByName = make(map[string]*clikit.Command, len(allOpsCommands)*2)
	opsByGroup = make(map[string][]*clikit.Command)
	for i := range allOpsCommands {
		c := &allOpsCommands[i]
		opsByName[c.Name] = c
		for _, a := range c.Aliases {
			opsByName[a] = c
		}
		if c.Group != "" {
			opsByGroup[c.Group] = append(opsByGroup[c.Group], c)
		}
	}

	opscli.Register(clikit.OpsHooks{
		RunAsName:         runAsName,
		RunAsTopLevel:     runAsTopLevel,
		LookupGroupMember: lookupGroupMember,
		PrintGroupHelp:    printGroupHelp,
		PrintCommandHelp:  printCommandHelp,
		IsHelpFallback:    func(string) bool { return false },
		PolicyCheckCommand: func() {
			delegateToLang("policy-check", []string{"policy-check"})
		},
	})
}

func runAsName(name string, run func([]string) error, args []string) error {
	origOSArgs := os.Args
	origCommandLine := flag.CommandLine
	newOSArgs := make([]string, 0, 2+len(args))
	newOSArgs = append(newOSArgs, origOSArgs[0], name)
	newOSArgs = append(newOSArgs, args...)
	os.Args = newOSArgs

	fs := flag.NewFlagSet(origOSArgs[0], flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	_ = fs.Parse(newOSArgs[1:])
	flag.CommandLine = fs
	defer func() {
		os.Args = origOSArgs
		flag.CommandLine = origCommandLine
	}()
	// Clear the 1-hop delegation guard now that an ops command has matched,
	// so long-lived daemons and subprocesses (e.g. coordinator agents calling
	// `ailang messages`) do not inherit a stale AILANG_DELEGATED_FROM marker.
	_ = os.Unsetenv(opsconfig.EnvDelegatedFrom)
	return run(args)
}

func runAsTopLevel(c *clikit.Command, args []string) error {
	return runAsName(c.Name, c.Run, args)
}

func lookupGroupMember(group, sub string) *clikit.Command {
	for _, c := range opsByGroup[group] {
		if c.Name == sub {
			return c
		}
		for _, a := range c.Aliases {
			if a == sub {
				return c
			}
		}
	}
	return nil
}

func printGroupHelp(w io.Writer, group string) {
	cmds := opsByGroup[group]
	fmt.Fprintf(w, "ailang-ops %s — %s commands\n\n", group, group)
	for _, c := range cmds {
		if c.Hidden {
			continue
		}
		fmt.Fprintf(w, "  %s%s%s\n", c.Name, clikit.HelpPad(c.Name, 26), c.Summary)
	}
}

func printCommandHelp(w io.Writer, c *clikit.Command) {
	fmt.Fprintf(w, "ailang-ops %s — %s\n", c.Name, c.Summary)
}

func printTopLevelHelp(w io.Writer) {
	fmt.Fprintf(w, "ailang-ops %s — AILANG fleet, coordinator, observatory, messaging & eval CLI\n\n", version.Version)
	fmt.Fprintln(w, "Usage:")
	fmt.Fprintln(w, "  ailang-ops <command> [args...]")
	fmt.Fprintln(w, "  ailang-ops <group> <subcommand> [args...]   (groups: ops, eval, dev)")
	fmt.Fprintln(w, "")
	groups := []string{clikit.GroupOps, clikit.GroupEval, clikit.GroupDev}
	for _, g := range groups {
		cmds := opsByGroup[g]
		if len(cmds) == 0 {
			continue
		}
		fmt.Fprintf(w, "%s commands:\n", strings.ToUpper(g[:1])+g[1:])
		sorted := append([]*clikit.Command(nil), cmds...)
		sort.Slice(sorted, func(i, j int) bool { return sorted[i].Name < sorted[j].Name })
		for _, c := range sorted {
			if c.Hidden {
				continue
			}
			fmt.Fprintf(w, "  %s%s%s\n", c.Name, clikit.HelpPad(c.Name, 28), c.Summary)
		}
		fmt.Fprintln(w, "")
	}
	fmt.Fprintln(w, "Language commands (run, check, fmt, test, repl, prompt, lsp, init, doctor, cache, ...)")
	fmt.Fprintln(w, "delegate transparently to the companion `ailang` binary (1-hop loop-guarded).")
}

func printVersion() {
	fmt.Printf("AILANG %s (ops, commit %s, built %s)\n", version.Version, version.Commit, version.BuildTime)
	if line := langBinaryVersionLine(); line != "" {
		fmt.Println(line)
	}
}

func main() {
	initOpsRegistry()

	args := os.Args[1:]
	if len(args) == 0 {
		printTopLevelHelp(os.Stdout)
		return
	}

	cmd := args[0]
	tail := args[1:]

	switch cmd {
	case "--version", "-v", "version":
		printVersion()
		return
	case "--help", "-h":
		printTopLevelHelp(os.Stdout)
		return
	case "help":
		if len(tail) == 0 {
			printTopLevelHelp(os.Stdout)
			return
		}
		target := tail[0]
		if target == clikit.GroupOps || target == clikit.GroupEval || target == clikit.GroupDev {
			printGroupHelp(os.Stdout, target)
			return
		}
		if c, ok := opsByName[target]; ok {
			if err := runAsTopLevel(c, []string{"--help"}); err != nil {
				fmt.Fprintf(os.Stderr, "ailang-ops %s: %v\n", target, err)
				os.Exit(1)
			}
			return
		}
		delegateToLang("help "+target, append([]string{"help"}, tail...))
		return
	case clikit.GroupOps, clikit.GroupEval, clikit.GroupDev:
		if len(tail) == 0 || clikit.WantsHelp(tail) {
			printGroupHelp(os.Stdout, cmd)
			return
		}
		if c := lookupGroupMember(cmd, tail[0]); c != nil {
			if err := runAsTopLevel(c, tail[1:]); err != nil {
				fmt.Fprintf(os.Stderr, "ailang-ops %s %s: %v\n", cmd, tail[0], err)
				os.Exit(1)
			}
			return
		}
		delegateToLang(cmd+" "+tail[0], args)
		return
	}

	if c, ok := opsByName[cmd]; ok {
		if err := runAsTopLevel(c, tail); err != nil {
			fmt.Fprintf(os.Stderr, "ailang-ops %s: %v\n", cmd, err)
			os.Exit(1)
		}
		return
	}

	delegateToLang(cmd, args)
}
