//go:build ailang_lang

package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// opsAbsentCommands lists every Internal-tier and message-plane command
// spelling (including aliases and group entry points) excluded from the
// language-only build (-tags ailang_lang). In M4 (Phase 3b), invoking any of
// them transparently delegates to ailang-ops found beside the running binary
// or on PATH; if ailang-ops is absent, it fails loudly with exit code 2 naming
// ailang-ops.
var opsAbsentCommands = map[string]bool{
	"access-approvals":            true,
	"access-control":              true,
	"ast-edit":                    true,
	"brain":                       true,
	"browser-profile":             true,
	"budget":                      true,
	"cache":                       true,
	"chains":                      true,
	"coordinator":                 true,
	"credit-gateway":              true,
	"daemon":                      true,
	"dashboard":                   true,
	"design-quorum":               true,
	"design-review":               true,
	"doctor":                      true,
	"eval":                        true,
	"eval-analyze":                true,
	"eval-censored-pairs":         true,
	"eval-chains":                 true,
	"eval-compare":                true,
	"eval-elo":                    true,
	"eval-matrix":                 true,
	"eval-paired":                 true,
	"eval-publish":                true,
	"eval-report":                 true,
	"eval-suite":                  true,
	"eval-summary":                true,
	"eval-sweet-spot":             true,
	"eval-trend":                  true,
	"exec":                        true,
	"generate-extension-registry": true,
	"messages":                    true,
	"micro-rag":                   true,
	"microrag":                    true,
	"mission":                     true,
	"models":                      true,
	"msg":                         true,
	"observatory":                 true,
	"pi":                          true,
	"policy-check":                true,
	"policy-tool":                 true,
	"rig-gate":                    true,
	"select-best":                 true,
	"serve":                       true,
	"server":                      true,
	"storage":                     true,
	"trace":                       true,
	"urag":                        true,
	"workspaces":                  true,
}

func opsBinaryName() string {
	if runtime.GOOS == "windows" {
		return "ailang-ops.exe"
	}
	return "ailang-ops"
}

// isSameExecutable reports whether a and b resolve to the same file on disk.
// Guards against infinite exec loops if a user symlinks or hardlinks
// ailang-ops back to a language-only ailang binary.
func isSameExecutable(a, b string) bool {
	if a == "" || b == "" {
		return false
	}
	sa, errA := os.Stat(a)
	sb, errB := os.Stat(b)
	if errA != nil || errB != nil {
		return false
	}
	return os.SameFile(sa, sb)
}

func isExecutableFile(path string) bool {
	st, err := os.Stat(path)
	if err != nil || st.IsDir() {
		return false
	}
	if runtime.GOOS == "windows" {
		return true
	}
	return st.Mode().Perm()&0111 != 0
}

// findOpsBinary locates ailang-ops using the Phase 3b resolution order:
//  1. Beside the running ailang executable (same directory as selfExe)
//  2. On PATH via exec.LookPath
//
// Any candidate pointing to selfExe itself (symlink/hardlink loop) is rejected.
func findOpsBinary(selfExe string) (string, bool) {
	name := opsBinaryName()
	if selfExe != "" {
		sibling := filepath.Join(filepath.Dir(selfExe), name)
		if isExecutableFile(sibling) && !isSameExecutable(selfExe, sibling) {
			return sibling, true
		}
		// If selfExe is a symlink (e.g. ~/.local/bin/ailang -> $GOPATH/bin/ailang),
		// also check beside the resolved target so a single-binary symlink works.
		if resolved, err := filepath.EvalSymlinks(selfExe); err == nil && resolved != selfExe {
			resolvedSibling := filepath.Join(filepath.Dir(resolved), name)
			if isExecutableFile(resolvedSibling) && !isSameExecutable(selfExe, resolvedSibling) {
				return resolvedSibling, true
			}
		}
	}
	if onPath, err := exec.LookPath(name); err == nil {
		if !isSameExecutable(selfExe, onPath) {
			return onPath, true
		}
	}
	return "", false
}

