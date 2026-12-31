package kernel

import (
	"context"
	"runtime"
	"testing"

	"github.com/sunholo-data/ailang/internal/bytecode"
	"github.com/sunholo-data/ailang/internal/gen/stmt"
)

// reclaimTestProgram builds a multi-function program with:
//   - sumList(xs: [int]) -> int: sums elements of xs (grows linear memory with len(xs))
//   - matchStr(s: string, xs: [string]) -> bool: compares against literals "needle"/"other"
//     and scans xs with std/list.contains (exercises m.strs[:m.texts], sameString, findString, gCheap)
//   - buildList(n: int) -> int: builds L.range(0, n) inside WASM and sums it (grows gAlloc & memory)
func reclaimTestProgram() *stmt.Program {
	num := stmt.PrimitiveType{Kind: stmt.PrimInt}
	str := stmt.PrimitiveType{Kind: stmt.PrimString}
	bl := stmt.PrimitiveType{Kind: stmt.PrimBool}
	intList := stmt.SliceType{Elem: num, Of: stmt.SliceList}
	strList := stmt.SliceType{Elem: str, Of: stmt.SliceList}

	addLambda := stmt.Lambda{
		Params: []stmt.Param{{Name: "a"}, {Name: "x"}},
		Return: stmt.BinOp{Op: stmt.OpAdd, Left: stmt.VarRef{Name: "a"}, Right: stmt.VarRef{Name: "x"}},
	}

	return &stmt.Program{FuncDecls: []stmt.FuncDecl{
		{
			Module:     "m",
			Name:       "sumList",
			ReturnType: num,
			Params:     []stmt.Param{{Name: "xs", Type: intList}},
			Return: stmt.Call{
				Func: stmt.GlobalRef{Module: "std/list", Name: "foldl"},
				Args: []stmt.Expr{addLambda, stmt.LitInt{Value: 0}, stmt.VarRef{Name: "xs"}},
			},
		},
		{
			Module:     "m",
			Name:       "buildSum",
			ReturnType: num,
			Params:     []stmt.Param{{Name: "n", Type: num}},
			Body: []stmt.Stmt{
				stmt.VarDecl{
					Name: "a",
					Type: stmt.SliceType{Elem: num, Of: stmt.SliceArray},
					Value: stmt.Call{
						Func: stmt.GlobalRef{Module: "std/array", Name: "fromList"},
						Args: []stmt.Expr{
							stmt.Call{
								Func: stmt.GlobalRef{Module: "std/list", Name: "range"},
								Args: []stmt.Expr{stmt.LitInt{Value: 0}, stmt.VarRef{Name: "n"}},
							},
						},
					},
				},
			},
			Return: stmt.Call{
				Func: stmt.GlobalRef{Module: "std/list", Name: "foldl"},
				Args: []stmt.Expr{
					stmt.Lambda{
						Params: []stmt.Param{{Name: "s"}, {Name: "i"}},
						Return: stmt.BinOp{
							Op:   stmt.OpAdd,
							Left: stmt.VarRef{Name: "s"},
							Right: stmt.Call{
								Func: stmt.GlobalRef{Module: "std/array", Name: "get"},
								Args: []stmt.Expr{stmt.VarRef{Name: "a"}, stmt.VarRef{Name: "i"}},
							},
						},
					},
					stmt.LitInt{Value: 0},
					stmt.Call{
						Func: stmt.GlobalRef{Module: "std/list", Name: "range"},
						Args: []stmt.Expr{stmt.LitInt{Value: 0}, stmt.VarRef{Name: "n"}},
					},
				},
			},
		},
		{
			Module:     "m",
			Name:       "matchStr",
			ReturnType: bl,
			Params: []stmt.Param{
				{Name: "s", Type: str},
				{Name: "xs", Type: strList},
			},
			Return: stmt.BinOp{
				Op: stmt.OpOr,
				Left: stmt.BinOp{
					Op:    stmt.OpEq,
					Left:  stmt.VarRef{Name: "s"},
					Right: stmt.LitString{Value: "needle"},
				},
				Right: stmt.Call{
					Func: stmt.GlobalRef{Module: "std/list", Name: "contains"},
					Args: []stmt.Expr{stmt.VarRef{Name: "xs"}, stmt.LitString{Value: "other"}},
				},
			},
		},
	}}
}

