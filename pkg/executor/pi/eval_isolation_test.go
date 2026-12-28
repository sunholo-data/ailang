package pi

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/config"
	"github.com/sunholo-data/ailang/pkg/executor"
)

// #2154 / D-TRIAGE-79 = A: an ordinary pi agent eval does not discover the
// machine's skills, prompt templates, context files or extensions, so a result does
// not depend on what is installed on the rig. pi's own system prompt is unchanged
// (that is the lean lane's job, and a separate A/B).
func TestBuildPiArgs_EvalRunIsolatesAmbientDiscovery(t *testing.T) {
	args, err := buildPiArgs("ollama/m", &executor.Task{ID: "t", EvalRun: true}, "do it")
	if err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(args, " ")
	for _, want := range []string{"--no-skills", "--no-prompt-templates", "--no-context-files", "--no-extensions", "--approve"} {
		if strings.Count(joined, want) != 1 {
			t.Errorf("eval args must carry %s exactly once: %q", want, args)
		}
	}
	for _, banned := range []string{"--system-prompt", "--tools"} {
		if strings.Contains(joined, banned) {
			t.Errorf("ordinary eval must keep pi's %s default: %q", banned, args)
		}
	}

	// Lean eval: each flag still appears once.
	tools, _ := executor.ProfileTools(executor.ToolProfileLean)
	lean, _ := buildPiArgs("ollama/m", &executor.Task{ID: "t", EvalRun: true, MinimalHarnessContext: true, AllowedTools: tools}, "do it")
	for _, want := range []string{"--no-skills", "--no-prompt-templates", "--no-context-files", "--no-extensions"} {
		if c := strings.Count(strings.Join(lean, " "), want); c != 1 {
			t.Errorf("lean eval: %s appears %d times: %q", want, c, lean)
		}
	}

	// Control: a non-eval task (mission stage, coordinator) keeps discovery.
	plain, _ := buildPiArgs("ollama/m", &executor.Task{ID: "t"}, "do it")
	if p := strings.Join(plain, " "); strings.Contains(p, "--no-skills") || strings.Contains(p, "--no-extensions") {
		t.Errorf("non-eval task lost discovery: %q", plain)
	}
}

// Named extras load by explicit path; μRAG "on" names its own extension, so the
// ON arm of that comparison cannot silently run without it.
func TestBuildPiArgs_EvalExtras(t *testing.T) {
	agent := t.TempDir()
	t.Setenv("PI_CODING_AGENT_DIR", agent)
	ext := filepath.Join(agent, "extensions")
	pkg := filepath.Join(agent, "npm", "node_modules", "@ollama", "pi-web-search")
	for _, d := range []string{ext, pkg} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	for _, n := range []string{"examples-search", "microrag-context"} {
		if err := os.WriteFile(filepath.Join(ext, n+".ts"), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	search, micro := "-e "+filepath.Join(ext, "examples-search.ts"), "-e "+filepath.Join(ext, "microrag-context.ts")

	for _, tc := range []struct {
		name, extras, micro string
		task                executor.Task
		want                []string
	}{
		{"none", "", "", executor.Task{}, nil},
		{"named", "pi:examples-search,pi:@ollama/pi-web-search", "0", executor.Task{}, []string{search, "-e " + pkg}},
		{"microrag on", "", "1", executor.Task{}, []string{micro}},
		{"microrag off for this model", "", "1", executor.Task{ExtraEnv: map[string]string{config.EnvMicroRAGEnabled: "0"}}, nil},
		{"lean keeps microrag out", "", "1", executor.Task{MinimalHarnessContext: true}, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv(config.EnvEvalExtras, tc.extras)
			t.Setenv(config.EnvMicroRAGEnabled, tc.micro)
			tc.task.ID, tc.task.EvalRun = "t", true
			args, err := buildPiArgs("ollama/m", &tc.task, "do it")
			if err != nil {
				t.Fatal(err)
			}
			joined := strings.Join(args, " ")
			if c := strings.Count(joined, "-e "); c != len(tc.want) {
				t.Errorf("%d extensions, want %d: %q", c, len(tc.want), args)
			}
			for _, w := range tc.want {
				if !strings.Contains(joined, w) {
					t.Errorf("missing %q: %q", w, args)
				}
			}
		})
	}

	t.Setenv(config.EnvEvalExtras, "pi:not-installed")
	if _, err := buildPiArgs("ollama/m", &executor.Task{ID: "t", EvalRun: true}, "do it"); err == nil {
		t.Error("an extra that is not installed must fail the run")
	}
}
