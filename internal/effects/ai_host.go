package effects

// External AI host-handler protocol (--ai-host / AILANG_AI_HOST).
//
// Forwards every AI effect operation over a Unix domain socket using
// newline-delimited JSON (NDJSON) so an external host (such as AILANG World)
// owns provider credentials, outbound network calls, policy checks, recording,
// and replay, while AILANG retains capability and @limit budget enforcement.
//
// Wire protocol (version 1):
//   - Transport: Unix domain socket (`unix://<path>` or `<path>`), one
//     request/response exchange per connection.
//   - Request: one JSON object line terminated by '\n':
//       {"version":1,"op":"call"|"call_json"|"call_media"|..., ...}
//   - Response:
//     * For non-streaming ops: one JSON object line:
//         {"ok":true,"output":"...","tokens_in":10,"tokens_out":5,...}
//       or
//         {"ok":false,"error_code":"RateLimit","error":"...","retryable":true}
//     * For "step_with_stream": zero or more stream-chunk JSON lines
//         {"chunk":"content_delta","text":"..."}
//         {"chunk":"thinking_delta","text":"..."}
//         {"chunk":"usage","tokens_in":...,"tokens_out":...}
//       followed by the final response JSON line ({"ok":true,...} or
//       {"ok":false,...}). A host that does not stream may emit only the final
//       response line; HostAIHandler then synthesizes one ContentDelta + Usage
//       callback pair.

import (
	"bufio"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/sunholo-data/ailang/internal/ai"
)

// AIHostProtocolVersion is the current NDJSON wire version for --ai-host.
const AIHostProtocolVersion = 1

const (
	defaultHostAITimeout  = 5 * time.Minute
	defaultHostAIMaxBytes = 64 * 1024 * 1024 // 64 MiB per NDJSON response line
)

// Compile-time assertions: HostAIHandler implements every AI effect handler
// interface so all AI ops forward cleanly to the host.
var (
	_ AIHandler              = (*HostAIHandler)(nil)
	_ AIHandlerWithImageRefs = (*HostAIHandler)(nil)
	_ AIHandlerWithOptions   = (*HostAIHandler)(nil)
	_ AIMediaHandler         = (*HostAIHandler)(nil)
	_ AISpeechHandler        = (*HostAIHandler)(nil)
	_ AISpeechUsageHandler   = (*HostAIHandler)(nil)
)

// HostAIRequest is the version 1 NDJSON request sent from AILANG to the host.
type HostAIRequest struct {
	Version          int                   `json:"version"`
	Op               string                `json:"op"`
	Model            string                `json:"model,omitempty"`
	Prompt           string                `json:"prompt,omitempty"`
	Schema           string                `json:"schema,omitempty"`
	Options          string                `json:"options,omitempty"`
	OutputPath       string                `json:"output_path,omitempty"`
	Voice            string                `json:"voice,omitempty"`
	Style            string                `json:"style,omitempty"`
	Media            []HostAIMediaPart     `json:"media,omitempty"`
	Refs             []HostAIImagePart     `json:"refs,omitempty"`
	Messages         []HostAIMessage       `json:"messages,omitempty"`
	Tools            []HostAIToolSchema    `json:"tools,omitempty"`
	CacheBreakpoints []HostCacheBreakpoint `json:"cache_breakpoints,omitempty"`
}

// HostAIMediaPart describes one media input attachment forwarded to the host.
// SHA256 is the lowercase hex digest of the decoded payload bytes when inline
// (raw base64 or data-URI), or of the source string for external URIs/paths.
type HostAIMediaPart struct {
	Kind       string `json:"kind,omitempty"`
	Source     string `json:"source,omitempty"`
	Path       string `json:"path,omitempty"`
	Mime       string `json:"mime,omitempty"`
	SHA256     string `json:"sha256,omitempty"`
	BytesB64   string `json:"bytes_b64,omitempty"`
	Resolution string `json:"resolution,omitempty"`
	Options    string `json:"options,omitempty"`
}

