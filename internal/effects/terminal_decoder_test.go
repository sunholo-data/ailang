package effects

import (
	"slices"
	"strings"
	"testing"
	"time"
)

func TestTerminalDecoderSplitAndEscape(t *testing.T) {
	d := &terminalDecoder{}
	now := time.Now()
	if err := d.feed([]byte{0xe2, 0x82}, now); err != nil {
		t.Fatal(err)
	}
	if ev, err := d.next(now, false); ev != nil || err != nil {
		t.Fatalf("partial UTF8: %v %v", ev, err)
	}
	_ = d.feed([]byte{0xac, 27, '['}, now)
	ev, err := d.next(now, false)
	if err != nil || ev == nil || ev.String() != "Key(Text(€))" {
		t.Fatalf("text: %v %v", ev, err)
	}
	if ev, err = d.next(now, false); ev != nil || err != nil {
		t.Fatalf("partial CSI: %v %v", ev, err)
	}
	_ = d.feed([]byte{'A'}, now.Add(10*time.Millisecond))
	ev, err = d.next(now, false)
	if err != nil || ev.String() != "Key(Up)" {
		t.Fatalf("up: %v %v", ev, err)
	}
	_ = d.feed([]byte{27}, now)
	if ev, _ = d.next(now.Add(29*time.Millisecond), false); ev != nil {
		t.Fatal("Escape resolved early")
	}
	ev, err = d.next(now.Add(30*time.Millisecond), false)
	if err != nil || ev.String() != "Key(Escape)" {
		t.Fatalf("escape: %v %v", ev, err)
	}
}

func TestTerminalDecoderRejectsUnsafeAndPartialEOF(t *testing.T) {
	for _, input := range [][]byte{{0xff}, {27, 'O', 'P'}, {27, '[', '1', 0x01}, {0xe2}, {27, '['}} {
		d := &terminalDecoder{}
		err := d.feed(input, time.Now())
		if err == nil {
			_, err = d.next(time.Now(), true)
		}
		if err == nil {
			t.Fatalf("accepted malformed/unsafe bytes: %v", input)
		}
	}
	d := &terminalDecoder{}
	if err := d.feed([]byte("\x1b["+strings.Repeat("1", 65)), time.Now()); err != nil {
		t.Fatal(err)
	}
	if _, err := d.next(time.Now(), false); err == nil || !strings.Contains(err.Error(), "exceeds 64 bytes") {
		t.Fatalf("oversized control accepted: %v", err)
	}
}

func TestTerminalDecoderLateContinuationCannotExtendDeadline(t *testing.T) {
	now := time.Now()
	d := &terminalDecoder{}
	_ = d.feed([]byte("\x1b["), now)
	_ = d.feed([]byte("A"), now.Add(31*time.Millisecond))
	if _, err := d.next(now.Add(31*time.Millisecond), false); err == nil {
		t.Fatal("late completed CSI escaped ambiguity deadline")
	}
	d = &terminalDecoder{}
	_ = d.feed([]byte("\x1b"), now)
	_ = d.feed([]byte("[A"), now.Add(31*time.Millisecond))
	event, err := d.next(now.Add(31*time.Millisecond), false)
	if err != nil || event.String() != "Key(Escape)" {
		t.Fatalf("late bytes prevented lone Escape: %v %v", event, err)
	}
}

