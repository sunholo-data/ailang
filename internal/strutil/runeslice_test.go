package strutil

import (
	"math/rand"
	"strings"
	"sync"
	"testing"
	"time"
)

// reference is the definition RuneSlice must agree with.
func reference(s string, start, end int) string {
	r := []rune(s)
	if start < 0 {
		start = 0
	}
	if end > len(r) {
		end = len(r)
	}
	if start >= end {
		return ""
	}
	return string(r[start:end])
}

func texts() map[string]string {
	return map[string]string{
		"empty":         "",
		"short ascii":   "hello",
		"short unicode": "h±llo 世界 🙂",
		"short invalid": "a\xffb\xe4\xb8",
		"long ascii":    strings.Repeat("abcdefghi1", 90),
		"long unicode":  strings.Repeat("abc±世🙂g1", 90),
		"late unicode":  strings.Repeat("a", 700) + "±" + strings.Repeat("b", 700),
		"long invalid":  strings.Repeat("abc±\xffg", 90),
		"replacement":   strings.Repeat("a\uFFFDb", 200),
	}
}

func TestRuneSliceMatchesTheDefinition(t *testing.T) {
	rng := rand.New(rand.NewSource(1))
	for name, s := range texts() {
		n := len([]rune(s))
		edges := []int{-5, -1, 0, 1, 63, 64, 65, 127, 128, n - 1, n, n + 1, len(s), len(s) + 9}
		for _, a := range edges {
			for _, b := range edges {
				if got, want := RuneSlice(s, a, b), reference(s, a, b); got != want {
					t.Fatalf("%s [%d,%d): got %q, want %q", name, a, b, got, want)
				}
			}
		}
		for i := 0; i < 2000; i++ {
			a, b := rng.Intn(n+20)-10, rng.Intn(n+20)-10
			if got, want := RuneSlice(s, a, b), reference(s, a, b); got != want {
				t.Fatalf("%s [%d,%d): got %q, want %q", name, a, b, got, want)
			}
		}
	}
}

// Pieces of a remembered text start at other addresses or have other lengths.
func TestRuneSliceOfAPiece(t *testing.T) {
	for name, s := range texts() {
		for rest := s; len(rest) > 0; rest = rest[1:] {
			RuneSlice(s, 3, 9)
			if got, want := RuneSlice(rest, 2, 70), reference(rest, 2, 70); got != want {
				t.Fatalf("%s, %d bytes left: got %q, want %q", name, len(rest), got, want)
			}
		}
		for n := len(s); n > 0; n -= 7 {
			RuneSlice(s, 3, 9)
			if got, want := RuneSlice(s[:n], 60, n+1), reference(s[:n], 60, n+1); got != want {
				t.Fatalf("%s, first %d bytes: got %q, want %q", name, n, got, want)
			}
		}
	}
}

func TestRuneSliceFromManyGoroutines(t *testing.T) {
	var wg sync.WaitGroup
	for g := 0; g < 8; g++ {
		wg.Add(1)
		go func(g int) {
			defer wg.Done()
			s := strings.Repeat("x±y", 300+g)
			for i := 0; i < 900; i++ {
				if got, want := RuneSlice(s, i, i+1), string([]rune("x±y")[i%3]); got != want {
					t.Errorf("goroutine %d, rune %d: got %q, want %q", g, i, got, want)
					return
				}
			}
		}(g)
	}
	wg.Wait()
}

// A quadratic scan of these texts takes minutes, a linear one milliseconds.
func TestRuneSliceScanIsLinear(t *testing.T) {
	for name, unit := range map[string]string{"ascii": "abcdefghi1", "unicode": "abcdefgh±1"} {
		s := strings.Repeat(unit, 100_000)
		began := time.Now()
		for i := 0; i < 1_000_000; i++ {
			RuneSlice(s, i, i+1)
		}
		if took := time.Since(began); took > 10*time.Second {
			t.Errorf("%s: one pass over 1,000,000 characters took %s", name, took)
		}
	}
	began := time.Now()
	for s := strings.Repeat("abcdefghi1", 30_000); s != ""; s = RuneSlice(s, 1, len(s)) {
	}
	if took := time.Since(began); took > 10*time.Second {
		t.Errorf("taking the rest of 300,000 characters took %s", took)
	}
}
