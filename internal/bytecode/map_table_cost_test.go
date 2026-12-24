package bytecode

import (
	"fmt"
	"runtime"
	"strings"
	"testing"
)

// What a map may cost, in bytes and in entries moved. Never in time.

func liveBytes() int64 {
	runtime.GC()
	runtime.GC() // the first one may leave what it was still marking
	var s runtime.MemStats
	runtime.ReadMemStats(&s)
	return int64(s.HeapAlloc)
}

// TST-FASTMAP-04: replacing a value does not copy the map.
func TestReplaceAllocatesLittle(t *testing.T) {
	const n, k = 5000, 10_000
	m := builtMap(t, n)
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	for i := 0; i < k; i++ {
		m = with(t, m, NewInt(int64(i*7919%n)), Unit())
	}
	runtime.ReadMemStats(&after)
	each := (after.TotalAlloc - before.TotalAlloc) / k
	t.Logf("%d bytes for each", each)
	if each > 350 {
		t.Errorf("replacing a value allocated %d bytes, want at most 350", each)
	}
	runtime.KeepAlive(m)
}

// TST-FASTMAP-05.
func TestLookupAllocatesNothing(t *testing.T) {
	for name, key := range modelKeys {
		m := NewMap(nil).AsMap()
		for i := 0; i < 100; i += 2 {
			m = with(t, m, key(i+4), Unit()) // from 4, so that only one zero is a key
		}
		for _, k := range []Value{key(8), key(9_999)} {
			if got := testing.AllocsPerRun(100, func() {
				if _, _, err := m.Lookup(k); err != nil {
					t.Fatal(err)
				}
			}); got != 0 {
				t.Errorf("%s: a lookup of %v made %v allocations", name, k, got)
			}
		}
	}
}

// TST-FASTMAP-06: a held version keeps one table alive, not all that follow.
func TestHeldVersionKeepsOneTable(t *testing.T) {
	const n = 5000
	start := liveBytes()
	first := builtMap(t, n)
	table := liveBytes() - start
	m := first
	for i := 0; i < 100_000; i++ {
		m = with(t, m, NewInt(int64(i%n)), Unit())
	}
	live := liveBytes() - start
	t.Logf("%d bytes for the table, %d at the end", table, live)
	if live > 4*table {
		t.Errorf("%d bytes are alive, want at most 4 times %d", live, table)
	}
	runtime.KeepAlive(first)
	runtime.KeepAlive(m)
}

// TST-FASTMAP-07: the same with values of 1 MB.
func TestHeldVersionKeepsFewLargeValues(t *testing.T) {
	const n, size = 20, 1 << 20
	large := func() Value { return NewString(strings.Repeat("x", size)) }
	start := liveBytes()
	first := NewMap(nil).AsMap()
	for i := 0; i < n; i++ {
		first = with(t, first, NewInt(int64(i)), large())
	}
	m := first
	for i := 0; i < 10*n; i++ {
		m = with(t, m, NewInt(int64(i%n)), large())
	}
	over := liveBytes() - start - 2*n*size // the values of the first and the last version
	t.Logf("%d MB more than the live values", over>>20)
	if over > 16<<20 {
		t.Errorf("%d MB more than the live values are kept, want at most 16", over>>20)
	}
	runtime.KeepAlive(first)
	runtime.KeepAlive(m)
}

// TST-FASTMAP-14: no way to use a map moves more than a constant number of
// entries for each update. Each case is an attack on that bound.
func TestEntriesMovedAreBounded(t *testing.T) {
	const n, k = 20_000, 20_000
	updates := 0
	ins := func(m *MapObj, key int, v Value) *MapObj {
		updates++
		return with(t, m, NewInt(int64(key)), v)
	}
	del := func(m *MapObj, key int) *MapObj {
		updates++
		return without(t, m, NewInt(int64(key)))
	}
	one, large := NewInt(1), NewString(strings.Repeat("x", 1<<20))
	cases := []struct {
		name string
		each int // allowed for each update of a map under 32 entries
		run  func(m *MapObj)
	}{
		{"both zeros in turn", 0, func(m *MapObj) {
			for i := 0; i < k; i++ {
				updates++
				m = with(t, m, zeroKey(i%2), one)
			}
		}},
		{"one large string replaced", 0, func(m *MapObj) {
			for i := 0; i < k; i++ {
				m = ins(m, 1, large)
			}
		}},
		{"always from the first version", 0, func(m *MapObj) {
			for i := 0; i < k; i++ {
				ins(m, i, one)
			}
		}},
		{"from the version where the table is full", 0, func(m *MapObj) {
			for i := 0; i < k/2; i++ {
				ins(m, -1-i, one)
			}
			for i := 0; i < n; i++ {
				m = ins(m, i, one)
			}
			for i := 0; i < k/2; i++ {
				ins(m, i, one)
			}
		}},
		{"from the version where the table is worn", 0, func(m *MapObj) {
			for i := 0; i < n/2; i++ {
				m = ins(m, i, one)
			}
			for i := 0; i < k; i++ {
				ins(m, i, one)
			}
		}},
		{"all versions kept, changed in turn", 0, func(m *MapObj) {
			kept := []*MapObj{m}
			for i := 0; i < k; i++ {
				kept = append(kept, ins(kept[i*7919%len(kept)], i%(2*n), one))
			}
		}},
		{"all versions kept, read in turn", 0, func(m *MapObj) {
			kept := []*MapObj{m}
			for i := 0; i < k; i++ {
				m = ins(m, i%(2*n), one)
				kept = append(kept, m)
			}
			for i := range kept {
				if _, ok, _ := kept[i*7919%len(kept)].Lookup(NewInt(3)); !ok {
					t.Fatal("3 is gone")
				}
			}
		}},
		{"an old version every few updates", 0, func(m *MapObj) {
			for i := 0; i < k; i++ {
				next := ins(m, i%n, one)
				if i%50 == 0 {
					next = ins(m, i%n, one)
				}
				m = next
			}
		}},
		{"one version of each table kept, all changed", 0, func(m *MapObj) {
			var kept []*MapObj
			for r := 0; r < 5; r++ {
				kept = append(kept, m)
				for i := 0; i < n+1; i++ {
					m = ins(m, i%n, one)
				}
			}
			for r := 0; r < 3; r++ {
				for _, old := range kept {
					ins(old, r, one)
					m = ins(m, r, one)
				}
			}
		}},
		{"new keys in and old keys out", 0, func(m *MapObj) {
			for i := 0; i < k; i++ {
				m = ins(del(m, i), n+i, one)
			}
		}},
		{"emptied, then one version changed again and again", 80, func(m *MapObj) {
			for i := 5; i < n; i++ {
				m = del(m, i)
			}
			for i := 0; i < k; i++ {
				ins(m, i, one)
			}
		}},
		{"many tables from one small one", 80, func(*MapObj) {
			m := builtMap(t, smallMap)
			for i := 0; i < k; i++ {
				next := ins(m, -i, one)
				for j := 0; j < 5; j++ {
					next = ins(next, -i-j, one)
				}
			}
		}},
	}
	for _, c := range cases {
		m := builtMap(t, n)
		mapWork.moved.Store(0)
		updates = 0
		c.run(m)
		moved := int(mapWork.moved.Load())
		t.Logf("%-50s %7d updates, %8d entries moved", c.name, updates, moved)
		if limit := c.each*updates + 5*(updates+n); moved > limit {
			t.Errorf("%s: %d entries moved in %d updates, want at most %d", c.name, moved, updates, limit)
		}
	}
}

