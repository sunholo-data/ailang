package effects

import (
	"fmt"
	"github.com/sunholo-data/ailang/internal/eval"
	"time"
	"unicode/utf8"
)

const terminalEscapeDelay = 30 * time.Millisecond
const terminalControlLimit = 64
const terminalReplyLimit = 262144

type terminalDecoder struct {
	paste          *terminalPaste
	discardControl bool
	inString       bool
	stringEscape   bool
	stringOverflow bool
	stringBuf      []byte
	pending        []byte
	escapeAt       time.Time
	// expiredEscape is how many leading bytes were still an undecided escape
	// sequence when its deadline passed: 0 none, 1 a lone Escape, more a cut-off
	// sequence. Bytes that arrive later are input of their own.
	expiredEscape int
}

func terminalTag(name string, fields ...eval.Value) eval.Value {
	module, typeName := "std/terminal", ""
	switch name {
	case "Some", "None":
		module, typeName = "std/option", "Option"
	case "Ok", "Err":
		module, typeName = "std/result", "Result"
	case "TerminalSession":
		typeName = "TerminalSession"
	case "Text", "Up", "Down", "Left", "Right", "Enter", "Escape", "Backspace", "Tab", "Home", "End", "PageUp", "PageDown", "Delete":
		typeName = "TerminalKey"
	case "Key", "Resize", "Reply", "EndOfInput", "Interrupted", "Idle":
		typeName = "TerminalEvent"
	case "Unsupported", "NotTTY", "Busy", "InvalidSession", "InvalidTimeout", "InputFailure", "QueryFailure", "CleanupFailure":
		typeName = "TerminalError"
	}
	return &eval.TaggedValue{CtorName: name, ModulePath: module, TypeName: typeName, Fields: fields}
}
func terminalText(text string) eval.Value {
	return terminalTag("Key", terminalTag("Text", &eval.StringValue{Value: text}))
}
func terminalKey(name string) eval.Value { return terminalTag("Key", terminalTag(name)) }
func terminalReply(payload string) eval.Value {
	return terminalTag("Reply", &eval.StringValue{Value: payload})
}

func isTerminalStringIntroducer(b byte) bool {
	return b == '_' || b == 'P' || b == ']'
}

// CAN and SUB abort the current sequence. Consume the cancellation byte
// with that sequence so the next read starts at the following key.
func cancelsTerminalControl(b byte) bool {
	return b == 0x18 || b == 0x1a
}

func (d *terminalDecoder) feed(data []byte, now time.Time) error {
	// Finish draining only bytes received before the original deadline.
	if d.discardControl && now.Sub(d.escapeAt) >= terminalEscapeDelay {
		d.skipControlTail(0, now, false)
	}
	if d.expiredEscape == 0 && !d.inString && len(d.pending) > 0 && d.pending[0] == 27 && !d.escapeAt.IsZero() && now.Sub(d.escapeAt) >= terminalEscapeDelay {
		isString := len(d.pending) >= 2 && isTerminalStringIntroducer(d.pending[1])
		if !isString && (len(d.pending) == 1 || !d.escapeDecided()) {
			d.expiredEscape = len(d.pending)
		}
	}
	if len(d.pending)+len(data) > 4096 {
		return fmt.Errorf("terminal input queue exceeds 4096 bytes")
	}
	if !d.inString && len(d.pending) == 0 && len(data) > 0 && data[0] == 27 {
		d.escapeAt = now
	}
	d.pending = append(d.pending, data...)
	return nil
}

func (d *terminalDecoder) escapeDecided() bool {
	// Alt keys end at the first complete rune. Only CSI and SS3 use final bytes.
	if d.pending[1] != '[' && d.pending[1] != 'O' {
		return utf8.FullRune(d.pending[1:])
	}
	return controlBoundary(d.pending, 2) < len(d.pending)
}

// Only parameter and intermediate bytes can extend a CSI or SS3. A malformed
// boundary also ends the wait, but belongs to the next key. Use the same
// boundary when checking the deadline and when consuming the control.
func controlBoundary(pending []byte, i int) int {
	for i < len(pending) && pending[i] >= 0x20 && pending[i] <= 0x3f {
		i++
	}
	return i
}

