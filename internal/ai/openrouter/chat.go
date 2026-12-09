package openrouter

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"

	"github.com/sunholo-data/ailang/internal/ai"
	"github.com/sunholo-data/ailang/internal/ai/openai"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"
)

// generateChat uses OpenRouter's Chat Completions API (/v1/chat/completions).
//
// OpenRouter's API is OpenAI-compatible. The wire format matches OpenAI Chat
// Completions exactly, with two notable extensions on the response:
//   - usage.prompt_tokens_details.cached_tokens — input tokens served from cache
//   - usage.cost — total inference cost in USD
//
// The optional HTTP-Referer and X-Title headers are an OpenRouter convention
// (used for app-leaderboard attribution). They are sent only when the
// OPENROUTER_HTTP_REFERER and OPENROUTER_X_TITLE environment variables are set.
func (c *Client) generateChat(ctx context.Context, req *ai.Request, reasoning ai.ReasoningDecision) (*ai.Response, error) {
	// Build messages
	var messages []chatMessage

	if req.SystemPrompt != "" {
		messages = append(messages, chatMessage{
			Role:    "system",
			Content: req.SystemPrompt,
		})
	}

	messages = append(messages, chatMessage{
		Role:    "user",
		Content: req.FullUserPrompt(),
	})

	// Build request. OpenRouter normalizes max_tokens for upstream providers,
	// so we always use MaxTokens (no max_completion_tokens distinction).
	apiReq := chatRequest{ChatRequest: openai.ChatRequest{
		Model:    req.Model,
		Messages: messages,
	}}

	// Broadcast correlation (M-OPENROUTER-BROADCAST-INGEST M3). No-op, and
	// wire-identical to before, when the caller set no correlation.
	if err := applyCorrelation(&apiReq, req.Correlation); err != nil {
		return nil, err
	}

	// Set max_tokens only when explicitly specified (0 = omit so the upstream
	// model uses its native output limit, matching step.go).
	if req.MaxTokens > 0 {
		apiReq.MaxTokens = req.MaxTokens
	}

	if req.Temperature > 0 {
		apiReq.Temperature = req.Temperature
	}

	// Check for seed in options
	if req.Options != nil {
		if seed, ok := req.Options["seed"].(int64); ok {
			apiReq.Seed = &seed
		}
	}

	// M-AI-REASONING-EFFORT (M5): the previous untyped "Effort-wins" branch
	// (Options["reasoning_effort"] silently beating reasoning_max_tokens, with
	// no validation) is REPLACED by the shared fail-loud resolver. All four
	// reasoning inputs are validated with deterministic precedence/conflict
	// rules before dispatch; effort maps to reasoning.effort, the deprecated
	// reasoning_max_tokens alone maps to reasoning.max_tokens (today's body),
	// and any conflicting combination fails loudly.
	switch reasoning.Kind {
	case ai.ReasoningEffortKind:
		apiReq.Reasoning = &reasoningField{Effort: reasoning.Effort}
	case ai.ReasoningMaxTokensKind:
		apiReq.Reasoning = &reasoningField{MaxTokens: reasoning.MaxTokensReasoning}
	}

	// Routing, built the same way as Step's. Generate used to translate only
	// the caller's policy, so it missed the registry defaults, the env override
	// and the fastest-host default (2026-10-16). A malformed max-price cap
	// fails loud rather than shipping a request that silently ignores the
	// caller's cost guard.
	provider, rerr := routeFor(req)
	if rerr != nil {
		return nil, ai.NewAIError(ai.CodeSchemaValidation,
			fmt.Sprintf("openrouter: invalid routing policy: %v", rerr), false)
	}
	apiReq.Provider = provider

	// Add structured output configuration
	if req.ResponseFormat == "json" {
		if req.ResponseSchema != "" {
			apiReq.ResponseFormat = &chatResponseFormat{
				Type: "json_schema",
				JSONSchema: &chatJSONSchema{
					Name:   "response",
					Schema: json.RawMessage(req.ResponseSchema),
					Strict: true,
				},
			}
		} else {
			apiReq.ResponseFormat = &chatResponseFormat{
				Type: "json_object",
			}
		}
	}

	// Image output (#1500): modalities + image_config. No-op for text requests.
	if err := applyImageRequest(&apiReq, req); err != nil {
		return nil, err
	}

	jsonBody, err := marshalChatRequest(apiReq, req)
	if err != nil {
		return nil, ai.NewProviderError("openrouter", 0, "failed to marshal request", err)
	}

	var result chatResponseDecoded
	if _, err := ai.DoJSON(ctx, ai.JSONCall{
		Provider: "openrouter",
		Client:   c.httpClient,
		URL:      c.baseURL + "/chat/completions",
		Headers:  c.requestHeaders(req.Attribution),
		Body:     jsonBody,
	}, &result); err != nil {
		return nil, err
	}

	if len(result.Choices) == 0 {
		return nil, ai.NewProviderError("openrouter", 0, "no choices in response", nil)
	}

	text := result.Choices[0].Message.Content

	// Image output: first image wins; the count goes on the active span.
	var imageData []byte
	var imageMIME string
	if ai.RequestsImage(req) {
		data, mime, count, imgErr := harvestImage(result.Choices[0].Message, req.Model)
		trace.SpanFromContext(ctx).SetAttributes(attribute.Int("ai.image_count", count))
		if imgErr != nil {
			return nil, imgErr
		}
		imageData, imageMIME = data, mime
	}

	// Calculate output tokens. For reasoning models, completion_tokens
	// includes reasoning_tokens — split them out the same way openai does.
	// Some upstreams report reasoning_tokens > completion_tokens (observed on
	// z-ai via OpenRouter); clamp at 0 rather than banking a negative count.
	outputTokens := result.Usage.CompletionTokens
	reasoningTokens := result.Usage.CompletionTokensDetails.ReasoningTokens
	if reasoningTokens > 0 {
		outputTokens = max(outputTokens-reasoningTokens, 0)
	}

	// Cost is reported as a float by OpenRouter; preserve precision via
	// strconv.FormatFloat. Empty string when the upstream did not report cost.
	costUSD := ""
	if result.Usage.Cost != 0 {
		costUSD = strconv.FormatFloat(result.Usage.Cost, 'f', -1, 64)
	}

	// FallbackChain: OpenRouter doesn't reliably surface a true fallback
	// chain in standard responses. For successful calls we report the
	// resolved model as a single-element chain so consumers always see a
	// non-empty list when routing was active. If we adopt a richer signal
	// later, this is the place to populate it.
	var fallbackChain []string
	if result.Model != "" {
		fallbackChain = []string{result.Model}
	}

	return &ai.Response{
		Text:         text,
		ImageData:    imageData,
		ImageMIME:    imageMIME,
		InputTokens:  result.Usage.PromptTokens,
		OutputTokens: outputTokens,
		TotalTokens:  result.Usage.TotalTokens,
		ReasonTokens: reasoningTokens,
		FinishReason: openai.MapChatFinishReason(result.Choices[0].FinishReason),
		CachedTokens: result.Usage.PromptTokensDetails.CachedTokens,
		// Also populate the normalized field. Setting only the deprecated
		// CachedTokens meant banked eval metrics recorded 0 cache reads for every
		// OpenRouter model, hiding whatever upstream caching was actually working.
		CacheReadInputTokens: result.Usage.PromptTokensDetails.CachedTokens,
		CostUSD:              costUSD,
		Model:                result.Model,
		RequestedModel:       req.Model,
		ResolvedProvider:     result.Provider,
		FallbackChain:        fallbackChain,
	}, nil
}
