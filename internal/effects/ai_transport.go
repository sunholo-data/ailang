package effects

import (
	"fmt"
	"net/http"
	"strings"

	"github.com/sunholo-data/ailang/internal/eval"
	"github.com/sunholo-data/ailang/pkg/ai"
	otelattribute "go.opentelemetry.io/otel/attribute"
	oteltrace "go.opentelemetry.io/otel/trace"
)

// AIHttpHeader is one HTTP header passed across the std/ai/transport seam.
type AIHttpHeader struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

// AIHttpReply is the response returned by std/ai/transport.postJson.
type AIHttpReply struct {
	Status  int            `json:"status"`
	Headers []AIHttpHeader `json:"headers"`
	Body    string         `json:"body"`
}

// AISseFrame is one SSE event or NDJSON line delivered by postSseFold.
type AISseFrame struct {
	EventType string `json:"event_type,omitempty"`
	Data      string `json:"data,omitempty"`
	Line      string `json:"line,omitempty"`
	IsLine    bool   `json:"is_line,omitempty"`
}

// AIUsageSummary carries normalized token/model metadata reported by a pure
// provider codec via std/ai/transport.reportUsage.
type AIUsageSummary struct {
	Model                    string `json:"model"`
	InputTokens              int    `json:"input_tokens"`
	OutputTokens             int    `json:"output_tokens"`
	ReasoningTokens          int    `json:"reasoning_tokens"`
	CacheReadInputTokens     int    `json:"cache_read_input_tokens"`
	CacheCreationInputTokens int    `json:"cache_creation_input_tokens"`
	FinishReason             string `json:"finish_reason"`
}

// AITransportTarget holds the host-owned origin, HTTP client, auth header
// callback, and optional path allowlist for one named route.
type AITransportTarget struct {
	Provider     string
	BaseURL      string
	HTTPClient   *http.Client
	AuthHeaders  func() (http.Header, error)
	AllowedPaths []string
}

// AITransportHandler is an optional capability implemented by HostAIHandler
// and FixtureAIHandler so std/ai/transport routes through --ai-host or
// --ai-stub-fixtures without touching real network endpoints.
type AITransportHandler interface {
	TransportPostJson(route, path, bodyJson string, headers []AIHttpHeader) (*AIHttpReply, error)
	TransportPostSse(route, path, bodyJson string, headers []AIHttpHeader, onFrame func(AISseFrame) (bool, error)) error
}

func init() {
	RegisterOp("AI", "transportPostJson", aiTransportPostJson)
	RegisterOp("AI", "transportPostSseFold", aiTransportPostSseFold)
	RegisterOp("AI", "transportReportUsage", aiTransportReportUsage)
}

// WithPrimaryTransport attaches a host-owned transport target for route "".
func (c *AIContext) WithPrimaryTransport(t *ai.TransportTarget, allowedPaths ...string) *AIContext {
	if c == nil || t == nil {
		return c
	}
	c.primaryTransport = convertAITransportTarget(t, allowedPaths)
	return c
}

// WithRouteTransport attaches a host-owned transport target for a named route.
func (c *AIContext) WithRouteTransport(route string, t *ai.TransportTarget, allowedPaths ...string) *AIContext {
	if c == nil || t == nil {
		return c
	}
	key := normalizeRouteProvider(route)
	if key == "" {
		return c
	}
	if c.routeTransports == nil {
		c.routeTransports = make(map[string]*AITransportTarget)
	}
	c.routeTransports[key] = convertAITransportTarget(t, allowedPaths)
	return c
}

// LastReportedUsage returns the most recent AIUsageSummary reported via
// std/ai/transport.reportUsage, or nil if none has been reported yet.
func (c *AIContext) LastReportedUsage() *AIUsageSummary {
	if c == nil {
		return nil
	}
	if c.lazy != nil {
		return c.lazy.metadataContext().LastReportedUsage()
	}
	if c.lastReportedUsage == nil {
		return nil
	}
	cp := *c.lastReportedUsage
	return &cp
}