func makeIntList(n int) bytecode.Value {
	elems := make([]bytecode.Value, n)
	for i := range elems {
		elems[i] = bytecode.NewInt(int64(i + 1))
	}
	return bytecode.NewList(elems)
}

func makeStrList(ss ...string) bytecode.Value {
	elems := make([]bytecode.Value, len(ss))
	for i, s := range ss {
		elems[i] = bytecode.NewString(s)
	}
	return bytecode.NewList(elems)
}

// TestModuleReclaimsLargeMemory verifies that after a single large call grows
// WebAssembly linear memory past the default reclaim threshold, the module
// replaces its instance (shrinking linear memory back to 1 page) and releases
// the grown buffer back to Go's heap.
func TestModuleReclaimsLargeMemory(t *testing.T) {
	p := reclaimTestProgram()

	// Control: ReclaimPages < 0 disables reclamation and keeps grown memory.
	disabled, err := Compile(p, Options{All: true, ReclaimPages: -1})
	if err != nil {
		t.Fatal(err)
	}
	defer disabled.Close()
	bigN := int64(2_500_000) // ~20 MiB of int64 list inside WASM (> 16 MiB default limit)
	v, out, err := disabled.Funcs["m.buildSum"].Call(context.Background(), []bytecode.Value{bytecode.NewInt(bigN)}, 1, 1000)
	if err != nil || out != Done {
		t.Fatalf("disabled call: out=%v err=%v", out, err)
	}
	wantSum := bigN * (bigN - 1) / 2
	if v.Int != wantSum {
		t.Fatalf("disabled sum = %d, want %d", v.Int, wantSum)
	}
	if sz := disabled.mem.Size(); sz <= defaultReclaimPages*pageBytes {
		t.Fatalf("control failed to grow past default limit: mem.Size()=%d", sz)
	}
	if disabled.reclaims != 0 {
		t.Fatalf("disabled module reclaimed %d times, want 0", disabled.reclaims)
	}

	// Default options: a large spike grows past 16 MiB and is reclaimed immediately on return.
	m, err := Compile(p, Options{All: true})
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()

	// Use ~64 MiB growth (8M ints = 64 MiB) so heap reclamation is unambiguously observable.
	hugeN := int64(8_000_000)
	runtime.GC()
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)

	v, out, err = m.Funcs["m.buildSum"].Call(context.Background(), []bytecode.Value{bytecode.NewInt(hugeN)}, 1, 1000)
	if err != nil || out != Done {
		t.Fatalf("default call: out=%v err=%v", out, err)
	}
	if want := hugeN * (hugeN - 1) / 2; v.Int != want {
		t.Fatalf("sum = %d, want %d", v.Int, want)
	}
	if sz := m.mem.Size(); sz != pageBytes {
		t.Fatalf("mem.Size() after large call = %d, want %d (1 page)", sz, pageBytes)
	}
	if m.reclaims != 1 {
		t.Fatalf("reclaims = %d, want 1", m.reclaims)
	}

	runtime.GC()
	runtime.ReadMemStats(&after)
	// Retained heap delta must be far below the 64+ MiB peak the call needed.
	retainedMB := int64(after.HeapAlloc-before.HeapAlloc) >> 20
	if after.HeapAlloc > before.HeapAlloc && retainedMB > 16 {
		t.Fatalf("heap stayed inflated after reclaim: before=%d MiB after=%d MiB (delta=%d MiB)",
			before.HeapAlloc>>20, after.HeapAlloc>>20, retainedMB)
	}
}

