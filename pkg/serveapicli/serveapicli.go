package serveapicli

import apiservercli "github.com/sunholo-data/ailang/internal/apiserver/cli"

// Run executes the `serve-api` CLI subcommand (HTTP, MCP, A2A, WebSocket).
// Hosts that register a feedback handler via pkg/feedbackhook before calling
// Run get the built-in submit_feedback MCP tool enabled in-process.
func Run(args []string) error {
	return apiservercli.Run(args, nil)
}
