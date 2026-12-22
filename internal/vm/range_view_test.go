package vm

import (
	"sync"
	"testing"

	"github.com/sunholo-data/ailang/internal/bytecode"
)

func rangeOf(t *testing.T, start, end int64) bytecode.Value {
	t.Helper()
	v, err := nativeBuiltin(t, "__list_range")([]bytecode.Value{i64(start), i64(end)})
	if err != nil {
		t.Fatal(err)
	}
	return v
}

// TST-INTARR-05: every list and array builtin gives the same answer for an
// unwritten range as for the same list written out.
func TestRangeBehavesLikeWrittenList(t *testing.T) {
	machine := NewVM(bytecode.NewImage())
	closure := func(params, regs uint8, code ...bytecode.Instruction) bytecode.Value {
		return bytecode.NewClosure(&bytecode.FuncPrototype{Name: "f", NumParams: params, NumRegs: regs, Instructions: code}, nil)
	}
	ret := func(r uint8) bytecode.Instruction { return bytecode.EncodeABC(bytecode.OpReturn, r, 0, 0) }
	others := []bytecode.Value{
		i64(2), i64(-3), ints(1, 9),
		closure(1, 1, ret(0)),
		closure(1, 2, bytecode.EncodeABC(bytecode.OpEq, 1, 0, 0), ret(1)),
		closure(2, 3, bytecode.EncodeABC(bytecode.OpSub, 2, 1, 0), ret(2)),
		closure(2, 5, // (a, b) -> (b, a - b)
			bytecode.EncodeABC(bytecode.OpMove, 2, 1, 0), bytecode.EncodeABC(bytecode.OpSub, 3, 0, 1),
			bytecode.EncodeABC(bytecode.OpMakeTuple, 4, 2, 2), ret(4)),
		closure(1, 1+1, bytecode.EncodeABC(bytecode.OpMakeList, 1, 0, 1), ret(1)),
	}
	run := map[string]func([]bytecode.Value) (bytecode.Value, error){}
	for i, name := range bytecode.BuiltinNames {
		run[name] = BuiltinTable[i]
	}
	for i, name := range bytecode.HOFBuiltinNames {
		run[name] = func(args []bytecode.Value) (bytecode.Value, error) { return HOFBuiltinTable[i](machine, args) }
	}
	written := ints(-2, -1, 0, 1, 2)
	const hole = -1
	succeeded := map[string]bool{}
	for name, fn := range run {
		if name == "_unreachable" {
			continue
		}
		var try func(args []int, k int)
		try = func(shape []int, k int) {
			if len(shape) < k {
				for o := hole; o < len(others); o++ {
					try(append(shape[:len(shape):len(shape)], o), k)
				}
				return
			}
			build := func(list bytecode.Value) []bytecode.Value {
				args := make([]bytecode.Value, k)
				for i, o := range shape {
					if args[i] = list; o != hole {
						args[i] = others[o]
					}
				}
				return args
			}
			want, wantErr := fn(build(written))
			got, gotErr := fn(build(rangeOf(t, -2, 3)))
			if (wantErr == nil) != (gotErr == nil) || (wantErr != nil && wantErr.Error() != gotErr.Error()) {
				t.Fatalf("%s%v: range err %v, list err %v", name, shape, gotErr, wantErr)
			}
			if wantErr == nil {
				succeeded[name] = true
				if got.String() != want.String() {
					t.Fatalf("%s%v: range gives %s, list gives %s", name, shape, got, want)
				}
			}
		}
		for k := 1; k <= 3; k++ {
			try(nil, k)
		}
	}
	for _, name := range []string{"_len", "__list_length", "__list_map", "__list_filter", "__list_foldl", "__list_foldr", "__list_flatMap",
		"__list_any", "__list_findIndex", "__list_mapAccumL", "__list_sortBy", "__list_reverse", "__list_contains", "_concat_List", "__array_from_list"} {
		if !succeeded[name] {
			t.Errorf("%s never succeeded, so it was not exercised", name)
		}
	}
}

// Mapping over a range must not write the range out.
func TestMapOverRangeAllocatesOnlyTheResult(t *testing.T) {
	const n = 50_000
	fold := HOFBuiltinTable[foldlHOFIndex]
	machine := NewVM(bytecode.NewImage())
	first := bytecode.NewClosure(&bytecode.FuncPrototype{Name: "a", NumParams: 2, NumRegs: 2, Instructions: []bytecode.Instruction{
		bytecode.EncodeABC(bytecode.OpReturn, 0, 0, 0)}}, nil)
	res := testing.Benchmark(func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			if _, err := fold(machine, []bytecode.Value{first, i64(0), rangeOf(t, 0, n)}); err != nil {
				b.Fatal(err)
			}
		}
	})
	if res.AllocedBytesPerOp() > n {
		t.Errorf("folding over a %d-element range allocated %d bytes; the range was written out", n, res.AllocedBytesPerOp())
	}
}

func TestRangeForcedConcurrently(t *testing.T) {
	r := rangeOf(t, 0, 1000)
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			if xs := r.AsList(); len(xs) != 1000 || xs[999] != i64(999) {
				t.Error("forced range is wrong")
			}
		})
	}
	wg.Wait()
}