func delegateOrExit(label string, forwardArgs []string) {
	selfExe, _ := os.Executable()
	if opsPath, ok := findOpsBinary(selfExe); ok {
		execOpsBinary(opsPath, forwardArgs)
		return // unreachable: execOpsBinary replaces process or exits
	}
	fmt.Fprintf(os.Stderr, "ailang %s: requires ailang-ops (not found beside ailang or on PATH); install ailang-ops or build without -tags ailang_lang\n", label)
	os.Exit(2)
}

func checkOpsAbsent(name string, args []string) bool {
	if !opsAbsentCommands[name] {
		return false
	}
	forward := make([]string, 0, 1+len(args))
	forward = append(forward, name)
	forward = append(forward, args...)
	delegateOrExit(name, forward)
	return true
}

func checkOpsAbsentGroup(group string, args []string) bool {
	if len(args) == 0 || !opsAbsentCommands[args[0]] {
		return false
	}
	forward := make([]string, 0, 1+len(args))
	forward = append(forward, group)
	forward = append(forward, args...)
	delegateOrExit(group+" "+args[0], forward)
	return true
}

func checkOpsAbsentHelp(args []string) bool {
	if len(args) == 0 || !opsAbsentCommands[args[0]] {
		return false
	}
	forward := make([]string, 0, 1+len(args))
	forward = append(forward, "help")
	forward = append(forward, args...)
	delegateOrExit("help "+args[0], forward)
	return true
}

// opsBinaryVersionLine probes ailang-ops --version (with a tight timeout) so
// `ailang version` makes mismatched ailang / ailang-ops pairs visible
// (M-V1-SIMPLIFICATION-PROGRAM Phase 3b).
func opsBinaryVersionLine() string {
	selfExe, _ := os.Executable()
	opsPath, ok := findOpsBinary(selfExe)
	if !ok {
		return ""
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, opsPath, "--version").Output()
	if err != nil {
		return ""
	}
	firstLine := strings.TrimSpace(strings.SplitN(string(out), "\n", 2)[0])
	firstLine = strings.TrimPrefix(firstLine, "AILANG ")
	if firstLine == "" {
		return ""
	}
	return fmt.Sprintf("Ops:    %s (%s)", firstLine, opsPath)
}

func isAccessApprovalsInvocation([]string) bool { return false }

type foldedNamespace struct {
	Sub     string
	Legacy  string
	Summary string
	Run     func()
	Help    func()
}

func foldedNamespaces() []foldedNamespace { return nil }

func opsLanguageCommands() []Command { return nil }

func evalCommands() []Command { return nil }

// platformCommands returns only the Stable and Experimental language-side
// commands in -tags ailang_lang builds; all Internal-tier fleet/ops commands
// are excluded and delegated to ailang-ops (or exit 2 if absent).
func platformCommands() []Command {
	return []Command{
		{
			Name:    "agent-prompt",
			Group:   groupDev,
			Summary: "Display the AILANG agent prompt",
			Run:     noArgs(runAgentPrompt),
		},
		{
			Name:    "mcp",
			Group:   groupOps,
			Summary: "Model Context Protocol server operations",
			Run:     noArgs(runMCPCommand),
		},
		{
			Name:    "serve-api",
			Group:   groupOps,
			Summary: "Serve AILANG exports as REST endpoints; --static sends security headers, --static-header overrides, --no-static-security-headers opts out",
			Run:     serveAPICommand,
		},
		{
			Name:    "editor",
			Group:   groupDev,
			Summary: "Install editor syntax highlighting (vscode, vim, neovim)",
			Run:     noArgs(editorCommand),
		},
		{
			Name:    "axioms",
			Group:   groupDev,
			Summary: "Design axiom compliance scorecard",
			Run:     noArgs(axiomsCommand),
		},
		{
			Name:    "pkg",
			Summary: "Package registry inspection and coordination",
			Run:     pkgGroupCommand,
		},
		{
			Name:    "sandbox-check",
			Group:   groupDev,
			Summary: "Diagnose FS sandbox path resolution (AILANG_FS_SANDBOX)",
			Run: func(args []string) error {
				sandboxCheckCommand(args)
				return nil
			},
		},
	}
}