// One bad key costs one error; every key around it still arrives (#2947).
func TestTerminalDecoderGoesOnAfterAnUnsupportedKey(t *testing.T) {
	const bad = "error"
	text := func(s string) (out []string) {
		for _, r := range s {
			out = append(out, "Key(Text("+string(r)+"))")
		}
		return out
	}
	for name, tc := range map[string]struct {
		input string
		want  []string
	}{
		"Ctrl-A":            {"\x01", []string{bad}},
		"Ctrl-O":            {"\x0f", []string{bad}},
		"Alt-Enter":         {"\x1b\r", []string{bad}},
		"Alt-é":             {"\x1bé", []string{bad}},
		"Alt interrupted":   {"\x1b\xf0\x9f\x98", []string{bad}},
		"Alt-Up":            {"\x1b\x1b[A", []string{bad, "Key(Up)"}},
		"Shift-Enter":       {"\x1b[13;2u", []string{"Reply([13;2u)"}},
		"Shift-Tab":         {"\x1b[Z", []string{"Reply([Z)"}},
		"Ctrl-Left":         {"\x1b[1;5D", []string{"Reply([1;5D)"}},
		"F1":                {"\x1bOP", []string{bad}},
		"bracketed paste":   {"\x1b[200~hi\nthere\x1b[201~", []string{"Key(Text(hi\nthere))"}},
		"C1 control":        {"\u0085", []string{bad}},
		"invalid UTF-8":     {"\xff", []string{bad}},
		"UTF-8 interrupted": {"\xf0\x9f\x98", []string{bad}},
		"UTF-8 then Enter":  {"\xe2\x82\r", []string{bad, "Key(Enter)"}},
		"UTF-8 then text":   {"\xf0\x9f界", []string{bad, "Key(Text(界))"}},
		"two invalid bytes": {"\xff\x80", []string{bad, bad}},
		"broken by a key":   {"\x1b[1\x1b[A", []string{bad, "Key(Up)"}},
		"broken by Enter":   {"\x1b[1\r", []string{bad, "Key(Enter)"}},
		"oversized":         {"\x1b[" + strings.Repeat("1;", 60) + "m", []string{bad}},
		"oversized CAN":     {"\x1b[" + strings.Repeat("1;", 60) + "\x18", []string{bad}},
		"two bad in a row":  {"\x01\x1bOP", []string{bad, bad}},
		"Ctrl-C after some": {"\x01\x03", []string{bad, "Interrupted"}},
	} {
		t.Run(name, func(t *testing.T) {
			now := time.Now()
			d := &terminalDecoder{}
			if err := d.feed([]byte("a"+tc.input+"b"), now); err != nil {
				t.Fatal(err)
			}
			var got []string
			for len(d.pending) > 0 {
				if len(got) > 20 {
					t.Fatalf("stuck: %v", got)
				}
				ev, err := d.next(now, false)
				switch {
				case err != nil:
					got = append(got, bad)
				case ev == nil:
					t.Fatalf("waiting with %q pending after %v", d.pending, got)
				default:
					got = append(got, ev.String())
				}
			}
			want := append(append(text("a"), tc.want...), text("b")...)
			if !slices.Equal(got, want) {
				t.Errorf("got %v, want %v", got, want)
			}
		})
	}
}

func TestTerminalDecoderKeepsWhatFollowsACutOffSequence(t *testing.T) {
	now := time.Now()
	later := now.Add(31 * time.Millisecond)
	d := &terminalDecoder{}
	_ = d.feed([]byte("\x1b["), now)
	_ = d.feed([]byte("A"), later)
	if _, err := d.next(later, false); err == nil {
		t.Fatal("late completed CSI escaped ambiguity deadline")
	}
	if ev, err := d.next(later, false); err != nil || ev == nil || ev.String() != "Key(Text(A))" {
		t.Fatalf("typing after a cut-off sequence was lost: %v %v", ev, err)
	}
	for _, input := range []string{"\x1b[1", "\xe2\x82", "\x1b\xc3"} {
		d = &terminalDecoder{}
		_ = d.feed([]byte(input), now)
		if _, err := d.next(now, true); err == nil {
			t.Fatalf("%q accepted at EOF", input)
		}
		if ev, err := d.next(now, true); ev != nil || err != nil {
			t.Fatalf("%q reported twice at EOF: %v %v", input, ev, err)
		}
	}
}

