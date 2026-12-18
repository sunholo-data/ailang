package pcoll

import (
	"fmt"
	"math"
	"testing"
	"time"
)

func checkAVLInvariants[V any](t *testing.T, m Map[V]) {
	t.Helper()
	var count int
	var prev string
	hasPrev := false
	var walk func(n *mapNode[V]) int8
	walk = func(n *mapNode[V]) int8 {
		if n == nil {
			return 0
		}
		lh := walk(n.left)
		if hasPrev && !(prev < n.key) {
			t.Fatalf("BST order violated: %q >= %q", prev, n.key)
		}
		prev = n.key
		hasPrev = true
		count++
		rh := walk(n.right)
		bf := int(lh) - int(rh)
		if bf < -1 || bf > 1 {
			t.Fatalf("AVL balance violated at %q: lh=%d rh=%d", n.key, lh, rh)
		}
		wantH := lh
		if rh > wantH {
			wantH = rh
		}
		wantH++
		if n.height != wantH {
			t.Fatalf("height mismatch at %q: got %d, want %d", n.key, n.height, wantH)
		}
		return wantH
	}
	walk(m.root)
	if count != m.size {
		t.Fatalf("size mismatch: field=%d, actual=%d", m.size, count)
	}
}

func TestMapBasicAndInvariants(t *testing.T) {
	var m Map[int]
	checkAVLInvariants(t, m)
	if m.Len() != 0 {
		t.Fatalf("empty len = %d", m.Len())
	}
	if _, ok := m.Get("a"); ok {
		t.Fatalf("unexpected hit on empty map")
	}

	// Insert ascending, descending, and interleaved keys to trigger all 4 rotation cases.
	for i := 0; i < 200; i++ {
		k := fmt.Sprintf("k%04d", (i*73)%200)
		m = m.Set(k, i)
		checkAVLInvariants(t, m)
	}
	if m.Len() != 200 {
		t.Fatalf("len = %d, want 200", m.Len())
	}

	// Overwrite existing keys without changing size.
	for i := 0; i < 50; i++ {
		k := fmt.Sprintf("k%04d", i)
		m = m.Set(k, 1000+i)
		checkAVLInvariants(t, m)
	}
	if m.Len() != 200 {
		t.Fatalf("len after overwrite = %d, want 200", m.Len())
	}
	if v, ok := m.Get("k0007"); !ok || v != 1007 {
		t.Fatalf("Get(k0007) = (%d, %v), want (1007, true)", v, ok)
	}

	// Delete nonexistent key.
	if m2, removed := m.Delete("missing"); removed || m2.root != m.root {
		t.Fatalf("Delete(missing) should return unchanged map")
	}

	// Delete every key in pseudo-random order.
	for i := 0; i < 200; i++ {
		k := fmt.Sprintf("k%04d", (i*37)%200)
		var removed bool
		m, removed = m.Delete(k)
		if !removed {
			t.Fatalf("Delete(%q) returned false", k)
		}
		checkAVLInvariants(t, m)
	}
	if m.Len() != 0 {
		t.Fatalf("len after deleting all = %d", m.Len())
	}
}

func TestMapPersistenceBranching(t *testing.T) {
	var base Map[int]
	for i := 0; i < 100; i++ {
		base = base.Set(fmt.Sprintf("k%03d", i), i)
	}

	branchA := base.Set("k050", 9999).Set("onlyA", 1)
	branchB := base.Set("k050", -1).Set("onlyB", 2)
	branchC, removed := base.Delete("k050")
	if !removed {
		t.Fatalf("expected k050 removed")
	}

	checkAVLInvariants(t, base)
	checkAVLInvariants(t, branchA)
	checkAVLInvariants(t, branchB)
	checkAVLInvariants(t, branchC)

	if v, _ := base.Get("k050"); v != 50 {
		t.Fatalf("base mutated: k050=%d", v)
	}
	if _, ok := base.Get("onlyA"); ok {
		t.Fatalf("base saw onlyA")
	}
	if _, ok := base.Get("onlyB"); ok {
		t.Fatalf("base saw onlyB")
	}
	if v, _ := branchA.Get("k050"); v != 9999 {
		t.Fatalf("branchA k050=%d", v)
	}
	if _, ok := branchA.Get("onlyB"); ok {
		t.Fatalf("branchA saw onlyB")
	}
	if v, _ := branchB.Get("k050"); v != -1 {
		t.Fatalf("branchB k050=%d", v)
	}
	if _, ok := branchB.Get("onlyA"); ok {
		t.Fatalf("branchB saw onlyA")
	}
	if _, ok := branchC.Get("k050"); ok {
		t.Fatalf("branchC still has k050")
	}
	if base.Len() != 100 || branchA.Len() != 101 || branchB.Len() != 101 || branchC.Len() != 99 {
		t.Fatalf("unexpected sizes: base=%d A=%d B=%d C=%d", base.Len(), branchA.Len(), branchB.Len(), branchC.Len())
	}
}

func TestMapEqualRespectsNonReflexiveEq(t *testing.T) {
	var m Map[float64]
	m = m.Set("nan", math.NaN())
	// Must NOT short-circuit m == m to true when eq(NaN, NaN) is false.
	if m.Equal(m, func(a, b float64) bool { return a == b }) {
		t.Fatalf("Equal short-circuited on NaN value")
	}
	m2 := m.Set("nan", 1.5)
	if !m2.Equal(m2, func(a, b float64) bool { return a == b }) {
		t.Fatalf("Equal failed on identical finite float map")
	}
}

func TestMapFromGoMap(t *testing.T) {
	src := make(map[string]int, 500)
	for i := 0; i < 500; i++ {
		src[fmt.Sprintf("i:%d", i)] = i
	}
	m := FromGoMap(src)
	checkAVLInvariants(t, m)
	if m.Len() != 500 {
		t.Fatalf("len = %d, want 500", m.Len())
	}
	keys := m.Keys()
	for i := 1; i < len(keys); i++ {
		if !(keys[i-1] < keys[i]) {
			t.Fatalf("keys not sorted at %d: %q >= %q", i, keys[i-1], keys[i])
		}
	}
}

func TestMapInsert20KPerf(t *testing.T) {
	start := time.Now()
	var m Map[int]
	for i := 0; i < 20000; i++ {
		m = m.Set(fmt.Sprintf("i:%d", i), i)
	}
	elapsed := time.Since(start)
	if m.Len() != 20000 {
		t.Fatalf("len = %d, want 20000", m.Len())
	}
	if elapsed > 500*time.Millisecond {
		t.Fatalf("20k persistent inserts took %v, want < 500ms", elapsed)
	}
	t.Logf("20k persistent AVL inserts: %v", elapsed)
}
