package vm

import (
	"fmt"
	"math"
	"math/rand"
	"runtime"
	"testing"

	"github.com/sunholo-data/ailang/internal/bytecode"
	"github.com/sunholo-data/ailang/internal/eval"
)

// TST-MAPCOST-02: always changing one old version runs on a tree. An insert
// there copies the path to the root, not the keys and values along it. With
// 32-byte values held in the nodes this was 2,900 bytes. The limits for the
// newest version are in internal/bytecode/map_table_cost_test.go.
func TestMapInsertIntoOldVersionDoesNotCopyEntries(t *testing.T) {
	pairs := make([]bytecode.Value, 100_000)
	for i := range pairs {
		pairs[i] = bytecode.NewTuple([]bytecode.Value{bytecode.NewInt(int64(2 * i)), bytecode.NewInt(1)})
	}
	base, err := builtinMapFromList([]bytecode.Value{bytecode.NewList(pairs)})
	if err != nil {
		t.Fatal(err)
	}
	const inserts = 1000
	best := ^uint64(0)
	for round := 0; round < 3; round++ {
		var m0, m1 runtime.MemStats
		runtime.ReadMemStats(&m0)
		for i := int64(0); i < inserts; i++ {
			if _, err := base.AsMap().Insert(bytecode.NewInt(199*i+1), bytecode.NewInt(0)); err != nil {
				t.Fatal(err)
			}
		}
		runtime.ReadMemStats(&m1)
		best = min(best, (m1.TotalAlloc-m0.TotalAlloc)/inserts)
	}
	t.Logf("%d bytes per insert", best)
	if best > 1400 {
		t.Errorf("an insert into 100,000 entries allocated %d bytes, want at most 1400", best)
	}
}

// TST-FASTMAP-04: counting with the built-ins copies no map. The rest of the
// cost is the Option of the lookup.
func TestMapCountingAllocatesLittle(t *testing.T) {
	const n, k = 5000, 10_000
	pairs := make([]bytecode.Value, n)
	for i := range pairs {
		pairs[i] = bytecode.NewTuple([]bytecode.Value{bytecode.NewString(fmt.Sprint(i)), bytecode.NewInt(0)})
	}
	m, err := builtinMapFromList([]bytecode.Value{bytecode.NewList(pairs)})
	if err != nil {
		t.Fatal(err)
	}
	args := make([]bytecode.Value, 3)
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	for i := 0; i < k; i++ {
		args[0], args[1] = m, pairs[i*7919%n].AsTuple()[0]
		old, err := builtinMapLookup(args[:2])
		if err != nil {
			t.Fatal(err)
		}
		args[2] = bytecode.NewInt(old.AsADT().Fields[0].Int + 1)
		if m, err = builtinMapInsert(args); err != nil {
			t.Fatal(err)
		}
	}
	runtime.ReadMemStats(&after)
	each := (after.TotalAlloc - before.TotalAlloc) / k
	t.Logf("%d bytes for each count", each)
	if each > 430 {
		t.Errorf("a count allocated %d bytes, want at most 430", each)
	}
}

