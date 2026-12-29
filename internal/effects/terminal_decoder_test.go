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
	for _, input := range [][]byte{{0xff}, {27, '[', '?', '9', '9', 'h'}, {0xe2}, {27, '['}} {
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
		"Alt-Up":            {"\x1b\x1b[A", []string{bad, "Key(Up)"}},
		"Shift-Enter":       {"\x1b[13;2u", []string{bad}},
		"Shift-Tab":         {"\x1b[Z", []string{bad}},
		"Ctrl-Left":         {"\x1b[1;5D", []string{bad}},
		"F1":                {"\x1bOP", []string{bad}},
		"bracketed paste":   {"\x1b[200~hi\x1b[201~", append(append([]string{bad}, text("hi")...), bad)},
		"C1 control":        {"\u0085", []string{bad}},
		"invalid UTF-8":     {"\xff", []string{bad}},
		"broken by a key":   {"\x1b[1\x1b[A", []string{bad, "Key(Up)"}},
		"broken by Enter":   {"\x1b[1\r", []string{bad, "Key(Enter)"}},
		"oversized":         {"\x1b[" + strings.Repeat("1;", 60) + "m", []string{bad}},
		"two bad in a row":  {"\x01\x1b[Z", []string{bad, bad}},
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
			for _, chunk := range []string{prefix, strings.Repeat("a", 3000), strings.Repeat("b", 3000) + end[:len(end)-1]} {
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
			if _, err := d.next(now, false); err == nil {
				t.Fatal("expected one unsupported reply error")
			}
			if ev, err := d.next(now, false); err != nil || ev == nil || ev.String() != "Key(Text(x))" {
				t.Fatalf("following key: %v %v", ev, err)
			}
		}
	}
}

func TestTerminalStringEOF(t *testing.T) {
	var d terminalDecoder
	now := time.Now()
	if err := d.feed([]byte("\x1b_unfinished"), now); err != nil {
		t.Fatal(err)
	}
	if _, err := d.next(now, true); err == nil {
		t.Fatal("expected incomplete reply error")
	}
	if ev, err := d.next(now, true); ev != nil || err != nil {
		t.Fatalf("after EOF: %v %v", ev, err)
	}
}
