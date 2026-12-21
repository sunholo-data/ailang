//go:build !ailang_lang

package main

// checkOpsAbsent, checkOpsAbsentGroup, and checkOpsAbsentHelp are no-ops in
// the default (ailang-ops) build because all ops commands are linked in-process.
func checkOpsAbsent(string, []string) bool      { return false }
func checkOpsAbsentGroup(string, []string) bool { return false }
func checkOpsAbsentHelp([]string) bool          { return false }

// opsBinaryVersionLine returns empty in the default build because this binary
// already contains the ops plane.
func opsBinaryVersionLine() string { return "" }

// opsLanguageCommands returns the two Internal-tier dev commands that live in
// the language-startup table (select-best, ast-edit). In default builds they
// are inserted right before replay/export-training so allCommands order and
// docs/docs/reference/cli.md stay byte-identical.
func opsLanguageCommands() []Command {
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
