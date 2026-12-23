package ai

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/sunholo-data/ailang/internal/trace"
)

// ReplayWarnResolvedModelUnavailable is the structured warning code emitted
// when a replay pins a routed AI call to its baseline resolved_model and that
// model is no longer available at replay time.
const ReplayWarnResolvedModelUnavailable = "RESOLVED_MODEL_UNAVAILABLE"

// TraceReplayWarning records a structured diagnostic produced during trace
// replay (for example, when a pinned AI resolved_model is retired/unavailable).
type TraceReplayWarning struct {
	Code           string `json:"code"`
	CallIndex      int    `json:"call_index"`
	OpName         string `json:"op_name,omitempty"`
	RequestedModel string `json:"requested_model,omitempty"`
	ResolvedModel  string `json:"resolved_model"`
	Message        string `json:"message"`
}

// ModelAvailabilityFunc optionally checks whether a pinned resolved_model is
// still available in the provider's catalog before network dispatch.
type ModelAvailabilityFunc func(model string) (available bool, reason string)

// TraceReplayOption configures a TraceReplayHandler.
type TraceReplayOption func(*TraceReplayHandler)

// WithTraceReplayReroute opts out of pin-to-resolved replay and preserves live
// provider routing (matching `ailang replay --reroute`).
func WithTraceReplayReroute(reroute bool) TraceReplayOption {
	return func(h *TraceReplayHandler) {
		h.reroute = reroute
	}
}

// WithTraceReplayWarningHandler registers a callback invoked synchronously
// whenever replay emits a structured TraceReplayWarning.
func WithTraceReplayWarningHandler(fn func(TraceReplayWarning)) TraceReplayOption {
	return func(h *TraceReplayHandler) {
		h.onWarning = fn
	}
}

// WithTraceReplayModelChecker registers an optional preflight model-catalog
// availability check for pinned resolved_model values.
func WithTraceReplayModelChecker(fn ModelAvailabilityFunc) TraceReplayOption {
	return func(h *TraceReplayHandler) {
		h.modelChecker = fn
	}
}

// TraceReplayHandler wraps a unified *Handler for trace replay
// (M-AI-EFFECT-MODES-FOLLOWUPS Item 4).
//
// By default (reroute == false), each AI effect invocation consults the next AI
// EffectEvent from the baseline trace: if that event recorded a non-empty
// ResolvedRoute.ResolvedModel, the call is dispatched directly against
// resolved_model with AIRoutingPolicy cleared (no live routing). When reroute
// is true (--reroute), calls dispatch through the base handler unchanged so
// live provider routing executes.
//
// If a pinned resolved_model is unavailable at replay time, TraceReplayHandler
// records and emits a structured RESOLVED_MODEL_UNAVAILABLE warning and returns
// the error loudly — it never silently falls back to live routing.
type TraceReplayHandler struct {
	base         *Handler
	aiEvents     []trace.EffectEvent
	cursor       int
	reroute      bool
	modelChecker ModelAvailabilityFunc
	onWarning    func(TraceReplayWarning)
	warnings     []TraceReplayWarning
	lastRoute    *trace.ResolvedRoute
}

// ExtractBaselineAIEvents returns all AI effect events from a baseline trace in
// execution order.
func ExtractBaselineAIEvents(events []trace.TraceEvent) []trace.EffectEvent {
	var out []trace.EffectEvent
	for _, ev := range events {
		if ev.Event == trace.EventEffect && ev.Effect != nil && ev.Effect.EffectName == "AI" {
			out = append(out, *ev.Effect)
		}
	}
	return out
}

// FirstBaselineAIModel inspects a baseline trace for the first routed AI event
// and returns the model to bind on the replay handler when the caller did not
// pass an explicit --ai flag:
//   - when reroute is false: prefers Route.ResolvedModel (falling back to RequestedModel)
//   - when reroute is true:  prefers Route.RequestedModel (falling back to ResolvedModel)
func FirstBaselineAIModel(events []trace.TraceEvent, reroute bool) string {
	for _, ev := range ExtractBaselineAIEvents(events) {
		if ev.Route == nil {
			continue
		}
		req := strings.TrimSpace(ev.Route.RequestedModel)
		res := strings.TrimSpace(ev.Route.ResolvedModel)
		if reroute {
			if req != "" {
				return req
			}
			if res != "" {
				return res
			}
			continue
		}
		if res != "" {
			return res
		}
		if req != "" {
			return req
		}
	}
	return ""
}