func convertAITransportTarget(t *ai.TransportTarget, allowedPaths []string) *AITransportTarget {
	if t == nil {
		return nil
	}
	var allowed []string
	if len(allowedPaths) > 0 {
		allowed = append([]string(nil), allowedPaths...)
	} else if len(t.AllowedPaths) > 0 {
		allowed = append([]string(nil), t.AllowedPaths...)
	}
	return &AITransportTarget{
		Provider:     t.Provider,
		BaseURL:      t.BaseURL,
		HTTPClient:   t.HTTPClient,
		AuthHeaders:  t.AuthHeaders,
		AllowedPaths: allowed,
	}
}

func (c *AIContext) copyTransportTo(target *AIContext) {
	if c.primaryTransport != nil && target.primaryTransport == nil {
		target.primaryTransport = c.primaryTransport
	}
	if len(c.routeTransports) > 0 {
		if target.routeTransports == nil {
			target.routeTransports = make(map[string]*AITransportTarget, len(c.routeTransports))
		}
		for k, v := range c.routeTransports {
			target.routeTransports[k] = v
		}
	}
}

// resolveTransport locates either a custom AITransportHandler (--ai-host /
// --ai-stub-fixtures) or a concrete AITransportTarget for the given route.
func (c *AIContext) resolveTransport(effCtx *EffContext, route string) (AITransportHandler, *AITransportTarget, error) {
	resolved, initErr := c.ready()
	if initErr != nil {
		return nil, nil, initErr
	}
	if resolved != c {
		return resolved.resolveTransport(effCtx, route)
	}
	if route == "" {
		if th, ok := c.handler.(AITransportHandler); ok {
			return th, nil, nil
		}
		if c.primaryTransport != nil {
			return nil, c.primaryTransport, nil
		}
		if target := transportTargetFromHandler(c.handler); target != nil {
			return nil, target, nil
		}
		return nil, nil, ai.NewAIError(ai.CodeProviderNotFound,
			"configured primary AI handler does not expose std/ai/transport", false)
	}

	key := normalizeRouteProvider(route)
	if r, ok := c.routes[key]; ok {
		if th, ok := r.handler.(AITransportHandler); ok {
			return th, nil, nil
		}
		if t := c.routeTransports[key]; t != nil {
			return nil, t, nil
		}
		if target := transportTargetFromHandler(r.handler); target != nil {
			return nil, target, nil
		}
	}
	if t := c.routeTransports[key]; t != nil {
		return nil, t, nil
	}
	if c.primaryProvider != "" && key == c.primaryProvider {
		if th, ok := c.handler.(AITransportHandler); ok {
			return th, nil, nil
		}
		if c.primaryTransport != nil {
			return nil, c.primaryTransport, nil
		}
		if target := transportTargetFromHandler(c.handler); target != nil {
			return nil, target, nil
		}
	}
	// Host/fixture handlers accept named routes directly so World / fixture
	// replay can key by route without registering local provider clients.
	if th, ok := c.handler.(AITransportHandler); ok {
		return th, nil, nil
	}
	if effCtx != nil {
		if p, ok := effCtx.LookupProvider(route); ok {
			if tp, ok := p.(ai.TransportProvider); ok {
				t := tp.TransportTarget()
				return nil, convertAITransportTarget(&t, nil), nil
			}
		}
	}
	return nil, nil, ai.NewAIError(ai.CodeProviderNotFound,
		fmt.Sprintf("AI transport route %q not found (configured routes: %s)",
			route, strings.Join(c.configuredRouteProviders(), ", ")), false)
}

func transportTargetFromHandler(h AIHandler) *AITransportTarget {
	type providerGetter interface{ Provider() ai.Provider }
	pg, ok := h.(providerGetter)
	if !ok {
		return nil
	}
	tp, ok := pg.Provider().(ai.TransportProvider)
	if !ok {
		return nil
	}
	t := tp.TransportTarget()
	return convertAITransportTarget(&t, nil)
}

