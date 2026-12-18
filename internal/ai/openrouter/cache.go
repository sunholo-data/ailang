package openrouter

// OpenRouter prompt-cache hint dispatch (M-AI-PROMPT-CACHING, v0.18.4).
//
// OpenRouter speaks OpenAI Chat Completions on the wire but routes the
// underlying call to whatever provider the model-string prefix names
// (anthropic/, openai/, google/, mistralai/, etc.). For prompt caching:
//
//   - "anthropic/..." → OpenRouter forwards Anthropic-style cache_control
//     markers on message content blocks ("system", "last_user", "tool_result").
//     We stamp them after the OpenAI-shape body is built, promoting bare JSON
//     string Content to a content array or stamping the last block of an
//     existing content array.
//
//   - "openai/..." → OpenAI auto-caches transparently; cache_control would
//     be invalid on an OpenAI request. NO-OP + once-per-session warning.
//
//   - "google/..." → Gemini's caching uses an async CachedContent API with
//     no synchronous request-side hint. NO-OP + once-per-session warning.
//
//   - Anything else (mistralai/, meta-llama/, unknown prefixes) → silent
//     NO-OP. We don't claim to know whether any given upstream supports
//     hints, so we don't emit a warning that might be wrong.

import (
	"encoding/json"
	"strings"

	"github.com/sunholo-data/ailang/internal/ai"
	"github.com/sunholo-data/ailang/internal/ai/openai"
)

// providerKeyForRoute returns the canonical provider name for the model
// prefix. Used by warnings to distinguish OpenRouter→OpenAI from direct
// OpenAI calls in stderr (so eval-harness debug output is unambiguous).
func providerKeyForRoute(model string) string {
	switch {
	case strings.HasPrefix(model, "anthropic/"):
		return "openrouter_routed_to_anthropic"
	case strings.HasPrefix(model, "openai/"):
		return "openrouter_routed_to_openai"
	case strings.HasPrefix(model, "google/"):
		return "openrouter_routed_to_gemini"
	default:
		return "openrouter_routed_to_unknown"
	}
}

// applyCacheHintsForRoute mutates apiReq in place to apply cache_breakpoints
// per the routed-to-provider's contract. Empty breakpoints = no-op (apiReq
// unchanged). Called after openai.BuildChatStepRequest so we can mutate
// the OpenAI-shape message array directly.
//
// For Anthropic-routed calls, this stamps cache_control:{type:"ephemeral"}
// on the targeted message content blocks ("system", "last_user", "tool_result")
// per OpenRouter's pass-through convention for Anthropic models.
func applyCacheHintsForRoute(apiReq *openai.ChatStepRequest, model string, breakpoints []ai.CacheBreakpoint) error {
	if len(breakpoints) == 0 {
		return nil
	}
	switch {
	case strings.HasPrefix(model, "anthropic/"):
		return stampAnthropicCacheControl(apiReq, breakpoints)
	case strings.HasPrefix(model, "openai/"):
		ai.WarnOnceCacheHintIgnored(providerKeyForRoute(model), "auto_cache")
		return nil
	case strings.HasPrefix(model, "google/"):
		ai.WarnOnceCacheHintIgnored(providerKeyForRoute(model), "no_explicit_api")
		return nil
	default:
		// Unknown route — silent. We don't know whether the underlying
		// provider supports hints, so we neither apply nor warn.
		return nil
	}
}

// anthropicSystemTextBlock is the wire shape for one entry in the system
// message's content array when routing to Anthropic via OpenRouter. Mirrors
// internal/ai/anthropic/cache.go but lives in OpenRouter to avoid a circular
// import (openrouter already imports openai; pulling in anthropic too would
// be cleaner if the helpers were in internal/ai itself).
type anthropicSystemTextBlock struct {
	Type         string                 `json:"type"`
	Text         string                 `json:"text"`
	CacheControl *anthropicCacheControl `json:"cache_control,omitempty"`
}

type anthropicCacheControl struct {
	Type string `json:"type"`
}

// hasBreakpoint reports whether any breakpoint targets the given position.
func hasBreakpoint(breakpoints []ai.CacheBreakpoint, position string) bool {
	for _, bp := range breakpoints {
		if bp.Position == position {
			return true
		}
	}
	return false
}

// stampMessageLastBlock attaches cache_control:{type:"ephemeral"} to the last
// content block of msg. Handles both bare JSON-string Content (promoting non-
// empty text to a single-element text array) and JSON-array Content (stamping
// the last block in place while preserving multimodal blocks such as image_url).
// Empty strings, null, empty arrays, and empty trailing text blocks are clean
// no-ops.
func stampMessageLastBlock(msg *openai.ChatStepMessage) error {
	if len(msg.Content) == 0 || string(msg.Content) == "null" {
		return nil
	}
	var text string
	if err := json.Unmarshal(msg.Content, &text); err == nil {
		if text == "" {
			return nil
		}
		blocks := []anthropicSystemTextBlock{
			{
				Type:         "text",
				Text:         text,
				CacheControl: &anthropicCacheControl{Type: "ephemeral"},
			},
		}
		raw, err := json.Marshal(blocks)
		if err != nil {
			return err
		}
		msg.Content = raw
		return nil
	}

	var blocks []map[string]any
	if err := json.Unmarshal(msg.Content, &blocks); err != nil || len(blocks) == 0 {
		return nil
	}
	last := blocks[len(blocks)-1]
	if last["type"] == "text" {
		if t, ok := last["text"].(string); ok && t == "" {
			return nil
		}
	}
	last["cache_control"] = map[string]string{"type": "ephemeral"}
	raw, err := json.Marshal(blocks)
	if err != nil {
		return err
	}
	msg.Content = raw
	return nil
}

// stampAnthropicCacheControl applies Anthropic-style cache_control markers to
// apiReq.Messages for "system", "last_user", and "tool_result" breakpoints
// (M-AI-ANTHROPIC-AGENT-CACHE-BREAKPOINTS, v1.1.0).
//
// Placement rules:
//   - "system": first message with Role == "system"
//   - "last_user": last message with Role == "user"
//   - "tool_result": last message with Role == "tool"
//
// Missing or empty targets are clean no-ops. Duplicate positions collapse to a
// single marker per target message.
func stampAnthropicCacheControl(apiReq *openai.ChatStepRequest, breakpoints []ai.CacheBreakpoint) error {
	if hasBreakpoint(breakpoints, "system") {
		for i := range apiReq.Messages {
			if apiReq.Messages[i].Role != "system" {
				continue
			}
			if err := stampMessageLastBlock(&apiReq.Messages[i]); err != nil {
				return err
			}
			break
		}
	}
	if hasBreakpoint(breakpoints, "last_user") {
		for i := len(apiReq.Messages) - 1; i >= 0; i-- {
			if apiReq.Messages[i].Role != "user" {
				continue
			}
			if err := stampMessageLastBlock(&apiReq.Messages[i]); err != nil {
				return err
			}
			break
		}
	}
	if hasBreakpoint(breakpoints, "tool_result") {
		for i := len(apiReq.Messages) - 1; i >= 0; i-- {
			if apiReq.Messages[i].Role != "tool" {
				continue
			}
			if err := stampMessageLastBlock(&apiReq.Messages[i]); err != nil {
				return err
			}
			break
		}
	}
	return nil
}