// TST-FASTMAP-14: a program keeps every version and changes old ones, the newest
// first. Each call replays only the changes up to the version that left before.
func TestOldVersionsReplayEachChangeOnce(t *testing.T) {
	const n, k = 200_000, 90_000
	evenly := func(gap int) (at []int) {
		for v := k - gap; v >= 0; v -= gap {
			at = append(at, v)
		}
		return at
	}
	for name, at := range map[string][]int{
		"quorum round 2": {85_000, 80_000, 60_000, 40_000, 20_000, 0},
		"every 5,000":    evenly(5000),
		"every 1,000":    evenly(1000),
	} {
		t.Run(name, func(t *testing.T) {
			m := with(t, builtMap(t, n), NewInt(n), Unit()) // the next table has room
			kept := make([]*MapObj, 0, k)
			for i := 0; i < k; i++ {
				kept = append(kept, m)
				m = with(t, m, NewInt(int64(i)), Unit())
			}
			if kept[0].t.Load() != m.t.Load() {
				t.Fatal("the versions are not in one table")
			}
			change := func(m *MapObj) (trees, replayed int64) {
				mapWork.trees.Store(0)
				mapWork.replayed.Store(0)
				with(t, m, NewInt(n+1), Unit())
				return mapWork.trees.Load(), mapWork.replayed.Load()
			}
			trees, replayed := change(kept[at[0]])
			if trees != 1 || replayed != 0 {
				t.Fatalf("the first old version built %d trees and replayed %d changes", trees, replayed)
			}
			for i, v := range at[1:] {
				trees, replayed := change(kept[v])
				if gap := int64(at[i] - v); trees != 0 || replayed != gap {
					t.Fatalf("version %d built %d trees and replayed %d changes, want 0 and %d", v, trees, replayed, gap)
				}
			}
			if trees, replayed := change(m); trees != 1 || replayed != 0 {
				t.Fatalf("the newest version built %d trees and replayed %d changes", trees, replayed)
			}
		})
	}
}

// TST-FASTMAP-14: after a family gave up, nothing is moved for its newest version.
func TestNothingMovesAfterGivingUp(t *testing.T) {
	const n = 2000
	m := builtMap(t, n)
	kept := []*MapObj{m}
	for i := 0; i < 2; i++ {
		m = with(t, m, NewInt(0), NewInt(int64(-i)))
		kept = append(kept, m)
	}
	m = with(t, m, NewInt(1), Unit())
	with(t, kept[1], NewInt(1), Unit())
	with(t, kept[0], NewInt(1), Unit())
	m = with(t, m, NewInt(1), Unit())
	mapWork.moved.Store(0)
	for i := 0; i < 5*n; i++ {
		m = with(t, m, NewInt(int64(i%(2*n))), Unit())
	}
	if got := mapWork.moved.Load(); got != 0 {
		t.Errorf("%d entries moved after the family gave up", got)
	}
}

func BenchmarkMap(b *testing.B) {
	for _, n := range []int{6, 5000, 200_000} {
		keys := make([]Value, n)
		for i := range keys {
			keys[i] = NewInt(int64(i))
		}
		b.Run(fmt.Sprintf("replace/%d", n), func(b *testing.B) {
			m := builtMap(b, n)
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				m = with(b, m, keys[i%n], keys[0])
			}
		})
		b.Run(fmt.Sprintf("lookup/%d", n), func(b *testing.B) {
			m := builtMap(b, n)
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				if _, ok, _ := m.Lookup(keys[i%n]); !ok {
					b.Fatal("lost a key")
				}
			}
		})
	}
}
