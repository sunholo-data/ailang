// Package ollama provides an Ollama API client implementing the ai.Provider interface.
// Ollama enables local model inference for cost-free, offline AI capabilities.
package ollama

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/sunholo-data/ailang/internal/ai"
	"github.com/sunholo-data/ailang/internal/ai/ollama/wire"
	"github.com/sunholo-data/ailang/internal/config"
	"github.com/sunholo-data/ailang/internal/riglease"
	"github.com/sunholo-data/ailang/internal/strutil"
	"github.com/sunholo-data/ailang/internal/telemetry"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

var ollamaTracer = telemetry.Tracer("ai.ollama")

const (
	// 127.0.0.1, deliberately not "localhost". On the rig two ollama servers can
	// listen on 11434 at once — ours from dev.ollama.serve.plist bound to
	// 127.0.0.1 (IPv4, carrying OLLAMA_GPU_OVERHEAD and OLLAMA_CONTEXT_LENGTH),
	// and the Ollama.app GUI bound to *:11434 (IPv6) with NO memory caps at all.
	// "localhost" resolves to both and Go tries ::1 first, so the harness silently
	// reached the UNCAPPED server: measured 2026-09-03, every eval request in the
	// server log carries client address "::1". Pinning IPv4 makes the lane
	// deterministic. Verify with `lsof -nP -iTCP:11434 -sTCP:LISTEN` — more than
	// one listener means the GUI app is running and its server must be stopped.
	defaultEndpoint = "http://127.0.0.1:11434"
)

// Client implements ai.Provider for local Ollama models.
type Client struct {
	client         *wire.Client
	endpoint       string
	frozenEndpoint bool
	httpTimeout    time.Duration
}

// ClientOption configures a Client.
type ClientOption func(*Client)

// WithEndpoint sets a custom Ollama endpoint.
func WithEndpoint(endpoint string) ClientOption {
	return func(c *Client) {
		c.endpoint = endpoint
	}
}

// WithFrozenEndpoint accepts an already resolved endpoint. Ordinary
// WithEndpoint retains the existing OLLAMA_HOST override behavior.
func WithFrozenEndpoint(endpoint string) ClientOption {
	return func(c *Client) {
		c.frozenEndpoint = true
		if endpoint != "" {
			c.endpoint = endpoint
		}
	}
}

// WithHTTPTimeout sets an explicit HTTP client timeout on the underlying
// Ollama wire client. Non-positive values leave Ollama's per-call deadline
// (AILANG_OLLAMA_HTTP_TIMEOUT_SEC, default 300s) in charge.
func WithHTTPTimeout(d time.Duration) ClientOption {
	return func(c *Client) {
		if d > 0 {
			c.httpTimeout = d
		}
	}
}

// HTTPTimeout returns any explicit HTTP client timeout configured via WithHTTPTimeout.
func (c *Client) HTTPTimeout() time.Duration {
	return c.httpTimeout
}

// NewClient creates a new Ollama client. The endpoint is decided HERE and
// nowhere else (M-V1-SIMPLIFY-S3 M4 removed a second copy of the default from
// cmd/ailang/exec.go): OLLAMA_HOST when set — it wins even over WithEndpoint,
// because the launchd plists and the rig's launchctl domain global set it to
// route every process to the same capped server — else defaultEndpoint,
// http://127.0.0.1:11434 (IPv4-pinned, see the constant's comment).
func NewClient(opts ...ClientOption) (*Client, error) {
	c := &Client{
		endpoint: defaultEndpoint,
	}

	// Apply options
	for _, opt := range opts {
		opt(c)
	}

	var host *url.URL
	if c.frozenEndpoint {
		host = wire.ParseHost(c.endpoint)
	} else {
		if envEndpoint := config.OllamaHost(); envEndpoint != "" {
			c.endpoint = envEndpoint
		}
		host = wire.ResolveHost(c.endpoint)
	}

	// The resolved endpoint is handed to the wire client explicitly. Before
	// M-V1-SIMPLIFY-S4 M4 it was exported as OLLAMA_HOST for the whole
	// process and read back through the SDK's ClientFromEnvironment — a
	// process-wide side effect of constructing one client.
	hc := http.DefaultClient
	if c.httpTimeout > 0 {
		hc = &http.Client{Timeout: c.httpTimeout}
	}
	wc, err := wire.NewClient(host, riglease.WithLease(hc))
	if err != nil {
		return nil, err
	}
	c.client = wc
	return c, nil
}

