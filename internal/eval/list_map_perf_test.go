package eval

import (
	"sync"
	"testing"
	"time"
)

func TestListConsPersistenceBranching(t *testing.T) {
	base := &ListValue{Elements: []Value{}}
	for i := 0; i < 20; i++ {
		base = base.Cons(&IntValue{Value: i})
	}
	// Snapshot base elements before branching.
	wantBase := make([]int, len(base.Elements))
	for i, e := range base.Elements {
		wantBase[i] = e.(*IntValue).Value
	}

	// Fork three independent branches from the same base and grow each.
	branchA := base.Cons(&IntValue{Value: 100}).Cons(&IntValue{Value: 101})
	branchB := base.Cons(&IntValue{Value: 200}).Cons(&IntValue{Value: 201})
	branchC := base.Cons(&IntValue{Value: 300}).Cons(&IntValue{Value: 301})

	// Base must be completely unchanged.
	if len(base.Elements) != len(wantBase) {
		t.Fatalf("base len = %d, want %d", len(base.Elements), len(wantBase))
	}
	for i, w := range wantBase {
		if got := base.Elements[i].(*IntValue).Value; got != w {
			t.Fatalf("base[%d] = %d, want %d", i, got, w)
		}
	}

	// Each branch must see only its own prepended heads followed by base.
	checkBranch := func(name string, l *ListValue, h0, h1 int) {
		t.Helper()
		if len(l.Elements) != len(wantBase)+2 {
			t.Fatalf("%s len = %d, want %d", name, len(l.Elements), len(wantBase)+2)
		}
		if got := l.Elements[0].(*IntValue).Value; got != h0 {
			t.Fatalf("%s[0] = %d, want %d", name, got, h0)
		}
		if got := l.Elements[1].(*IntValue).Value; got != h1 {
			t.Fatalf("%s[1] = %d, want %d", name, got, h1)
		}
		for i, w := range wantBase {
			if got := l.Elements[i+2].(*IntValue).Value; got != w {
				t.Fatalf("%s[%d] = %d, want %d", name, i+2, got, w)
			}
		}
		if cap(l.Elements) != len(l.Elements) {
			t.Fatalf("%s cap %d != len %d (append could alias backing buffer)", name, cap(l.Elements), len(l.Elements))
		}
	}
	checkBranch("branchA", branchA, 101, 100)
	checkBranch("branchB", branchB, 201, 200)
	checkBranch("branchC", branchC, 301, 300)
}

func TestListConsConcurrentBranching(t *testing.T) {
	base := &ListValue{Elements: []Value{}}
	for i := 0; i < 10; i++ {
		base = base.Cons(&IntValue{Value: i})
	}
	const workers = 16
	results := make([]*ListValue, workers)
	var wg sync.WaitGroup
	wg.Add(workers)
	for w := 0; w < workers; w++ {
		go func(id int) {
			defer wg.Done()
			cur := base
			for j := 0; j < 20; j++ {
				cur = cur.Cons(&IntValue{Value: id*1000 + j})
			}
			results[id] = cur
		}(w)
	}
	wg.Wait()

	for id, res := range results {
		if len(res.Elements) != 30 {
			t.Fatalf("worker %d len = %d, want 30", id, len(res.Elements))
		}
		if got := res.Elements[0].(*IntValue).Value; got != id*1000+19 {
			t.Fatalf("worker %d head = %d, want %d", id, got, id*1000+19)
		}
		if got := res.Elements[20].(*IntValue).Value; got != 9 {
			t.Fatalf("worker %d base[0] = %d, want 9", id, got)
		}
	}
}

func TestListCons50KPerf(t *testing.T) {
	const n = 50000
	start := time.Now()
	acc := &ListValue{Elements: []Value{}}
	for i := 0; i < n; i++ {
		acc = acc.Cons(&IntValue{Value: i})
	}
	elapsed := time.Since(start)

	if len(acc.Elements) != n {
		t.Fatalf("len = %d, want %d", len(acc.Elements), n)
	}
	if acc.Elements[0].(*IntValue).Value != n-1 || acc.Elements[n-1].(*IntValue).Value != 0 {
		t.Fatalf("unexpected boundary elements: first=%v last=%v", acc.Elements[0], acc.Elements[n-1])
	}
	if elapsed > 500*time.Millisecond {
		t.Fatalf("50k eval ListValue.Cons took %v, want < 500ms", elapsed)
	}
	t.Logf("50k eval ListValue.Cons: %v", elapsed)
}