// HostAIImagePart describes one reference image attachment forwarded to the host.
type HostAIImagePart struct {
	Source   string `json:"source,omitempty"`
	Path     string `json:"path,omitempty"`
	Mime     string `json:"mime,omitempty"`
	SHA256   string `json:"sha256,omitempty"`
	BytesB64 string `json:"bytes_b64,omitempty"`
}

// HostAIMessage is one multi-turn conversation entry for step* ops.
type HostAIMessage struct {
	Role       string            `json:"role"`
	Content    string            `json:"content,omitempty"`
	ToolCalls  []HostAIToolCall  `json:"tool_calls,omitempty"`
	ToolCallID string            `json:"tool_call_id,omitempty"`
	Media      []HostAIMediaPart `json:"media,omitempty"`
}

// HostAIToolSchema advertises a tool to the model for step* ops.
type HostAIToolSchema struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	Parameters  string `json:"parameters,omitempty"`
}

// HostAIToolCall is a model-emitted tool call in a step* request or response.
type HostAIToolCall struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Arguments string `json:"arguments"`
}

// HostCacheBreakpoint carries a prompt-cache hint for step_with_cache/stream.
type HostCacheBreakpoint struct {
	Position string `json:"position"`
	TTL      string `json:"ttl,omitempty"`
}

// HostAIResponse is the version 1 NDJSON final response from the host.
type HostAIResponse struct {
	OK                       bool             `json:"ok"`
	Output                   string           `json:"output,omitempty"`
	OutputPath               string           `json:"output_path,omitempty"`
	Base64                   string           `json:"base64,omitempty"`
	MimeType                 string           `json:"mime_type,omitempty"`
	PCMBase64                string           `json:"pcm_base64,omitempty"`
	Reasoning                string           `json:"reasoning,omitempty"`
	FinishReason             string           `json:"finish_reason,omitempty"`
	Model                    string           `json:"model,omitempty"`
	ToolCalls                []HostAIToolCall `json:"tool_calls,omitempty"`
	TokensIn                 int              `json:"tokens_in,omitempty"`
	TokensOut                int              `json:"tokens_out,omitempty"`
	TotalTokens              int              `json:"total_tokens,omitempty"`
	ReasonTokens             int              `json:"reason_tokens,omitempty"`
	CacheReadInputTokens     int              `json:"cache_read_input_tokens,omitempty"`
	CacheCreationInputTokens int              `json:"cache_creation_input_tokens,omitempty"`
	CostUSD                  string           `json:"cost_usd,omitempty"`
	ErrorCode                string           `json:"error_code,omitempty"`
	Error                    string           `json:"error,omitempty"`
	Retryable                *bool            `json:"retryable,omitempty"`
}

// hostWireLine decodes either an intermediate stream chunk or the final
// HostAIResponse on the same NDJSON stream.
type hostWireLine struct {
	Chunk string `json:"chunk,omitempty"`
	Text  string `json:"text,omitempty"`
	HostAIResponse
}

// HostAIOption configures a HostAIHandler.
type HostAIOption func(*HostAIHandler)

// WithHostAIDefaultModel sets the default model name sent on requests that do
// not carry a per-call model override.
func WithHostAIDefaultModel(model string) HostAIOption {
	return func(h *HostAIHandler) {
		h.defaultModel = strings.TrimSpace(model)
	}
}

// WithHostAITimeout overrides the per-call socket deadline.
func WithHostAITimeout(d time.Duration) HostAIOption {
	return func(h *HostAIHandler) {
		if d > 0 {
			h.timeout = d
		}
	}
}

// WithHostAIMaxResponseBytes overrides the maximum NDJSON response line size.
func WithHostAIMaxResponseBytes(n int) HostAIOption {
	return func(h *HostAIHandler) {
		if n > 0 {
			h.maxResponseBytes = n
		}
	}
}