// aiTransportPostJson implements AI.transportPostJson(route, path, bodyJson, headers)
// -> Result[AIHttpReply, AIError].
func aiTransportPostJson(ctx *EffContext, args []eval.Value) (eval.Value, error) {
	if len(args) != 4 {
		return nil, fmt.Errorf("E_AI_TYPE_ERROR: transportPostJson: expected 4 arguments, got %d", len(args))
	}
	routeVal, ok := args[0].(*eval.StringValue)
	if !ok {
		return nil, fmt.Errorf("E_AI_TYPE_ERROR: transportPostJson: expected string route, got %T", args[0])
	}
	pathVal, ok := args[1].(*eval.StringValue)
	if !ok {
		return nil, fmt.Errorf("E_AI_TYPE_ERROR: transportPostJson: expected string path, got %T", args[1])
	}
	bodyVal, ok := args[2].(*eval.StringValue)
	if !ok {
		return nil, fmt.Errorf("E_AI_TYPE_ERROR: transportPostJson: expected string bodyJson, got %T", args[2])
	}
	headers, err := decodeAIHttpHeaders(args[3])
	if err != nil {
		return makeAIErrorResultRecord(ai.NewAIError(ai.CodeSchemaValidation, err.Error(), false)), nil
	}
	if ctx.AI == nil {
		return makeAIErrorResultRecord(ai.NewAIError(ai.CodeProviderNotFound, ErrNoAIHandler.Error(), false)), nil
	}

	// Enforce path & header confinement unconditionally before routing/replay.
	if err := validateTransportPath(pathVal.Value, nil); err != nil {
		return makeAIErrorResultRecord(classifyOpError(err)), nil
	}
	if _, err := sanitizeGuestHeaders(headers); err != nil {
		return makeAIErrorResultRecord(classifyOpError(err)), nil
	}

	th, target, err := ctx.AI.resolveTransport(ctx, routeVal.Value)
	if err != nil {
		aiErr := classifyOpError(err)
		ctx.RecordAIEffect("transport.postJson", []string{routeVal.Value, pathVal.Value}, fmt.Sprintf(errResultPrefix, aiErr.Code), nil)
		return makeAIErrorResultRecord(aiErr), nil
	}

	var reply *AIHttpReply
	if th != nil {
		reply, err = th.TransportPostJson(routeVal.Value, pathVal.Value, bodyVal.Value, headers)
	} else {
		reply, err = executeTransportPostJson(requestContext(ctx), target, pathVal.Value, bodyVal.Value, headers)
	}
	if err != nil {
		aiErr := classifyOpError(err)
		ctx.RecordAIEffect("transport.postJson", []string{routeVal.Value, pathVal.Value}, fmt.Sprintf(errResultPrefix, aiErr.Code), nil)
		return makeAIErrorResultRecord(aiErr), nil
	}

	ctx.RecordAIEffect("transport.postJson",
		[]string{routeVal.Value, pathVal.Value},
		fmt.Sprintf("status:%d bytes:%d", reply.Status, len(reply.Body)),
		nil,
	)
	return makeOkAIHttpReply(reply), nil
}

