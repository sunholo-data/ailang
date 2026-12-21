package apiserver

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"sync"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/sunholo-data/ailang/internal/config"
	"github.com/sunholo-data/ailang/serveapi/protocol"
)

// FeedbackHandler handles submit_feedback MCP tool calls.
// Registered from the ops side (cmd/ailang/ops_init.go) in default builds so
// internal/apiserver stays independent of internal/feedback (M-PLATFORM-SPLIT S7).
type FeedbackHandler func(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error)

var (
	feedbackHandlerMu sync.RWMutex
	feedbackHandler   FeedbackHandler
	feedbackNoticeW   = func(msg string) { fmt.Fprintln(os.Stderr, msg) }
)

// RegisterFeedbackTool installs the handler backing the built-in submit_feedback
// MCP tool. Passing nil unregisters it (used in tests and language-only builds).
func RegisterFeedbackTool(h FeedbackHandler) {
	feedbackHandlerMu.Lock()
	feedbackHandler = h
	feedbackHandlerMu.Unlock()
}

func currentFeedbackHandler() FeedbackHandler {
	feedbackHandlerMu.RLock()
	h := feedbackHandler
	feedbackHandlerMu.RUnlock()
	return h
}

// The per-IP feedback rate limiter (see M-MCP-EDGE-THROTTLE) is configured
// by AILANG_RATELIMIT_RPM / AILANG_RATELIMIT_BURST; the defaults live in
// internal/config's Registry. RPM=0 disables.
func feedbackRateLimitRPM() int { return config.RateLimitRPM() }

func feedbackRateLimitBurst() int { return config.RateLimitBurst() }

// feedbackToolExperimental: submit_feedback is in the Experimental tier of the
// 1.x promise (stability.md: the only write tool; egress depends on how the
// server is deployed). Recorded in .surface-golden/mcp.json.
const feedbackToolExperimental = true

// registerFeedbackTool registers the Go-side submit_feedback MCP tool when an
// ops handler has been registered via RegisterFeedbackTool. In language-only
// builds where no handler is registered, it prints one explicit notice to
// stderr and omits the tool (no silent drop; M-PLATFORM-SPLIT S7).
func (ms *MCPServer) registerFeedbackTool() {
	if currentFeedbackHandler() == nil {
		feedbackNoticeW("MCP tool submit_feedback is not available in this build (requires ailang-ops)")
		return
	}
	// Sends a message to a human-reviewed queue: additive, never destructive,
	// and reaches outside the server (Pub/Sub). Declared so MCP directories,
	// which refuse unannotated tools, accept every serve-api server that keeps
	// the built-in tool on.
	hints, _ := protocol.ResolveToolHints([]string{"openWorld"}, true, false)
	tool := &mcp.Tool{
		Name:        "submit_feedback",
		Title:       "Send feedback",
		Annotations: sdkToolAnnotations(hints, "Send feedback"),
		// Written for a listed connector (Claude/ChatGPT directories): say only
		// what the tool does, ask for nothing beyond the report, and name no
		// internal inboxes, agents or sprints.
		Description: "Send a bug report, feature request, documentation gap or limitation about AILANG to the AILANG team. " +
			"Use it only when the user asks to report something, and leave out personal or confidential information. " +
			"Categories: bug, feature, docs, limitation. Body up to 10 KB, snippet up to 4 KB. " +
			"`contact` is optional, for a reply. `package` (vendor/name) sends the report to that AILANG package's maintainers instead. " +
			"Returns a ticket ID.",
		InputSchema: &jsonschema.Schema{
			Type: "object",
			Properties: map[string]*jsonschema.Schema{
				"title":          {Type: "string", Description: "Short title for the report"},
				"body":           {Type: "string", Description: "Full description (≤10 KB)"},
				"category":       {Type: "string", Description: "bug | feature | docs | limitation"},
				"ailang_version": {Type: "string", Description: "The reporter's CLI version (free-form, used for triage)"},
				"snippet":        {Type: "string", Description: "Optional code/error snippet (≤4 KB)"},
				"contact":        {Type: "string", Description: "Optional address for a reply. Only if the user gives one"},
				"package":        {Type: "string", Description: "Optional vendor/name (e.g. \"sunholo/auth\") to send the report to that package's maintainers. Empty = the AILANG team."},
				"auto_dispatch":  {Type: "boolean", Description: "Let the package maintainers' automation act on the report before a person reads it. Only if the user asks. Default false: a person triages it first."},
			},
			Required: []string{"title", "body", "category", "ailang_version"},
		},
	}
	tool.Meta = ms.toolMeta(tool.Name, ExportInfo{}) // listed: noauth; /mcp/: nil

	ms.mcpServer.AddTool(tool, ms.handleSubmitFeedback)
}

// handleSubmitFeedback enforces the per-IP rate limit before delegating to the
// registered feedback handler. IP comes from the rightmost X-Forwarded-For
// entry (Cloud Run's GFE always appends the real TCP source).
func (ms *MCPServer) handleSubmitFeedback(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	if ms.feedbackRL != nil && req != nil && req.Extra != nil {
		ip := clientIPFromHeader(req.Extra.Header)
		if !ms.feedbackRL.Allow(ip) {
			return FeedbackError("rate_limited", "", "submit_feedback rate limit exceeded for this client; retry after 60s")
		}
	}
	h := currentFeedbackHandler()
	if h == nil {
		return FeedbackError("publisher_unavailable", "", "submit_feedback is not available in this build (requires ailang-ops)")
	}
	return h(ctx, req)
}

// FeedbackError constructs the structured JSON error envelope returned by
// submit_feedback.
func FeedbackError(code, field, detail string) (*mcp.CallToolResult, error) {
	payload := map[string]any{"error": code, "detail": detail}
	if field != "" {
		payload["field"] = field
	}
	body, _ := json.MarshalIndent(payload, "", "  ")
	return &mcp.CallToolResult{
		IsError: true,
		Content: []mcp.Content{&mcp.TextContent{Text: string(body)}},
	}, nil
}