func TestMapInsertPersistenceBranching(t *testing.T) {
	base := NewMap()
	for i := 0; i < 100; i++ {
		var err error
		base, err = base.Insert(&IntValue{Value: i}, &IntValue{Value: i})
		if err != nil {
			t.Fatal(err)
		}
	}

	branchA, err := base.Insert(&IntValue{Value: 50}, &IntValue{Value: 5000})
	if err != nil {
		t.Fatal(err)
	}
	branchA, err = branchA.Insert(&IntValue{Value: 999}, &IntValue{Value: 1})
	if err != nil {
		t.Fatal(err)
	}

	branchB, err := base.Insert(&IntValue{Value: 50}, &IntValue{Value: -50})
	if err != nil {
		t.Fatal(err)
	}
	branchB, err = branchB.Remove(&IntValue{Value: 10})
	if err != nil {
		t.Fatal(err)
	}

	// Base unchanged.
	if base.Size() != 100 {
		t.Fatalf("base size = %d, want 100", base.Size())
	}
	if v, ok, _ := base.Lookup(&IntValue{Value: 50}); !ok || v.(*IntValue).Value != 50 {
		t.Fatalf("base[50] = (%v, %v), want (50, true)", v, ok)
	}
	if _, ok, _ := base.Lookup(&IntValue{Value: 999}); ok {
		t.Fatalf("base unexpectedly contains key 999")
	}
	if _, ok, _ := base.Lookup(&IntValue{Value: 10}); !ok {
		t.Fatalf("base lost key 10")
	}

	// branchA isolated from branchB.
	if branchA.Size() != 101 {
		t.Fatalf("branchA size = %d, want 101", branchA.Size())
	}
	if v, ok, _ := branchA.Lookup(&IntValue{Value: 50}); !ok || v.(*IntValue).Value != 5000 {
		t.Fatalf("branchA[50] = (%v, %v), want (5000, true)", v, ok)
	}
	if _, ok, _ := branchA.Lookup(&IntValue{Value: 10}); !ok {
		t.Fatalf("branchA lost key 10")
	}

	// branchB isolated from branchA.
	if branchB.Size() != 99 {
		t.Fatalf("branchB size = %d, want 99", branchB.Size())
	}
	if v, ok, _ := branchB.Lookup(&IntValue{Value: 50}); !ok || v.(*IntValue).Value != -50 {
		t.Fatalf("branchB[50] = (%v, %v), want (-50, true)", v, ok)
	}
	if _, ok, _ := branchB.Lookup(&IntValue{Value: 999}); ok {
		t.Fatalf("branchB unexpectedly saw key 999")
	}
	if _, ok, _ := branchB.Lookup(&IntValue{Value: 10}); ok {
		t.Fatalf("branchB still contains removed key 10")
	}
}

func TestMapInsert20KPerf(t *testing.T) {
	const n = 20000
	start := time.Now()
	m := NewMap()
	for i := 0; i < n; i++ {
		var err error
		k := &IntValue{Value: i}
		m, err = m.Insert(k, k)
		if err != nil {
			t.Fatal(err)
		}
	}
	elapsed := time.Since(start)

	if m.Size() != n {
		t.Fatalf("size = %d, want %d", m.Size(), n)
	}
	if v, ok, err := m.Lookup(&IntValue{Value: 12345}); err != nil || !ok || v.(*IntValue).Value != 12345 {
		t.Fatalf("Lookup(12345) = (%v, %v, %v)", v, ok, err)
	}
	if elapsed > 500*time.Millisecond {
		t.Fatalf("20k eval MapValue.Insert took %v, want < 500ms", elapsed)
	}
	t.Logf("20k eval MapValue.Insert: %v", elapsed)
}
