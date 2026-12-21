package pi

import (
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/ops/executor"
)

// #2154 / D-TRIAGE-79 = A: an ordinary pi agent eval does not discover the
// machine's skills, prompt templates or context files, so a result does not
// depend on what is installed on the rig. The tool set and pi's own system
// prompt are unchanged (that is the lean lane's job, and a separate A/B).
func TestBuildPiArgs_EvalRunIsolatesAmbientDiscovery(t *testing.T) {
	args, err := buildPiArgs("ollama/m", &executor.Task{ID: "t", EvalRun: true}, "do it")
	if err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(args, " ")
	for _, want := range []string{"--no-skills", "--no-prompt-templates", "--no-context-files"} {
		if strings.Count(joined, want) != 1 {
			t.Errorf("eval args must carry %s exactly once: %q", want, args)
		}
	}
	for _, banned := range []string{"--system-prompt", "--tools", "--no-extensions"} {
		if strings.Contains(joined, banned) {
			t.Errorf("ordinary eval must keep pi's %s default: %q", banned, args)
		}
	}

	// Lean eval: each flag still appears once.
	tools, _ := executor.ProfileTools(executor.ToolProfileLean)
	lean, _ := buildPiArgs("ollama/m", &executor.Task{ID: "t", EvalRun: true, MinimalHarnessContext: true, AllowedTools: tools}, "do it")
	for _, want := range []string{"--no-skills", "--no-prompt-templates", "--no-context-files"} {
		if c := strings.Count(strings.Join(lean, " "), want); c != 1 {
			t.Errorf("lean eval: %s appears %d times: %q", want, c, lean)
		}
	}

	// Control: a non-eval task (mission stage, coordinator) keeps discovery.
	plain, _ := buildPiArgs("ollama/m", &executor.Task{ID: "t"}, "do it")
	if strings.Contains(strings.Join(plain, " "), "--no-skills") {
		t.Errorf("non-eval task lost skill discovery: %q", plain)
	}
}
