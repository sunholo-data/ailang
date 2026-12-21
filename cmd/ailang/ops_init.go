//go:build !ailang_lang

package main

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/sunholo-data/ailang/internal/apiserver"
	"github.com/sunholo-data/ailang/internal/ops/feedback"
	"github.com/sunholo-data/ailang/internal/ops/observatory"
)

func init() {
	// S1 (M-PLATFORM-SPLIT): register the observatory startup health probe from
	// the ops side so cmd/ailang/commands.go stays independent of observatory.
	// In the language-only build (-tags ailang_lang), this file is excluded and
	// probeObservatoryHealth remains a no-op (language builds have no platform commands).
	probeObservatoryHealth = func() {
		observatory.CheckHealth(observatory.DefaultDatabasePath())
	}

	// S7 (M-PLATFORM-SPLIT): register the Firestore/PubSub-backed submit_feedback
	// MCP tool handler from the ops side so internal/apiserver stays independent
	// of internal/feedback.
	apiserver.RegisterFeedbackTool(opsHandleSubmitFeedback)
}

func opsHandleSubmitFeedback(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	var args struct {
		Title         string `json:"title"`
		Body          string `json:"body"`
		Category      string `json:"category"`
		AILangVersion string `json:"ailang_version"`
		Snippet       string `json:"snippet"`
		Contact       string `json:"contact"`
		Package       string `json:"package"`
		AutoDispatch  bool   `json:"auto_dispatch"`
	}
	if err := json.Unmarshal(req.Params.Arguments, &args); err != nil {
		return apiserver.FeedbackError("invalid_arguments", "", fmt.Sprintf("could not parse arguments: %v", err))
	}

	feedReq := feedback.Request{
		Title:         args.Title,
		Body:          args.Body,
		Category:      args.Category,
		AILangVersion: args.AILangVersion,
		Snippet:       args.Snippet,
		Contact:       args.Contact,
		Package:       args.Package,
		AutoDispatch:  args.AutoDispatch,
	}

	// Validate FIRST so bad input always gets a structured field error,
	// even when the publisher (Firestore + Pub/Sub) isn't reachable.
	if err := feedback.Validate(feedReq); err != nil {
		if fe, ok := err.(*feedback.FieldError); ok {
			return apiserver.FeedbackError(fe.Code, fe.Field, fe.Detail)
		}
		return apiserver.FeedbackError("invalid_input", "", err.Error())
	}

	pub, err := feedback.Get(ctx)
	if err != nil {
		return apiserver.FeedbackError("publisher_unavailable", "", err.Error())
	}

	res, err := pub.Submit(ctx, feedReq)
	if err != nil {
		if fe, ok := err.(*feedback.FieldError); ok {
			return apiserver.FeedbackError(fe.Code, fe.Field, fe.Detail)
		}
		return apiserver.FeedbackError("publish_failed", "", err.Error())
	}

	body, err := json.MarshalIndent(res, "", "  ")
	if err != nil {
		return apiserver.FeedbackError("marshal_failed", "", err.Error())
	}
	return &mcp.CallToolResult{
		Content: []mcp.Content{&mcp.TextContent{Text: string(body)}},
	}, nil
}
