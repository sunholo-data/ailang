package eval

import (
	"fmt"
	"sync"
	"testing"

	"github.com/sunholo-data/ailang/internal/core"
	"github.com/sunholo-data/ailang/internal/types"
)

func TestEnvironmentInlineAndSpill(t *testing.T) {
	env := NewEnvironment()
	if env.values != nil || env.inlineLen != 0 {
		t.Fatalf("expected empty inline env, got values=%v inlineLen=%d", env.values, env.inlineLen)
	}

	// Fill up to inline capacity without allocating map.
	for i := 0; i < envInlineCap; i++ {
		k := fmt.Sprintf("k%d", i)
		env.Set(k, &IntValue{Value: i})
		if env.values != nil {
			t.Fatalf("expected inline storage at %d bindings, map was allocated", i+1)
		}
		if int(env.inlineLen) != i+1 {
			t.Fatalf("inlineLen = %d, want %d", env.inlineLen, i+1)
		}
	}

	// Overwriting an existing key at full inline capacity must stay inline.
	env.Set("k2", &IntValue{Value: 200})
	if env.values != nil || int(env.inlineLen) != envInlineCap {
		t.Fatalf("overwrite at cap should stay inline: values=%v inlineLen=%d", env.values, env.inlineLen)
	}
	if v, ok := env.Get("k2"); !ok || v.(*IntValue).Value != 200 {
		t.Fatalf("k2 = %v, %v; want 200, true", v, ok)
	}

	// Adding one more distinct key spills cleanly into values and clears inline.
	env.Set("k4", &IntValue{Value: 4})
	if env.values == nil {
		t.Fatal("expected map allocation on spill")
	}
	if env.inlineLen != 0 {
		t.Fatalf("inlineLen = %d after spill, want 0", env.inlineLen)
	}
	for i, ent := range env.inline {
		if ent.name != "" || ent.value != nil {
			t.Fatalf("inline[%d] not cleared after spill: %+v", i, ent)
		}
	}

	// Overwrite and add more keys after spill.
	env.Set("k0", &IntValue{Value: 100})
	env.Set("k5", &IntValue{Value: 5})

	want := map[string]int{"k0": 100, "k1": 1, "k2": 200, "k3": 3, "k4": 4, "k5": 5}
	for k, w := range want {
		v, ok := env.Get(k)
		if !ok || v.(*IntValue).Value != w {
			t.Fatalf("Get(%q) = %v, %v; want %d, true", k, v, ok, w)
		}
	}
	if _, ok := env.Get("missing"); ok {
		t.Fatal("Get(missing) unexpectedly succeeded")
	}
}

func TestEnvironmentCloneAndGetAllBindings(t *testing.T) {
	// Spilled parent
	parent := NewEnvironment()
	for i := 0; i < 6; i++ {
		parent.Set(fmt.Sprintf("p%d", i), &IntValue{Value: i})
	}
	parent.Set("shared", &StringValue{Value: "parent"})

	// Inline child shadowing parent
	child := parent.Extend("shared", &StringValue{Value: "child"})
	child.Set("c1", &IntValue{Value: 10})
	if child.values != nil {
		t.Fatal("expected inline child env")
	}

	clonedInline := child.Clone()
	if clonedInline.values != nil {
		t.Fatal("expected inline clone")
	}
	clonedInline.Set("shared", &StringValue{Value: "clone"})
	if v, _ := child.Get("shared"); v.(*StringValue).Value != "child" {
		t.Fatalf("child mutated by clone: %v", v)
	}

	// Spill child and verify clone independence on spilled env
	for i := 0; i < 5; i++ {
		child.Set(fmt.Sprintf("cs%d", i), &IntValue{Value: i})
	}
	clonedSpilled := child.Clone()
	clonedSpilled.Set("c1", &IntValue{Value: 99})
	if v, _ := child.Get("c1"); v.(*IntValue).Value != 10 {
		t.Fatalf("spilled child mutated by clone: %v", v)
	}

	all := child.GetAllBindings()
	if all["shared"].(*StringValue).Value != "child" {
		t.Fatalf("GetAllBindings shadow mismatch: %v", all["shared"])
	}
	if all["p5"].(*IntValue).Value != 5 || all["cs4"].(*IntValue).Value != 4 {
		t.Fatalf("GetAllBindings missing expected keys: %v", all)
	}
}

func TestEnvironmentFastConstructorsDuplicatesAndSpill(t *testing.T) {
	parent := NewEnvironment()

	// Duplicate params within inline cap
	e1 := parent.newChildWithParams([]string{"a", "b", "a"}, []Value{
		&IntValue{Value: 1}, &IntValue{Value: 2}, &IntValue{Value: 3},
	})
	if e1.values != nil || e1.inlineLen != 2 {
		t.Fatalf("expected 2 inline entries, got values=%v inlineLen=%d", e1.values, e1.inlineLen)
	}
	if v, _ := e1.Get("a"); v.(*IntValue).Value != 3 {
		t.Fatalf("expected last duplicate to win: got %v", v)
	}

	// More than inline cap params
	params := []string{"p0", "p1", "p2", "p3", "p4"}
	args := []Value{&IntValue{Value: 0}, &IntValue{Value: 1}, &IntValue{Value: 2}, &IntValue{Value: 3}, &IntValue{Value: 4}}
	e2 := parent.newChildWithParams(params, args)
	if e2.values == nil {
		t.Fatal("expected spilled map for 5 params")
	}
	for i, p := range params {
		if v, ok := e2.Get(p); !ok || v.(*IntValue).Value != i {
			t.Fatalf("Get(%q) = %v, %v; want %d", p, v, ok, i)
		}
	}

	// newChildFromEntries duplicate and > inline cap
	e3 := parent.newChildFromEntries([]envEntry{
		{name: "x", value: &IntValue{Value: 1}},
		{name: "x", value: &IntValue{Value: 9}},
	})
	if e3.values != nil || e3.inlineLen != 1 {
		t.Fatalf("expected 1 inline entry, got values=%v inlineLen=%d", e3.values, e3.inlineLen)
	}
	if v, _ := e3.Get("x"); v.(*IntValue).Value != 9 {
		t.Fatalf("expected x=9, got %v", v)
	}
}