func TestTerminalDecoderWaitsForTheRestOfAnAltKey(t *testing.T) {
	now := time.Now()
	d := &terminalDecoder{}
	_ = d.feed([]byte("\x1b\xc3"), now)
	if ev, err := d.next(now, false); ev != nil || err != nil {
		t.Fatalf("decided too early: %v %v", ev, err)
	}
	_ = d.feed([]byte("\xa9b"), now.Add(time.Millisecond))
	if _, err := d.next(now, false); err == nil {
		t.Fatal("Alt-é accepted")
	}
	if ev, err := d.next(now, false); err != nil || ev.String() != "Key(Text(b))" {
		t.Fatalf("after Alt-é: %v %v", ev, err)
	}
}

func TestTerminalStringReplies(t *testing.T) {
	for _, prefix := range []string{"\x1b_", "\x1bP", "\x1b]"} {
		for _, end := range []string{"\x07", "\x1b\\"} {
			var d terminalDecoder
			now := time.Now()
			// A valid UTF-8 character may straddle two reads.
			partA := strings.Repeat("a", 3000) + "\xe2"
			partB := "\x82\xac" + strings.Repeat("b", 3000)
			for _, chunk := range []string{prefix, partA, partB + end[:len(end)-1]} {
				if err := d.feed([]byte(chunk), now); err != nil {
					t.Fatal(err)
				}
				if ev, err := d.next(now, false); ev != nil || err != nil {
					t.Fatalf("%q partial reply: %v %v", prefix, ev, err)
				}
				now = now.Add(time.Second)
			}
			if err := d.feed([]byte(end[len(end)-1:]+"x"), now); err != nil {
				t.Fatal(err)
			}
			want := "Reply(" + prefix[1:] + partA + partB + ")"
			if ev, err := d.next(now, false); err != nil || ev == nil || ev.String() != want {
				t.Fatalf("reply %q/%q: got (%v, %v), want %q", prefix, end, ev, err, want)
			}
			if ev, err := d.next(now, false); err != nil || ev == nil || ev.String() != "Key(Text(x))" {
				t.Fatalf("following key: %v %v", ev, err)
			}
		}
	}
}

func TestTerminalStringReplyInvalidUTF8(t *testing.T) {
	for _, tc := range []struct{ name, start, end string }{
		{"APC", "\x1b_\xff", "payload\x1b\\"},
		{"DCS", "\x1bP\xe2", "\x82\x1b\\"},
		{"OSC", "\x1b]title\xc3", "x\x07"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var d terminalDecoder
			now := time.Now()
			if err := d.feed([]byte(tc.start), now); err != nil {
				t.Fatal(err)
			}
			if ev, err := d.next(now, false); ev != nil || err != nil {
				t.Fatalf("unfinished reply: %v, %v", ev, err)
			}
			if err := d.feed([]byte(tc.end+"k"), now); err != nil {
				t.Fatal(err)
			}
			if ev, err := d.next(now, false); ev != nil || err == nil || !strings.Contains(err.Error(), "invalid UTF-8") {
				t.Fatalf("expected invalid UTF-8 error, got %v, %v", ev, err)
			}
			if ev, err := d.next(now, false); err != nil || ev == nil || ev.String() != "Key(Text(k))" {
				t.Fatalf("following key: %v, %v", ev, err)
			}
		})
	}
}

func TestTerminalTernSurfaceProtocolAPC(t *testing.T) {
	var d terminalDecoder
	now := time.Now()
	apc := "\x1b_tsp;e;{\"ev\":\"action\",\"act\":\"key\",\"value\":\"c\"}\x1b\\z"
	if err := d.feed([]byte(apc), now); err != nil {
		t.Fatal(err)
	}
	want := `Reply(_tsp;e;{"ev":"action","act":"key","value":"c"})`
	if ev, err := d.next(now, false); err != nil || ev == nil || ev.String() != want {
		t.Fatalf("APC reply: got (%v, %v), want %q", ev, err, want)
	}
	if ev, err := d.next(now, false); err != nil || ev == nil || ev.String() != "Key(Text(z))" {
		t.Fatalf("following keystroke: got (%v, %v)", ev, err)
	}
}

