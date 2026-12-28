// Package ai provides a unified interface for AI provider implementations.
//
// This package is designed to be used by:
//   - Eval harness (internal/eval_harness/)
//   - CLI --ai flag (cmd/ailang/)
//   - std/ai effect (internal/effects/)
//
// Each provider (openai, gemini, anthropic) implements the Provider interface
// and can be wrapped with Handler for use with the effects system.
package ai

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

// Attribution carries per-request OpenRouter app-attribution overrides.
// When non-nil and fields are non-empty, they take precedence over env vars
// and defaults. Used by eval harness and CLI to track usage by pipeline type.
type Attribution struct {
	HTTPReferer string // e.g. "https://ailang.sunholo.com/eval"
	Title       string // e.g. "AILANG Eval Suite"
	Categories  string // e.g. "cli-agent,programming-app"
}

// Request represents a generic AI request.
//
// Most fields map directly onto provider-native parameters. The optional
// Routing field carries an AIRoutingPolicy for dynamic provider selection
// — currently consumed only by OpenRouter; other providers reject a
// non-zero policy with ErrRoutingNotSupported.
type Request struct {
	// Attribution carries per-request OpenRouter app-attribution overrides.
	// When set, fields override env vars and defaults in the OpenRouter client.
	Attribution *Attribution

	// Model is the model name (e.g., "gemini-2.5-flash", "gpt-5", "claude-sonnet-4-5")
	Model string

	// SystemPrompt contains system/developer instructions
	SystemPrompt string

	// UserPrompt contains the user message
	UserPrompt string

	// MaxTokens is the maximum number of response tokens (0 = provider default)
	MaxTokens int

	// MaxTokensExplicit records that MaxTokens came from an explicit caller or
	// operator cap (--ai-max-tokens, AILANG_AI_MAX_TOKENS, WithExplicitMaxTokens)
	// rather than a handler or model-registry default, so provider floors (such
	// as Ollama's 16384 thinking floor) honor it verbatim even below the floor.
	MaxTokensExplicit bool

	// ReasoningEffort controls per-call reasoning/thinking-token spend
	// (M-AI-REASONING-EFFORT, v0.31.0). Valid values are "", "off", "low",
	// "medium", and "high". Empty preserves the provider's current request body
	// exactly (the sole compatibility default). Every non-empty value must be
	// honored exactly by the selected provider/model or request construction
	// returns a typed ErrUnsupportedReasoningEffort (wrapped in a non-retryable
	// *AIError) before network dispatch — it is never silently weakened,
	// omitted, or ignored. See internal/ai/reasoning.go (ResolveReasoning).
	//
	// Exact token counts remain available through
	// Options["thinking_budget_tokens"] (Gemini/Anthropic) and the deprecated
	// OpenRouter-only Options["reasoning_max_tokens"], subject to the same
	// validation.
	ReasoningEffort string

	// AllowUnverifiedReasoningEffort opts in to bypassing checkCapability for
	// matching (provider, model) pairs not yet in reasoningCapabilities. Nil
	// preserves strict fail-loud refusal (the default). Effort vocabulary,
	// conflicts, budget ranges, fixed-budget mappings, and MaxTokens checks
	// still run and fail loudly even when opted in.
	AllowUnverifiedReasoningEffort *UnverifiedEffortAllowlist

	// Temperature controls randomness (0.0-2.0, 0 = provider default)
	Temperature float64

	// ResponseFormat controls structured output. Values: "json" or "" (text).
	// When set to "json", providers configure their native structured output.
	ResponseFormat string

	// ResponseSchema is an optional JSON Schema string for structured output.
	// When provided with ResponseFormat="json", providers enforce this schema.
	// When empty with ResponseFormat="json", providers return valid JSON without schema.
	ResponseSchema string

	// ResponseModalities controls output types. Values: ["TEXT"], ["IMAGE"], ["TEXT", "IMAGE"].
	// When set to ["IMAGE"], providers that support image generation will return image data.
	ResponseModalities []string

	// ImageOptions configures image generation parameters (used with ResponseModalities containing "IMAGE").
	ImageOptions *ImageOptions

	// InputImages are reference images that condition an image-generation
	// request (image+text input: editing, identity-preserving variations).
	// Set only by the callImage*WithRefs path, alongside ResponseModalities
	// ["IMAGE"]. Providers that support it (gemini: inlineData parts;
	// openrouter: image_url content parts) attach them to the user turn; every
	// other provider already rejects image requests outright, so references are
	// never silently dropped. Nil = text-only prompt, wire-identical to before.
	InputImages []ImagePart

	// InputMedia carries typed media attachments (Image or File with optional
	// server-side slicing controls) for single-shot callMediaResult calls
	// (M-STD-AI-GEMINI-FILE-SLICING, #2458). Nil = text-only prompt.
	InputMedia []MediaPart

	// Options contains provider-specific options
	Options map[string]any

	// CachedPrefix is a stable leading chunk of the user turn, split out so a
	// prompt-cache breakpoint can be placed at the boundary between it and the
	// volatile remainder (M-ANTHROPIC-CACHE-HIT-RATE, v0.31.0).
	//
	// The provider-neutral contract is that the model always sees
	// CachedPrefix + UserPrompt. Only the ENCODING differs by provider:
	//
	//   - Anthropic: when a CacheBreakpoint with Position "user_prefix" is also
	//     declared, the user turn is emitted as a two-block content array with
	//     cache_control on the first block. Without that breakpoint, the two
	//     strings are concatenated and the wire shape is unchanged.
	//   - Every other provider: concatenated, byte-identical to pre-v0.31.0.
	//
	// Empty (the zero value) means "no split" and is bit-for-bit identical to
	// the pre-v0.31.0 wire shape on every provider.
	//
	// Why a separate field rather than markers inside UserPrompt: the split
	// point is structural, not textual. Keeping it typed means non-Anthropic
	// providers can ignore caching entirely while still sending the full prompt,
	// and no provider has to parse sentinel strings out of user content.
	CachedPrefix string

	// Routing is an optional dynamic-routing policy. When set with HasRouting()
	// returning true, only providers that support routing (currently: openrouter)
	// will accept the request. Other providers return ErrRoutingNotSupported.
	Routing *AIRoutingPolicy

	// DeclaredAIMode carries the AI effect mode declared on the caller's
	// function signature (AIModeFixed, AIModeRouteable, AIModeReplayOnly) when
	// known, or "" when unset (legacy/CLI-pre-validated callers). Consumed by
	// routing-capable providers (currently: openrouter) as defence-in-depth to
	// reject non-zero Routing policies unless the declared mode permits
	// routing (M-AI-EFFECT-MODES-FOLLOWUPS Item 1).
	DeclaredAIMode string

	// Correlation carries OpenRouter Broadcast correlation identifiers
	// (M-OPENROUTER-BROADCAST-INGEST). Nil — the zero value — means the request
	// is wire-identical to one made before this field existed.
	//
	// Only the openrouter provider consumes it. Other providers ignore it
	// rather than erroring: these are observability hints, not semantics, so a
	// caller that sets them should not have to know which provider it drew.
	Correlation *Correlation

	// Messages, when non-empty, supersedes SystemPrompt + UserPrompt.
	// Used for multi-turn conversations and Provider.Step tool dispatch.
	// Adapters that see a non-empty Messages MUST use it; legacy single-shot
	// callers that only set SystemPrompt + UserPrompt continue to work
	// unchanged on the Generate path.
	Messages []Message

	// Tools advertises tool schemas the model may call. Empty = no tools.
	// Only consulted by Provider.Step. Providers that do not support tools
	// (currently: ollama) return AIError{Code: CodeToolsNotSupported,
	// Retryable: false} when len(Tools) > 0.
	Tools []ToolSchema

	// CacheBreakpoints declares opt-in prompt-cache hints (M-AI-PROMPT-CACHING,
	// v0.18.4). Empty = no caching, bit-for-bit identical wire shape to today.
	// Each provider interprets per its own contract:
	//
	//   - Anthropic (direct): stamps cache_control: {type:"ephemeral"} on the
	//     matching content block ("system", "user_prefix", "last_user",
	//     "tool_result").
	//   - OpenAI: NO-OP (auto-caches prompts ≥1024 tokens). Emits a one-shot
	//     session warning so callers know hints were observed but ignored.
	//   - Gemini: NO-OP for v0.18.4. Emits one-shot warning. Explicit
	//     CachedContent API integration deferred to a later sprint.
	//   - OpenRouter: dispatches based on model-string prefix (anthropic/...
	//     -> Anthropic shape for "system", "last_user", "tool_result";
	//     openai/... or google/... -> NO-OP + warning).
	//   - Ollama: silent NO-OP (local model, no caching API).
	CacheBreakpoints []CacheBreakpoint
}