// aiTransportPostSseFold implements AI.transportPostSseFold(route, path, bodyJson, headers, init, onFrame)
// -> Result[s, AIError].
func aiTransportPostSseFold(ctx *EffContext, args []eval.Value) (eval.Value, error) {
	if len(args) != 6 {
		return nil, fmt.Errorf("E_AI_TYPE_ERROR: transportPostSseFold: expected 6 arguments, got %d", len(args))
	}
	routeVal, ok := args[0].(*eval.StringValue)
	if !ok {
		return nil, fmt.Errorf("E_AI_TYPE_ERROR: transportPostSseFold: expected string route, got %T", args[0])
	}
	pathVal, ok := args[1].(*eval.StringValue)
	if !ok {
		return nil, fmt.Errorf("E_AI_TYPE_ERROR: transportPostSseFold: expected string path, got %T", args[1])
	}
	bodyVal, ok := args[2].(*eval.StringValue)
	if !ok {
		return nil, fmt.Errorf("E_AI_TYPE_ERROR: transportPostSseFold: expected string bodyJson, got %T", args[2])
	}
	headers, err := decodeAIHttpHeaders(args[3])
	if err != nil {
		return makeAIErrorResultRecord(ai.NewAIError(ai.CodeSchemaValidation, err.Error(), false)), nil
	}
	acc := args[4]
	onFrameFn := args[5]
	if onFrameFn == nil {
		return nil, fmt.Errorf("E_AI_TYPE_ERROR: transportPostSseFold: onFrame callback is nil")
	}
	if ctx.AI == nil {
		return makeAIErrorResultRecord(ai.NewAIError(ai.CodeProviderNotFound, ErrNoAIHandler.Error(), false)), nil
	}
	if ctx.FnCallerN == nil {
		return makeAIErrorResultRecord(ai.NewAIError(ai.CodeInternal, "transportPostSseFold: FnCallerN not wired (evaluator integration missing)", false)), nil
	}

	if err := validateTransportPath(pathVal.Value, nil); err != nil {
		return makeAIErrorResultRecord(classifyOpError(err)), nil
	}
	if _, err := sanitizeGuestHeaders(headers); err != nil {
		return makeAIErrorResultRecord(classifyOpError(err)), nil
	}

	th, target, err := ctx.AI.resolveTransport(ctx, routeVal.Value)
	if err != nil {
		aiErr := classifyOpError(err)
		ctx.RecordAIEffect("transport.postSseFold", []string{routeVal.Value, pathVal.Value}, fmt.Sprintf(errResultPrefix, aiErr.Code), nil)
		return makeAIErrorResultRecord(aiErr), nil
	}

	frames := 0
	var callbackErrResult eval.Value
	var callbackRuntimeErr error
	onFrame := func(frame AISseFrame) (bool, error) {
		frames++
		res, callErr := ctx.FnCallerN(onFrameFn, []eval.Value{acc, encodeAISseFrame(frame)})
		if callErr != nil {
			callbackRuntimeErr = callErr
			return false, callErr
		}
		resTag, ok := res.(*eval.TaggedValue)
		if !ok {
			callbackRuntimeErr = fmt.Errorf("transportPostSseFold: onFrame must return Result[FoldStep[s], AIError], got %T", res)
			return false, callbackRuntimeErr
		}
		switch resTag.CtorName {
		case "Err":
			if len(resTag.Fields) != 1 {
				callbackRuntimeErr = fmt.Errorf("transportPostSseFold: malformed Err result from onFrame")
				return false, callbackRuntimeErr
			}
			callbackErrResult = resTag
			return false, nil
		case "Ok":
			if len(resTag.Fields) != 1 {
				callbackRuntimeErr = fmt.Errorf("transportPostSseFold: malformed Ok result from onFrame")
				return false, callbackRuntimeErr
			}
			stepTag, ok := resTag.Fields[0].(*eval.TaggedValue)
			if !ok || len(stepTag.Fields) != 1 {
				callbackRuntimeErr = fmt.Errorf("transportPostSseFold: onFrame Ok must wrap FoldStep (Continue|Stop), got %T", resTag.Fields[0])
				return false, callbackRuntimeErr
			}
			switch stepTag.CtorName {
			case "Continue":
				acc = stepTag.Fields[0]
				return true, nil
			case "Stop":
				acc = stepTag.Fields[0]
				return false, nil
			default:
				callbackRuntimeErr = fmt.Errorf("transportPostSseFold: unknown FoldStep constructor %q", stepTag.CtorName)
				return false, callbackRuntimeErr
			}
		default:
			callbackRuntimeErr = fmt.Errorf("transportPostSseFold: unknown Result constructor %q", resTag.CtorName)
			return false, callbackRuntimeErr
		}
	}

	if th != nil {
		err = th.TransportPostSse(routeVal.Value, pathVal.Value, bodyVal.Value, headers, onFrame)
	} else {
		err = executeTransportPostSse(requestContext(ctx), target, pathVal.Value, bodyVal.Value, headers, onFrame)
	}
	if callbackRuntimeErr != nil {
		return nil, callbackRuntimeErr
	}
	if callbackErrResult != nil {
		ctx.RecordAIEffect("transport.postSseFold", []string{routeVal.Value, pathVal.Value}, fmt.Sprintf("frames:%d err:callback", frames), nil)
		return callbackErrResult, nil
	}
	if err != nil {
		aiErr := classifyOpError(err)
		ctx.RecordAIEffect("transport.postSseFold", []string{routeVal.Value, pathVal.Value}, fmt.Sprintf(errResultPrefix, aiErr.Code), nil)
		return makeAIErrorResultRecord(aiErr), nil
	}

	ctx.RecordAIEffect("transport.postSseFold", []string{routeVal.Value, pathVal.Value}, fmt.Sprintf("frames:%d ok", frames), nil)
	return &eval.TaggedValue{
		ModulePath: "std/result",
		TypeName:   "Result",
		CtorName:   "Ok",
		Fields:     []eval.Value{acc},
	}, nil
}

