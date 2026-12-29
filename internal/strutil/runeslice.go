package strutil

import (
	"sync/atomic"
	"unicode/utf8"
	"unsafe"
)

// RuneSlice returns runes [start, end) of s. Both bounds are clamped to the
// string, and an empty or inverted range gives "". The result is what
// string([]rune(s)[start:end]) gives, including U+FFFD for invalid UTF-8.
//
// A program that reads a text one character at a time calls this with the same
// string and a rising index. Finding out on every call whether the text is
// ASCII, or where rune i starts, makes that scan quadratic: 80,000 characters
// took 2 to 11 seconds. So the answer is remembered for the last few long
// strings, and a call costs at most runeStride decoded runes.
func RuneSlice(s string, start, end int) string {
	if start < 0 {
		start = 0
	}
	if end > len(s) { // a string never has more runes than bytes
		end = len(s)
	}
	if start >= end {
		return ""
	}
	var x *runeIndex
	if len(s) < minIndexed || len(s) > maxIndexed {
		x = newRuneIndex(s, false)
	} else {
		x = indexOf(s)
	}
	switch {
	case x.ascii:
		return s[start:end]
	case !x.valid:
		runes := []rune(s)
		if end > len(runes) {
			end = len(runes)
		}
		if start >= end {
			return ""
		}
		return string(runes[start:end])
	}
	from := x.offset(s, 0, 0, start)
	return s[from:x.offset(s, from, start, end)]
}

const (
	runeStride = 64
	// Below minIndexed a fresh look is as cheap as a lookup. Above maxIndexed
	// the memory kept alive is not worth it.
	minIndexed = 256
	maxIndexed = 64 << 20
	keptTexts  = 4
)

// runeIndex describes one string. It is never changed once published.
type runeIndex struct {
	s            string
	ascii, valid bool
	starts       []int // byte offset of rune k*runeStride
}

// kept holds the last few long strings looked at. Each entry keeps its string
// alive, so no other string can have the same address while it is here, and
// comparing address and length is enough to recognise one.
var (
	kept     [keptTexts]atomic.Pointer[runeIndex]
	keptNext atomic.Uint32
)

func indexOf(s string) *runeIndex {
	at := uintptr(unsafe.Pointer(unsafe.StringData(s)))
	for i := range kept {
		x := kept[i].Load()
		if x == nil {
			continue
		}
		from := uintptr(unsafe.Pointer(unsafe.StringData(x.s)))
		if at == from && len(s) == len(x.s) {
			return x
		}
		// A piece of an ASCII text is ASCII: this is the "take the rest" loop.
		if x.ascii && at >= from && at+uintptr(len(s)) <= from+uintptr(len(x.s)) {
			return x
		}
	}
	x := newRuneIndex(s, true)
	kept[(keptNext.Add(1)-1)%keptTexts].Store(x)
	return x
}

func newRuneIndex(s string, withStarts bool) *runeIndex {
	x := &runeIndex{s: s, ascii: true, valid: true}
	for i := 0; i < len(s); i++ {
		if s[i] >= utf8.RuneSelf {
			x.ascii = false
			break
		}
	}
	if x.ascii {
		return x
	}
	if x.valid = utf8.ValidString(s); !x.valid || !withStarts {
		return x
	}
	x.starts = make([]int, 0, len(s)/runeStride+1)
	n := 0
	for i := range s {
		if n%runeStride == 0 {
			x.starts = append(x.starts, i)
		}
		n++
	}
	return x
}

// offset is the byte offset of rune n, or len(s) when s is shorter. The caller
// knows that rune `rune` starts at byte `pos`, and that rune <= n.
func (x *runeIndex) offset(s string, pos, rune, n int) int {
	if k := n / runeStride; len(x.starts) > 0 && k*runeStride > rune {
		if k >= len(x.starts) {
			k = len(x.starts) - 1
		}
		if k*runeStride > rune {
			pos, rune = x.starts[k], k*runeStride
		}
	}
	for rune < n && pos < len(s) {
		_, size := utf8.DecodeRuneInString(s[pos:])
		pos += size
		rune++
	}
	return pos
}
