package serveapi

import (
	"github.com/sunholo-data/ailang/internal/apiserver"
)

// FeedbackHandler handles MCP `submit_feedback` tool invocations.
type FeedbackHandler = apiserver.FeedbackHandler

// RegisterFeedbackTool wires the process-wide `submit_feedback` MCP tool
// handler (called by ailang-ops at startup).
func RegisterFeedbackTool(h FeedbackHandler) {
	apiserver.RegisterFeedbackTool(h)
}

// FeedbackError constructs a structured MCP tool error result for feedback
// validation or publishing failures.
var FeedbackError = apiserver.FeedbackError