// StreamChunk is one event emitted to the user callback during a
// stepWithStream call (M-AI-STEP-STREAMING, v0.18.7). The interface +
// concrete types let providers fire typed deltas without a per-provider
// ADT. Mirrors the AILANG `std/ai.StreamChunk` ADT shape.
//
// Variants:
//   - ContentDelta:  assistant text fragment (v0.18.7)
//   - ThinkingDelta: reasoning/thought fragment (v0.18.8) — surfaces
//     Anthropic extended-thinking, OpenAI o1/o3
//     reasoning_content, and Gemini thought parts.
//     Reasoning text is NOT included in StepResult.Text;
//     callers that want to log/render thinking must
//     capture it via this callback.
//   - Usage:         terminal token-count summary (v0.18.7)
//
// Future variant: ToolCallDelta — see M-AI-STEP-STREAMING-TOOLS.
type StreamChunk interface {
	// streamChunkMarker is intentionally unexported — closes the type
	// to the variants defined in this package.
	streamChunkMarker()
}

// StreamContentDelta carries a slice of assistant text content as it
// arrives over SSE. Multiple deltas may fire per response; the final
// StepResult.Text is the concatenation of all of them.
type StreamContentDelta struct {
	Text string
}

func (StreamContentDelta) streamChunkMarker() {
	// Marker method — intentionally empty. Closes the StreamChunk
	// interface to the variants defined in this package.
}

