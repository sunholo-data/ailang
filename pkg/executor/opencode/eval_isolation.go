package opencode

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strings"
	"time"

	"github.com/sunholo-data/ailang/pkg/executor"
)

// evalSkillsExtra switches the machine's skill folders back on for an eval. Any
// other opencode extra is the name of a configured MCP server.
const evalSkillsExtra = "skills"

// evalIsolationEnv keeps the machine's own OpenCode setup out of an eval, and
// returns what AILANG_EVAL_EXTRAS switched back on. Nil outside evals.
//
// Measured on the rig 2026-12-28 with opencode 1.15.7: an eval was offered 52
// skills from ~/.claude and ~/.agents (use-ailang among them) and a connection to
// the AILANG docs server. Providers stay: they are how the model is reached.
//
// OpenCode eval baseline boundary: 2026-12-28.
func evalIsolationEnv(ctx context.Context, opencodePath string, env []string, task *executor.Task) (extraEnv, extras []string, err error) {
	if task == nil || !task.EvalRun {
		return nil, nil, nil
	}
	extras, err = executor.EvalExtras("opencode")
	if err != nil {
		return nil, nil, err
	}
	servers, err := configuredMCPServers(ctx, opencodePath, env)
	if err != nil {
		return nil, nil, err
	}
	for _, e := range extras {
		if e != evalSkillsExtra && !slices.Contains(servers, e) {
			return nil, nil, fmt.Errorf("opencode: eval extra %q is neither %q nor a configured MCP server (%s)",
				e, evalSkillsExtra, strings.Join(servers, ", "))
		}
	}
	// Named servers are switched on explicitly, so an extra works even where the
	// machine's config has it disabled.
	mcp := make(map[string]map[string]bool, len(servers))
	for _, s := range servers {
		mcp[s] = map[string]bool{"enabled": slices.Contains(extras, s)}
	}
	overlay, err := json.Marshal(map[string]any{"mcp": mcp})
	if err != nil {
		return nil, nil, fmt.Errorf("opencode: eval isolation: %w", err)
	}
	extraEnv = []string{"OPENCODE_CONFIG_CONTENT=" + string(overlay)}
	if !slices.Contains(extras, evalSkillsExtra) {
		extraEnv = append(extraEnv, "OPENCODE_DISABLE_EXTERNAL_SKILLS=1")
	}
	return extraEnv, extras, nil
}

// configuredMCPServers asks opencode which MCP servers the machine configures.
// It runs outside the workspace, so a server a benchmark ships is not listed and
// stays on. The resolved config can hold keys: never put it in an error.
func configuredMCPServers(ctx context.Context, opencodePath string, env []string) ([]string, error) {
	dir, err := os.MkdirTemp("", "ailang-opencode-config-")
	if err != nil {
		return nil, fmt.Errorf("opencode: eval isolation: %w", err)
	}
	defer func() { _ = os.RemoveAll(dir) }()
	// A file, not a pipe: opencode exits before a pipe drains and cuts long output.
	out, err := os.CreateTemp(dir, "config-*.json")
	if err != nil {
		return nil, fmt.Errorf("opencode: eval isolation: %w", err)
	}
	defer func() { _ = out.Close() }()

	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, opencodePath, "debug", "config")
	cmd.Dir, cmd.Env, cmd.Stdout = dir, env, out
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("opencode: eval isolation: `opencode debug config` failed: %w", err)
	}
	raw, err := os.ReadFile(out.Name())
	if err != nil {
		return nil, fmt.Errorf("opencode: eval isolation: %w", err)
	}
	if i := bytes.IndexByte(raw, '{'); i > 0 {
		raw = raw[i:]
	}
	var cfg struct {
		MCP map[string]json.RawMessage `json:"mcp"`
	}
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return nil, fmt.Errorf("opencode: eval isolation: `opencode debug config` did not print JSON (%d bytes)", len(raw))
	}
	names := make([]string, 0, len(cfg.MCP))
	for n := range cfg.MCP {
		names = append(names, n)
	}
	slices.Sort(names)
	return names, nil
}
