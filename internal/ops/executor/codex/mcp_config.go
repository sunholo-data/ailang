package codex

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/sunholo-data/ailang/internal/ops/executor"
)

var (
	mcpNamePattern = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)
	envNamePattern = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
)

// promptFromStdin is codex exec's PROMPT argument meaning "read the prompt from stdin".
const promptFromStdin = "-"

// buildCodexArgs ends with "-": codex exec then reads the prompt from stdin, which the
// caller supplies. The prompt never goes on argv — see the claude executor's
// prompt_delivery.go for the measured cost (a sibling agent's `pkill -f "ailang run"`
// SIGTERMed every eval agent whose argv carried the teaching prompt).
//
// The sandbox flags come from resolveCodexPermissions, the decision the daemon
// path shares: a nil tool policy keeps the bypass flag, a read-only one gets
// --sandbox read-only, and anything Codex cannot express is refused here.
func buildCodexArgs(task *executor.Task, model string) ([]string, error) {
	var allowed []string
	if task != nil {
		allowed = task.AllowedTools
	}
	perms, err := resolveCodexPermissions(allowed)
	if err != nil {
		return nil, err
	}
	args := []string{"exec", "--json", "--skip-git-repo-check"}
	args = append(args, perms.execArgs()...)
	args = append(args, "--model", model)
	if task != nil {
		for _, server := range task.MCPServers {
			if !mcpNamePattern.MatchString(server.Name) {
				return nil, fmt.Errorf("invalid MCP server name %q", server.Name)
			}
			if server.Command == "" {
				return nil, fmt.Errorf("MCP server %q command is required", server.Name)
			}
			prefix := "mcp_servers." + server.Name + "."
			args = append(args, "-c", prefix+"command="+strconv.Quote(server.Command))
			if len(server.Args) > 0 {
				args = append(args, "-c", prefix+"args="+tomlStringArray(server.Args))
			}
			if len(server.EnvVars) > 0 {
				for _, name := range server.EnvVars {
					if !envNamePattern.MatchString(name) {
						return nil, fmt.Errorf("MCP server %q has invalid environment variable name %q", server.Name, name)
					}
				}
				args = append(args, "-c", prefix+"env_vars="+tomlStringArray(server.EnvVars))
			}
			if server.Required {
				args = append(args, "-c", prefix+"required=true")
			}
		}
	}
	return append(args, promptFromStdin), nil
}

func tomlStringArray(values []string) string {
	quoted := make([]string, len(values))
	for i, value := range values {
		quoted[i] = strconv.Quote(value)
	}
	return "[" + strings.Join(quoted, ",") + "]"
}