// ParseAIHostSocket normalizes and validates an --ai-host socket address.
// Accepts `<path>` or `unix://<path>`; rejects empty paths and non-unix URI
// schemes so callers fail closed on misconfiguration.
func ParseAIHostSocket(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", fmt.Errorf("--ai-host: socket path must not be empty")
	}
	if strings.HasPrefix(s, "unix://") {
		s = strings.TrimPrefix(s, "unix://")
		if s == "" {
			return "", fmt.Errorf("--ai-host: unix:// socket path must not be empty")
		}
		return s, nil
	}
	if idx := strings.Index(s, "://"); idx > 0 {
		scheme := s[:idx]
		return "", fmt.Errorf("--ai-host: unsupported scheme %q (expected Unix domain socket path or unix://<path>)", scheme)
	}
	return s, nil
}

// HostAIHandler forwards every AI effect operation to an external host over a
// Unix domain socket using NDJSON v1.
type HostAIHandler struct {
	socketPath       string
	defaultModel     string
	timeout          time.Duration
	maxResponseBytes int
}

// NewHostAIHandler creates a HostAIHandler targeting the given Unix socket.
func NewHostAIHandler(socketAddr string, opts ...HostAIOption) (*HostAIHandler, error) {
	sockPath, err := ParseAIHostSocket(socketAddr)
	if err != nil {
		return nil, err
	}
	h := &HostAIHandler{
		socketPath:       sockPath,
		timeout:          defaultHostAITimeout,
		maxResponseBytes: defaultHostAIMaxBytes,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(h)
		}
	}
	return h, nil
}

// SocketPath returns the normalized Unix domain socket path.
func (h *HostAIHandler) SocketPath() string {
	return h.socketPath
}

// Call forwards AI.call / AI.callResult.
func (h *HostAIHandler) Call(input string) (string, error) {
	resp, err := h.roundTrip(HostAIRequest{
		Version: AIHostProtocolVersion,
		Op:      "call",
		Model:   h.defaultModel,
		Prompt:  input,
	}, nil)
	if err != nil {
		return "", err
	}
	return resp.Output, nil
}

// CallJson forwards AI.callJson / AI.callJsonSimple and their *Result variants.
func (h *HostAIHandler) CallJson(input string, schema string) (string, error) {
	resp, err := h.roundTrip(HostAIRequest{
		Version: AIHostProtocolVersion,
		Op:      "call_json",
		Model:   h.defaultModel,
		Prompt:  input,
		Schema:  schema,
	}, nil)
	if err != nil {
		return "", err
	}
	return resp.Output, nil
}

// CallMediaResult forwards AI.callMediaResult after validating media parts and
// options locally.
func (h *HostAIHandler) CallMediaResult(prompt string, media []ai.MediaPart, options string) (*ai.Response, error) {
	parts := make([]ai.MediaPart, len(media))
	copy(parts, media)
	if err := ai.ValidateMediaParts(parts); err != nil {
		return nil, err
	}
	opts, err := ai.ParseMediaCallOptions(options)
	if err != nil {
		return nil, err
	}
	model := opts.Model
	if model == "" {
		model = h.defaultModel
	}
	resp, err := h.roundTrip(HostAIRequest{
		Version: AIHostProtocolVersion,
		Op:      "call_media",
		Model:   model,
		Prompt:  prompt,
		Options: options,
		Media:   encodeHostMediaParts(parts),
	}, nil)
	if err != nil {
		return nil, err
	}
	return hostResponseToAIResponse(resp, model), nil
}

// CallImage forwards AI.callImage. If the host returns image bytes in `base64`
// instead of writing the file itself, HostAIHandler writes them to outputPath.
func (h *HostAIHandler) CallImage(prompt string, outputPath string, options string) (string, error) {
	return h.callImageOp("call_image", prompt, nil, outputPath, options)
}

