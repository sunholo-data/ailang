package strutil

import (
	"strings"
	"sync"
	"testing"
)

func referenceSliceRunes(s string, start, end int) string {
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

func TestSliceRunes_MatchesReference(t *testing.T) {
	samples := []string{
		"",
		"hello",
		"caf\xc3\xa9",
		"a\u4e2d\U0001f600b",
		strings.Repeat("abcdefghi1", 100),      // >64 bytes ASCII
		strings.Repeat("abcdefgh\u00b11", 100), // >64 bytes mixed UTF-8
		strings.Repeat("\u4e2d\u6587\U0001f680", 40),
		"bad\xffutf8\xfeend",
		strings.Repeat("ok", 40) + "\xff" + strings.Repeat("ok", 40),
	}
	indices := []int{-5, -1, 0, 1, 2, 5, 63, 64, 65, 127, 128, 129, 500, 2000}

	for _, s := range samples {
		for _, start := range indices {
			for _, end := range indices {
				got := SliceRunes(s, start, end)
				want := referenceSliceRunes(s, start, end)
				if got != want {
					t.Fatalf("SliceRunes(len=%d, %d, %d) = %q, want %q", len(s), start, end, got, want)
				}
			}
		}
	}
}

func TestSliceRunes_ScanLinearAndConcurrent(t *testing.T) {
	ascii := strings.Repeat("abcdefghi1", 8000)        // 80k runes
	unicode := strings.Repeat("abcdefgh\u00b11", 8000) // 80k runes

	var wg sync.WaitGroup
	for _, tc := range []struct {
		name string
		s    string
	}{
		{"ascii", ascii},
		{"unicode", unicode},
	} {
		s := tc.s
		wg.Add(2)
		for g := 0; g < 2; g++ {
			go func() {
				defer wg.Done()
				hits := 0
				n := len([]rune(s))
				for i := 0; i < n; i++ {
					if SliceRunes(s, i, i+1) == "1" {
						hits++
					}
				}
				if hits != 8000 {
					t.Errorf("%s: got %d hits, want 8000", tc.name, hits)
				}
			}()
		}
	}
	wg.Wait()
}
