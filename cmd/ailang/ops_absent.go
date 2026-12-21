//go:build ailang_lang

package main

import (
	"fmt"
	"os"
)

// opsAbsentCommands lists every Internal-tier command spelling (including
// aliases and group entry points) excluded from the language-only build
// (-tags ailang_lang). Invoking any of them fails loudly with exit code 2
// naming ailang-ops (M-PLATFORM-SPLIT M2).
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

func checkOpsAbsent(name string) bool {
	if !opsAbsentCommands[name] {
		return false
	}
	fmt.Fprintf(os.Stderr, "ailang %s: not in this build (ailang-ops); install ailang-ops or build without -tags ailang_lang\n", name)
	os.Exit(2)
	return true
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
// are excluded and handled by checkOpsAbsent (exit 2).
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
