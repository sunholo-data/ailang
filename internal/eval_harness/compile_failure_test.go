package eval_harness

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

// Stderr strings below are verbatim from `ailang run` on 2026-11-28.
func TestIsCompileFailure(t *testing.T) {
	cases := []struct {
		name, stderr string
		want         bool
	}{
		{"import of a missing export", "Error: IMP010: symbol 'HttpMethod' not exported by 'std/net' — did you mean 'httpRequest'? (exported by 'std/net')", true},
		{"undefined variable", "Error: type error in benchmark/undef (decl 0): undefined variable: nope at benchmark/undef.ail:2:43", true},
		{"unknown effect", "Error: module loading error: failed to load benchmark/eff.ail: parse errors in benchmark/eff.ail:\nPAR_EFF002_UNKNOWN at benchmark/eff.ail:2:33: unknown effect 'JSON'", true},
		{"parser code alone", "PAR_UNEXPECTED_TOKEN at benchmark/par.ail:2:68: expected next token to be ), got [ instead", true},
		{"module code alone", "Error: MOD015: duplicate import of 'length'", true},
		{"division by zero at runtime", "Error: execution failed: RT001: integer division by zero at benchmark/rt.ail:3:64", false},
		{"program's own stderr", "IMPORTANT: 3 records skipped\nMODE=fast", false},
		{"clean", "", false},
	}
	for _, c := range cases {
		if got := IsCompileFailure(c.stderr); got != c.want {
			t.Errorf("%s: IsCompileFailure = %v, want %v", c.name, got, c.want)
		}
	}
}

// The agent's working directory is the workspace root and the solution is written to
// benchmark/solution.ail, so every command the task prompt shows must use that path. The bare
// `solution.ail` form sent a 12B model into 20 failed runs across four benchmarks (2026-11-28).
func TestAILANGTaskPrompt_CommandsUseWorkspaceRelativeSolutionPath(t *testing.T) {
	onDisk, err := os.ReadFile("templates/agent_task_ailang.txt")
	if err != nil {
		t.Fatalf("read template: %v", err)
	}
	sources := map[string]string{
		"templates/agent_task_ailang.txt": string(onDisk),
		"fallback template":               getDefaultTaskTemplate("ailang"),
		"default verification steps":      getDefaultVerificationSteps("IO"),
		"tool-aware verification steps":   getToolAwareVerificationSteps("IO"),
		"tool-aware guidance":             getToolAwareGuidance(),
	}
	cmd := regexp.MustCompile("ailang (?:run|check|test|ai-check)[^\n`]*solution\\.ail")
	for name, text := range sources {
		for _, m := range cmd.FindAllString(text, -1) {
			if !strings.Contains(m, "benchmark/solution.ail") {
				t.Errorf("%s: command uses a path that does not exist from the workspace root: %q", name, m)
			}
		}
	}
	if n := len(cmd.FindAllString(sources["fallback template"], -1)); n == 0 {
		t.Error("fallback template shows no ailang command; the pattern no longer sees what it guards")
	}
}