// CallImageBase64 forwards AI.callImageBase64.
func (h *HostAIHandler) CallImageBase64(prompt string, options string) (string, error) {
	return h.callImageBase64Op("call_image_base64", prompt, nil, options)
}

// CallImageWithRefs forwards AI.callImageWithRefs.
func (h *HostAIHandler) CallImageWithRefs(prompt string, refs []ai.ImagePart, outputPath string, options string) (string, error) {
	return h.callImageOp("call_image_with_refs", prompt, refs, outputPath, options)
}

// CallImageBase64WithRefs forwards AI.callImageBase64WithRefs.
func (h *HostAIHandler) CallImageBase64WithRefs(prompt string, refs []ai.ImagePart, options string) (string, error) {
	return h.callImageBase64Op("call_image_base64_with_refs", prompt, refs, options)
}

func (h *HostAIHandler) callImageOp(op, prompt string, refs []ai.ImagePart, outputPath, options string) (string, error) {
	model := h.resolveImageModel(options)
	resp, err := h.roundTrip(HostAIRequest{
		Version:    AIHostProtocolVersion,
		Op:         op,
		Model:      model,
		Prompt:     prompt,
		OutputPath: outputPath,
		Options:    options,
		Refs:       encodeHostImageParts(refs),
	}, nil)
	if err != nil {
		return "", err
	}
	if resp.Base64 != "" {
		raw, decErr := base64.StdEncoding.DecodeString(resp.Base64)
		if decErr != nil {
			return "", ai.NewAIError(ai.CodeProtocolError, fmt.Sprintf("ai-host %s: invalid base64 image payload: %v", op, decErr), false)
		}
		target := outputPath
		if resp.OutputPath != "" {
			target = resp.OutputPath
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return "", fmt.Errorf("ai-host %s: failed to create output directory: %w", op, err)
		}
		if err := os.WriteFile(target, raw, 0o644); err != nil {
			return "", fmt.Errorf("ai-host %s: failed to write image: %w", op, err)
		}
		return target, nil
	}
	if resp.OutputPath != "" {
		return resp.OutputPath, nil
	}
	if resp.Output != "" {
		return resp.Output, nil
	}
	return outputPath, nil
}

func (h *HostAIHandler) callImageBase64Op(op, prompt string, refs []ai.ImagePart, options string) (string, error) {
	model := h.resolveImageModel(options)
	resp, err := h.roundTrip(HostAIRequest{
		Version: AIHostProtocolVersion,
		Op:      op,
		Model:   model,
		Prompt:  prompt,
		Options: options,
		Refs:    encodeHostImageParts(refs),
	}, nil)
	if err != nil {
		return "", err
	}
	if resp.Output != "" {
		return resp.Output, nil
	}
	if resp.Base64 != "" {
		mime := resp.MimeType
		if mime == "" {
			mime = "image/png"
		}
		payload, _ := json.Marshal(struct {
			Base64   string `json:"base64"`
			MimeType string `json:"mime_type"`
		}{Base64: resp.Base64, MimeType: mime})
		return string(payload), nil
	}
	return "", ai.NewAIError(ai.CodeProtocolError, fmt.Sprintf("ai-host %s: empty image response", op), false)
}

func (h *HostAIHandler) resolveImageModel(options string) string {
	if opts := ai.ParseImageOptions(options); opts != nil && opts.Model != "" {
		return opts.Model
	}
	return h.defaultModel
}

// CallSpeech forwards AI.callSpeech after validating speech options locally.
func (h *HostAIHandler) CallSpeech(text, voice, style, options string) ([]byte, error) {
	res, err := h.CallSpeechWithUsage(text, voice, style, options)
	if err != nil {
		return nil, err
	}
	return res.PCM, nil
}