// reject drops the n bytes at fault before reporting them, so one bad key costs
// one error and the next key still decodes.
func (d *terminalDecoder) reject(n int, now time.Time, format string, args ...any) (eval.Value, error) {
	d.consume(n, now)
	return nil, fmt.Errorf(format, args...)
}

func (d *terminalDecoder) consume(n int, now time.Time) {
	d.pending = d.pending[n:]
	if len(d.pending) == 0 {
		d.pending = nil
	}
	d.escapeAt = time.Time{}
	d.expiredEscape = 0
	if !d.inString && len(d.pending) > 0 && d.pending[0] == 27 {
		d.escapeAt = now
	}
}

// decodeTerminalRune counts an interrupted UTF-8 prefix as one bad key.
// FullRune becomes true at the byte that breaks the prefix. Leave that
// byte for the next key, but always consume an invalid leading byte.
func decodeTerminalRune(key []byte) (rune, int, bool) {
	r, n := utf8.DecodeRune(key)
	if r == utf8.RuneError && n == 1 {
		for n < len(key) && !utf8.FullRune(key[:n+1]) {
			n++
		}
		return r, n, false
	}
	return r, n, true
}

func (d *terminalDecoder) next(now time.Time, eof bool) (eval.Value, error) {
	if d.paste != nil {
		return d.readPaste(now, eof)
	}
	if d.discardControl {
		d.skipControlTail(0, now, eof)
	}
	if d.inString {
		return d.readString(now, eof)
	}
	if len(d.pending) == 0 {
		return nil, nil
	}
	b := d.pending[0]
	if b == 27 {
		return d.escape(now, eof)
	}
	names := map[byte]string{'\r': "Enter", '\n': "Enter", 127: "Backspace", 8: "Backspace", '\t': "Tab", 4: "EndOfInput", 3: "Interrupted"}
	if name, ok := names[b]; ok {
		d.consume(1, now)
		if name == "EndOfInput" || name == "Interrupted" {
			return terminalTag(name), nil
		}
		return terminalKey(name), nil
	}
	if b < 32 {
		return d.reject(1, now, "unsupported control byte 0x%02x", b)
	}
	if !utf8.FullRune(d.pending) {
		if eof {
			return d.reject(len(d.pending), now, "incomplete UTF-8 at EOF")
		}
		return nil, nil
	}
	r, n, valid := decodeTerminalRune(d.pending)
	if !valid {
		return d.reject(n, now, "invalid UTF-8")
	}
	if r >= 0x80 && r <= 0x9f {
		return d.reject(n, now, "unsupported control character U+%04X", r)
	}
	text := string(d.pending[:n])
	d.consume(n, now)
	return terminalText(text), nil
}
func (d *terminalDecoder) escape(now time.Time, eof bool) (eval.Value, error) {
	if d.expiredEscape == 1 {
		d.consume(1, now)
		return terminalKey("Escape"), nil
	}
	if d.expiredEscape > 1 {
		return d.reject(d.expiredEscape, now, "incomplete escape sequence at ambiguity deadline")
	}

	if d.escapeAt.IsZero() {
		d.escapeAt = now
	}
	if len(d.pending) == 1 {
		if !eof && now.Sub(d.escapeAt) < terminalEscapeDelay {
			return nil, nil
		}
		d.consume(1, now)
		return terminalKey("Escape"), nil
	}
	switch d.pending[1] {
	case '_', 'P', ']': // APC, DCS, OSC
		intro := d.pending[1]
		d.inString = true
		d.stringEscape = false
		d.stringOverflow = false
		d.stringBuf = []byte{intro}
		d.consume(2, now)
		return d.readString(now, eof)
	}
	if d.pending[1] != '[' && d.pending[1] != 'O' {
		// Alt sends Escape and then the key, which may be several bytes long. A
		// second Escape may start a sequence of its own, so it stays.
		if d.pending[1] == 27 {
			return d.reject(1, now, "unsupported escape sequence")
		}
		if !utf8.FullRune(d.pending[1:]) {
			if !eof && now.Sub(d.escapeAt) < terminalEscapeDelay {
				return nil, nil
			}
			return d.reject(len(d.pending), now, "incomplete UTF-8 in Alt key")
		}
		_, n, _ := decodeTerminalRune(d.pending[1:])
		return d.reject(1+n, now, "unsupported escape sequence")
	}
	i := controlBoundary(d.pending, 2)
	if i == len(d.pending) && i <= terminalControlLimit {
		if eof || now.Sub(d.escapeAt) >= terminalEscapeDelay {
			return d.reject(len(d.pending), now, "incomplete escape sequence")
		}
		return nil, nil
	}
	if i >= terminalControlLimit {
		d.skipControlTail(i, now, eof)
		return nil, fmt.Errorf("control sequence exceeds %d bytes", terminalControlLimit)
	}
	if cancelsTerminalControl(d.pending[i]) {
		return d.reject(i+1, now, "terminal control sequence cancelled")
	}
	if b := d.pending[i]; b < 0x40 || b > 0x7e {
		return d.reject(i, now, "malformed control sequence")
	}
	end := i + 1
	keys := map[string]string{"[A": "Up", "[B": "Down", "[C": "Right", "[D": "Left", "[H": "Home", "[F": "End", "OA": "Up", "OB": "Down", "OC": "Right", "OD": "Left", "OH": "Home", "OF": "End", "[1~": "Home", "[4~": "End", "[7~": "Home", "[8~": "End", "[5~": "PageUp", "[6~": "PageDown", "[3~": "Delete"}
	name, ok := keys[string(d.pending[1:end])]
	if !ok {
		if d.pending[1] == '[' {
			payload := string(d.pending[1:end])
			if payload == "[200~" {
				d.paste = &terminalPaste{}
				d.consume(end, now)
				d.escapeAt = time.Time{}
				return d.readPaste(now, eof)
			}
			d.consume(end, now)
			return terminalReply(payload), nil
		}
		return d.reject(end, now, "unsupported control sequence")
	}
	d.consume(end, now)
	return terminalKey(name), nil
}