func TestTerminalStringReplyLargeAndExactLimit(t *testing.T) {
	for _, tc := range []struct {
		name       string
		payloadLen int // bytes after introducer; total = 1 + payloadLen
		terminator string
	}{
		{"100KiB_ST", 100 * 1024, "\x1b\\"},
		{"exact_limit_ST", terminalReplyLimit - 1, "\x1b\\"},
		{"exact_limit_BEL", terminalReplyLimit - 1, "\x07"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var d terminalDecoder
			now := time.Now()
			body := strings.Repeat("q", tc.payloadLen)
			stream := "\x1b_" + body + tc.terminator + "k"
			var got []string
			for offset := 0; offset < len(stream); offset += 256 {
				end := min(offset+256, len(stream))
				if err := d.feed([]byte(stream[offset:end]), now); err != nil {
					t.Fatal(err)
				}
				for {
					ev, err := d.next(now, false)
					if err != nil {
						t.Fatalf("unexpected error at offset %d: %v", offset, err)
					}
					if ev == nil {
						break
					}
					got = append(got, ev.String())
				}
				now = now.Add(50 * time.Millisecond)
			}
			want := "Reply(_" + body + ")"
			if len(got) != 2 || got[0] != want || got[1] != "Key(Text(k))" {
				t.Fatalf("got %d events (first len=%d, second=%v), want reply len=%d then Key(Text(k))",
					len(got), len(got[0]), got[len(got)-1], len(want))
			}
		})
	}
}

func TestTerminalStringReplyOverLimitDrainsAndPreservesNextKey(t *testing.T) {
	for _, term := range []string{"\x07", "\x1b\\"} {
		var d terminalDecoder
		now := time.Now()
		// 1-byte introducer + terminalReplyLimit bytes = terminalReplyLimit + 1 (over limit by 1)
		stream := "\x1b_" + strings.Repeat("x", terminalReplyLimit) + term + "n"
		var errs []error
		var events []string
		for offset := 0; offset < len(stream); offset += 256 {
			end := min(offset+256, len(stream))
			if err := d.feed([]byte(stream[offset:end]), now); err != nil {
				t.Fatal(err)
			}
			for {
				ev, err := d.next(now, false)
				if err != nil {
					errs = append(errs, err)
					continue
				}
				if ev == nil {
					break
				}
				events = append(events, ev.String())
			}
			now = now.Add(50 * time.Millisecond)
		}
		if len(errs) != 1 || !strings.Contains(errs[0].Error(), "terminal reply too long") {
			t.Fatalf("term %q: expected one 'terminal reply too long' error, got %v", term, errs)
		}
		if !slices.Equal(events, []string{"Key(Text(n))"}) {
			t.Fatalf("term %q: expected following key Key(Text(n)), got %v", term, events)
		}
	}
}

func TestTerminalUnknownCSIReplies(t *testing.T) {
	for _, tc := range []struct {
		name  string
		input string
		want  string
	}{
		{"DA1", "\x1b[?62;52;c", "Reply([?62;52;c)"},
		{"focus_in", "\x1b[I", "Reply([I)"},
		{"focus_out", "\x1b[O", "Reply([O)"},
		{"CPR", "\x1b[10;20R", "Reply([10;20R)"},
		{"OSC_BEL", "\x1b]10;rgb:ffff/ffff/ffff\x07", "Reply(]10;rgb:ffff/ffff/ffff)"},
		{"recognized_Up", "\x1b[A", "Key(Up)"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var d terminalDecoder
			now := time.Now()
			if err := d.feed([]byte(tc.input+"a"), now); err != nil {
				t.Fatal(err)
			}
			if ev, err := d.next(now, false); err != nil || ev == nil || ev.String() != tc.want {
				t.Fatalf("got (%v, %v), want %q", ev, err, tc.want)
			}
			if ev, err := d.next(now, false); err != nil || ev == nil || ev.String() != "Key(Text(a))" {
				t.Fatalf("following key: got (%v, %v)", ev, err)
			}
		})
	}
}

