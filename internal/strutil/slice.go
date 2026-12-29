package strutil

import (
	"sync"
	"unicode/utf8"
)

const (
	sliceCacheMinLen = 65
	sliceCacheMaxLen = 16 << 20 // 16 MiB cap so single giant strings don't pin memory
	sliceCacheSlots  = 8
	sliceRuneStride  = 64
)

// sliceIndex is an immutable rune-offset checkpoint index for one string.
// It is created once per repeatedly sliced string and never mutated afterwards.
type sliceIndex struct {
	s           string
	ascii       bool
	validUTF8   bool
	runeLen     int
	checkpoints []int // byte offset at rune index k*sliceRuneStride
}

type sliceCache struct {
	mu       sync.RWMutex
	entries  [sliceCacheSlots]*sliceIndex
	nextSlot int
	seen     [sliceCacheSlots]string
	nextSeen int
}

var globalSliceCache sliceCache

// SliceRunes returns s[start:end] by Unicode rune index with clamping:
// negative start/end clamp to 0, end clamps to rune length, and start >= end
// returns "". Semantics match string([]rune(s)[start:end]) byte-for-byte,
// including U+FFFD replacement for invalid UTF-8 bytes.
//
// Repeated slices on the same string (>64 bytes, <=16 MiB) use a bounded,
// race-free 8-entry checkpoint cache so scanning with substring(s, i, i+1) is
// O(n) rather than O(n^2) for both ASCII and multi-byte UTF-8 strings.
// One-off slices avoid building an index altogether.
func SliceRunes(s string, start, end int) string {
	if start < 0 {
		start = 0
	}
	if end <= 0 || start >= end {
		return ""
	}
	n := len(s)
	if n == 0 {
		return ""
	}
	if n < sliceCacheMinLen || n > sliceCacheMaxLen {
		return sliceDirect(s, start, end)
	}

	if idx := globalSliceCache.lookup(s); idx != nil {
		return sliceWithIndex(idx, start, end)
	}

	// Build an index on the second slice of the same string so one-off slices
	// pay zero full-string scan and zero heap allocation.
	if globalSliceCache.markOrCheckSeen(s) {
		idx := buildSliceIndex(s)
		globalSliceCache.store(idx)
		return sliceWithIndex(idx, start, end)
	}

	return sliceDirect(s, start, end)
}

func (c *sliceCache) lookup(s string) *sliceIndex {
	c.mu.RLock()
	for _, e := range c.entries {
		// Go's string == compares length then backing pointer first, so cache
		// hits on the same immutable string do not scan bytes.
		if e != nil && e.s == s {
			c.mu.RUnlock()
			return e
		}
	}
	c.mu.RUnlock()
	return nil
}

func (c *sliceCache) markOrCheckSeen(s string) bool {
	c.mu.Lock()
	for _, prev := range c.seen {
		if prev == s {
			c.mu.Unlock()
			return true
		}
	}
	c.seen[c.nextSeen] = s
	c.nextSeen = (c.nextSeen + 1) % sliceCacheSlots
	c.mu.Unlock()
	return false
}

func (c *sliceCache) store(idx *sliceIndex) {
	c.mu.Lock()
	c.entries[c.nextSlot] = idx
	c.nextSlot = (c.nextSlot + 1) % sliceCacheSlots
	c.mu.Unlock()
}

func buildSliceIndex(s string) *sliceIndex {
	ascii := true
	validUTF8 := true
	runeIdx := 0
	checkpoints := make([]int, 0, len(s)/sliceRuneStride+1)
	for pos := 0; pos < len(s); {
		if runeIdx%sliceRuneStride == 0 {
			checkpoints = append(checkpoints, pos)
		}
		b := s[pos]
		if b < utf8.RuneSelf {
			pos++
			runeIdx++
			continue
		}
		ascii = false
		r, size := utf8.DecodeRuneInString(s[pos:])
		if r == utf8.RuneError && size == 1 {
			validUTF8 = false
		}
		pos += size
		runeIdx++
	}
	return &sliceIndex{
		s:           s,
		ascii:       ascii,
		validUTF8:   validUTF8,
		runeLen:     runeIdx,
		checkpoints: checkpoints,
	}
}

func sliceWithIndex(idx *sliceIndex, start, end int) string {
	s := idx.s
	if idx.ascii {
		if end > len(s) {
			end = len(s)
		}
		if start >= end {
			return ""
		}
		return s[start:end]
	}
	if !idx.validUTF8 {
		return sliceFallbackRunes(s, start, end)
	}
	if end > idx.runeLen {
		end = idx.runeLen
	}
	if start >= end {
		return ""
	}
	startByte := runeIndexToByte(s, idx.checkpoints, start)
	var endByte int
	switch {
	case end == idx.runeLen:
		// No checkpoint exists at runeLen when it is a multiple of the stride.
		endByte = len(s)
	case end-start <= sliceRuneStride:
		endByte = advanceRunes(s, startByte, end-start)
	default:
		endByte = runeIndexToByte(s, idx.checkpoints, end)
	}
	return s[startByte:endByte]
}

// runeIndexToByte requires target < the string's rune length.
func runeIndexToByte(s string, checkpoints []int, target int) int {
	block := target / sliceRuneStride
	pos := checkpoints[block]
	return advanceRunes(s, pos, target-block*sliceRuneStride)
}

func advanceRunes(s string, pos, count int) int {
	for i := 0; i < count && pos < len(s); i++ {
		if s[pos] < utf8.RuneSelf {
			pos++
			continue
		}
		_, size := utf8.DecodeRuneInString(s[pos:])
		pos += size
	}
	return pos
}

// sliceDirect slices s[start:end] in a single pass up to end with zero
// allocation when UTF-8 is valid; falls back to []rune only if an invalid
// UTF-8 byte is seen so U+FFFD replacement semantics match Go exactly.
func sliceDirect(s string, start, end int) string {
	pos := 0
	runeIdx := 0
	startByte := -1
	for pos < len(s) && runeIdx < end {
		if runeIdx == start {
			startByte = pos
		}
		if s[pos] < utf8.RuneSelf {
			pos++
			runeIdx++
			continue
		}
		r, size := utf8.DecodeRuneInString(s[pos:])
		if r == utf8.RuneError && size == 1 {
			return sliceFallbackRunes(s, start, end)
		}
		pos += size
		runeIdx++
	}
	if startByte < 0 {
		return ""
	}
	return s[startByte:pos]
}

func sliceFallbackRunes(s string, start, end int) string {
	runes := []rune(s)
	n := len(runes)
	if start < 0 {
		start = 0
	}
	if end < 0 {
		end = 0
	}
	if end > n {
		end = n
	}
	if start >= end {
		return ""
	}
	return string(runes[start:end])
}
