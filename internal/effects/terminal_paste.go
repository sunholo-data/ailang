package effects

import (
	"fmt"
	"time"
	"unicode/utf8"

	"github.com/sunholo-data/ailang/internal/eval"
)

const pasteEnd = "\x1b[201~"

type terminalPaste struct {
	text     []byte
	matched  int
	overflow bool
}

// Drain even oversized pastes through their closing marker so pasted newlines
// cannot turn into Enter keys. Keep only the marker position across reads.
func (d *terminalDecoder) readPaste(now time.Time, eof bool) (eval.Value, error) {
	p := d.paste
	for i, b := range d.pending {
		if len(p.text) < terminalReplyLimit+len(pasteEnd) {
			p.text = append(p.text, b)
		} else {
			p.overflow = true
		}
		if b == pasteEnd[p.matched] {
			p.matched++
		} else if b == pasteEnd[0] {
			p.matched = 1
		} else {
			p.matched = 0
		}
		if p.matched != len(pasteEnd) {
			continue
		}
		d.paste = nil
		d.consume(i+1, now)
		if p.overflow {
			return nil, fmt.Errorf("terminal paste exceeds %d bytes", terminalReplyLimit)
		}
		body := p.text[:len(p.text)-len(pasteEnd)]
		if !utf8.Valid(body) {
			return nil, fmt.Errorf("invalid UTF-8 in terminal paste")
		}
		return terminalText(string(body)), nil
	}
	d.consume(len(d.pending), now)
	if eof {
		d.paste = nil
		return nil, fmt.Errorf("incomplete terminal paste at EOF")
	}
	return nil, nil
}
