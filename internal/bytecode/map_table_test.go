package bytecode

import (
	"fmt"
	"math"
	"math/rand"
	"sort"
	"strings"
	"sync"
	"testing"
)

func hasTable(m *MapObj) bool { return m.t.Load() != nil }

func with(t testing.TB, m *MapObj, k, v Value) *MapObj {
	t.Helper()
	next, err := m.Insert(k, v)
	if err != nil {
		t.Fatal(err)
	}
	return next.AsMap()
}

func without(t testing.TB, m *MapObj, k Value) *MapObj {
	t.Helper()
	next, err := m.Remove(k)
	if err != nil {
		t.Fatal(err)
	}
	return next.AsMap()
}

// builtMap has the ints below n as keys and values, as fromList makes it.
func builtMap(t testing.TB, n int) *MapObj {
	t.Helper()
	b := NewMapBuilder(n)
	for i := 0; i < n; i++ {
		k := NewInt(int64(i))
		if err := b.Put(&k, &k); err != nil {
			t.Fatal(err)
		}
	}
	return b.Done().AsMap()
}

// mapModel says what a map holds: by canonical key, the key as shown and the value.
type mapModel map[string]struct {
	key string
	val int64
}

func (m mapModel) String() string {
	ks := make([]string, 0, len(m))
	for k := range m {
		ks = append(ks, k)
	}
	sort.Strings(ks)
	for i, k := range ks {
		ks[i] = fmt.Sprintf("%s: %d", m[k].key, m[k].val)
	}
	return "Map{" + strings.Join(ks, ", ") + "}"
}

// modelKeys make different keys from different numbers, except the zeros.
var modelKeys = map[string]func(int) Value{
	"int":    func(i int) Value { return NewInt(int64(i*37 - 400)) },
	"string": func(i int) Value { return NewString(strings.Repeat("a", i%4) + fmt.Sprint(i)) },
	"long":   func(i int) Value { return NewString("abcdefg" + fmt.Sprint(i*7919%1000)) },
	"tuple":  func(i int) Value { return NewTuple([]Value{NewInt(int64(i % 7)), NewString(fmt.Sprint(i))}) },
	"float":  func(i int) Value { return NewFloat(float64(i) - 20) },
	"record": func(i int) Value {
		return NewRecord([]RecordField{{"x", NewInt(int64(i % 5))}, {"y", NewInt(int64(i))}})
	},
	"ctor": func(i int) Value {
		return NewADT(edgeType, i%5, NewInt(int64(i)))
	},
	"zeros":        zeroKey,
	"nested zeros": func(i int) Value { return NewTuple([]Value{NewInt(int64(i / 4)), zeroKey(i % 4)}) },
}

func zeroKey(i int) Value { return NewFloat(math.Copysign(float64(i/2), float64(i%2)-0.5)) }

// TST-FASTMAP-01 and -15: every version gives its own answers, shows its own
// keys and stays as it was, whichever versions were changed or read before.
func TestMapVersionsAgainstModel(t *testing.T) {
	kinds := make([]string, 0, len(modelKeys))
	for k := range modelKeys {
		kinds = append(kinds, k)
	}
	sort.Strings(kinds)
	for seed := 0; seed < 450; seed++ {
		r := rand.New(rand.NewSource(int64(seed)))
		kind := kinds[seed%len(kinds)]
		key, span := modelKeys[kind], 1+r.Intn(200)
		back := []int{0, 2, 20}[r.Intn(3)] // percent of the steps that use an old version
		pick := func(n int) int {
			if r.Intn(100) < back {
				return r.Intn(n)
			}
			return n - 1
		}
		maps, models := []*MapObj{NewMap(nil).AsMap()}, []mapModel{{}}
		for i := 0; i < 400; i++ {
			from := pick(len(maps))
			k := key(r.Intn(span))
			model := mapModel{}
			for c, e := range models[from] {
				model[c] = e
			}
			if r.Intn(4) == 0 {
				maps = append(maps, without(t, maps[from], k))
				delete(model, canonicalKey(&k))
			} else {
				maps = append(maps, with(t, maps[from], k, NewInt(int64(i))))
				e := model[canonicalKey(&k)]
				e.key, e.val = k.String(), int64(i)
				model[canonicalKey(&k)] = e
			}
			models = append(models, model)

			at, p := pick(len(maps)), key(r.Intn(span))
			v, ok, err := maps[at].Lookup(p)
			want, has := models[at][canonicalKey(&p)]
			if err != nil || ok != has || ok && v.Int != want.val || maps[at].Len() != len(models[at]) {
				t.Fatalf("%s, seed %d, step %d, version %d: %v is %v %v, want %v %v", kind, seed, i, at, p, v, ok, want, has)
			}
			if r.Intn(40) == 0 {
				at := r.Intn(len(maps))
				if got, want := maps[at].String(), models[at].String(); got != want {
					t.Fatalf("%s, seed %d, step %d, version %d:\n got %s\nwant %s", kind, seed, i, at, got, want)
				}
			}
		}
		for _, at := range r.Perm(len(maps)) {
			if got, want := maps[at].String(), models[at].String(); got != want {
				t.Fatalf("%s, seed %d, version %d:\n got %s\nwant %s", kind, seed, at, got, want)
			}
		}
	}
}