// CheckConnection verifies Ollama is running and accessible.
func (c *Client) CheckConnection(ctx context.Context) error {
	_, err := c.client.List(ctx)
	if err != nil {
		return ai.NewProviderError("ollama", 0, fmt.Sprintf(
			"Ollama not running at %s: %v\n\n"+
				"To start Ollama:\n"+
				"  1. Install: https://ollama.ai/download\n"+
				"  2. Start:   ollama serve\n"+
				"  3. Pull:    ollama pull codellama:7b",
			c.endpoint, err), nil)
	}
	return nil
}

// Generate implements ai.Provider.
// It uses Ollama's Generate API (/api/generate) rather than Chat (/api/chat):
// for a single-turn tool-less request they are semantically equivalent (the
// model template is applied either way, with System as the system override),
// but measured on the rig (ollama 0.33.1, gemma4:e4b, 2026-08-28) the same
// byte-identical schema-enforced request takes ~0.6s via /api/generate and
// 15-26s via /api/chat, with server-side runner time ~1-2s in both cases —
// the gap is in ollama's chat-endpoint scheduling. fb_2dbfd79dbe2d1d3c.
// The tool paths (Step, streaming Step) still use /api/chat because they need
// multi-turn messages and tool definitions, which Generate cannot express.
func (c *Client) Generate(ctx context.Context, req *ai.Request) (*ai.Response, error) {
	// Bound the call so a stalled native /api/chat stream can't hang forever
	// (M-OLLAMA-NATIVE-TIMEOUT; mirrors Step). No-op when called via Step, which
	// already applied the deadline.
	ctx, cancel := ollamaCallContext(ctx)
	defer cancel()

	if req.Routing != nil && req.Routing.HasRouting() {
		return nil, ai.NewProviderError("ollama", 0,
			"this provider does not support AIRoutingPolicy; use openrouter instead",
			ai.ErrRoutingNotSupported)
	}
	if ai.RequestsImage(req) {
		return nil, ai.NewProviderError("ollama", 0, "image generation not supported by provider \"ollama\" (model: "+req.Model+")", nil)
	}
	think, rErr := resolveOllamaThink(req)
	if rErr != nil {
		return nil, rErr
	}
	legacyImages, err := ai.ExtractLegacyInputMedia("ollama", req, func() (bool, error) {
		return c.supportsVision(ctx, req.Model)
	})
	if err != nil {
		return nil, err
	}
	ollamaImages, err := toOllamaImagesStrict(legacyImages)
	if err != nil {
		return nil, err
	}
	// Start OTEL span
	ctx, span := telemetry.StartSpan(ctx, ollamaTracer, "ollama.generate",
		trace.WithAttributes(
			attribute.String("ai.provider", "ollama"),
			attribute.String("ai.model", req.Model),
			attribute.String("ai.endpoint", c.endpoint),
			attribute.String("ai.prompt_preview", strutil.Truncate(req.UserPrompt, 100)),
		),
	)
	defer span.End()

	var response strings.Builder

	// Build options
	options := map[string]interface{}{
		"seed": int64(42), // Deterministic by default
	}
	// num_ctx is omitted by default so ollama sizes context from the model —
	// see resolveOllamaNumCtx (step.go) for why the old hardcoded 8192 sat below
	// the prompts we actually send.
	if n, ok := resolveOllamaNumCtx(); ok {
		options["num_ctx"] = n
	}

	// Set max output tokens if specified
	if req.MaxTokens > 0 {
		options["num_predict"] = req.MaxTokens
	} else {
		options["num_predict"] = 4096 // Default max output
	}

	if req.Temperature > 0 {
		options["temperature"] = req.Temperature
	}

	// Build generate request (strip any "ollama:"/"ollama/" routing prefix —
	// Ollama rejects the prefixed form as an invalid model name).
	genReq := &wire.GenerateRequest{
		Model:   bareModel(req.Model),
		Prompt:  req.FullUserPrompt(),
		System:  req.SystemPrompt,
		Think:   think,
		Options: options,
		Images:  ollamaImages,
	}

	// Add JSON format if structured output requested
	if req.ResponseFormat == "json" {
		if req.ResponseSchema != "" {
			genReq.Format = json.RawMessage(req.ResponseSchema)
		} else {
			genReq.Format = json.RawMessage(`"json"`)
		}
	}

	// Use Generate API for instruction following.
	// M-LYCEUM-PROVIDER M3: this transport STREAMS, so both wall time and TTFT
	// are observable client-side: TTFT = call start → first stream callback.
	var tally tokenTally
	var thinkingChunks int
	start := time.Now()
	var ttft time.Duration
	firstChunk := true
	err = c.client.Generate(ctx, genReq, func(resp wire.GenerateResponse) error {
		if firstChunk {
			ttft = time.Since(start)
			firstChunk = false
		}
		if resp.Thinking != "" {
			thinkingChunks++
		}
		response.WriteString(resp.Response)
		tally.observe(resp.Metrics)
		return nil
	})
	wallMS := time.Since(start).Milliseconds()

	if err != nil {
		span.SetAttributes(
			attribute.String("error.message", strutil.Truncate(err.Error(), 200)),
			attribute.String("error.category", telemetry.CategorizeError(err)),
		)
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
		return nil, &ai.ProviderError{Provider: "ollama", Message: err.Error(), Err: err, WallMS: wallMS}
	}
	// Surface a swallowed ctx deadline/cancel (stalled native stream) explicitly —
	// see the matching guard in Step (M-OLLAMA-NATIVE-TIMEOUT).
	if ctxErr := ctx.Err(); ctxErr != nil {
		span.RecordError(ctxErr)
		span.SetStatus(codes.Error, ctxErr.Error())
		return nil, &ai.ProviderError{Provider: "ollama", Message: ctxErr.Error(), Err: ctxErr, WallMS: wallMS}
	}

	span.SetAttributes(
		attribute.String("ai.response_model", req.Model),
		attribute.String("ai.response_preview", strutil.Truncate(response.String(), 100)),
		attribute.Int("ai.tokens_in", tally.in),
		attribute.Int("ai.tokens_out", tally.out),
	)

	out := &ai.Response{
		Text:   response.String(),
		Model:  req.Model,
		WallMS: wallMS,
		TTFTMS: ttft.Milliseconds(),
	}
	tally.apply(out)
	if thinkingChunks > 0 {
		if response.Len() == 0 && out.OutputTokens > 0 {
			out.ReasonTokens = out.OutputTokens
		} else {
			out.ReasonTokens = thinkingChunks
			if out.OutputTokens > 0 && out.ReasonTokens > out.OutputTokens {
				out.ReasonTokens = out.OutputTokens
			}
		}
	}
	return out, nil
}