// NewTraceReplayHandler wraps base with baseline trace replay pinning.
func NewTraceReplayHandler(base *Handler, baseline []trace.TraceEvent, opts ...TraceReplayOption) *TraceReplayHandler {
	h := &TraceReplayHandler{
		base:     base,
		aiEvents: ExtractBaselineAIEvents(baseline),
	}
	for _, opt := range opts {
		if opt != nil {
			opt(h)
		}
	}
	return h
}

// NewTraceReplayHandlerFromJSONL parses a baseline JSONL trace stream via
// trace.ReadJSONL and wraps base with a TraceReplayHandler. Malformed JSONL
// fails loudly with an error.
func NewTraceReplayHandlerFromJSONL(base *Handler, r io.Reader, opts ...TraceReplayOption) (*TraceReplayHandler, error) {
	if r == nil {
		return nil, errors.New("trace replay handler: nil baseline trace reader")
	}
	events, err := trace.ReadJSONL(r)
	if err != nil {
		return nil, fmt.Errorf("trace replay handler: parse baseline JSONL: %w", err)
	}
	return NewTraceReplayHandler(base, events, opts...), nil
}

// Base returns the wrapped underlying *Handler.
func (h *TraceReplayHandler) Base() *Handler { return h.base }

// Reroute reports whether live routing (--reroute) is enabled.
func (h *TraceReplayHandler) Reroute() bool { return h.reroute }

// Cursor returns the number of AI effect calls dispatched so far.
func (h *TraceReplayHandler) Cursor() int { return h.cursor }

// Warnings returns a copy of all structured replay warnings emitted so far.
func (h *TraceReplayHandler) Warnings() []TraceReplayWarning {
	out := make([]TraceReplayWarning, len(h.warnings))
	copy(out, h.warnings)
	return out
}

// LastRoutingMetadata implements effects.AIHandlerWithRouting.
func (h *TraceReplayHandler) LastRoutingMetadata() *trace.ResolvedRoute {
	return h.lastRoute
}

type callDispatchPlan struct {
	handler        *Handler
	callIndex      int
	opName         string
	requestedModel string
	pinnedModel    string
}

func (h *TraceReplayHandler) prepareCall(defaultOp string) (callDispatchPlan, error) {
	if h.base == nil {
		return callDispatchPlan{}, errors.New("trace replay handler: nil base AI handler")
	}
	idx := h.cursor
	h.cursor++

	plan := callDispatchPlan{
		handler:   h.base,
		callIndex: idx,
		opName:    defaultOp,
	}
	if h.reroute || idx >= len(h.aiEvents) {
		return plan, nil
	}
	ev := h.aiEvents[idx]
	if ev.OpName != "" {
		plan.opName = ev.OpName
	}
	if ev.Route == nil {
		return plan, nil
	}
	resolved := strings.TrimSpace(ev.Route.ResolvedModel)
	if resolved == "" {
		return plan, nil
	}
	plan.requestedModel = strings.TrimSpace(ev.Route.RequestedModel)
	plan.pinnedModel = resolved

	if h.modelChecker != nil {
		if ok, reason := h.modelChecker(resolved); !ok {
			detail := strings.TrimSpace(reason)
			if detail == "" {
				detail = "model reported unavailable by catalog check"
			}
			msg := fmt.Sprintf(
				"replay call #%d (%s): captured resolved_model %q is no longer available (%s); pass --reroute to opt into live routing",
				idx, plan.opName, resolved, detail,
			)
			h.recordWarning(TraceReplayWarning{
				Code:           ReplayWarnResolvedModelUnavailable,
				CallIndex:      idx,
				OpName:         plan.opName,
				RequestedModel: plan.requestedModel,
				ResolvedModel:  resolved,
				Message:        msg,
			})
			h.lastRoute = nil
			return callDispatchPlan{}, NewAIError(CodeModelNotFound, msg, false)
		}
	}

	pinned := *h.base
	pinned.model = resolved
	pinned.routingPolicy = nil
	pinned.lastRoute = nil
	plan.handler = &pinned
	return plan, nil
}