// Two maps are equal when they hold the same, however they were made.
func TestMapEqualityDoesNotSeeTheTable(t *testing.T) {
	eq := func(a, b Value) bool { return a.Equal(b) }
	table := builtMap(t, 40)
	old := builtMap(t, 40)
	for i := 0; i < 2; i++ { // two old versions, so that old gets a tree
		with(t, old, NewInt(100), Unit())
		with(t, old, NewInt(101), Unit())
	}
	if !hasTable(table) || hasTable(old) {
		t.Fatal("want one map of each kind")
	}
	grown := without(t, with(t, builtMap(t, 40), NewInt(77), Unit()), NewInt(77))
	other := with(t, builtMap(t, 40), NewInt(7), NewInt(8))
	for _, m := range []*MapObj{table, old, grown} {
		for _, n := range []*MapObj{table, old, grown} {
			if !m.Equal(n, eq) {
				t.Errorf("%v and %v differ", m, n)
			}
		}
		if m.Equal(other, eq) || other.Equal(m, eq) || m.Equal(builtMap(t, 39), eq) {
			t.Errorf("%v equals a map with other values", m)
		}
	}
}

// A map may hold an older version of itself, in the same table. Showing or
// comparing it must not wait for its own lock.
func TestMapThatHoldsItsOlderVersion(t *testing.T) {
	a := with(t, builtMap(t, 2), NewInt(2), NewInt(2)) // its table has room
	b := with(t, a, NewInt(9), Value{Tag: TagMap, Obj: a})
	if a.t.Load() == nil || a.t.Load() != b.t.Load() {
		t.Fatal("want both versions in one table")
	}
	if got, want := b.String(), "Map{0: 0, 1: 1, 2: 2, 9: Map{0: 0, 1: 1, 2: 2}}"; got != want {
		t.Errorf("got %s, want %s", got, want)
	}
	v := Value{Tag: TagMap, Obj: b}
	if !v.Equal(v) {
		t.Error("a map differs from itself")
	}
}

func TestMapBuilder(t *testing.T) {
	b := NewMapBuilder(0)
	for i := 0; i < 10_000; i++ {
		k := NewInt(int64(i % 1500))
		one := NewInt(1)
		sum, err := b.PutNew(&k, &one)
		if err != nil || (sum != nil) != (i >= 1500) {
			t.Fatal(i, sum, err)
		}
		if sum != nil {
			sum.Int++
		}
	}
	m := b.Done().AsMap()
	if v, ok, _ := m.Lookup(NewInt(3)); m.Len() != 1500 || !ok || v.Int != 7 {
		t.Fatalf("%d entries, 3 is %v", m.Len(), v)
	}

	// The last key wins with its value, and a list of repeated keys leaves no
	// large table behind.
	b = NewMapBuilder(1000)
	for i := 0; i < 1000; i++ {
		k, v := zeroKey(i%2), NewInt(int64(i))
		if err := b.Put(&k, &v); err != nil {
			t.Fatal(err)
		}
	}
	m = b.Done().AsMap()
	last := zeroKey(1)
	if got, want := m.String(), "Map{"+last.String()+": 999}"; got != want {
		t.Errorf("got %s, want %s", got, want)
	}
	if c := cap(m.t.Load().slots); c > 4 {
		t.Errorf("room for %d entries, want at most 4", c)
	}
	bad := NewList(nil)
	if _, err := NewMapBuilder(1).PutNew(&bad, &bad); err == nil {
		t.Error("PutNew accepted a list as a key")
	}
	if err := NewMapBuilder(1).Put(&bad, &bad); err == nil {
		t.Error("Put accepted a list as a key")
	}
}