// TestModuleReclaimPreservesState checks that texts (m.strs[:m.texts]), all
// globals (including gTick, gCheap, gAlloc, gDue, gPaid), and every exported
// Func in m.Funcs survive an instance replacement intact.
func TestModuleReclaimPreservesState(t *testing.T) {
	p := reclaimTestProgram()
	m, err := Compile(p, Options{All: true, ReclaimPages: 4})
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()

	// Seed string comparisons (bumps gCheap + gTick) and check literal texts.
	matchFn := m.Funcs["m.matchStr"]
	sumFn := m.Funcs["m.sumList"]
	buildFn := m.Funcs["m.buildSum"]

	v, out, err := matchFn.Call(context.Background(), []bytecode.Value{
		bytecode.NewString("miss"),
		makeStrList("a", "b", "other"),
	}, 1, 1000)
	if err != nil || out != Done || !v.Bool {
		t.Fatalf("pre-reclaim matchStr: v=%v out=%v err=%v", v, out, err)
	}
	if m.texts < 2 {
		t.Fatalf("expected >= 2 literal texts, got %d", m.texts)
	}
	origTexts := make([]string, m.texts)
	for i := range m.texts {
		origTexts[i] = m.strs[i].AsString()
	}

	tickBefore := m.Work()
	cheapBefore := m.globals[gCheap].Get()
	allocBefore := m.globals[gAlloc].Get()
	if tickBefore == 0 {
		t.Fatal("expected non-zero gTick before reclaim")
	}

	// Trigger reclaim through buildSum (> 4 pages = 256 KiB -> 50k ints ~ 400 KiB).
	// Seed non-zero sentinels on gDue and gPaid to prove every global is copied.
	m.globals[gDue].Set(123456)
	m.globals[gPaid].Set(789012)
	v, out, err = buildFn.Call(context.Background(), []bytecode.Value{bytecode.NewInt(50_000)}, 1, 1000)
	if err != nil || out != Done {
		t.Fatalf("buildSum: out=%v err=%v", out, err)
	}
	if want := int64(50_000 * 49_999 / 2); v.Int != want {
		t.Fatalf("buildSum = %d, want %d", v.Int, want)
	}
	if m.reclaims != 1 {
		t.Fatalf("reclaims = %d, want 1", m.reclaims)
	}
	if m.mem.Size() != pageBytes {
		t.Fatalf("mem.Size() = %d, want %d", m.mem.Size(), pageBytes)
	}

	// Globals must be preserved (monotonic counters did not reset to 0).
	if m.Work() <= tickBefore {
		t.Fatalf("gTick lost across reclaim: before=%d after=%d", tickBefore, m.Work())
	}
	if m.globals[gCheap].Get() != cheapBefore {
		t.Fatalf("gCheap changed across reclaim: before=%d after=%d", cheapBefore, m.globals[gCheap].Get())
	}
	if m.globals[gAlloc].Get() <= allocBefore {
		t.Fatalf("gAlloc lost across reclaim: before=%d after=%d", allocBefore, m.globals[gAlloc].Get())
	}
	if m.globals[gDue].Get() == 0 {
		t.Fatalf("gDue reset to 0 across reclaim")
	}
	if m.globals[gPaid].Get() == 0 {
		t.Fatalf("gPaid reset to 0 across reclaim")
	}

	// Literal texts must be intact.
	if len(m.strs) != m.texts {
		t.Fatalf("len(m.strs) = %d, want %d", len(m.strs), m.texts)
	}
	for i, want := range origTexts {
		if got := m.strs[i].AsString(); got != want {
			t.Fatalf("m.strs[%d] = %q, want %q", i, got, want)
		}
	}

	// Other functions in m.Funcs (matchStr, sumList) must be rebound to the new instance.
	v, out, err = matchFn.Call(context.Background(), []bytecode.Value{
		bytecode.NewString("needle"),
		makeStrList("x", "y"),
	}, 1, 1000)
	if err != nil || out != Done || !v.Bool {
		t.Fatalf("post-reclaim matchStr(needle): v=%v out=%v err=%v", v, out, err)
	}
	v, out, err = matchFn.Call(context.Background(), []bytecode.Value{
		bytecode.NewString("nope"),
		makeStrList("x", "other"),
	}, 1, 1000)
	if err != nil || out != Done || !v.Bool {
		t.Fatalf("post-reclaim matchStr(other): v=%v out=%v err=%v", v, out, err)
	}
	v, out, err = matchFn.Call(context.Background(), []bytecode.Value{
		bytecode.NewString("nope"),
		makeStrList("x", "y"),
	}, 1, 1000)
	if err != nil || out != Done || v.Bool {
		t.Fatalf("post-reclaim matchStr(false): v=%v out=%v err=%v", v, out, err)
	}
	v, out, err = sumFn.Call(context.Background(), []bytecode.Value{makeIntList(100)}, 1, 1000)
	if err != nil || out != Done || v.Int != 5050 {
		t.Fatalf("post-reclaim sumList: v=%v out=%v err=%v", v, out, err)
	}
}

