package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"github.com/sunholo-data/ailang/internal/trace"
)

// Handler wraps a Provider for use with the effects.AIHandler interface.
// This bridges the unified AI package with AILANG's effect system.
//
// Thread-safety: single-threaded use within one evaluation. lastRoute is
// updated after every call and read immediately afterwards by the AI
// effect ops via LastRoutingMetadata().
type Handler struct {
	provider          Provider
	model             string
	systemPrompt      string
	maxTokens         int
	maxTokensExplicit bool
	modelMaxTokens    func(model string) int

	// routingPolicy is attached to every outgoing Request when non-nil. Set
	// via WithRoutingPolicy. Only OpenRouter consumes it; other providers
	// reject a non-zero policy with ErrRoutingNotSupported. nil = no policy.
	routingPolicy *AIRoutingPolicy

	// declaredAIMode is forwarded onto every outgoing Request as
	// DeclaredAIMode so routing-capable providers can enforce
	// ErrRoutingRequiresRouteableMode as defence-in-depth. "" = unset.
	declaredAIMode string

	// attribution carries per-request OpenRouter app-attribution overrides.
	// Passed through to every Request. nil = use env vars / defaults.
	attribution *Attribution

	// reasoningEffort is the handler-wide default reasoning effort
	// ("" = unset, preserving provider defaults). Set via WithReasoningEffort.
	reasoningEffort string

	// allowUnverifiedEffort is the explicit operator opt-in allowlist for
	// models not yet in reasoningCapabilities (nil = strict fail-loud default).
	allowUnverifiedEffort *UnverifiedEffortAllowlist

	// lastRoute caches routing metadata from the most recent successful
	// Generate() call. nil when the response had no routing-distinct
	// metadata (direct providers, OR calls that didn't engage routing).
	lastRoute *trace.ResolvedRoute
}

// HandlerOption configures a Handler.
type HandlerOption func(*Handler)

// WithSystemPrompt sets the system prompt for all requests.
func WithSystemPrompt(prompt string) HandlerOption {
	return func(h *Handler) {
		h.systemPrompt = prompt
	}
}

// WithMaxTokens sets the maximum response tokens.
// Passing 0 leaves the cap unset so providers with optional caps (Gemini,
// OpenAI, OpenRouter) use the model's native output limit.
func WithMaxTokens(tokens int) HandlerOption {
	return func(h *Handler) {
		h.maxTokens = tokens
	}
}

// WithExplicitMaxTokens sets an operator-specified maximum response-token cap
// (--ai-max-tokens / AILANG_AI_MAX_TOKENS) that overrides provider floors.
func WithExplicitMaxTokens(tokens int) HandlerOption {
	return func(h *Handler) {
		h.maxTokens = tokens
		h.maxTokensExplicit = tokens > 0
	}
}

// WithModelMaxTokens supplies a per-call max_output_tokens lookup used by
// Step / StepWithCache / StepWithStream when a call overrides the bound model.
// Returning 0 leaves the cap unset for that call instead of inheriting the
// bound --ai model's cap.
func WithModelMaxTokens(fn func(model string) int) HandlerOption {
	return func(h *Handler) {
		h.modelMaxTokens = fn
	}
}

// WithRoutingPolicy attaches an AIRoutingPolicy to every outgoing Request
// from this handler. The policy is consumed only by the OpenRouter provider;
// other providers will reject a non-zero policy with ErrRoutingNotSupported.
//
// Pass nil (or omit the option) for no policy.
func WithRoutingPolicy(p *AIRoutingPolicy) HandlerOption {
	return func(h *Handler) {
		h.routingPolicy = p
	}
}

// WithDeclaredAIMode attaches the caller's declared AI effect mode
// (AIModeFixed, AIModeRouteable, AIModeReplayOnly) to every outgoing Request
// dispatched by this handler. Routing-capable providers reject non-zero
// AIRoutingPolicy values with ErrRoutingRequiresRouteableMode when the mode is
// fixed (M-AI-EFFECT-MODES-FOLLOWUPS Item 1). Pass "" (or omit) when unset.
func WithDeclaredAIMode(mode string) HandlerOption {
	return func(h *Handler) {
		h.declaredAIMode = mode
	}
}

// WithAttribution attaches per-request OpenRouter app-attribution overrides.
// The values override env vars and defaults. Only consumed by OpenRouter.
func WithAttribution(a *Attribution) HandlerOption {
	return func(h *Handler) {
		h.attribution = a
	}
}