// CallSpeechWithUsage forwards AI.callSpeech and returns PCM with token usage
// and model/voice metadata from the host response (#2603).
func (h *HostAIHandler) CallSpeechWithUsage(text, voice, style, options string) (*ai.SpeechResult, error) {
	opts, err := ai.ParseSpeechOptions(options)
	if err != nil {
		return nil, err
	}
	resp, err := h.roundTrip(HostAIRequest{
		Version: AIHostProtocolVersion,
		Op:      "call_speech",
		Model:   h.defaultModel,
		Prompt:  text,
		Voice:   voice,
		Style:   style,
		Options: options,
	}, nil)
	if err != nil {
		return nil, err
	}
	encoded := resp.PCMBase64
	if encoded == "" {
		encoded = resp.Base64
	}
	if encoded == "" {
		encoded = resp.Output
	}
	pcm, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return nil, ai.NewAIError(ai.CodeProtocolError, fmt.Sprintf("ai-host call_speech: invalid base64 PCM payload: %v", err), false)
	}
	model := resp.Model
	if model == "" {
		model = opts.Model
	}
	if model == "" {
		model = h.defaultModel
	}
	return &ai.SpeechResult{
		PCM:          pcm,
		InputTokens:  resp.TokensIn,
		OutputTokens: resp.TokensOut,
		Model:        model,
		Voice:        voice,
	}, nil
}

// Step forwards AI.step.
func (h *HostAIHandler) Step(model string, messages []ai.Message, tools []ai.ToolSchema) (*ai.Response, error) {
	return h.stepOp("step", model, messages, tools, nil, "", nil)
}

// StepWithCache forwards AI.stepWithCache.
func (h *HostAIHandler) StepWithCache(model string, messages []ai.Message, tools []ai.ToolSchema, cacheBreakpoints []ai.CacheBreakpoint) (*ai.Response, error) {
	return h.stepOp("step_with_cache", model, messages, tools, cacheBreakpoints, "", nil)
}

// StepWithOptions forwards AI.stepWithOptions.
func (h *HostAIHandler) StepWithOptions(model string, messages []ai.Message, tools []ai.ToolSchema, cacheBreakpoints []ai.CacheBreakpoint, opts ai.StepOptions) (*ai.Response, error) {
	optionsJSON := ""
	if opts != (ai.StepOptions{}) {
		b, err := json.Marshal(opts)
		if err != nil {
			return nil, ai.NewAIError(ai.CodeInternal, fmt.Sprintf("ai-host step_with_options: marshal options: %v", err), false)
		}
		optionsJSON = string(b)
	}
	return h.stepOp("step_with_options", model, messages, tools, cacheBreakpoints, optionsJSON, nil)
}

// StepWithStream forwards AI.stepWithStream / AI.stepWithStreamRecorded.
// If the host emits intermediate stream chunks, each is delivered to onChunk;
// if the host returns only the final response line, one synthetic ContentDelta
// (when Text != "") plus StreamUsage is delivered to onChunk.
func (h *HostAIHandler) StepWithStream(model string, messages []ai.Message, tools []ai.ToolSchema, cacheBreakpoints []ai.CacheBreakpoint, onChunk func(ai.StreamChunk)) (*ai.Response, error) {
	return h.stepOp("step_with_stream", model, messages, tools, cacheBreakpoints, "", onChunk)
}