// StreamThinkingDelta carries a slice of model reasoning/thought content
// as it arrives over SSE (M-AI-STEP-STREAMING-THINKING, v0.18.8).
// Distinguished from StreamContentDelta because reasoning is typically
// rendered in a separate UI surface (collapsible panel, side pane) and
// excluded from logged transcripts.
//
// Per-provider sources:
//   - Anthropic: content_block_delta events of type "thinking_delta"
//     (extended-thinking-enabled requests on claude-opus-4.5 etc.).
//   - OpenAI:    delta.reasoning_content on o1/o3 reasoning models.
//   - Gemini:    parts with thought:true flag.
//   - OpenRouter: dispatches to whichever upstream provider's shape the
//     routed-to model uses.
//
// Reasoning text is NOT included in the final ai.Response.Text; it
// flows ONLY through this callback. ReasonTokens (existing field on
// ai.Response) tracks the count separately for cost telemetry.
type StreamThinkingDelta struct {
	Text string
}

func (StreamThinkingDelta) streamChunkMarker() {
	// Marker method — intentionally empty. See StreamContentDelta.
}

// StreamUsage carries the usage block (token counts + cache metrics)
// from the provider's terminal SSE event. Fires once per stream, near
// the end. Mirrors the same field set as ai.Response's token fields so
// callers can do incremental cost tracking.
type StreamUsage struct {
	InputTokens              int
	OutputTokens             int
	ReasoningTokens          int
	CacheReadInputTokens     int
	CacheCreationInputTokens int
}

