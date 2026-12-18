package effects

import (
	"fmt"
	"net/http"
	"strings"

	"github.com/sunholo-data/ailang/internal/eval"
)

// StreamHTTPStreamPost opens an ungated streaming HTTP POST connection.
//
// Unlike StreamSSEPost (which rejects non-200 status codes and non-SSE
// Content-Types before returning a connection), StreamHTTPStreamPost returns
// Ok(StreamConn) for any completed HTTP response regardless of status code or
// Content-Type. Callers inspect the HTTP status and response headers via
// sseResponse(conn), and consume the body through the standard event loop:
//   - Content-Type starting with "text/event-stream" → sseReadLoop (SSE framing)
//   - Anything else → ndjsonReadLoop (each non-empty line delivered as SSEData("message", line))
//
// Default request headers:
//   - Accept: text/event-stream, application/json (MCP Streamable-HTTP requirement)
//   - Cache-Control: no-cache
//   - Content-Type: application/json
//
// Caller-supplied config.headers override any default.
//
// Args: [url: string, body: string, config: record{headers}]
// Returns: Result[StreamConn(int), StreamErrorKind]
func StreamHTTPStreamPost(ctx *EffContext, args []eval.Value) (eval.Value, error) {
	if len(args) != 3 {
		return nil, fmt.Errorf("_stream_httpStreamPost: expected 3 arguments, got %d", len(args))
	}

	urlVal, ok := args[0].(*eval.StringValue)
	if !ok {
		return nil, fmt.Errorf("_stream_httpStreamPost: expected String for url, got %T", args[0])
	}

	bodyVal, ok := args[1].(*eval.StringValue)
	if !ok {
		return nil, fmt.Errorf("_stream_httpStreamPost: expected String for body, got %T", args[1])
	}

	if ctx.Stream == nil {
		return nil, fmt.Errorf("E_STREAM_NO_CONTEXT: Stream effect not configured (missing --caps Stream)")
	}

	// Budget check: consumes one Stream budget unit (mirrors ssePost / ndjsonPost).
	if err := ctx.RequireCapWithBudget("Stream", "stream.http_stream_post"); err != nil {
		return makeStreamErr("BudgetExhausted", err.Error()), nil
	}

	if err := ctx.Stream.ValidateURL(urlVal.Value); err != nil {
		return makeStreamErr("ConnectionFailed", err.Error()), nil
	}

	headers := make(http.Header)
	headers.Set("Accept", "text/event-stream, application/json")
	headers.Set("Cache-Control", "no-cache")
	headers.Set("Content-Type", "application/json")

	if configRec, ok := args[2].(*eval.RecordValue); ok {
		if hdrs, ok := configRec.Fields["headers"]; ok {
			if hdrList, ok := hdrs.(*eval.ListValue); ok {
				for _, hdr := range hdrList.Elements {
					if hdrRec, ok := hdr.(*eval.RecordValue); ok {
						nameVal, _ := hdrRec.Fields["name"].(*eval.StringValue)
						valVal, _ := hdrRec.Fields["value"].(*eval.StringValue)
						if nameVal != nil && valVal != nil {
							headers.Set(nameVal.Value, valVal.Value)
						}
					}
				}
			}
		}
	}

	client, err := streamHTTPClient(ctx, urlVal.Value)
	if err != nil {
		return makeStreamErr("ConnectionFailed", err.Error()), nil
	}

	req, err := http.NewRequestWithContext(requestContext(ctx), "POST", urlVal.Value, strings.NewReader(bodyVal.Value))
	if err != nil {
		return makeStreamErr("ConnectionFailed", fmt.Sprintf("HTTP stream POST request creation failed: %s", err.Error())), nil
	}
	req.Header = headers

	resp, err := client.Do(req)
	if err != nil {
		return makeStreamErr("ConnectionFailed", fmt.Sprintf("HTTP stream POST connection failed: %s", transportMessage(err))), nil
	}

	// Dispatch framing based on response Content-Type (D6):
	// text/event-stream* → SSE framing; anything else → line-delimited delivery.
	ct := strings.ToLower(strings.TrimSpace(resp.Header.Get("Content-Type")))
	isSSE := strings.HasPrefix(ct, "text/event-stream")

	protocol := "NDJSON"
	openedText := "HTTP-POST"
	if isSSE {
		protocol = "SSE"
		openedText = "SSE-POST"
	}

	conn := &StreamConnection{
		protocol:    protocol,
		httpResp:    resp,
		status:      StreamStatusOpen,
		eventBuffer: make(chan streamEvent, ctx.Stream.EventBufferSize),
		done:        make(chan struct{}),
		idleTimeout: ctx.Stream.IdleTimeout,
		maxDuration: ctx.Stream.MaxDuration,
	}

	id, err := ctx.Stream.AcquireConnection(conn)
	if err != nil {
		resp.Body.Close()
		return makeStreamErr("ConnectionFailed", err.Error()), nil
	}

	// Enqueue Opened BEFORE starting the read goroutine so it is always first.
	conn.eventBuffer <- streamEvent{
		kind: "opened",
		text: openedText,
	}

	if isSSE {
		go conn.sseReadLoop()
	} else {
		go conn.ndjsonReadLoop()
	}

	return makeStreamOk(makeStreamConn(id)), nil
}

func init() {
	RegisterOp("Stream", "http_stream_post", StreamHTTPStreamPost)
}
