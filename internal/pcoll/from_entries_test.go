package pcoll

import (
	"fmt"
	"math/rand"
	"testing"
)

// TST-MAPCOST-03: the sorted build equals inserting one at a time.
func TestFromEntriesMatchesInserts(t *testing.T) {
	r := rand.New(rand.NewSource(1))
	for _, n := range []int{0, 1, 2, 3, 7, 8, 100, 1000} {
		for _, keys := range []int{1, n/3 + 1, 10*n + 1} { // many, some and few repeats
			var es []Entry[int]
			var want Map[int]
			for i := 0; i < n; i++ {
				k := fmt.Sprint(r.Intn(keys))
				es = append(es, Entry[int]{Key: k, Val: i})
				want = want.Set(k, i)
			}
			got := FromEntries(es)
			checkAVLInvariants(t, got)
			if !got.Equal(want, func(a, b int) bool { return a == b }) {
				t.Errorf("%d entries over %d keys differ from inserting them", n, keys)
			}
		}
	}
}

// Entries already in order, as when a map crosses engines, are not sorted again
// but still lose their earlier duplicates.
func TestFromEntriesSortedWithDuplicates(t *testing.T) {
	m := FromEntries([]Entry[int]{{"a", 1}, {"a", 2}, {"b", 3}, {"b", 4}, {"b", 5}})
	a, _ := m.Get("a")
	b, _ := m.Get("b")
	if m.Len() != 2 || a != 2 || b != 5 {
		t.Errorf("len %d, a=%d, b=%d; want 2, 2, 5", m.Len(), a, b)
	}
}