func TestEnvironmentConcurrentSpill(t *testing.T) {
	env := NewEnvironment()
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		for i := 0; i < 500; i++ {
			env.Set(fmt.Sprintf("k%d", i%12), &IntValue{Value: i})
		}
	}()
	for g := 0; g < 8; g++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < 500; i++ {
				env.Get("k0")
				env.Get("k7")
				c := env.Clone()
				c.Get("k3")
				_ = c.GetAllBindings()
			}
		}()
	}
	wg.Wait()
}

func TestMatchPatternEntriesBacktrackingAndManyBindings(t *testing.T) {
	// Partial failure inside compound pattern must truncate dst back.
	pat := &core.TuplePattern{
		Elements: []core.CorePattern{
			&core.VarPattern{Name: "x"},
			&core.LitPattern{Value: 42},
		},
	}
	val := &TupleValue{Elements: []Value{&IntValue{Value: 1}, &IntValue{Value: 99}}}
	var buf [envInlineCap]envEntry
	entries, ok := matchPatternEntries(pat, val, buf[:0])
	if ok || len(entries) != 0 {
		t.Fatalf("expected mismatch with 0 entries, got ok=%v len=%d", ok, len(entries))
	}

	// Wildcard tail list pattern matches without requiring tail ListValue.
	wild := core.CorePattern(&core.WildcardPattern{})
	listPat := &core.ListPattern{
		Elements: []core.CorePattern{&core.VarPattern{Name: "h"}},
		Tail:     &wild,
	}
	listVal := &ListValue{Elements: []Value{&IntValue{Value: 7}, &IntValue{Value: 8}}}
	entries, ok = matchPatternEntries(listPat, listVal, buf[:0])
	if !ok || len(entries) != 1 || entries[0].name != "h" || entries[0].value.(*IntValue).Value != 7 {
		t.Fatalf("unexpected wildcard tail match: ok=%v entries=%+v", ok, entries)
	}

	// More than envInlineCap bindings grows slice cleanly.
	widePat := &core.TuplePattern{
		Elements: []core.CorePattern{
			&core.VarPattern{Name: "a"},
			&core.VarPattern{Name: "b"},
			&core.VarPattern{Name: "c"},
			&core.VarPattern{Name: "d"},
			&core.VarPattern{Name: "e"},
		},
	}
	wideVal := &TupleValue{Elements: []Value{
		&IntValue{Value: 1}, &IntValue{Value: 2}, &IntValue{Value: 3}, &IntValue{Value: 4}, &IntValue{Value: 5},
	}}
	m, ok := matchPattern(widePat, wideVal)
	if !ok || len(m) != 5 || m["e"].(*IntValue).Value != 5 {
		t.Fatalf("wide match failed: ok=%v m=%v", ok, m)
	}
}

func TestBuildClosureMetaCacheReset(t *testing.T) {
	e := NewCoreEvaluator()
	limit1 := 3
	cti1 := types.CoreTypeInfo{
		42: &types.TFunc2{
			EffectRow: &types.Row{
				Kind:    types.EffectRow,
				Labels:  map[string]types.Type{"IO": types.TUnit},
				Budgets: map[string]*int{"IO": &limit1},
			},
		},
	}
	e.SetCoreTypeInfo(cti1)
	lam := &core.Lambda{CoreNode: core.CoreNode{NodeID: 42}, Params: []string{"x"}, Body: v("x")}
	fn1, err := e.buildClosure(lam, e.env)
	if err != nil {
		t.Fatalf("buildClosure failed: %v", err)
	}
	if fn1.EffectBudgets["IO"] != 3 {
		t.Fatalf("expected IO budget 3, got %v", fn1.EffectBudgets)
	}
	// Second call hits cache and preserves budget.
	fn2, err := e.buildClosure(lam, e.env)
	if err != nil || fn2.EffectBudgets["IO"] != 3 {
		t.Fatalf("cached buildClosure mismatch: %v, err=%v", fn2.EffectBudgets, err)
	}

	// Resetting coreTypeInfo invalidates the cache.
	limit2 := 9
	cti2 := types.CoreTypeInfo{
		42: &types.TFunc2{
			EffectRow: &types.Row{
				Kind:    types.EffectRow,
				Labels:  map[string]types.Type{"IO": types.TUnit},
				Budgets: map[string]*int{"IO": &limit2},
			},
		},
	}
	e.SetCoreTypeInfo(cti2)
	fn3, err := e.buildClosure(lam, e.env)
	if err != nil || fn3.EffectBudgets["IO"] != 9 {
		t.Fatalf("expected invalidated IO budget 9, got %v (err=%v)", fn3.EffectBudgets, err)
	}
}