// WithReasoningEffort sets the default reasoning effort for all requests
// dispatched by this handler ("" = unset, preserving provider defaults).
func WithReasoningEffort(effort string) HandlerOption {
	return func(h *Handler) {
		h.reasoningEffort = effort
	}
}

// WithAllowUnverifiedReasoningEffort sets an explicit operator opt-in allowlist
// letting validated reasoning controls pass through checkCapability for matching
// (provider, model) pairs. Passing nil keeps strict fail-loud refusal.
func WithAllowUnverifiedReasoningEffort(allow *UnverifiedEffortAllowlist) HandlerOption {
	return func(h *Handler) {
		h.allowUnverifiedEffort = allow
	}
}

// StepOptions is the parsed std/ai.stepWithOptions JSON options object.
// Unknown keys are rejected with CodeSchemaValidation so misspelt options
// never fail silently.
type StepOptions struct {
	ReasoningEffort string `json:"reasoning_effort,omitempty"`
	MaxOutputTokens int    `json:"max_output_tokens,omitempty"` // 0 = inherit handler/registry cap
}

// ParseStepOptions parses the stepWithOptions JSON string ("" and "{}" mean
// handler defaults). Unknown keys, invalid reasoning_effort values, or
// negative max_output_tokens fail loudly with a non-retryable
// CodeSchemaValidation *AIError.
func ParseStepOptions(s string) (StepOptions, error) {
	var o StepOptions
	if strings.TrimSpace(s) == "" {
		return o, nil
	}
	dec := json.NewDecoder(bytes.NewReader([]byte(s)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&o); err != nil {
		return o, NewAIError(CodeSchemaValidation,
			fmt.Sprintf("stepWithOptions options: %v (allowed keys: reasoning_effort, max_output_tokens)", err), false)
	}
	if err := dec.Decode(&struct{}{}); err != io.EOF {
		return o, NewAIError(CodeSchemaValidation,
			"stepWithOptions options: trailing data after JSON object", false)
	}
	if !IsValidReasoningEffort(o.ReasoningEffort) {
		return o, reasoningError(ErrInvalidReasoningEffort,
			"stepWithOptions options: reasoning_effort %q is not one of \"\"/off/low/medium/high/xhigh/max",
			o.ReasoningEffort)
	}
	if o.MaxOutputTokens < 0 {
		return o, NewAIError(CodeSchemaValidation,
			fmt.Sprintf("stepWithOptions options: max_output_tokens must be >= 0 (got %d)", o.MaxOutputTokens), false)
	}
	return o, nil
}

// NewHandler creates a new Handler that wraps a Provider.
//
// The Handler implements effects.AIHandler, allowing any Provider to be
// used with AILANG's AI effect system.
//
// Example:
//
//	client := anthropic.NewClient(apiKey)
//	handler := ai.NewHandler(client, "claude-sonnet-4-5",
//	    ai.WithSystemPrompt("You are a helpful assistant."),
//	    ai.WithMaxTokens(4096),
//	)
//	effCtx.AI = effects.NewAIContext(handler)
func NewHandler(provider Provider, model string, opts ...HandlerOption) *Handler {
	h := &Handler{
		provider:  provider,
		model:     model,
		maxTokens: 0, // Unset: let provider use its native limit or required default
	}
	for _, opt := range opts {
		opt(h)
	}
	return h
}

// Call implements effects.AIHandler.
// It sends the input to the provider and returns the generated text.
func (h *Handler) Call(input string) (string, error) {
	resp, err := h.provider.Generate(context.Background(), &Request{
		Model:                          h.model,
		SystemPrompt:                   h.systemPrompt,
		UserPrompt:                     input,
		MaxTokens:                      h.maxTokens,
		MaxTokensExplicit:              h.maxTokensExplicit,
		Routing:                        h.routingPolicy,
		DeclaredAIMode:                 h.declaredAIMode,
		Attribution:                    h.attribution,
		ReasoningEffort:                h.reasoningEffort,
		AllowUnverifiedReasoningEffort: h.allowUnverifiedEffort,
	})
	h.captureRoute(resp, err)
	if err != nil {
		return "", err
	}
	return resp.Text, nil
}

// captureRoute updates h.lastRoute from a Response. Called after every
// provider.Generate so the AI effect ops can attach routing metadata to
// trace events. We only populate lastRoute when the response has
// routing-distinct metadata (RequestedModel != Model OR CachedTokens > 0
// OR CostUSD != "" OR ResolvedProvider != ""); otherwise leave it nil so
// trace events for direct providers stay clean.
//
// On error we clear the previous metadata so a subsequent successful call
// from a non-routing provider doesn't inherit stale routing info.
func (h *Handler) captureRoute(resp *Response, err error) {
	if err != nil || resp == nil {
		h.lastRoute = nil
		return
	}

	hasRouting := resp.RequestedModel != "" && resp.RequestedModel != resp.Model
	hasRouting = hasRouting || resp.ResolvedProvider != ""
	hasRouting = hasRouting || resp.CachedTokens > 0
	hasRouting = hasRouting || resp.CostUSD != ""
	hasRouting = hasRouting || len(resp.FallbackChain) > 0

	if !hasRouting {
		h.lastRoute = nil
		return
	}

	h.lastRoute = &trace.ResolvedRoute{
		RequestedModel:   resp.RequestedModel,
		ResolvedModel:    resp.Model,
		ResolvedProvider: resp.ResolvedProvider,
		FallbackChain:    resp.FallbackChain,
		PromptTokens:     resp.InputTokens,
		CompletionTokens: resp.OutputTokens,
		CachedTokens:     resp.CachedTokens,
		ReasoningTokens:  resp.ReasonTokens,
		CostUSD:          resp.CostUSD,
	}
}

// LastRoutingMetadata returns routing info for the most recent Call,
// CallJson, or related operation, or nil if the call did not engage
// routing.
//
// Thread-safety: caller must invoke immediately after the matching
// Call/CallJson returns, before any other handler operation.
// Single-threaded use only — matches the AI handler contract.
func (h *Handler) LastRoutingMetadata() *trace.ResolvedRoute {
	return h.lastRoute
}

// jsonMaxTokensMinimum is the minimum max_tokens for JSON structured output.
// JSON responses are often larger than freeform text (keys, braces, quotes),
// so we use a higher floor to avoid truncation.
const jsonMaxTokensMinimum = 8192

// CallJson sends a request configured for JSON structured output.
// If schema is non-empty, providers enforce the schema on the response.
// If schema is empty, providers return valid JSON without schema enforcement.
//
// Uses at least 8192 max tokens (JSON responses need more room than freeform text).
// Trims whitespace from the response (some providers pad output to token boundary).
func (h *Handler) CallJson(input string, schema string) (string, error) {
	// JSON structured output needs more tokens than freeform text unless an
	// explicit operator cap was set. Only raise a smaller non-explicit cap;
	// leave 0 ("unset") as 0 so providers with optional caps use the model's
	// full native output limit.
	maxTokens := h.maxTokens
	if !h.maxTokensExplicit && maxTokens > 0 && maxTokens < jsonMaxTokensMinimum {
		maxTokens = jsonMaxTokensMinimum
	}

	resp, err := h.provider.Generate(context.Background(), &Request{
		Model:                          h.model,
		SystemPrompt:                   h.systemPrompt,
		UserPrompt:                     input,
		MaxTokens:                      maxTokens,
		MaxTokensExplicit:              h.maxTokensExplicit,
		ResponseFormat:                 "json",
		ResponseSchema:                 schema,
		Routing:                        h.routingPolicy,
		DeclaredAIMode:                 h.declaredAIMode,
		ReasoningEffort:                h.reasoningEffort,
		AllowUnverifiedReasoningEffort: h.allowUnverifiedEffort,
	})
	h.captureRoute(resp, err)
	if err != nil {
		return "", err
	}
	// Trim whitespace: some providers (notably Gemini) pad structured output
	// with trailing spaces when approaching the token limit.
	return strings.TrimSpace(resp.Text), nil
}

// CallWithContext is like Call but accepts a context for cancellation/timeout.
func (h *Handler) CallWithContext(ctx context.Context, input string) (string, error) {
	resp, err := h.provider.Generate(ctx, &Request{
		Model:                          h.model,
		SystemPrompt:                   h.systemPrompt,
		UserPrompt:                     input,
		MaxTokens:                      h.maxTokens,
		MaxTokensExplicit:              h.maxTokensExplicit,
		Routing:                        h.routingPolicy,
		DeclaredAIMode:                 h.declaredAIMode,
		ReasoningEffort:                h.reasoningEffort,
		AllowUnverifiedReasoningEffort: h.allowUnverifiedEffort,
	})
	h.captureRoute(resp, err)
	if err != nil {
		return "", err
	}
	return resp.Text, nil
}

// GenerateWithDetails returns the full response including token counts.
// This is useful for eval harness and cost tracking.
func (h *Handler) GenerateWithDetails(ctx context.Context, input string) (*Response, error) {
	return h.provider.Generate(ctx, &Request{
		Model:                          h.model,
		SystemPrompt:                   h.systemPrompt,
		UserPrompt:                     input,
		MaxTokens:                      h.maxTokens,
		MaxTokensExplicit:              h.maxTokensExplicit,
		Routing:                        h.routingPolicy,
		DeclaredAIMode:                 h.declaredAIMode,
		ReasoningEffort:                h.reasoningEffort,
		AllowUnverifiedReasoningEffort: h.allowUnverifiedEffort,
	})
}

// Provider returns the underlying provider.
func (h *Handler) Provider() Provider {
	return h.provider
}

// Model returns the model name.
func (h *Handler) Model() string {
	return h.model
}

// DeclaredAIMode returns the declared AI effect mode configured on this handler
// ("" when unset).
func (h *Handler) DeclaredAIMode() string {
	return h.declaredAIMode
}

// Step implements effects.AIHandler.Step (M-AI-TOOL-LOOP, v0.17.0). It
// dispatches to the bound provider's Step method, wiring the per-call
// model + handler-bound system prompt + max-tokens + routing policy onto
// the request, and forwards Messages + Tools verbatim. Errors flow back
// unchanged — the effect-op layer wraps them into *AIError before
// returning Err(AIError record) to AILANG.
//
// Note: the model parameter is per-call routable; the handler-bound model
// (h.model) is used only as a default when model == "".
func (h *Handler) Step(model string, messages []Message, tools []ToolSchema) (*Response, error) {
	return h.StepWithCache(model, messages, tools, nil)
}

// StepWithCache is the cache-aware variant introduced by M-AI-PROMPT-CACHING
// (v0.18.4). Same dispatch as Step but threads CacheBreakpoints onto the
// outgoing Request so per-provider step.go can stamp cache_control markers
// (Anthropic) or NO-OP with a once-per-session warning (OpenAI/Gemini).
//
// Empty cacheBreakpoints behaves bit-for-bit identically to Step.
// StepWithStream is the streaming variant introduced by M-AI-STEP-STREAMING
// (v0.18.7). Same dispatch as StepWithCache but each provider's per-chunk
// SSE callback fires onChunk with typed StreamChunk values during the call.
// The returned *Response is byte-equal to what StepWithCache would return
// for the same input — onChunk is observational, not behavioral.
//
// v1 provider support:
//   - Anthropic + OpenAI + OpenRouter: full SSE streaming
//   - Ollama: full SSE streaming with AILANG_OLLAMA_V1_STREAM=1 on the /v1
//     tool path; otherwise the same synthetic chunks as the fallback below
//   - configdriven: NO-OP fallback (call Step + fire one synthetic
//     ContentDelta + Usage from the final response)
func (h *Handler) maxTokensForStep(model string) int {
	if h.maxTokensExplicit {
		return h.maxTokens
	}
	if model != "" && model != h.model && h.modelMaxTokens != nil {
		return h.modelMaxTokens(model)
	}
	return h.maxTokens
}

func (h *Handler) effectiveMaxTokens(model string, opts StepOptions) (int, bool) {
	if opts.MaxOutputTokens > 0 {
		return opts.MaxOutputTokens, true
	}
	return h.maxTokensForStep(model), h.maxTokensExplicit
}

func (h *Handler) StepWithStream(model string, messages []Message, tools []ToolSchema, cacheBreakpoints []CacheBreakpoint, onChunk func(StreamChunk)) (*Response, error) {
	return h.StepWithStreamOptions(model, messages, tools, cacheBreakpoints, StepOptions{}, onChunk)
}

// StepWithStreamOptions is the options-aware variant of StepWithStream
// (M-AI-PROVIDER-SURFACE-V1-2, #2601). Non-empty opts.ReasoningEffort and
// positive opts.MaxOutputTokens override handler defaults for this call only.
func (h *Handler) StepWithStreamOptions(model string, messages []Message, tools []ToolSchema, cacheBreakpoints []CacheBreakpoint, opts StepOptions, onChunk func(StreamChunk)) (*Response, error) {
	return h.StepWithStreamOptionsContext(context.Background(), model, messages, tools, cacheBreakpoints, opts, onChunk)
}

// StepWithStreamOptionsContext passes the caller's cancellation and deadline to the provider.
func (h *Handler) StepWithStreamOptionsContext(ctx context.Context, model string, messages []Message, tools []ToolSchema, cacheBreakpoints []CacheBreakpoint, opts StepOptions, onChunk func(StreamChunk)) (*Response, error) {
	chosenModel := model
	if chosenModel == "" {
		chosenModel = h.model
	}
	effort := h.reasoningEffort
	if opts.ReasoningEffort != "" {
		effort = opts.ReasoningEffort
	}
	maxTokens, maxTokensExplicit := h.effectiveMaxTokens(chosenModel, opts)
	streamingProvider, ok := h.provider.(StreamingProvider)
	if !ok {
		// Provider doesn't implement streaming — fall back to non-streaming
		// StepWithOptions + one synthetic ContentDelta + Usage from the final response.
		// Preserves the callback contract so callers don't need to branch.
		resp, err := h.StepWithOptionsContext(ctx, chosenModel, messages, tools, cacheBreakpoints, opts)
		if err != nil {
			return nil, err
		}
		if onChunk != nil {
			if resp.Text != "" {
				onChunk(StreamContentDelta{Text: resp.Text})
			}
			onChunk(StreamUsage{
				InputTokens:              resp.InputTokens,
				OutputTokens:             resp.OutputTokens,
				ReasoningTokens:          resp.ReasonTokens,
				CacheReadInputTokens:     resp.CacheReadInputTokens,
				CacheCreationInputTokens: resp.CacheCreationInputTokens,
			})
		}
		return resp, nil
	}
	resp, err := streamingProvider.StreamStep(ctx, &Request{
		Model:                          chosenModel,
		SystemPrompt:                   h.systemPrompt,
		MaxTokens:                      maxTokens,
		MaxTokensExplicit:              maxTokensExplicit,
		Routing:                        h.routingPolicy,
		DeclaredAIMode:                 h.declaredAIMode,
		ReasoningEffort:                effort,
		AllowUnverifiedReasoningEffort: h.allowUnverifiedEffort,
		Messages:                       messages,
		Tools:                          tools,
		CacheBreakpoints:               cacheBreakpoints,
	}, onChunk)
	h.captureRoute(resp, err)
	if err != nil {
		return nil, err
	}
	return resp, nil
}

func (h *Handler) StepWithCache(model string, messages []Message, tools []ToolSchema, cacheBreakpoints []CacheBreakpoint) (*Response, error) {
	return h.StepWithOptions(model, messages, tools, cacheBreakpoints, StepOptions{})
}

// StepWithOptions is the options-aware variant of StepWithCache
// (M-AI-REASONING-EFFORT-LEVELS, v1.1.0; extended with MaxOutputTokens in #2601).
// Non-empty per-call opts.ReasoningEffort and positive opts.MaxOutputTokens
// override handler defaults; zero values inherit them.
func (h *Handler) StepWithOptions(model string, messages []Message, tools []ToolSchema, cacheBreakpoints []CacheBreakpoint, opts StepOptions) (*Response, error) {
	return h.StepWithOptionsContext(context.Background(), model, messages, tools, cacheBreakpoints, opts)
}

// StepWithOptionsContext passes the caller's cancellation and deadline to the provider.
func (h *Handler) StepWithOptionsContext(ctx context.Context, model string, messages []Message, tools []ToolSchema, cacheBreakpoints []CacheBreakpoint, opts StepOptions) (*Response, error) {
	chosenModel := model
	if chosenModel == "" {
		chosenModel = h.model
	}
	effort := h.reasoningEffort
	if opts.ReasoningEffort != "" {
		effort = opts.ReasoningEffort
	}
	maxTokens, maxTokensExplicit := h.effectiveMaxTokens(chosenModel, opts)
	resp, err := h.provider.Step(ctx, &Request{
		Model:                          chosenModel,
		SystemPrompt:                   h.systemPrompt,
		MaxTokens:                      maxTokens,
		MaxTokensExplicit:              maxTokensExplicit,
		Routing:                        h.routingPolicy,
		DeclaredAIMode:                 h.declaredAIMode,
		ReasoningEffort:                effort,
		AllowUnverifiedReasoningEffort: h.allowUnverifiedEffort,
		Messages:                       messages,
		Tools:                          tools,
		CacheBreakpoints:               cacheBreakpoints,
	})
	h.captureRoute(resp, err)
	if err != nil {
		return nil, err
	}
	return resp, nil
}