func (h *HostAIHandler) stepOp(op, model string, messages []ai.Message, tools []ai.ToolSchema, breakpoints []ai.CacheBreakpoint, options string, onChunk func(ai.StreamChunk)) (*ai.Response, error) {
	effModel := model
	if effModel == "" {
		effModel = h.defaultModel
	}
	sawChunk := false
	var chunkCB func(ai.StreamChunk)
	if onChunk != nil {
		chunkCB = func(ch ai.StreamChunk) {
			sawChunk = true
			onChunk(ch)
		}
	}
	resp, err := h.roundTrip(HostAIRequest{
		Version:          AIHostProtocolVersion,
		Op:               op,
		Model:            effModel,
		Options:          options,
		Messages:         encodeHostMessages(messages),
		Tools:            encodeHostTools(tools),
		CacheBreakpoints: encodeHostBreakpoints(breakpoints),
	}, chunkCB)
	if err != nil {
		return nil, err
	}
	out := hostResponseToAIResponse(resp, effModel)
	if onChunk != nil && !sawChunk {
		if out.Text != "" {
			onChunk(ai.StreamContentDelta{Text: out.Text})
		}
		onChunk(ai.StreamUsage{
			InputTokens:              out.InputTokens,
			OutputTokens:             out.OutputTokens,
			CacheReadInputTokens:     out.CacheReadInputTokens,
			CacheCreationInputTokens: out.CacheCreationInputTokens,
		})
	}
	return out, nil
}

// roundTrip performs one NDJSON exchange over the Unix domain socket.
func (h *HostAIHandler) roundTrip(req HostAIRequest, onChunk func(ai.StreamChunk)) (*HostAIResponse, error) {
	dialer := net.Dialer{Timeout: h.timeout}
	conn, err := dialer.Dial("unix", h.socketPath)
	if err != nil {
		return nil, classifyHostTransportError("dial", h.socketPath, err)
	}
	defer conn.Close()

	if h.timeout > 0 {
		if err := conn.SetDeadline(time.Now().Add(h.timeout)); err != nil {
			return nil, classifyHostTransportError("deadline", h.socketPath, err)
		}
	}

	payload, err := json.Marshal(req)
	if err != nil {
		return nil, ai.NewAIError(ai.CodeProtocolError, fmt.Sprintf("ai-host: marshal %s request: %v", req.Op, err), false)
	}
	payload = append(payload, '\n')
	if _, err := conn.Write(payload); err != nil {
		return nil, classifyHostTransportError("write", h.socketPath, err)
	}

	reader := bufio.NewReader(io.LimitReader(conn, int64(h.maxResponseBytes)+1))
	for {
		line, readErr := reader.ReadBytes('\n')
		if len(line) > h.maxResponseBytes {
			return nil, ai.NewAIError(ai.CodeProtocolError, fmt.Sprintf("ai-host: response exceeded %d bytes", h.maxResponseBytes), false)
		}
		trimmed := strings.TrimSpace(string(line))
		if trimmed == "" {
			if readErr != nil {
				if errors.Is(readErr, io.EOF) {
					return nil, ai.NewAIError(ai.CodeProtocolError, fmt.Sprintf("ai-host: unexpected EOF from %s", h.socketPath), false)
				}
				return nil, classifyHostTransportError("read", h.socketPath, readErr)
			}
			continue
		}

		var wire hostWireLine
		if err := json.Unmarshal([]byte(trimmed), &wire); err != nil {
			return nil, ai.NewAIError(ai.CodeProtocolError, fmt.Sprintf("ai-host: malformed JSON response: %v", err), false)
		}

		if wire.Chunk != "" {
			if onChunk != nil {
				switch wire.Chunk {
				case "content_delta":
					onChunk(ai.StreamContentDelta{Text: wire.Text})
				case "thinking_delta":
					onChunk(ai.StreamThinkingDelta{Text: wire.Text})
				case "usage":
					onChunk(ai.StreamUsage{
						InputTokens:              wire.TokensIn,
						OutputTokens:             wire.TokensOut,
						CacheReadInputTokens:     wire.CacheReadInputTokens,
						CacheCreationInputTokens: wire.CacheCreationInputTokens,
					})
				}
			}
			if readErr != nil {
				if errors.Is(readErr, io.EOF) {
					return nil, ai.NewAIError(ai.CodeProtocolError, fmt.Sprintf("ai-host: stream ended without final response from %s", h.socketPath), false)
				}
				return nil, classifyHostTransportError("read", h.socketPath, readErr)
			}
			continue
		}

		if !wire.OK {
			code := wire.ErrorCode
			if code == "" {
				code = ai.CodeInternal
			}
			msg := wire.Error
			if msg == "" {
				msg = fmt.Sprintf("host AI handler rejected %s", req.Op)
			}
			retryable := ai.IsRetryable(code)
			if wire.Retryable != nil {
				retryable = *wire.Retryable
			}
			return nil, ai.NewAIError(code, msg, retryable)
		}
		return &wire.HostAIResponse, nil
	}
}