func (StreamUsage) streamChunkMarker() {
	// Marker method — intentionally empty. See StreamContentDelta.
}

// FullUserPrompt returns the complete user-turn text the model must see:
// CachedPrefix followed by UserPrompt.
//
// Every provider that does NOT implement prompt-cache splitting must send this
// rather than UserPrompt alone — otherwise setting CachedPrefix would silently
// truncate the prompt. Providers that DO implement splitting (currently only
// Anthropic) encode the same text as separate content blocks instead.
//
// Keeping this as one method means a new provider cannot forget the prefix by
// reaching for the more obvious req.UserPrompt field: the contract lives in one
// place with one doc comment.
func (r *Request) FullUserPrompt() string {
	if r.CachedPrefix == "" {
		return r.UserPrompt
	}
	return r.CachedPrefix + r.UserPrompt
}

// CacheBreakpoint is a single opt-in prompt-cache hint. Mirrors the AILANG
// `std/ai.CacheBreakpoint` record shape byte-for-byte.
//
//	Position : "system" | "user_prefix" | "last_user" | "tool_result"
//	           "system"      — cache the system prompt (v0.18.4).
//	           "user_prefix" — cache Request.CachedPrefix, the stable leading
//	                           chunk of the user turn (v0.31.0). Use this when
//	                           the reusable content is large but lives in the
//	                           user message, which is the common shape for
//	                           teaching-prompt-plus-task requests.
//	           "last_user"   — cache up to the last content block of the last
//	                           user message (Anthropic direct + OpenRouter
//	                           anthropic/*, v1.1.0).
//	           "tool_result" — cache up to the last tool_result block
//	                           (Anthropic direct + OpenRouter anthropic/*, v1.1.0).
//	TTL      : "ephemeral" | "5m"
//	           Anthropic ephemeral = ~5min server TTL; longer Anthropic tiers TBD.
//	           Providers that don't expose TTL choices ignore this field.
//
// A breakpoint whose Position names nothing cacheable in the request (e.g.
// "user_prefix" with an empty CachedPrefix) is a no-op, not an error.
type CacheBreakpoint struct {
	Position string
	TTL      string
}

// Message is one entry in a multi-turn AI conversation.
//
//	Role           string ("user" | "assistant" | "tool" | "system")
//	Content        prose content (may be empty for assistant messages
//	               whose ToolCalls is non-empty)
//	ToolCalls      assistant only — tool invocations the model emitted
//	ToolCallID     "tool" role only — references a prior ToolCall.ID
type Message struct {
	Role       string
	Content    string
	ToolCalls  []ToolCall
	ToolCallID string
	// Media is the ordered typed media attachment list (Image or File parts,
	// M-STD-AI-GEMINI-FILE-SLICING, v0.60.7). Empty = text-only message.
	Media []MediaPart
	// Images is the legacy Go-side vision attachment list (M-STD-AI-VISION-INPUT,
	// v0.30.0), retained for Go-level caller/test compatibility. Providers read
	// EffectiveMedia() so both Media and Images flow through one path.
	Images []ImagePart
	// ReasoningItems carries opaque provider-native reasoning output items
	// (e.g. Responses API `reasoning` items with `encrypted_content`) for
	// stateless multi-turn carry-over across tool calls (`store: false`).
	ReasoningItems []json.RawMessage
}

// EffectiveMedia returns the message's ordered media attachments, combining
// Media with any legacy Go-side Images entries.
func (m Message) EffectiveMedia() []MediaPart {
	if len(m.Images) == 0 {
		return m.Media
	}
	out := make([]MediaPart, 0, len(m.Media)+len(m.Images))
	out = append(out, m.Media...)
	for _, img := range m.Images {
		out = append(out, MediaPart{
			Kind:   MediaKindImage,
			Source: img.Source,
			Mime:   img.Mime,
		})
	}
	return out
}

