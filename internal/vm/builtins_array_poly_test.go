package vm

import (
	"testing"

	"github.com/sunholo-data/ailang/internal/builtins"
	"github.com/sunholo-data/ailang/internal/bytecode"
	"github.com/sunholo-data/ailang/internal/eval"
)

// Native polymorphic std/array builtins (stapledons_godot report 2026-10-01:
// std/array was unusable under --strict-bytecode). Same parity discipline as
// builtins_list_poly_test.go: VM function vs the registered evaluator Impl.

func floats(xs ...float64) bytecode.Value { return bytecode.NewFloatArray(xs) }

func boxed(xs ...int64) bytecode.Value {
	vs := make([]bytecode.Value, len(xs))
	for i, x := range xs {
		vs[i] = bytecode.NewInt(x)
	}
	return bytecode.NewArray(vs)
}

func pair(i int64, v bytecode.Value) bytecode.Value {
	return bytecode.NewTuple([]bytecode.Value{bytecode.NewInt(i), v})
}

func f64(x float64) bytecode.Value { return bytecode.NewFloat(x) }

func TestPolyArrayBuiltinsMatchEvaluator(t *testing.T) {
	cases := []struct {
		ir   string
		args []bytecode.Value
	}{
		{"__array_from_list", []bytecode.Value{ints(5, 6, 7)}},
		{"__array_from_list", []bytecode.Value{ints()}},
		{"__array_from_list", []bytecode.Value{bytecode.NewList([]bytecode.Value{f64(1.5), f64(2)})}},
		{"__array_to_list", []bytecode.Value{boxed(1, 2)}},
		{"__array_to_list", []bytecode.Value{floats(1.5, 2.5)}},
		{"__array_get", []bytecode.Value{boxed(5, 6, 7), i64(1)}},
		{"__array_get", []bytecode.Value{floats(1.5, 2.5), i64(0)}},
		{"__array_get", []bytecode.Value{boxed(5, 6, 7), i64(3)}},
		{"__array_get", []bytecode.Value{boxed(5, 6, 7), i64(-1)}},
		{"__array_unsafe_get", []bytecode.Value{boxed(5, 6, 7), i64(2)}},
		{"__array_unsafe_get", []bytecode.Value{boxed(), i64(0)}},
		{"__array_length", []bytecode.Value{boxed(5, 6, 7)}},
		{"__array_length", []bytecode.Value{floats(1, 2)}},
		{"__array_set", []bytecode.Value{boxed(5, 6, 7), i64(1), i64(9)}},
		{"__array_set", []bytecode.Value{floats(1, 2), i64(0), f64(9.5)}},
		{"__array_set", []bytecode.Value{boxed(5, 6, 7), i64(7), i64(9)}},
		{"__array_make", []bytecode.Value{i64(3), i64(4)}},
		{"__array_make", []bytecode.Value{i64(2), f64(0.5)}},
		{"__array_make", []bytecode.Value{i64(0), i64(4)}},
		{"__array_make", []bytecode.Value{i64(-1), i64(4)}},
		{"__array_append", []bytecode.Value{boxed(1, 2), i64(3)}},
		{"__array_append", []bytecode.Value{floats(1.5), f64(2.5)}},
		{"__array_append", []bytecode.Value{boxed(), i64(3)}},
		{"__array_update_many", []bytecode.Value{boxed(1, 2, 3), bytecode.NewList([]bytecode.Value{pair(0, i64(9)), pair(0, i64(8)), pair(2, i64(7))})}},
		{"__array_update_many", []bytecode.Value{floats(1, 2), bytecode.NewList([]bytecode.Value{pair(1, f64(5.5))})}},
		{"__array_update_many", []bytecode.Value{boxed(1, 2), bytecode.NewList([]bytecode.Value{pair(2, i64(9))})}},
		{"__array_update_many", []bytecode.Value{boxed(1, 2), bytecode.NewList(nil)}},
		{"__array_update_many", []bytecode.Value{boxed(1, 2), bytecode.NewList([]bytecode.Value{pair(-1, i64(9))})}},
		{"__array_slice", []bytecode.Value{boxed(10, 20, 30, 40), i64(1), i64(3)}},
		{"__array_slice", []bytecode.Value{boxed(10, 20, 30, 40), i64(-5), i64(2)}},
		{"__array_slice", []bytecode.Value{boxed(10, 20, 30, 40), i64(2), i64(99)}},
		{"__array_slice", []bytecode.Value{boxed(10, 20, 30, 40), i64(3), i64(1)}},
		{"__array_slice", []bytecode.Value{floats(1.5, 2.5, 3.5), i64(1), i64(3)}},
		{"__array_slice", []bytecode.Value{floats(1.5, 2.5, 3.5), i64(2), i64(2)}},
	}
	// Every int case runs again with its array packed (TST-INTARR-01).
	for _, c := range cases {
		if len(c.args) > 0 && c.args[0].Tag == bytecode.TagArray {
			if p := packedOrBoxed(c.args[0].AsArray().Elems); p.AsArray().Ints != nil {
				c.args = append([]bytecode.Value{p}, c.args[1:]...)
				cases = append(cases, c)
			}
		}
	}
	for _, c := range cases {
		got, vmErr := nativeBuiltin(t, c.ir)(c.args)

		spec, ok := builtins.GetSpec(c.ir[1:])
		if !ok {
			t.Fatalf("%s: not in registry", c.ir)
		}
		evArgs := make([]eval.Value, len(c.args))
		for i, a := range c.args {
			ev, err := BytecodeToEval(a)
			if err != nil {
				t.Fatalf("%s: convert arg %d: %v", c.ir, i, err)
			}
			evArgs[i] = ev
		}
		want, evErr := spec.Impl(nil, evArgs)

		if (vmErr != nil) != (evErr != nil) {
			t.Errorf("%s%v: vm err=%v, evaluator err=%v", c.ir, c.args, vmErr, evErr)
			continue
		}
		if vmErr != nil {
			continue
		}
		wantBC, err := EvalToBytecode(want)
		if err != nil {
			t.Fatalf("%s: convert result: %v", c.ir, err)
		}
		if !runtimeEq(got, wantBC) {
			t.Errorf("%s%v = %s, evaluator says %s", c.ir, c.args, got, wantBC)
		}
		if got.Tag == bytecode.TagArray && got.AsArray().Len() > 0 && got.AsArray().At(0).Tag == bytecode.TagInt && got.AsArray().Ints == nil {
			t.Errorf("%s%v returned a boxed int array", c.ir, c.args)
		}
		if got.Tag == bytecode.TagArray && wantBC.Tag == bytecode.TagArray &&
			(got.AsArray().Floats != nil) != (wantBC.AsArray().Floats != nil) {
			t.Errorf("%s%v: packed=%v, evaluator packed=%v", c.ir, c.args,
				got.AsArray().Floats != nil, wantBC.AsArray().Floats != nil)
		}
	}
}