// TestModuleReclaimDeferredWhileActive ensures an active outer call prevents
// instance replacement during a nested call, and preserves the outer call's
// entries in m.strs.
func TestModuleReclaimDeferredWhileActive(t *testing.T) {
	p := reclaimTestProgram()
	m, err := Compile(p, Options{All: true, ReclaimPages: 4})
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()

	// Simulate an active outer call that has pushed a string into m.strs.
	m.active = 1
	outerStr := bytecode.NewString("outer-live")
	m.strs = append(m.strs, outerStr)
	outerLen := len(m.strs)
	origInst := m.inst

	// Nested call grows memory well past 4 pages.
	v, out, err := m.Funcs["m.buildSum"].Call(context.Background(), []bytecode.Value{bytecode.NewInt(50_000)}, 2, 1000)
	if err != nil || out != Done || v.Int != 50_000*49_999/2 {
		t.Fatalf("nested buildSum: v=%v out=%v err=%v", v, out, err)
	}
	if m.reclaims != 0 {
		t.Fatalf("reclaimed while active: reclaims=%d, want 0", m.reclaims)
	}
	if m.inst != origInst {
		t.Fatal("instance replaced while outer call was active")
	}
	if m.mem.Size() <= 4*pageBytes {
		t.Fatalf("expected grown memory while active, got %d", m.mem.Size())
	}
	if len(m.strs) != outerLen || m.strs[outerLen-1].AsString() != "outer-live" {
		t.Fatalf("nested call clobbered outer m.strs: len=%d want=%d", len(m.strs), outerLen)
	}

	// Clean up simulated outer call, then a normal outermost call sees grown memory and reclaims.
	m.strs = m.strs[:m.texts]
	m.active = 0

	v, out, err = m.Funcs["m.buildSum"].Call(context.Background(), []bytecode.Value{bytecode.NewInt(10)}, 1, 1000)
	if err != nil || out != Done || v.Int != 45 {
		t.Fatalf("outermost small call: v=%v out=%v err=%v", v, out, err)
	}
	if m.reclaims != 1 || m.mem.Size() != pageBytes {
		t.Fatalf("expected reclaim once inactive: reclaims=%d mem.Size()=%d", m.reclaims, m.mem.Size())
	}
}

// TestModuleReclaimNoThrashOnRepeatedLargeCalls verifies that a function needing
// memory above the limit on every call does NOT replace the instance on every
// call, while a subsequent small call reclaims immediately and resets backoff.
func TestModuleReclaimNoThrashOnRepeatedLargeCalls(t *testing.T) {
	p := reclaimTestProgram()
	m, err := Compile(p, Options{All: true, ReclaimPages: 4})
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()

	buildFn := m.Funcs["m.buildSum"]
	const largeN = 50_000
	const wantLarge = largeN * (largeN - 1) / 2

	// 1st large call: spike reclaims immediately.
	v, out, err := buildFn.Call(context.Background(), []bytecode.Value{bytecode.NewInt(largeN)}, 1, 1000)
	if err != nil || out != Done || v.Int != wantLarge {
		t.Fatalf("call 1: v=%v out=%v err=%v", v, out, err)
	}
	if m.reclaims != 1 || m.mem.Size() != pageBytes {
		t.Fatalf("call 1 should reclaim spike: reclaims=%d mem=%d", m.reclaims, m.mem.Size())
	}

	// 99 more consecutive large calls: must NOT thrash (logarithmic reclaims, << 100).
	for i := 2; i <= 100; i++ {
		v, out, err := buildFn.Call(context.Background(), []bytecode.Value{bytecode.NewInt(largeN)}, 1, 1000)
		if err != nil || out != Done || v.Int != wantLarge {
			t.Fatalf("call %d: v=%v out=%v err=%v", i, v, out, err)
		}
	}
	if m.reclaims > 8 {
		t.Fatalf("thrashed on 100 repeated large calls: reclaims=%d (want <= 8)", m.reclaims)
	}
	if m.mem.Size() <= 4*pageBytes {
		t.Fatalf("expected instance to hold grown memory during repeated large calls, got %d", m.mem.Size())
	}

	// Now a small call runs: memory is above limit, call is small -> reclaims immediately and resets backoff!
	beforeSmall := m.reclaims
	v, out, err = buildFn.Call(context.Background(), []bytecode.Value{bytecode.NewInt(10)}, 1, 1000)
	if err != nil || out != Done || v.Int != 45 {
		t.Fatalf("small call: v=%v out=%v err=%v", v, out, err)
	}
	if m.reclaims != beforeSmall+1 || m.mem.Size() != pageBytes {
		t.Fatalf("small call after burst should reclaim immediately: reclaims=%d->%d mem=%d", beforeSmall, m.reclaims, m.mem.Size())
	}

	// Because backoff reset, the next single large spike reclaims immediately again.
	beforeNext := m.reclaims
	v, out, err = buildFn.Call(context.Background(), []bytecode.Value{bytecode.NewInt(largeN)}, 1, 1000)
	if err != nil || out != Done || v.Int != wantLarge {
		t.Fatalf("post-reset spike: v=%v out=%v err=%v", v, out, err)
	}
	if m.reclaims != beforeNext+1 || m.mem.Size() != pageBytes {
		t.Fatalf("post-reset spike should reclaim immediately: reclaims=%d->%d mem=%d", beforeNext, m.reclaims, m.mem.Size())
	}
}

