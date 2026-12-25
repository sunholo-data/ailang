package main

// platformCommands assembles the language-side Stable/Experimental platform
// rows (always linked) plus the ops-side rows registered by opsPlatformCommands
// (populated by internal/ops/cli in default builds, empty in -tags ailang_lang).
func platformCommands() []Command {
	cmds := []Command{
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
		{
			Name:    "doctor",
			Group:   groupDev,
			Summary: "Environment diagnostics (builtins, memory, managed_agents, ...)",
			Run:     noArgs(runDoctor),
		},
		{
			Name:    "cache",
			Group:   groupDev,
			Aliases: []string{"brain"},
			Summary: "Project brain / semantic cache operations",
			Run:     noArgs(cacheCommand),
		},
		{
			Name:    "micro-rag",
			Group:   groupDev,
			Aliases: []string{"microrag", "urag"},
			Summary: "Micro-RAG index and retrieval operations",
			Run:     noArgs(microragCommand),
		},
		{
			Name:    "policy-check",
			Group:   groupDev,
			Summary: "Evaluate a policy program against its cases",
			Run:     noArgs(policyCheckCommand),
		},
		{
			Name:    "policy-tool",
			Group:   groupDev,
			Summary: "Typed tool endpoint of the ailang_only lane: one JSON request on stdin, one response on stdout",
			Run:     noArgs(policyToolCommand),
		},
	}
	return append(cmds, opsPlatformCommands()...)
}