func TestPolyArrayEmpty(t *testing.T) {
	for _, args := range [][]bytecode.Value{nil, {bytecode.Unit()}} {
		got, err := nativeBuiltin(t, "__array_empty")(args)
		if err != nil || got.Tag != bytecode.TagArray || got.AsArray().Len() != 0 {
			t.Errorf("__array_empty(%v) = %v, %v", args, got, err)
		}
	}
}

// TestPolyArrayCarriesADTs: the point of a native port.
func TestPolyArrayCarriesADTs(t *testing.T) {
	some := bytecode.UntypedADT(0, "Some", []bytecode.Value{bytecode.NewInt(1)})
	arr, err := nativeBuiltin(t, "__array_from_list")([]bytecode.Value{bytecode.NewList([]bytecode.Value{some})})
	if err != nil {
		t.Fatal(err)
	}
	got, err := nativeBuiltin(t, "__array_get")([]bytecode.Value{arr, i64(0)})
	if err != nil || !runtimeEq(got, some) {
		t.Errorf("get(fromList([Some 1]), 0) = %v, %v", got, err)
	}
}

// TST-INTARR-02: one write to an int array copies 8 bytes per element.
func TestIntArraySetAllocation(t *testing.T) {
	const n = 100_000
	arr, err := nativeBuiltin(t, "__array_make")([]bytecode.Value{i64(n), i64(1)})
	if err != nil {
		t.Fatal(err)
	}
	set := nativeBuiltin(t, "__array_set")
	args := []bytecode.Value{arr, i64(5), i64(9)}
	res := testing.Benchmark(func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			if _, err := set(args); err != nil {
				b.Fatal(err)
			}
		}
	})
	if per := res.AllocedBytesPerOp() / n; per >= 10 {
		t.Errorf("set allocates %d bytes per element, want under 10", per)
	}
}

