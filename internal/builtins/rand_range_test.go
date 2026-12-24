package builtins

import (
	"errors"
	"math"
	"slices"
	"testing"

	"github.com/sunholo-data/ailang/internal/effects"
	"github.com/sunholo-data/ailang/internal/eval"
)

// drawInts seeds the os and the seeded source with 42 and draws from [min, max].
func drawInts(t *testing.T, mode string, min, max, n int) []int {
	t.Helper()
	ctx := randCtx()
	SetRandSeed(42)
	ctx.SetSeededModeSeed(42)
	ctx.PushRandMode(mode)
	out := make([]int, n)
	for i := range out {
		v, err := randIntImpl(ctx, intArgs(min, max))
		if err != nil {
			t.Fatal(err)
		}
		out[i] = v.(*eval.IntValue).Value
	}
	return out
}

// The numbers a seed gives, recorded before ranges over MaxInt numbers worked.
// Programs replay with them.
func TestRandIntKeepsItsSequences(t *testing.T) {
	for _, tc := range []struct {
		min, max int
		want     []int
	}{
		{1, 6, []int{6, 6, 3, 1, 2, 2}},
		{0, math.MaxInt - 1, []int{3440579354231278675, 608747136543856411, 5571782338101878760, 1926012586526624009, 404153945743547657, 3534334367214237261}},
		{math.MinInt, -2, []int{-5782792682623497133, -8614624900310919397, -3651589698752897048, -7297359450328151799, -8819218091111228151, -5689037669640538547}},
	} {
		for _, mode := range []string{"os", "seeded"} {
			if got := drawInts(t, mode, tc.min, tc.max, 6); !slices.Equal(got, tc.want) {
				t.Errorf("%s [%d, %d]: %#v, want %#v", mode, tc.min, tc.max, got, tc.want)
			}
		}
	}
}

// Ranges of more than MaxInt numbers panicked: their size does not fit an int.
func TestRandIntInWideRanges(t *testing.T) {
	for _, r := range [][2]int{
		{0, math.MaxInt},
		{math.MaxInt, 0},
		{math.MinInt, -1},
		{-1, math.MaxInt},
		{math.MinInt, 0},
		{math.MinInt + 1, math.MaxInt},
		{math.MinInt, math.MaxInt},
	} {
		lo, hi := min(r[0], r[1]), max(r[0], r[1])
		for _, mode := range []string{"os", "seeded", "crypto"} {
			got := drawInts(t, mode, r[0], r[1], 400)
			quarters := map[uint64]bool{} // which 2^62 numbers of the range, from lo
			for _, v := range got {
				if v < lo || v > hi {
					t.Fatalf("%s: %d is not in [%d, %d]", mode, v, lo, hi)
				}
				quarters[(uint64(v)-uint64(lo))>>62] = true
			}
			last := uint64(hi) - uint64(lo)
			for q := range uint64(4) {
				if q<<62|(1<<62-1) <= last && !quarters[q] {
					t.Errorf("%s: 400 draws from [%d, %d] miss part %d", mode, lo, hi, q)
				}
			}
			if mode != "crypto" && !slices.Equal(got, drawInts(t, mode, r[0], r[1], 400)) {
				t.Errorf("%s: one seed gave two sequences in [%d, %d]", mode, lo, hi)
			}
		}
	}
}

func TestRandIntInAWideRangeNeedsASeed(t *testing.T) {
	ctx := effects.NewEffContext(nil)
	ctx.Grant(effects.NewCapability("Rand"))
	ctx.PushRandMode("seeded")
	if ctx.SeedProvided() {
		t.Skip("AILANG_SEED is set")
	}
	_, err := randIntImpl(ctx, intArgs(0, math.MaxInt))
	var want *effects.SeededModeError
	if !errors.As(err, &want) {
		t.Errorf("got %v", err)
	}
}