func classifyHostTransportError(stage, socketPath string, err error) error {
	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() {
		return ai.NewAIError(ai.CodeTimeout, fmt.Sprintf("ai-host %s %s: %v", stage, socketPath, err), true)
	}
	return ai.NewAIError(ai.CodeConnectionFailed, fmt.Sprintf("ai-host %s %s: %v", stage, socketPath, err), true)
}

func hostResponseToAIResponse(resp *HostAIResponse, requestedModel string) *ai.Response {
	total := resp.TotalTokens
	if total == 0 && (resp.TokensIn > 0 || resp.TokensOut > 0) {
		total = resp.TokensIn + resp.TokensOut
	}
	model := resp.Model
	if model == "" {
		model = requestedModel
	}
	out := &ai.Response{
		Text:                     resp.Output,
		Reasoning:                resp.Reasoning,
		InputTokens:              resp.TokensIn,
		OutputTokens:             resp.TokensOut,
		TotalTokens:              total,
		ReasonTokens:             resp.ReasonTokens,
		CacheReadInputTokens:     resp.CacheReadInputTokens,
		CacheCreationInputTokens: resp.CacheCreationInputTokens,
		CostUSD:                  resp.CostUSD,
		Model:                    model,
		RequestedModel:           requestedModel,
		FinishReason:             resp.FinishReason,
	}
	if len(resp.ToolCalls) > 0 {
		out.ToolCalls = make([]ai.ToolCall, len(resp.ToolCalls))
		for i, tc := range resp.ToolCalls {
			out.ToolCalls[i] = ai.ToolCall{
				ID:        tc.ID,
				Name:      tc.Name,
				Arguments: tc.Arguments,
			}
		}
		if out.FinishReason == "" {
			out.FinishReason = "tool_calls"
		}
	} else if out.FinishReason == "" {
		out.FinishReason = "stop"
	}
	return out
}

func encodeHostMediaParts(parts []ai.MediaPart) []HostAIMediaPart {
	if len(parts) == 0 {
		return nil
	}
	out := make([]HostAIMediaPart, len(parts))
	for i, p := range parts {
		path, b64, digest := inspectMediaSource(p.Source)
		out[i] = HostAIMediaPart{
			Kind:       string(p.Kind),
			Source:     p.Source,
			Path:       path,
			Mime:       p.Mime,
			SHA256:     digest,
			BytesB64:   b64,
			Resolution: p.Resolution,
			Options:    p.Options,
		}
	}
	return out
}

func encodeHostImageParts(parts []ai.ImagePart) []HostAIImagePart {
	if len(parts) == 0 {
		return nil
	}
	out := make([]HostAIImagePart, len(parts))
	for i, p := range parts {
		path, b64, digest := inspectMediaSource(p.Source)
		out[i] = HostAIImagePart{
			Source:   p.Source,
			Path:     path,
			Mime:     p.Mime,
			SHA256:   digest,
			BytesB64: b64,
		}
	}
	return out
}