func TestTerminalStringNotTruncatedByEscapeDelay(t *testing.T) {
	var d terminalDecoder
	now := time.Now()
	if err := d.feed([]byte("\x1b_"), now); err != nil {
		t.Fatal(err)
	}
	// Even if a second feed arrives past the 30ms escape ambiguity deadline
	// before next() was called, an APC/DCS/OSC sequence must not be truncated.
	if err := d.feed([]byte("payload\x1b\\"), now.Add(100*time.Millisecond)); err != nil {
		t.Fatal(err)
	}
	if ev, err := d.next(now.Add(100*time.Millisecond), false); err != nil || ev == nil || ev.String() != "Reply(_payload)" {
		t.Fatalf("got (%v, %v), want Reply(_payload)", ev, err)
	}
}

func TestTerminalStringEOF(t *testing.T) {
	var d terminalDecoder
	now := time.Now()
	if err := d.feed([]byte("\x1b_unfinished"), now); err != nil {
		t.Fatal(err)
	}
	if _, err := d.next(now, true); err == nil || !strings.Contains(err.Error(), "incomplete terminal string at EOF") {
		t.Fatalf("expected incomplete reply error, got %v", err)
	}
	if ev, err := d.next(now, true); ev != nil || err != nil {
		t.Fatalf("after EOF: %v %v", ev, err)
	}
}

func TestTerminalOversizedControlSplitAcrossReads(t *testing.T) {
	now := time.Now()
	var d terminalDecoder
	if err := d.feed([]byte("\x1b["+strings.Repeat("1", 63)), now); err != nil {
		t.Fatal(err)
	}
	if _, err := d.next(now, false); err == nil || !strings.Contains(err.Error(), "exceeds 64") {
		t.Fatalf("expected overflow, got %v", err)
	}
	for _, chunk := range []string{";2", "Da"} {
		if err := d.feed([]byte(chunk), now); err != nil {
			t.Fatal(err)
		}
		ev, err := d.next(now, false)
		if chunk == ";2" {
			if ev != nil || err != nil {
				t.Fatalf("partial tail leaked: %v %v", ev, err)
			}
		} else if err != nil || ev == nil || ev.String() != "Key(Text(a))" {
			t.Fatalf("following key: %v %v", ev, err)
		}
	}
}

func TestTerminalPasteAcrossReads(t *testing.T) {
	now := time.Now()
	d := &terminalDecoder{}
	for _, part := range []string{"\x1b[200~", "a\n", "€\x1b[20"} {
		if err := d.feed([]byte(part), now); err != nil {
			t.Fatal(err)
		}
		if ev, err := d.next(now, false); ev != nil || err != nil {
			t.Fatalf("partial paste: %v %v", ev, err)
		}
		now = now.Add(time.Second)
	}
	if err := d.feed([]byte("1~x"), now); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Key(Text(a\n€))", "Key(Text(x))"} {
		ev, err := d.next(now, false)
		if err != nil || ev == nil || ev.String() != want {
			t.Fatalf("got %v %v, want %s", ev, err, want)
		}
	}
}

func TestTerminalPasteFailureRecovery(t *testing.T) {
	now := time.Now()
	for _, input := range []string{"\xff", "unfinished", "oversized"} {
		d := &terminalDecoder{}
		if err := d.feed([]byte("\x1b[200~"), now); err != nil {
			t.Fatal(err)
		}
		if input == "oversized" {
			for i := 0; i < terminalReplyLimit/1024; i++ {
				if ev, err := d.next(now, false); err != nil || ev != nil {
					t.Fatalf("early result %v %v", ev, err)
				}
				if err := d.feed(make([]byte, 1024), now); err != nil {
					t.Fatal(err)
				}
			}
		}
		eof := input == "unfinished"
		if !eof {
			input += pasteEnd + "x"
		}
		if err := d.feed([]byte(input), now); err != nil {
			t.Fatal(err)
		}
		if ev, err := d.next(now, eof); ev != nil || err == nil {
			t.Fatalf("expected paste error, got %v %v", ev, err)
		}
		if !eof {
			if ev, err := d.next(now, false); err != nil || ev == nil || ev.String() != "Key(Text(x))" {
				t.Fatalf("lost next key: %v %v", ev, err)
			}
		}
	}
}

