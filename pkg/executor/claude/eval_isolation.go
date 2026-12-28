package claude

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/sunholo-data/ailang/pkg/executor"
)

// evalIsolationSettings turns off what Claude Code adds by itself: the bundled
// agents-md, telemetry and plugin-authoring plugins, and auto-memory.
const evalIsolationSettings = `{"enabledPlugins":{"cc-plugin-agents-md@builtin":false,"cc-plugin-telemetry@builtin":false,"cc-plugin-plugin-authoring@builtin":false},"autoMemoryEnabled":false}`

// evalIsolationArgs keeps the machine's own Claude setup out of an eval, so a
// result does not depend on where it ran (the rule pi already follows, #2154).
//
// Measured on the rig 2026-12-28 with claude 2.1.358: an eval-style launch loaded
// 41 skills (use-ailang and the sprint skills among them), the ailang-parse
// plugin's MCP tools and the user's hooks. These flags removed all of them.
//
// "project" stays on because the workspace belongs to the harness: the fmt-hook
// arm is a workspace .claude/settings.json, and a benchmark may ship its own
// CLAUDE.md or .mcp.json. --strict-mcp-config would ignore that .mcp.json, so it
// is passed by name when present.
//
// Claude agent eval baseline boundary: rows before this change ran without it.
func evalIsolationArgs(task *executor.Task) ([]string, error) {
	if task == nil || !task.EvalRun {
		return nil, nil
	}
	args := []string{
		"--setting-sources", "project",
		"--settings", evalIsolationSettings,
		"--disable-slash-commands",
		"--strict-mcp-config",
	}
	if task.Workspace == "" {
		return args, nil
	}
	mcp := filepath.Join(task.Workspace, ".mcp.json")
	switch _, err := os.Stat(mcp); {
	case err == nil:
		args = append(args, "--mcp-config", mcp)
	case !errors.Is(err, fs.ErrNotExist):
		return nil, fmt.Errorf("claude: eval isolation: %w", err)
	}
	return args, nil
}
