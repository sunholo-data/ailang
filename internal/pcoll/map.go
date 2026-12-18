package pcoll

import "sort"

// Map is a persistent, immutable ordered map keyed by canonical string keys.
//
// Backed by a persistent AVL tree: Lookup, Set, and Delete are O(log n) and
// share unchanged subtrees across versions without mutating any existing node.
// In-order iteration (ForEach, Keys) visits entries in ascending canonical key
// order in O(n) time without sorting.
//
// The zero value of Map[V] is a valid empty map.
type Map[V any] struct {
	root *mapNode[V]
	size int
}

type mapNode[V any] struct {
	key    string
	val    V
	left   *mapNode[V]
	right  *mapNode[V]
	height int8
}

// Entry is a key-value pair for bulk map construction.
type Entry[V any] struct {
	Key string
	Val V
}

// Len returns the number of entries in the map in O(1) time.
func (m Map[V]) Len() int {
	return m.size
}

// Get looks up key in O(log n) time with zero allocations.
func (m Map[V]) Get(key string) (V, bool) {
	cur := m.root
	for cur != nil {
		if key < cur.key {
			cur = cur.left
		} else if key > cur.key {
			cur = cur.right
		} else {
			return cur.val, true
		}
	}
	var zero V
	return zero, false
}

// Set returns a new Map with key mapped to val. The receiver is never mutated.
// Runs in O(log n) time and allocates O(log n) nodes along the updated path.
func (m Map[V]) Set(key string, val V) Map[V] {
	root, inserted := avlSet(m.root, key, val)
	size := m.size
	if inserted {
		size++
	}
	return Map[V]{root: root, size: size}
}

// Delete returns a new Map without key and reports whether key was present.
// If key is absent, the receiver is returned unchanged with zero allocations.
func (m Map[V]) Delete(key string) (Map[V], bool) {
	if m.root == nil {
		return m, false
	}
	root, removed := avlDelete(m.root, key)
	if !removed {
		return m, false
	}
	return Map[V]{root: root, size: m.size - 1}, true
}

// ForEach calls fn for every entry in ascending canonical key order.
// Iteration stops early if fn returns false.
func (m Map[V]) ForEach(fn func(key string, val V) bool) {
	avlForEach(m.root, fn)
}

// Keys returns all canonical keys in ascending sorted order in O(n) time.
func (m Map[V]) Keys() []string {
	if m.size == 0 {
		return nil
	}
	keys := make([]string, 0, m.size)
	avlForEach(m.root, func(k string, _ V) bool {
		keys = append(keys, k)
		return true
	})
	return keys
}

// Equal reports whether m and other have identical keys and values equal under
// eq. Runs in O(n) time via lockstep in-order iteration. Does NOT short-circuit
// on pointer identity so caller-defined non-reflexive equality (e.g. NaN != NaN)
// is always respected.
func (m Map[V]) Equal(other Map[V], eq func(a, b V) bool) bool {
	if m.size != other.size {
		return false
	}
	if m.size == 0 {
		return true
	}
	var it1, it2 mapIter[V]
	it1.pushLeft(m.root)
	it2.pushLeft(other.root)
	for {
		n1 := it1.next()
		n2 := it2.next()
		if n1 == nil || n2 == nil {
			return n1 == nil && n2 == nil
		}
		if n1.key != n2.key || !eq(n1.val, n2.val) {
			return false
		}
	}
}