// ImagePart is one vision-input image attached to a Message. Source is a
// base64 payload or data-URI (local-path sources are a deferred follow-up);
// Mime is the IANA media type, e.g. "image/png". Mirrors the AILANG record
// {source: string, mime: string}.
type ImagePart struct {
	Source string
	Mime   string
}

// ToolSchema is a JSON-Schema-described tool the model may call.
// Parameters is the raw JSON Schema string (same shape as Request.ResponseSchema).
type ToolSchema struct {
	Name        string
	Description string
	Parameters  string // JSON Schema as a string
}

// ToolCall is a single tool invocation emitted by the model in a Step
// response. The host dispatches it and feeds the result back as a Message
// with Role="tool" and ToolCallID matching this ID.
type ToolCall struct {
	ID        string // provider-assigned (Anthropic, OpenAI) or adapter-generated (Gemini)
	Name      string // tool name from the advertised ToolSchema
	Arguments string // JSON-encoded; caller decodes per the advertised parameters schema
}

// ImageOptions configures image generation parameters.
type ImageOptions struct {
	// AspectRatio controls the image aspect ratio (e.g., "1:1", "16:9", "9:16").
	AspectRatio string

	// MIMEType controls the output format (e.g., "image/png", "image/jpeg").
	MIMEType string

	// Model is a per-call model override parsed from the options JSON "model"
	// key (#1496). Empty = the handler's bound model. The Handler copies it onto
	// Request.Model; providers never read it from here.
	Model string
}