func (h *TraceReplayHandler) finishCall(plan callDispatchPlan, err error) error {
	if plan.handler != nil {
		h.lastRoute = plan.handler.LastRoutingMetadata()
	} else {
		h.lastRoute = nil
	}
	if err != nil && plan.pinnedModel != "" && isResolvedModelUnavailableError(err) {
		msg := fmt.Sprintf(
			"replay call #%d (%s): captured resolved_model %q is no longer available (%v); pass --reroute to opt into live routing",
			plan.callIndex, plan.opName, plan.pinnedModel, err,
		)
		h.recordWarning(TraceReplayWarning{
			Code:           ReplayWarnResolvedModelUnavailable,
			CallIndex:      plan.callIndex,
			OpName:         plan.opName,
			RequestedModel: plan.requestedModel,
			ResolvedModel:  plan.pinnedModel,
			Message:        msg,
		})
	}
	return err
}

func (h *TraceReplayHandler) recordWarning(w TraceReplayWarning) {
	h.warnings = append(h.warnings, w)
	if h.onWarning != nil {
		h.onWarning(w)
	}
}

func isResolvedModelUnavailableError(err error) bool {
	if err == nil {
		return false
	}
	if classified := ClassifyError(err); classified != nil {
		switch classified.Code {
		case CodeModelNotFound, CodeProviderNotFound, CodeModelNotAllowed:
			return true
		}
	}
	lower := strings.ToLower(err.Error())
	for _, sig := range []string{
		"model not found",
		"not a valid model",
		"invalid model",
		"unknown model",
		"no endpoints found",
		"no longer available",
		"does not exist",
	} {
		if strings.Contains(lower, sig) {
			return true
		}
	}
	return false
}

