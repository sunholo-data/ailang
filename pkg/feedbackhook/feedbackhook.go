// Package feedbackhook decouples the built-in submit_feedback MCP tool in
// internal/apiserver from the ops-side publisher in internal/ops/feedback
// without pulling internal/apiserver into serveapi's protocol closure
// (M-PLATFORM-SPLIT Stage 3A).
package feedbackhook

import (
	"context"
	"encoding/json"
	"sync"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// Handler handles submit_feedback MCP tool calls.
type Handler func(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error)

var (
	mu      sync.RWMutex
	handler Handler
)

// Register installs the process-wide submit_feedback MCP tool handler.
// Passing nil unregisters it (used in tests and language-only builds).
func Register(h Handler) {
	mu.Lock()
	handler = h
	mu.Unlock()
}

// Current returns the currently registered submit_feedback handler, or nil.
func Current() Handler {
	mu.RLock()
	h := handler
	mu.RUnlock()
	return h
}

// Error constructs the structured JSON error envelope returned by submit_feedback.
func Error(code, field, detail string) (*mcp.CallToolResult, error) {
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