// Response represents a generic AI response.
type Response struct {
	// Text is the generated text content
	Text string

	// Reasoning is the model's thinking/reasoning, surfaced separately from Text.
	// Reasoning models over OpenAI-compat (Qwen3 via Ollama, DeepSeek, etc.) return
	// this in a `reasoning` (Ollama) or `reasoning_content` (DashScope/DeepSeek)
	// field. Capturing it prevents the silent-loss bug (Qwen-Agent#789) and lets us
	// recover a tool call the model emitted inside its reasoning.
	Reasoning string

	// ReasoningItems carries opaque provider-native reasoning output items
	// (e.g. Responses API `reasoning` items with `encrypted_content`) returned
	// by this turn so callers can replay them on the next assistant Message.
	ReasoningItems []json.RawMessage

	// ImageData contains raw image bytes (PNG/JPEG) when the response includes an image.
	// Nil for text-only responses.
	ImageData []byte

	// ImageMIME is the MIME type of ImageData (e.g., "image/png").
	// Empty for text-only responses.
	ImageMIME string

	// InputTokens is the number of prompt/input tokens
	InputTokens int

	// OutputTokens is the number of completion/output tokens
	OutputTokens int

	// TotalTokens is InputTokens + OutputTokens
	TotalTokens int

	// ReasonTokens is the number of reasoning/thinking tokens. It is DISJOINT
	// from OutputTokens: providers that report a merged figure (OpenAI, OpenRouter,
	// Anthropic) subtract it out, and cost callers bill OutputTokens+ReasonTokens.
	ReasonTokens int

	// CachedTokens is the number of cached input tokens (provider-specific).
	// OpenRouter reports this in usage.prompt_tokens_details.cached_tokens.
	// Other providers may leave this as 0.
	//
	// DEPRECATED: prefer CacheReadInputTokens (same data, normalized name).
	// Kept for back-compat with the OpenRouter cost-normalization path.
	CachedTokens int

	// CacheReadInputTokens is the number of input tokens served from the
	// provider's prompt cache (a "cache hit"). Anthropic surfaces this as
	// usage.cache_read_input_tokens; OpenAI as usage.prompt_tokens_details.cached_tokens;
	// Gemini as usageMetadata.cachedContentTokenCount. Providers that don't
	// support prompt caching (or didn't this turn) report 0.
	CacheReadInputTokens int

	// CacheCreationInputTokens is the number of input tokens written into
	// the provider's prompt cache this turn (a "cache write"). Anthropic-
	// specific (usage.cache_creation_input_tokens); other providers leave 0.
	// Useful for distinguishing "cold cache" vs "warm cache" cost profiles
	// in eval-harness telemetry.
	CacheCreationInputTokens int

	// CostUSD is the inference cost in USD as reported by the provider.
	// Stored as a string to preserve provider-reported precision.
	// OpenRouter reports this in usage.cost. Empty string if not reported.
	CostUSD string

	// Model is the model that was actually used (may differ from request)
	Model string

	// RequestedModel is the model the caller asked for. May differ from
	// Model (which is what the provider actually used) when routing is in
	// effect. OpenRouter is the only provider where these can differ today;
	// direct providers leave this empty (in which case Model is the
	// requested-and-used model).
	RequestedModel string

	// ResolvedProvider is the underlying provider that ultimately served
	// the request (e.g., "anthropic" when OpenRouter routed to
	// claude-sonnet-4.5). Empty when not applicable or not reported.
	ResolvedProvider string

	// FallbackChain lists the models tried in order before settling on
	// Model. Empty for direct providers; usually [Model] for successful
	// first-try OpenRouter calls. Reserved for future use when richer
	// fallback signals become available.
	FallbackChain []string

	// ToolCalls, when non-empty, indicates the model wants the host to
	// dispatch these tools and feed results back via a follow-up Step call.
	// Only populated by Provider.Step responses; Generate leaves this nil.
	ToolCalls []ToolCall

	// FinishReason is the normalized stop reason. One of:
	//   "stop"        — natural end of model turn (no tool calls)
	//   "tool_calls"  — model emitted tool calls; loop driver should dispatch
	//   "length"      — truncated by max_tokens
	//   "error"       — provider-side error after partial response
	// Provider refusals and content_filter blocks are NOT returned as a
	// Response with FinishReason="error"; Step/StreamStep surface them as a
	// typed, non-retryable *AIError with Code=CodeContentFilter.
	// Empty on legacy Generate responses (back-compat).
	FinishReason string

	// WallMS is the client-observed wall time of the whole generation HTTP
	// round trip (request sent → response fully read), in milliseconds.
	// M-LYCEUM-PROVIDER M3 route A/B: this is the per-call latency datum the
	// result JSONs were missing. 0 means unmeasured (not "instant").
	WallMS int64

	// TTFTMS is time-to-first-token: client-observed delay from request sent
	// to the first byte of the response body, in milliseconds. Only measurable
	// on streaming transports (ollama native stream); non-streaming HTTP
	// (openai chat/responses) cannot observe it — the whole body arrives at
	// once, so any number would be the wall time, not TTFT. 0 means
	// unmeasured, NOT instant. OpenRouter's server-side TTFT is visible in
	// the broadcast observatory (trace.metadata.openrouter.provider_time_to_first_token_ms)
	// but not client-side on this transport.
	TTFTMS int64
}

// RequestsImage returns true if the request asks for image generation.
func RequestsImage(req *Request) bool {
	for _, m := range req.ResponseModalities {
		if m == "IMAGE" {
			return true
		}
	}
	return false
}

// Provider interface for AI providers.
// Each provider (openai, gemini, anthropic) implements this interface.
type Provider interface {
	// Generate makes a single completion request.
	// The context can be used for cancellation and timeouts.
	Generate(ctx context.Context, req *Request) (*Response, error)

	// Step is the multi-turn / tool-aware variant of Generate, added by
	// M-AI-TOOL-LOOP (v0.17.0). It uses req.Messages and req.Tools, and
	// populates resp.ToolCalls + resp.FinishReason. Adapters that have
	// not yet implemented Step return an *AIError with Code = CodeInternal
	// and a "not yet implemented" message; adapters that fundamentally
	// cannot support tools (e.g. ollama) return CodeToolsNotSupported when
	// len(req.Tools) > 0 and otherwise fall through to Generate.
	Step(ctx context.Context, req *Request) (*Response, error)

	// Name returns the provider name (e.g., "openai", "gemini", "anthropic")
	Name() string
}

