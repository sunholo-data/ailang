package pcoll

import (
	"slices"
	"strings"
)

// FromEntries builds a balanced Map from entries in any order. When a key
// repeats, its last entry wins. It sorts and overwrites es, which the caller
// must not use again, and allocates one node per key.
func FromEntries[V any](es []Entry[V]) Map[V] {
	byKey := func(a, b Entry[V]) int { return strings.Compare(a.Key, b.Key) }
	if !slices.IsSortedFunc(es, byKey) {
		slices.SortStableFunc(es, byKey) // stable: equal keys stay in list order
	}
	n := 0
	for i, e := range es {
		if i+1 < len(es) && es[i+1].Key == e.Key {
			continue
		}
		es[n] = e
		n++
	}
	return Map[V]{root: buildBalanced(es[:n]), size: n}
}

func buildBalanced[V any](es []Entry[V]) *mapNode[V] {
	if len(es) == 0 {
		return nil
	}
	mid := len(es) / 2
	return newMapNode(es[mid].Key, es[mid].Val, buildBalanced(es[:mid]), buildBalanced(es[mid+1:]))
}