func rewriteJSONOptionModelIfPresent(optionsJSON, pinnedModel string) string {
	if pinnedModel == "" || strings.TrimSpace(optionsJSON) == "" {
		return optionsJSON
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal([]byte(optionsJSON), &fields); err != nil {
		// Preserve invalid JSON verbatim so the target parser fails loudly.
		return optionsJSON
	}
	rawModel, exists := fields["model"]
	if !exists {
		return optionsJSON
	}
	var existing string
	if err := json.Unmarshal(rawModel, &existing); err != nil || strings.TrimSpace(existing) == "" {
		return optionsJSON
	}
	encoded, err := json.Marshal(pinnedModel)
	if err != nil {
		return optionsJSON
	}
	fields["model"] = encoded
	out, err := json.Marshal(fields)
	if err != nil {
		return optionsJSON
	}
	return string(out)
}

// Call implements effects.AIHandler.
func (h *TraceReplayHandler) Call(input string) (string, error) {
	plan, err := h.prepareCall("call")
	if err != nil {
		return "", err
	}
	out, callErr := plan.handler.Call(input)
	return out, h.finishCall(plan, callErr)
}

// CallWithContext dispatches a context-aware text call with replay pinning.
func (h *TraceReplayHandler) CallWithContext(ctx context.Context, input string) (string, error) {
	plan, err := h.prepareCall("call")
	if err != nil {
		return "", err
	}
	out, callErr := plan.handler.CallWithContext(ctx, input)
	return out, h.finishCall(plan, callErr)
}

// GenerateWithDetails dispatches a full-response text call with replay pinning.
func (h *TraceReplayHandler) GenerateWithDetails(ctx context.Context, input string) (*Response, error) {
	plan, err := h.prepareCall("call")
	if err != nil {
		return nil, err
	}
	resp, callErr := plan.handler.GenerateWithDetails(ctx, input)
	return resp, h.finishCall(plan, callErr)
}

// CallJson implements effects.AIHandler.
func (h *TraceReplayHandler) CallJson(input, schema string) (string, error) {
	plan, err := h.prepareCall("callJson")
	if err != nil {
		return "", err
	}
	out, callErr := plan.handler.CallJson(input, schema)
	return out, h.finishCall(plan, callErr)
}

// CallImage implements effects.AIHandler.
func (h *TraceReplayHandler) CallImage(prompt, outputPath, options string) (string, error) {
	return h.CallImageWithRefs(prompt, nil, outputPath, options)
}

// CallImageBase64 implements effects.AIHandler.
func (h *TraceReplayHandler) CallImageBase64(prompt, options string) (string, error) {
	return h.CallImageBase64WithRefs(prompt, nil, options)
}

// CallImageWithRefs implements effects.AIHandlerWithImageRefs.
func (h *TraceReplayHandler) CallImageWithRefs(prompt string, refs []ImagePart, outputPath, options string) (string, error) {
	plan, err := h.prepareCall("callImage")
	if err != nil {
		return "", err
	}
	opts := rewriteJSONOptionModelIfPresent(options, plan.pinnedModel)
	out, callErr := plan.handler.CallImageWithRefs(prompt, refs, outputPath, opts)
	return out, h.finishCall(plan, callErr)
}

// CallImageBase64WithRefs implements effects.AIHandlerWithImageRefs.
func (h *TraceReplayHandler) CallImageBase64WithRefs(prompt string, refs []ImagePart, options string) (string, error) {
	plan, err := h.prepareCall("callImageBase64")
	if err != nil {
		return "", err
	}
	opts := rewriteJSONOptionModelIfPresent(options, plan.pinnedModel)
	out, callErr := plan.handler.CallImageBase64WithRefs(prompt, refs, opts)
	return out, h.finishCall(plan, callErr)
}

// CallMediaResult implements effects.AIMediaHandler.
func (h *TraceReplayHandler) CallMediaResult(prompt string, media []MediaPart, options string) (*Response, error) {
	plan, err := h.prepareCall("callMediaResult")
	if err != nil {
		return nil, err
	}
	opts := rewriteJSONOptionModelIfPresent(options, plan.pinnedModel)
	resp, callErr := plan.handler.CallMediaResult(prompt, media, opts)
	return resp, h.finishCall(plan, callErr)
}

// CallSpeech implements effects.AISpeechHandler.
func (h *TraceReplayHandler) CallSpeech(text, voice, style, options string) ([]byte, error) {
	plan, err := h.prepareCall("callSpeech")
	if err != nil {
		return nil, err
	}
	opts := rewriteJSONOptionModelIfPresent(options, plan.pinnedModel)
	pcm, callErr := plan.handler.CallSpeech(text, voice, style, opts)
	return pcm, h.finishCall(plan, callErr)
}

// CallSpeechWithUsage implements effects.AISpeechUsageHandler.
func (h *TraceReplayHandler) CallSpeechWithUsage(text, voice, style, options string) (*SpeechResult, error) {
	plan, err := h.prepareCall("callSpeechWithUsage")
	if err != nil {
		return nil, err
	}
	opts := rewriteJSONOptionModelIfPresent(options, plan.pinnedModel)
	res, callErr := plan.handler.CallSpeechWithUsage(text, voice, style, opts)
	return res, h.finishCall(plan, callErr)
}

// Step implements effects.AIHandler.
func (h *TraceReplayHandler) Step(model string, messages []Message, tools []ToolSchema) (*Response, error) {
	return h.StepWithOptions(model, messages, tools, nil, StepOptions{})
}

// StepWithCache implements effects.AIHandler.
func (h *TraceReplayHandler) StepWithCache(model string, messages []Message, tools []ToolSchema, cacheBreakpoints []CacheBreakpoint) (*Response, error) {
	return h.StepWithOptions(model, messages, tools, cacheBreakpoints, StepOptions{})
}

// StepWithOptions implements effects.AIHandlerWithOptions.
func (h *TraceReplayHandler) StepWithOptions(model string, messages []Message, tools []ToolSchema, cacheBreakpoints []CacheBreakpoint, opts StepOptions) (*Response, error) {
	plan, err := h.prepareCall("step")
	if err != nil {
		return nil, err
	}
	targetModel := model
	if plan.pinnedModel != "" {
		targetModel = plan.pinnedModel
	}
	resp, callErr := plan.handler.StepWithOptions(targetModel, messages, tools, cacheBreakpoints, opts)
	return resp, h.finishCall(plan, callErr)
}

// StepWithStream implements effects.AIHandler.
func (h *TraceReplayHandler) StepWithStream(model string, messages []Message, tools []ToolSchema, cacheBreakpoints []CacheBreakpoint, onChunk func(StreamChunk)) (*Response, error) {
	return h.StepWithStreamOptions(model, messages, tools, cacheBreakpoints, StepOptions{}, onChunk)
}

// StepWithStreamOptions implements effects.AIHandlerWithStreamOptions.
func (h *TraceReplayHandler) StepWithStreamOptions(model string, messages []Message, tools []ToolSchema, cacheBreakpoints []CacheBreakpoint, opts StepOptions, onChunk func(StreamChunk)) (*Response, error) {
	plan, err := h.prepareCall("stepWithStream")
	if err != nil {
		return nil, err
	}
	targetModel := model
	if plan.pinnedModel != "" {
		targetModel = plan.pinnedModel
	}
	resp, callErr := plan.handler.StepWithStreamOptions(targetModel, messages, tools, cacheBreakpoints, opts, onChunk)
	return resp, h.finishCall(plan, callErr)
}