// aiTransportReportUsage implements AI.transportReportUsage(usage: AIUsageSummary) -> ().
func aiTransportReportUsage(ctx *EffContext, args []eval.Value) (eval.Value, error) {
	if len(args) != 1 {
		return nil, fmt.Errorf("E_AI_TYPE_ERROR: transportReportUsage: expected 1 argument, got %d", len(args))
	}
	if ctx.AI == nil {
		return nil, ErrNoAIHandler
	}
	usage, err := decodeAIUsageSummary(args[0])
	if err != nil {
		return nil, fmt.Errorf("E_AI_TYPE_ERROR: transportReportUsage: %w", err)
	}
	cp := usage
	ctx.AI.lastReportedUsage = &cp
	if ctx.AI.lazy != nil {
		if target := ctx.AI.lazy.metadataContext(); target != nil {
			target.lastReportedUsage = &cp
		}
	}
	if ctx.GoCtx != nil {
		if span := oteltrace.SpanFromContext(ctx.GoCtx); span.IsRecording() {
			span.SetAttributes(
				otelattribute.String("ai.model", usage.Model),
				otelattribute.Int("ai.tokens_in", usage.InputTokens),
				otelattribute.Int("ai.tokens_out", usage.OutputTokens),
				otelattribute.Int("ai.reasoning_tokens", usage.ReasoningTokens),
				otelattribute.Int("ai.cache_read_input_tokens", usage.CacheReadInputTokens),
				otelattribute.Int("ai.cache_creation_input_tokens", usage.CacheCreationInputTokens),
				otelattribute.String("ai.finish_reason", usage.FinishReason),
				otelattribute.Bool("ai.usage_reported", true),
			)
		}
	}
	ctx.RecordAIEffect("transport.reportUsage",
		[]string{truncateForTrace(usage.Model)},
		fmt.Sprintf("in:%d out:%d reason:%d finish:%s", usage.InputTokens, usage.OutputTokens, usage.ReasoningTokens, usage.FinishReason),
		nil,
	)
	return &eval.UnitValue{}, nil
}

func decodeAIHttpHeaders(v eval.Value) ([]AIHttpHeader, error) {
	lv, ok := v.(*eval.ListValue)
	if !ok {
		return nil, fmt.Errorf("headers: expected list[AIHttpHeader], got %T", v)
	}
	out := make([]AIHttpHeader, len(lv.Elements))
	for i, el := range lv.Elements {
		rec, ok := el.(*eval.RecordValue)
		if !ok {
			return nil, fmt.Errorf("headers[%d]: expected AIHttpHeader record, got %T", i, el)
		}
		nameVal, ok := rec.Fields["name"].(*eval.StringValue)
		if !ok {
			return nil, fmt.Errorf("headers[%d].name: expected string", i)
		}
		valVal, ok := rec.Fields["value"].(*eval.StringValue)
		if !ok {
			return nil, fmt.Errorf("headers[%d].value: expected string", i)
		}
		out[i] = AIHttpHeader{Name: nameVal.Value, Value: valVal.Value}
	}
	return out, nil
}

