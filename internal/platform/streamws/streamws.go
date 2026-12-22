// Package streamws is the gorilla/websocket transport for the Stream effect.
//
// The language core (internal/effects) defines the StreamTransport seam and
// never links a websocket library; this package implements the seam and the
// binary registers it once at startup via Register (cmd/ailang/platform_init.go).
// Part of M-V1-SIMPLIFICATION-PROGRAM Phase 1.3: the core is a leaf of the
// platform.
package streamws

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/gorilla/websocket"
	"github.com/sunholo-data/ailang/internal/effects"
	"github.com/sunholo-data/ailang/internal/tlstrust"
)

// Register installs this transport for ws:// and wss:// URLs.
func Register() {
	effects.RegisterStreamTransport("ws", Open)
}

// ErrNoDialer is returned when the core handed no DialContext: this transport
// never resolves a hostname on its own (M-EXECUTOR-POLICY-HARDENING M2), so a
// missing dialer is a harness error, not a reason to dial the name.
var ErrNoDialer = errors.New("streamws: StreamDialConfig.DialContext is nil — the core must supply the pinned dialer")

// Open dials a websocket per cfg through cfg.DialContext ONLY — the address
// the core authorized and pinned. The URL's hostname still drives the TLS
// ServerName and the Host header (gorilla derives both from the URL), so
// certificate verification is against the name, not the pinned IP. Proxy is
// nil: Stream transports never used one. On a failed handshake the error
// carries the HTTP status when the server sent one.
func Open(cfg effects.StreamDialConfig) (effects.StreamTransport, error) {
	if cfg.DialContext == nil {
		return nil, ErrNoDialer
	}
	tlsCfg := cfg.TLSClientConfig
	if strings.HasPrefix(strings.ToLower(cfg.URL), "wss://") {
		var err error
		tlsCfg, err = tlstrust.TLSConfig(cfg.TLSClientConfig)
		if err != nil {
			return nil, err
		}
	}
	dialer := websocket.Dialer{
		HandshakeTimeout: cfg.HandshakeTimeout,
		Subprotocols:     cfg.Subprotocols,
		ReadBufferSize:   1024,
		WriteBufferSize:  1024,
		NetDialContext:   cfg.DialContext,
		TLSClientConfig:  tlsCfg,
		Proxy:            nil,
	}
	conn, resp, err := dialer.Dial(cfg.URL, cfg.Headers)
	if err != nil {
		if resp != nil {
			return nil, fmt.Errorf("HTTP %d: %w", resp.StatusCode, err)
		}
		return nil, err
	}
	conn.SetReadLimit(cfg.MaxMessageSize)
	return &transport{conn: conn, readLimit: cfg.MaxMessageSize}, nil
}

// transport adapts one *websocket.Conn to effects.StreamTransport.
type transport struct {
	conn      *websocket.Conn
	readLimit int64 // 0 = gorilla's default (none); named in a read-limit error
}

func (t *transport) Subprotocol() string { return t.conn.Subprotocol() }

// Recv blocks for the next frame. A clean peer close (normal closure or
// going-away) is returned as *effects.StreamCloseError; any other error is
// returned unchanged for the core to report as a ProtocolError.
func (t *transport) Recv() (effects.StreamFrame, error) {
	for {
		frame, ok, err := t.recvOne()
		if err != nil || ok {
			return frame, err
		}
		// Unrecognised message type: the core's read loop skipped these; keep reading.
	}
}

func (t *transport) recvOne() (effects.StreamFrame, bool, error) {
	msgType, data, err := t.conn.ReadMessage()
	if err != nil {
		// 1005 (no status) is how a browser's bare ws.close() arrives: a clean
		// close that carried no code, not a protocol error.
		if websocket.IsCloseError(err, websocket.CloseNormalClosure, websocket.CloseGoingAway, websocket.CloseNoStatusReceived) {
			ce := &effects.StreamCloseError{Code: websocket.CloseNormalClosure}
			var wsErr *websocket.CloseError
			if errors.As(err, &wsErr) {
				ce.Code = wsErr.Code
				ce.Reason = wsErr.Text
			}
			return effects.StreamFrame{}, false, ce
		}
		// gorilla aborts the read without the size it saw; name the limit so
		// the bridge's end reason carries a number, not just the sentinel.
		if errors.Is(err, websocket.ErrReadLimit) {
			return effects.StreamFrame{}, false, fmt.Errorf("%w: message over %d bytes", err, t.readLimit)
		}
		return effects.StreamFrame{}, false, err
	}
	switch msgType {
	case websocket.TextMessage:
		return effects.StreamFrame{Kind: effects.StreamFrameText, Data: data}, true, nil
	case websocket.BinaryMessage:
		return effects.StreamFrame{Kind: effects.StreamFrameBinary, Data: data}, true, nil
	case websocket.PingMessage:
		return effects.StreamFrame{Kind: effects.StreamFramePing, Data: data}, true, nil
	default:
		return effects.StreamFrame{}, false, nil
	}
}

// Send writes one text or binary frame.
func (t *transport) Send(frame effects.StreamFrame) error {
	msgType := websocket.BinaryMessage
	if frame.Kind == effects.StreamFrameText {
		msgType = websocket.TextMessage
	}
	return t.conn.WriteMessage(msgType, frame.Data)
}

// Close sends a normal-closure frame with a 3s deadline, then closes the socket.
func (t *transport) Close() error {
	return t.CloseWithCode(websocket.CloseNormalClosure, "")
}

// CloseWithCode sends a close frame with code and reason (3s deadline), then
// closes the socket. The reason is cut to the 123 bytes a close frame allows.
func (t *transport) CloseWithCode(code int, reason string) error {
	if len(reason) > 123 {
		reason = reason[:123]
	}
	_ = t.conn.WriteControl(
		websocket.CloseMessage,
		websocket.FormatCloseMessage(code, reason),
		time.Now().Add(3*time.Second),
	)
	return t.conn.Close()
}