func TestTerminalAltRecoveryAcrossDelayedRead(t *testing.T) {
	d := &terminalDecoder{}
	now := time.Now()
	for i, chunk := range []string{"\x1bé7", "r"} {
		if err := d.feed([]byte(chunk), now.Add(time.Duration(i)*terminalEscapeDelay)); err != nil {
			t.Fatal(err)
		}
	}
	now = now.Add(terminalEscapeDelay)
	if ev, err := d.next(now, false); err == nil || ev != nil {
		t.Fatalf("expected one unsupported Alt key error, got %v, %v", ev, err)
	}
	for _, want := range []string{"Key(Text(7))", "Key(Text(r))"} {
		if ev, err := d.next(now, false); err != nil || ev == nil || ev.String() != want {
			t.Fatalf("want %s, got %v, %v", want, ev, err)
		}
	}
}

func TestTerminalExpiredSequencePreservesLaterReads(t *testing.T) {
	var d terminalDecoder
	now := time.Now()
	// The second read supplies a digit after the first CSI expired.
	for i, chunk := range []string{"\x1b[", "1", "A"} {
		if err := d.feed([]byte(chunk), now.Add(time.Duration(i)*terminalEscapeDelay)); err != nil {
			t.Fatal(err)
		}
	}
	now = now.Add(2 * terminalEscapeDelay)
	if _, err := d.next(now, false); err == nil {
		t.Fatal("expected expired CSI error")
	}
	event, err := d.next(now, false)
	if err != nil || event == nil || event.String() != terminalText("1").String() {
		t.Fatalf("following digit lost: %v, %v", event, err)
	}
}

func TestTerminalMalformedControlPreservesKeysAcrossDeadline(t *testing.T) {
	for _, tc := range []struct {
		name, input, want string
	}{
		{"CSI before Enter", "\x1b[1\r", "Key(Enter)"},
		{"SS3 before interrupt", "\x1bO\x03", "Interrupted"},
		{"CSI before UTF-8", "\x1b[1界", "Key(Text(界))"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var d terminalDecoder
			now := time.Now()
			later := now.Add(terminalEscapeDelay)
			// A second read arrives before the first one has been decoded.
			if err := d.feed([]byte(tc.input), now); err != nil {
				t.Fatal(err)
			}
			if err := d.feed([]byte("7"), later); err != nil {
				t.Fatal(err)
			}
			if ev, err := d.next(later, false); err == nil || ev != nil {
				t.Fatalf("expected one malformed control error, got %v, %v", ev, err)
			}
			for _, want := range []string{tc.want, "Key(Text(7))"} {
				if ev, err := d.next(later, false); err != nil || ev == nil || ev.String() != want {
					t.Fatalf("want %s, got %v, %v", want, ev, err)
				}
			}
		})
	}
}

func TestTerminalTruncatedAltKeyReportedOnce(t *testing.T) {
	for _, tc := range []struct {
		name string
		eof  bool
	}{
		{"deadline", false},
		{"EOF", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var d terminalDecoder
			now := time.Now()
			// Escape followed by the first three bytes of a four-byte rune.
			if err := d.feed([]byte("\x1b\xf0\x9f\x98"), now); err != nil {
				t.Fatal(err)
			}
			if ev, err := d.next(now, false); ev != nil || err != nil {
				t.Fatalf("decided before deadline: %v, %v", ev, err)
			}
			if !tc.eof {
				now = now.Add(terminalEscapeDelay)
			}
			if ev, err := d.next(now, tc.eof); ev != nil || err == nil {
				t.Fatalf("expected incomplete Alt key error, got %v, %v", ev, err)
			}
			if ev, err := d.next(now, tc.eof); ev != nil || err != nil {
				t.Fatalf("reported truncated Alt key twice: %v, %v", ev, err)
			}
		})
	}
}