func decodeAIUsageSummary(v eval.Value) (AIUsageSummary, error) {
	rec, ok := v.(*eval.RecordValue)
	if !ok {
		return AIUsageSummary{}, fmt.Errorf("expected AIUsageSummary record, got %T", v)
	}
	getStr := func(field string) (string, error) {
		sv, ok := rec.Fields[field].(*eval.StringValue)
		if !ok {
			return "", fmt.Errorf("field %s: expected string", field)
		}
		return sv.Value, nil
	}
	getInt := func(field string) (int, error) {
		iv, ok := rec.Fields[field].(*eval.IntValue)
		if !ok {
			return 0, fmt.Errorf("field %s: expected int", field)
		}
		return iv.Value, nil
	}
	model, err := getStr("model")
	if err != nil {
		return AIUsageSummary{}, err
	}
	inTok, err := getInt("input_tokens")
	if err != nil {
		return AIUsageSummary{}, err
	}
	outTok, err := getInt("output_tokens")
	if err != nil {
		return AIUsageSummary{}, err
	}
	reasonTok, err := getInt("reasoning_tokens")
	if err != nil {
		return AIUsageSummary{}, err
	}
	cacheRead, err := getInt("cache_read_input_tokens")
	if err != nil {
		return AIUsageSummary{}, err
	}
	cacheCreate, err := getInt("cache_creation_input_tokens")
	if err != nil {
		return AIUsageSummary{}, err
	}
	finish, err := getStr("finish_reason")
	if err != nil {
		return AIUsageSummary{}, err
	}
	return AIUsageSummary{
		Model:                    model,
		InputTokens:              inTok,
		OutputTokens:             outTok,
		ReasoningTokens:          reasonTok,
		CacheReadInputTokens:     cacheRead,
		CacheCreationInputTokens: cacheCreate,
		FinishReason:             finish,
	}, nil
}

func makeOkAIHttpReply(reply *AIHttpReply) eval.Value {
	hdrs := make([]eval.Value, len(reply.Headers))
	for i, h := range reply.Headers {
		hdrs[i] = &eval.RecordValue{
			Fields: map[string]eval.Value{
				"name":  &eval.StringValue{Value: h.Name},
				"value": &eval.StringValue{Value: h.Value},
			},
		}
	}
	rec := &eval.RecordValue{
		Fields: map[string]eval.Value{
			"status":  &eval.IntValue{Value: reply.Status},
			"headers": &eval.ListValue{Elements: hdrs},
			"body":    &eval.StringValue{Value: reply.Body},
		},
	}
	return &eval.TaggedValue{
		ModulePath: "std/result",
		TypeName:   "Result",
		CtorName:   "Ok",
		Fields:     []eval.Value{rec},
	}
}

func encodeAISseFrame(frame AISseFrame) eval.Value {
	if frame.IsLine {
		return &eval.TaggedValue{
			ModulePath: "std/ai/transport",
			TypeName:   "SseFrame",
			CtorName:   "SseLine",
			Fields:     []eval.Value{&eval.StringValue{Value: frame.Line}},
		}
	}
	return &eval.TaggedValue{
		ModulePath: "std/ai/transport",
		TypeName:   "SseFrame",
		CtorName:   "SseEvent",
		Fields: []eval.Value{
			&eval.RecordValue{
				Fields: map[string]eval.Value{
					"event_type": &eval.StringValue{Value: frame.EventType},
					"data":       &eval.StringValue{Value: frame.Data},
				},
			},
		},
	}
}