// FromGoMap builds a perfectly balanced Map from a Go map in O(n log n) time
// with exactly one node allocation per entry.
func FromGoMap[V any](entries map[string]V) Map[V] {
	n := len(entries)
	if n == 0 {
		return Map[V]{}
	}
	keys := make([]string, 0, n)
	for k := range entries {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	root := buildBalancedFromGoMap(keys, entries, 0, n)
	return Map[V]{root: root, size: n}
}

func buildBalancedFromGoMap[V any](keys []string, entries map[string]V, lo, hi int) *mapNode[V] {
	if lo >= hi {
		return nil
	}
	mid := lo + (hi-lo)/2
	left := buildBalancedFromGoMap(keys, entries, lo, mid)
	right := buildBalancedFromGoMap(keys, entries, mid+1, hi)
	k := keys[mid]
	return newMapNode(k, entries[k], left, right)
}

// --- AVL internals -----------------------------------------------------------

func nodeHeight[V any](n *mapNode[V]) int8 {
	if n == nil {
		return 0
	}
	return n.height
}

func newMapNode[V any](key string, val V, left, right *mapNode[V]) *mapNode[V] {
	lh := nodeHeight(left)
	rh := nodeHeight(right)
	h := lh
	if rh > h {
		h = rh
	}
	return &mapNode[V]{
		key:    key,
		val:    val,
		left:   left,
		right:  right,
		height: h + 1,
	}
}

func balance[V any](key string, val V, left, right *mapNode[V]) *mapNode[V] {
	bf := int(nodeHeight(left)) - int(nodeHeight(right))
	if bf > 1 {
		if nodeHeight(left.left) < nodeHeight(left.right) {
			lr := left.right
			return newMapNode(
				lr.key, lr.val,
				newMapNode(left.key, left.val, left.left, lr.left),
				newMapNode(key, val, lr.right, right),
			)
		}
		return newMapNode(
			left.key, left.val,
			left.left,
			newMapNode(key, val, left.right, right),
		)
	}
	if bf < -1 {
		if nodeHeight(right.right) < nodeHeight(right.left) {
			rl := right.left
			return newMapNode(
				rl.key, rl.val,
				newMapNode(key, val, left, rl.left),
				newMapNode(right.key, right.val, rl.right, right.right),
			)
		}
		return newMapNode(
			right.key, right.val,
			newMapNode(key, val, left, right.left),
			right.right,
		)
	}
	return newMapNode(key, val, left, right)
}

func avlSet[V any](n *mapNode[V], key string, val V) (*mapNode[V], bool) {
	if n == nil {
		return &mapNode[V]{key: key, val: val, height: 1}, true
	}
	if key < n.key {
		newLeft, inserted := avlSet(n.left, key, val)
		return balance(n.key, n.val, newLeft, n.right), inserted
	}
	if key > n.key {
		newRight, inserted := avlSet(n.right, key, val)
		return balance(n.key, n.val, n.left, newRight), inserted
	}
	return &mapNode[V]{
		key:    key,
		val:    val,
		left:   n.left,
		right:  n.right,
		height: n.height,
	}, false
}

func avlDelete[V any](n *mapNode[V], key string) (*mapNode[V], bool) {
	if n == nil {
		return nil, false
	}
	if key < n.key {
		newLeft, removed := avlDelete(n.left, key)
		if !removed {
			return n, false
		}
		return balance(n.key, n.val, newLeft, n.right), true
	}
	if key > n.key {
		newRight, removed := avlDelete(n.right, key)
		if !removed {
			return n, false
		}
		return balance(n.key, n.val, n.left, newRight), true
	}
	// Found node to delete.
	if n.left == nil {
		return n.right, true
	}
	if n.right == nil {
		return n.left, true
	}
	minNode, newRight := avlPopMin(n.right)
	return balance(minNode.key, minNode.val, n.left, newRight), true
}

func avlPopMin[V any](n *mapNode[V]) (*mapNode[V], *mapNode[V]) {
	if n.left == nil {
		return n, n.right
	}
	minNode, newLeft := avlPopMin(n.left)
	return minNode, balance(n.key, n.val, newLeft, n.right)
}

func avlForEach[V any](n *mapNode[V], fn func(key string, val V) bool) bool {
	if n == nil {
		return true
	}
	if !avlForEach(n.left, fn) {
		return false
	}
	if !fn(n.key, n.val) {
		return false
	}
	return avlForEach(n.right, fn)
}

// mapIter is a zero-allocation stack-based in-order iterator (max AVL height
// for 2^63 nodes is < 92, and in practice < 64 for up to 2^44 nodes).
type mapIter[V any] struct {
	stack [64]*mapNode[V]
	top   int
}

func (it *mapIter[V]) pushLeft(n *mapNode[V]) {
	for n != nil {
		it.stack[it.top] = n
		it.top++
		n = n.left
	}
}

func (it *mapIter[V]) next() *mapNode[V] {
	if it.top == 0 {
		return nil
	}
	it.top--
	n := it.stack[it.top]
	if n.right != nil {
		it.pushLeft(n.right)
	}
	return n
}