// StreamingProvider is an OPTIONAL capability — providers that implement it
// expose a typed-StepResult streaming variant where onChunk fires per SSE
// chunk during the call. The returned *Response is byte-equal to what Step
// would return for the same input — onChunk is observational, not behavioral.
//
// Introduced by M-AI-STEP-STREAMING (v0.18.7). Phase 1 implementations:
// anthropic, openai, openrouter. Providers without StreamingProvider get
// a NO-OP fallback at the Handler layer (call Step + fire one synthetic
// ContentDelta + Usage).
type StreamingProvider interface {
	StreamStep(ctx context.Context, req *Request, onChunk func(StreamChunk)) (*Response, error)
}

// ProviderError represents an error from an AI provider.
type ProviderError struct {
	Provider   string // Provider name
	StatusCode int    // HTTP status code (0 if not applicable)
	Message    string // Error message
	Err        error  // Underlying error (may be nil)

	// WallMS is the client-observed wall time from request sent to the error
	// surfacing, in milliseconds — the latency of the FAILED call. This is the
	// datum that answers "did the gateway time out after 30s or 5 minutes?"
	// for route A/Bs (M-LYCEUM-PROVIDER M3). 0 = unmeasured. Stamp sites: the
	// provider clients, on the error paths where the round trip was measured.
	WallMS int64
}

func (e *ProviderError) Error() string {
	if e.StatusCode > 0 {
		return fmt.Sprintf("%s error (%d): %s", e.Provider, e.StatusCode, e.Message)
	}
	if e.Err != nil {
		// Surface the underlying cause on status-0 (pre-HTTP / transport) errors
		// so callers and logs see the actual DNS/TLS/proxy/timeout reason instead
		// of bare "<provider> error: request failed". Skip when Err is already a
		// structured *AIError (e.g. DoJSON's undecodable-2xx CodeProtocolError)
		// or when Message already includes the cause text (e.g. ollama).
		var aiErr *AIError
		if !errors.As(e.Err, &aiErr) {
			if cause := e.Err.Error(); cause != "" && !strings.Contains(e.Message, cause) {
				return fmt.Sprintf("%s error: %s: %s", e.Provider, e.Message, cause)
			}
		}
	}
	return fmt.Sprintf("%s error: %s", e.Provider, e.Message)
}

func (e *ProviderError) Unwrap() error {
	return e.Err
}

// NewProviderError creates a new ProviderError.
func NewProviderError(provider string, statusCode int, message string, err error) *ProviderError {
	return &ProviderError{
		Provider:   provider,
		StatusCode: statusCode,
		Message:    message,
		Err:        err,
	}
}

// SystemText is the whole system instruction for a provider with one top-level
// system field instead of a system role inside messages (Anthropic, Gemini,
// the ChatGPT Responses API): SystemPrompt, then every non-empty system-role
// message in order, separated by a blank line. Dropping those messages instead
// lost a multi-turn caller's entire system prompt — measured 2026-10-12, motoko
// on direct Anthropic sent no system field at all (its prompt arrives as a
// system-role message), so the model never saw the lane rules.
func (r *Request) SystemText() string {
	var parts []string
	if r.SystemPrompt != "" {
		parts = append(parts, r.SystemPrompt)
	}
	for _, m := range r.Messages {
		if m.Role == "system" && m.Content != "" {
			parts = append(parts, m.Content)
		}
	}
	return strings.Join(parts, "\n\n")
}