// TST-FASTMAP-08: who gets a tree, and when.
func TestOneOldVersionLeavesAloneAndTheSecondEndsTheTables(t *testing.T) {
	const n = 1000
	first := with(t, builtMap(t, n), NewInt(n), Unit()) // its table has room
	m := with(t, first, NewInt(1), NewInt(-1))
	second := m
	for i := 0; i < 20; i++ {
		m = with(t, m, NewInt(int64(i)), NewInt(-2))
	}
	if first.t.Load() != m.t.Load() {
		t.Fatal("want all versions in one table")
	}
	mapWork.trees.Store(0)
	for i := 0; i < 1000; i++ {
		if hasTable(with(t, first, NewInt(int64(i)), Unit())) {
			t.Fatal("a map made from a tree has a table")
		}
	}
	if got := mapWork.trees.Load(); got != 1 || hasTable(first) {
		t.Fatalf("one old version, changed 1,000 times, built %d trees", got)
	}
	m = with(t, m, NewInt(5), NewInt(-3))
	if !hasTable(m) || !hasTable(second) {
		t.Fatal("other versions lost the table with the first old one")
	}

	with(t, second, NewInt(0), Unit())
	if hasTable(second) {
		t.Fatal("the second old version kept its table")
	}
	m = with(t, m, NewInt(5), NewInt(-4))
	for i := 0; i < 3*n; i++ {
		if hasTable(m) {
			t.Fatalf("a table again after %d changes", i)
		}
		if i%2 == 0 {
			m = with(t, m, NewInt(int64(n+i)), Unit())
		} else {
			m = without(t, m, NewInt(int64(n+i-1)))
		}
	}
	if got := mapWork.trees.Load(); got > 2 {
		t.Errorf("%d trees were built from one table, want at most 2", got)
	}
	if !hasTable(builtMap(t, n)) {
		t.Error("a new map has no table")
	}
}

// The family goes with the copies: old versions of two tables count together.
func TestFamilyCountsOverItsTables(t *testing.T) {
	const n = 100
	m := builtMap(t, n)
	var old []*MapObj // one of each table
	for len(old) < 2 {
		old = append(old, m)
		for i := 0; i <= n; i++ { // enough to wear the table out
			m = with(t, m, NewInt(3), Unit())
		}
		if m.t.Load() == old[len(old)-1].t.Load() {
			t.Fatal("still the same table")
		}
	}
	m = with(t, m, NewInt(4), Unit())
	for i, o := range old {
		if !hasTable(m) {
			t.Fatalf("a tree after %d old versions", i)
		}
		with(t, o, NewInt(5), Unit())
		m = with(t, m, NewInt(6), Unit())
	}
	if hasTable(m) {
		t.Error("the family did not give up after two old versions")
	}
}

// An old version of a small map is copied, so that it keeps a table.
func TestSmallOldVersionsKeepTables(t *testing.T) {
	m := builtMap(t, smallMap)
	for i := 0; i < 100; i++ {
		if !hasTable(with(t, m, NewInt(int64(i)), Unit())) || !hasTable(without(t, m, NewInt(1))) {
			t.Fatalf("a tree after %d changes of one small map", i)
		}
	}
}

// TST-FASTMAP-09: goroutines use the versions of one table. Run with -race.
func TestMapVersionsSharedByGoroutines(t *testing.T) {
	const rounds, workers, steps = 60, 6, 40
	for round := 0; round < rounds; round++ {
		m := with(t, builtMap(t, 29), NewInt(29), NewInt(29)) // its table has room
		want := m.String()
		m = with(t, m, NewInt(0), NewInt(0)) // and is not sorted for this one
		var g sync.WaitGroup
		for w := 0; w < workers; w++ {
			g.Add(1)
			go func() {
				defer g.Done()
				own := m
				for i := 0; i < steps; i++ {
					// The first to change m keeps the table, and the walks of the
					// others sort it at the same time.
					if got := m.String(); got != want {
						t.Errorf("shared version changed to %s", got)
						return
					}
					k := NewInt(int64(1000 + 100*w + i))
					next, err := own.Insert(k, NewInt(int64(w)))
					if err != nil {
						t.Error(err)
						return
					}
					own = next.AsMap()
					v, ok, _ := own.Lookup(k)
					if _, leaked, _ := m.Lookup(k); !ok || v.Int != int64(w) || leaked || own.Len() != 31+i {
						t.Errorf("worker %d step %d: %v %v, leaked %v, %d entries", w, i, v, ok, leaked, own.Len())
						return
					}
				}
			}()
		}
		g.Wait()
	}

	// Many kept versions, read and changed in different orders.
	m := NewMap(nil).AsMap()
	kept, texts := []*MapObj{m}, []string{m.String()}
	model := mapModel{}
	for i := 0; i < 300; i++ {
		k := NewInt(int64(i % 200))
		m = with(t, m, k, NewInt(int64(i)))
		e := model[canonicalKey(&k)]
		e.key, e.val = k.String(), int64(i)
		model[canonicalKey(&k)] = e
		kept, texts = append(kept, m), append(texts, model.String())
	}
	var g sync.WaitGroup
	for w := 0; w < workers; w++ {
		g.Add(1)
		go func() {
			defer g.Done()
			for i := range kept {
				at := (i*11 + w*31) % len(kept)
				if _, err := kept[at].Insert(NewInt(int64(w)), Unit()); err != nil {
					t.Error(err)
				}
				if got := kept[at].String(); got != texts[at] {
					t.Errorf("version %d changed", at)
					return
				}
			}
		}()
	}
	g.Wait()
}