// TestModuleReclaimAfterLimitOutcome ensures memory grown before hitting a
// MaxPages Limit outcome is still reclaimed on return.
func TestModuleReclaimAfterLimitOutcome(t *testing.T) {
	p := reclaimTestProgram()
	m, err := Compile(p, Options{All: true, MaxPages: 8, ReclaimPages: 4})
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()

	// Ask for a list that exceeds MaxPages (8 pages = 512 KiB -> 100k ints = 800 KiB).
	_, out, err := m.Funcs["m.buildSum"].Call(context.Background(), []bytecode.Value{bytecode.NewInt(100_000)}, 1, 1000)
	if err != nil || out != Limit {
		t.Fatalf("expected Limit, got out=%v err=%v", out, err)
	}
	if m.mem.Size() != pageBytes {
		t.Fatalf("grown memory not reclaimed after Limit: mem.Size()=%d, want %d", m.mem.Size(), pageBytes)
	}
}

// TestModuleReclaimAfterCloseIsSafe ensures calling a function after Close
// fails cleanly without attempting to instantiate on a closed runtime.
func TestModuleReclaimAfterCloseIsSafe(t *testing.T) {
	p := reclaimTestProgram()
	m, err := Compile(p, Options{All: true, ReclaimPages: 4})
	if err != nil {
		t.Fatal(err)
	}
	m.Close()
	_, out, _ := m.Funcs["m.buildSum"].Call(context.Background(), []bytecode.Value{bytecode.NewInt(10)}, 1, 1000)
	if out == Done {
		t.Fatal("expected non-Done after Close")
	}
}

// TestModuleReclaimEntryCopyPath verifies that memory grown solely by copying
// large input lists on entry (in.lists, zero WASM gAlloc) also triggers
// immediate spike reclamation and logarithmic backoff on repeated large calls.
func TestModuleReclaimEntryCopyPath(t *testing.T) {
	p := reclaimTestProgram()
	m, err := Compile(p, Options{All: true, ReclaimPages: 4})
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()

	sumFn := m.Funcs["m.sumList"]
	large := makeIntList(50_000) // ~400 KiB > 4 pages (256 KiB)
	const wantLarge = int64(50_000 * 50_001 / 2)

	v, out, err := sumFn.Call(context.Background(), []bytecode.Value{large}, 1, 1000)
	if err != nil || out != Done || v.Int != wantLarge {
		t.Fatalf("entry-copy call 1: v=%v out=%v err=%v", v, out, err)
	}
	if m.reclaims != 1 || m.mem.Size() != pageBytes {
		t.Fatalf("entry-copy spike should reclaim: reclaims=%d mem=%d", m.reclaims, m.mem.Size())
	}

	for i := 2; i <= 50; i++ {
		v, out, err := sumFn.Call(context.Background(), []bytecode.Value{large}, 1, 1000)
		if err != nil || out != Done || v.Int != wantLarge {
			t.Fatalf("entry-copy call %d: v=%v out=%v err=%v", i, v, out, err)
		}
	}
	if m.reclaims > 7 {
		t.Fatalf("entry-copy path thrashed: reclaims=%d over 50 calls", m.reclaims)
	}

	// Small input list while grown -> immediate reclaim.
	before := m.reclaims
	v, out, err = sumFn.Call(context.Background(), []bytecode.Value{makeIntList(10)}, 1, 1000)
	if err != nil || out != Done || v.Int != 55 {
		t.Fatalf("small sumList: v=%v out=%v err=%v", v, out, err)
	}
	if m.reclaims != before+1 || m.mem.Size() != pageBytes {
		t.Fatalf("small sumList should reclaim: reclaims=%d->%d mem=%d", before, m.reclaims, m.mem.Size())
	}
}