func TestTerminalCancelledControlRecovery(t *testing.T) {
	for name, partial := range map[string]string{
		"OSC": "]partial",
		"DCS": "Ppartial",
		"APC": "_partial\x1b", // Split inside a possible string terminator.
		"CSI": "[1;",
		"SS3": "O",
	} {
		for cancel, b := range map[string]byte{"CAN": 0x18, "SUB": 0x1a} {
			t.Run(name+"/"+cancel, func(t *testing.T) {
				now := time.Now()
				var d terminalDecoder
				if err := d.feed([]byte("\x1b"+partial), now); err != nil {
					t.Fatal(err)
				}
				if ev, err := d.next(now, false); ev != nil || err != nil {
					t.Fatalf("partial reply: %v, %v", ev, err)
				}
				if err := d.feed([]byte{b, 27, '[', 'A', 'x'}, now); err != nil {
					t.Fatal(err)
				}
				if ev, err := d.next(now, false); err == nil || ev != nil {
					t.Fatalf("expected one cancellation error, got %v, %v", ev, err)
				}
				for _, want := range []string{"Key(Up)", "Key(Text(x))"} {
					if ev, err := d.next(now, false); err != nil || ev == nil || ev.String() != want {
						t.Fatalf("want %s, got %v, %v", want, ev, err)
					}
				}
			})
		}
	}
}

func TestTerminalOversizedControlDeadline(t *testing.T) {
	for _, intro := range []string{"\x1b[", "\x1bO"} {
		for _, tc := range []struct {
			name        string
			early, late string
			want        string
		}{
			{"no tail", "", "a", "Key(Text(a))"},
			{"partial tail", ";2", "7", "Key(Text(7))"},
			{"timely final", "D", "a", "Key(Text(a))"},
		} {
			t.Run(intro[1:]+"/"+tc.name, func(t *testing.T) {
				var d terminalDecoder
				start := time.Now()
				deadline := start.Add(terminalEscapeDelay)
				if err := d.feed([]byte(intro+strings.Repeat("1", 63)), start); err != nil {
					t.Fatal(err)
				}
				if ev, err := d.next(start, false); err == nil || ev != nil || !strings.Contains(err.Error(), "exceeds 64") {
					t.Fatalf("want one overflow error, got %v, %v", ev, err)
				}
				if tc.early != "" {
					before := deadline.Add(-time.Millisecond)
					if err := d.feed([]byte(tc.early), before); err != nil {
						t.Fatal(err)
					}
					if ev, err := d.next(before, false); err != nil || ev != nil {
						t.Fatalf("control tail leaked: %v, %v", ev, err)
					}
				}
				if err := d.feed([]byte(tc.late), deadline); err != nil {
					t.Fatal(err)
				}
				if ev, err := d.next(deadline, false); err != nil || ev == nil || ev.String() != tc.want {
					t.Fatalf("want %s, got %v, %v", tc.want, ev, err)
				}
			})
		}
	}
}

func TestTerminalOversizedControlBufferedBeforeDeadline(t *testing.T) {
	var d terminalDecoder
	start := time.Now()
	deadline := start.Add(terminalEscapeDelay)
	// The host can deliver both chunks before the decoder runs.
	if err := d.feed([]byte("\x1b["+strings.Repeat("1", 63)), start); err != nil {
		t.Fatal(err)
	}
	if err := d.feed([]byte("x"), deadline); err != nil {
		t.Fatal(err)
	}
	if ev, err := d.next(deadline, false); err == nil || ev != nil {
		t.Fatalf("want one control error, got %v, %v", ev, err)
	}
	if ev, err := d.next(deadline, false); err != nil || ev == nil || ev.String() != "Key(Text(x))" {
		t.Fatalf("lost next key: %v, %v", ev, err)
	}
}