func encodeHostMessages(messages []ai.Message) []HostAIMessage {
	if len(messages) == 0 {
		return nil
	}
	out := make([]HostAIMessage, len(messages))
	for i, m := range messages {
		hm := HostAIMessage{
			Role:       m.Role,
			Content:    m.Content,
			ToolCallID: m.ToolCallID,
			Media:      encodeHostMediaParts(m.EffectiveMedia()),
		}
		if len(m.ToolCalls) > 0 {
			hm.ToolCalls = make([]HostAIToolCall, len(m.ToolCalls))
			for j, tc := range m.ToolCalls {
				hm.ToolCalls[j] = HostAIToolCall{
					ID:        tc.ID,
					Name:      tc.Name,
					Arguments: tc.Arguments,
				}
			}
		}
		out[i] = hm
	}
	return out
}

func encodeHostTools(tools []ai.ToolSchema) []HostAIToolSchema {
	if len(tools) == 0 {
		return nil
	}
	out := make([]HostAIToolSchema, len(tools))
	for i, t := range tools {
		out[i] = HostAIToolSchema{
			Name:        t.Name,
			Description: t.Description,
			Parameters:  t.Parameters,
		}
	}
	return out
}

func encodeHostBreakpoints(bps []ai.CacheBreakpoint) []HostCacheBreakpoint {
	if len(bps) == 0 {
		return nil
	}
	out := make([]HostCacheBreakpoint, len(bps))
	for i, bp := range bps {
		out[i] = HostCacheBreakpoint{
			Position: bp.Position,
			TTL:      bp.TTL,
		}
	}
	return out
}

// inspectMediaSource classifies a MediaPart/ImagePart Source into path,
// inline base64 bytes, and a SHA-256 hex digest.
//   - data:<mime>;base64,<b64>: extracts <b64>, digests decoded bytes.
//   - gs://, https://, http://: remote URI, digests URI bytes (no bytes_b64).
//   - file://<path> or /path or ./path or ../path: sets Path, digests path bytes.
//   - raw base64: sets BytesB64, digests decoded bytes.
func inspectMediaSource(src string) (path string, bytesB64 string, digest string) {
	trimmed := strings.TrimSpace(src)
	if trimmed == "" {
		return "", "", ""
	}
	if strings.HasPrefix(trimmed, "data:") {
		if comma := strings.IndexByte(trimmed, ','); comma > 0 {
			header := trimmed[:comma]
			body := trimmed[comma+1:]
			if strings.Contains(strings.ToLower(header), ";base64") {
				if raw, err := decodeBase64Flexible(body); err == nil {
					sum := sha256.Sum256(raw)
					return "", base64.StdEncoding.EncodeToString(raw), hex.EncodeToString(sum[:])
				}
			}
		}
		sum := sha256.Sum256([]byte(trimmed))
		return "", "", hex.EncodeToString(sum[:])
	}
	if strings.HasPrefix(trimmed, "gs://") || strings.HasPrefix(trimmed, "https://") || strings.HasPrefix(trimmed, "http://") {
		sum := sha256.Sum256([]byte(trimmed))
		return "", "", hex.EncodeToString(sum[:])
	}
	if strings.HasPrefix(trimmed, "file://") {
		p := strings.TrimPrefix(trimmed, "file://")
		sum := sha256.Sum256([]byte(p))
		return p, "", hex.EncodeToString(sum[:])
	}
	if strings.HasPrefix(trimmed, "/") || strings.HasPrefix(trimmed, "./") || strings.HasPrefix(trimmed, "../") {
		sum := sha256.Sum256([]byte(trimmed))
		return trimmed, "", hex.EncodeToString(sum[:])
	}
	if raw, err := decodeBase64Flexible(trimmed); err == nil {
		sum := sha256.Sum256(raw)
		return "", base64.StdEncoding.EncodeToString(raw), hex.EncodeToString(sum[:])
	}
	sum := sha256.Sum256([]byte(trimmed))
	return "", "", hex.EncodeToString(sum[:])
}

func decodeBase64Flexible(s string) ([]byte, error) {
	if raw, err := base64.StdEncoding.DecodeString(s); err == nil {
		return raw, nil
	}
	return base64.RawStdEncoding.DecodeString(s)
}