// TST-FASTMAP-01 and -15: versions made from random older ones show what they
// show on the evaluator, with every kind of key. 0.0 and -0.0 are one key, and
// each version shows the one it was given.
func TestMapVersionsMatchEvaluator(t *testing.T) {
	zero := func(i int) eval.Value { return ef(math.Copysign(float64(i/2), float64(i%2)-0.5)) }
	kinds := map[string]func(int) eval.Value{
		"int":          func(i int) eval.Value { return ei(i*37 - 400) },
		"string":       func(i int) eval.Value { return es(fmt.Sprint("key number ", i)) },
		"float":        func(i int) eval.Value { return ef(float64(i)/4 - 3) },
		"zeros":        zero,
		"tuple":        func(i int) eval.Value { return et(ei(i%7), es(fmt.Sprint(i))) },
		"tuple zeros":  func(i int) eval.Value { return et(ei(i/4), zero(i%4)) },
		"record zeros": func(i int) eval.Value { return er(map[string]eval.Value{"x": zero(i % 8), "y": ei(i / 8)}) },
		"ctor zeros":   func(i int) eval.Value { return ector([]string{"North", "East"}[i%2], zero(i/2)) },
	}
	for name, key := range kinds {
		for seed := int64(0); seed < 12; seed++ {
			r := rand.New(rand.NewSource(seed))
			vms, evs := []*bytecode.MapObj{bytecode.NewMap(nil).AsMap()}, []*eval.MapValue{eval.NewMap()}
			for i := 0; i < 300; i++ {
				from := len(vms) - 1
				if r.Intn(100) < []int{0, 3, 25}[seed%3] {
					from = r.Intn(len(vms))
				}
				k := key(r.Intn(1 + int(seed)*8))
				var next bytecode.Value
				var ev *eval.MapValue
				var err, evErr error
				if r.Intn(4) == 0 {
					next, err = vms[from].Remove(bcMirror(t, k))
					ev, evErr = evs[from].Remove(k)
				} else {
					next, err = vms[from].Insert(bcMirror(t, k), bytecode.NewInt(int64(i)))
					ev, evErr = evs[from].Insert(k, ei(i))
				}
				if err != nil || evErr != nil {
					t.Fatal(err, evErr)
				}
				vms, evs = append(vms, next.AsMap()), append(evs, ev)
			}
			for _, i := range r.Perm(len(vms)) {
				if got, want := Show(bytecode.Value{Tag: bytecode.TagMap, Obj: vms[i]}), eval.Show(evs[i]); got != want {
					t.Fatalf("%s, seed %d, version %d:\n  vm        %s\n  evaluator %s", name, seed, i, got, want)
				}
			}
		}
	}
}

// A map may hold an older version of itself, in the same table. Nothing that
// visits it may wait for its own lock.
func TestMapThatHoldsItsOlderVersion(t *testing.T) {
	put := func(m bytecode.Value, k int64, v bytecode.Value) bytecode.Value {
		t.Helper()
		next, err := m.AsMap().Insert(bytecode.NewInt(k), v)
		if err != nil {
			t.Fatal(err)
		}
		return next
	}
	a := put(bytecode.NewMap(nil), 1, bytecode.NewInt(1))
	b := put(a, 2, a)
	const want = "Map{1: 1, 2: Map{1: 1}}"
	if got := Show(b); got != want {
		t.Errorf("shown as %s", got)
	}
	if hasClosure(b) {
		t.Error("found a function")
	}
	if eq, err := runtimeEqChecked(b, b); err != nil || !eq {
		t.Errorf("not equal to itself: %v %v", eq, err)
	}
	ev, err := BytecodeToEval(b)
	if err != nil || eval.Show(ev) != want {
		t.Errorf("on the evaluator: %v %v", ev, err)
	}
}

// Equality of maps sees functions and NaN in the values, as it does in a list.
func TestMapEqualityOfValues(t *testing.T) {
	one := func(v bytecode.Value) bytecode.Value {
		m, err := bytecode.NewMap(nil).AsMap().Insert(bytecode.NewInt(1), v)
		if err != nil {
			t.Fatal(err)
		}
		return m
	}
	nan, fn := one(bytecode.NewFloat(math.NaN())), one(bytecode.NewClosure(nil, nil))
	if eq, err := runtimeEqChecked(nan, nan); eq || err != nil {
		t.Errorf("NaN: %v %v", eq, err)
	}
	for _, other := range []bytecode.Value{fn, one(bytecode.NewInt(1)), bytecode.NewMap(nil)} {
		if _, err := runtimeEqChecked(fn, other); err == nil {
			t.Errorf("no error for a function against %s", Show(other))
		}
	}
}