// Buffer APC, DCS, and OSC replies across reads up to terminalReplyLimit,
// draining to BEL or ST (ESC \) on overflow so the next keystroke survives.
func (d *terminalDecoder) readString(now time.Time, eof bool) (eval.Value, error) {
	for i, b := range d.pending {
		if cancelsTerminalControl(b) {
			d.resetString()
			return d.reject(i+1, now, "terminal reply cancelled")
		}
		if d.stringEscape {
			d.stringEscape = false
			if b == '\\' {
				return d.finishString(i+1, now)
			}
			d.appendStringByte(27)
		}
		if b == 7 {
			return d.finishString(i+1, now)
		}
		if b == 27 {
			d.stringEscape = true
			continue
		}
		d.appendStringByte(b)
	}
	d.consume(len(d.pending), now)
	if eof {
		d.resetString()
		return nil, fmt.Errorf("incomplete terminal string at EOF")
	}
	return nil, nil
}

func (d *terminalDecoder) appendStringByte(b byte) {
	if d.stringOverflow {
		return
	}
	if len(d.stringBuf) >= terminalReplyLimit {
		d.stringOverflow = true
		d.stringBuf = nil
		return
	}
	d.stringBuf = append(d.stringBuf, b)
}

func (d *terminalDecoder) resetString() {
	d.inString = false
	d.stringEscape = false
	d.stringOverflow = false
	d.stringBuf = nil
}

func (d *terminalDecoder) finishString(consumed int, now time.Time) (eval.Value, error) {
	overflow := d.stringOverflow
	payload := d.stringBuf
	d.resetString()
	if overflow {
		return d.reject(consumed, now, "terminal reply too long")
	}
	// Validate the complete reply because a rune can span device reads.
	if !utf8.Valid(payload) {
		return d.reject(consumed, now, "invalid UTF-8 in terminal reply")
	}
	d.consume(consumed, now)
	return terminalReply(string(payload)), nil
}

// An oversized CSI or SS3 may span reads. Discard through its final byte,
// leaving any malformed boundary for the normal key decoder.
func (d *terminalDecoder) skipControlTail(i int, now time.Time, eof bool) {
	i = controlBoundary(d.pending, i)
	start := d.escapeAt
	d.discardControl = i == len(d.pending) && !eof && now.Sub(start) < terminalEscapeDelay
	if i < len(d.pending) && (cancelsTerminalControl(d.pending[i]) || (d.pending[i] >= 0x40 && d.pending[i] <= 0x7e)) {
		i++
	}
	d.consume(i, now)
	if d.discardControl {
		// A partial tail must not restart the ambiguity timer.
		d.escapeAt = start
	}
}