// A mixed slice cannot come from a typed program, but must not be packed.
func TestPackLeavesMixedElementsBoxed(t *testing.T) {
	for _, elems := range [][]bytecode.Value{{i64(1), f64(2)}, {f64(1), i64(2)}, {i64(1), bytecode.NewBool(true)}} {
		if a := packedOrBoxed(elems).AsArray(); a.Ints != nil || a.Floats != nil || a.Len() != 2 {
			t.Errorf("%v was packed", elems)
		}
	}
}

func TestHOFArrayBuiltins(t *testing.T) {
	arr := bytecode.NewIntArray([]int64{3, 1, 4, 1, 5})
	// map
	double := mockCaller(func(args []bytecode.Value) (bytecode.Value, error) {
		return bytecode.NewInt(args[0].Int * 2), nil
	})
	mapped, err := hofBuiltinArrayMap(double, []bytecode.Value{dummyClosure, arr})
	if err != nil {
		t.Fatal(err)
	}
	if mapped.AsArray().Ints == nil || !runtimeEq(mapped, bytecode.NewIntArray([]int64{6, 2, 8, 2, 10})) {
		t.Fatalf("array map = %s", Show(mapped))
	}

	// foldl
	accFn := mockCaller(func(args []bytecode.Value) (bytecode.Value, error) {
		return bytecode.NewInt(args[0].Int*10 + args[1].Int), nil
	})
	folded, err := hofBuiltinArrayFoldl(accFn, []bytecode.Value{dummyClosure, i64(0), arr})
	if err != nil || folded.Int != 31415 {
		t.Fatalf("array foldl = %v, err=%v", folded, err)
	}

	// filter
	ge3 := mockCaller(func(args []bytecode.Value) (bytecode.Value, error) {
		return bytecode.NewBool(args[0].Int >= 3), nil
	})
	filtered, err := hofBuiltinArrayFilter(ge3, []bytecode.Value{dummyClosure, arr})
	if err != nil || filtered.AsArray().Ints == nil || !runtimeEq(filtered, bytecode.NewIntArray([]int64{3, 4, 5})) {
		t.Fatalf("array filter = %s, err=%v", Show(filtered), err)
	}

	// sortBy (stability check)
	items := bytecode.NewArray([]bytecode.Value{
		pair(2, bytecode.NewString("a")),
		pair(1, bytecode.NewString("b")),
		pair(2, bytecode.NewString("c")),
		pair(1, bytecode.NewString("d")),
	})
	cmp := mockCaller(func(args []bytecode.Value) (bytecode.Value, error) {
		return bytecode.NewInt(args[0].AsTuple()[0].Int - args[1].AsTuple()[0].Int), nil
	})
	sorted, err := hofBuiltinArraySortBy(cmp, []bytecode.Value{dummyClosure, items})
	if err != nil {
		t.Fatal(err)
	}
	wantTags := []string{"b", "d", "a", "c"}
	for i, wt := range wantTags {
		if got := sorted.AsArray().At(i).AsTuple()[1].AsString(); got != wt {
			t.Errorf("array sortBy[%d] = %q, want %q", i, got, wt)
		}
	}
}