// resolveOllamaThink resolves reasoning controls via ai.ResolveReasoning against
// provider "ollama" and maps the decision to Ollama's native wire.ThinkValue.
// Returns (nil, nil) when unset so default wire payloads remain byte-identical.
func resolveOllamaThink(req *ai.Request) (*wire.ThinkValue, error) {
	if req == nil {
		return nil, nil
	}
	dec, err := ai.ResolveReasoning(req, "ollama", bareModel(req.Model))
	if err != nil {
		return nil, err
	}
	return thinkValueFromDecision(req, dec), nil
}

func thinkValueFromDecision(req *ai.Request, dec ai.ReasoningDecision) *wire.ThinkValue {
	switch dec.Kind {
	case ai.ReasoningEffortKind:
		if dec.Effort == ai.ReasoningEffortOff {
			return wire.ThinkBool(false)
		}
		return wire.ThinkLevel(dec.Effort)
	case ai.ReasoningNone:
		if req != nil && req.Options != nil {
			if b, ok := req.Options["think"].(bool); ok {
				return wire.ThinkBool(b)
			}
		}
		return nil
	default:
		return nil
	}
}

// toOllamaImagesStrict converts validated single-shot image parts into Ollama
// wire ImageData, decoding each normalized base64 payload so encoding/json
// writes it exactly once on the wire. Unlike step's toOllamaImages (which skips
// undecodable entries), any malformed or empty image aborts the whole batch
// with a non-retryable SchemaValidation AIError before /api/generate is called.
func toOllamaImagesStrict(imgs []ai.ImagePart) ([]wire.ImageData, error) {
	if len(imgs) == 0 {
		return nil, nil
	}
	out := make([]wire.ImageData, 0, len(imgs))
	for i, img := range imgs {
		b64 := strings.TrimSpace(rawBase64(img.Source))
		if b64 == "" {
			return nil, ai.NewAIError(ai.CodeSchemaValidation,
				fmt.Sprintf("ollama: media[%d]: empty image payload", i), false)
		}
		raw, err := base64.StdEncoding.DecodeString(b64)
		if err != nil {
			return nil, ai.NewAIError(ai.CodeSchemaValidation,
				fmt.Sprintf("ollama: media[%d]: invalid base64 image payload: %v", i, err), false)
		}
		out = append(out, wire.ImageData(raw))
	}
	return out, nil
}

// Name implements ai.Provider.
func (c *Client) Name() string {
	return "ollama"
}

// NewHandler creates an ai.Handler wrapping this client.
func (c *Client) NewHandler(model string, opts ...ai.HandlerOption) *ai.Handler {
	return ai.NewHandler(c, model, opts...)
}
