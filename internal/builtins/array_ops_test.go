package builtins

import (
	"fmt"
	"math"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/effects"
	"github.com/sunholo-data/ailang/internal/eval"
)

func mockHOFCtx(fn1 func(eval.Value) (eval.Value, error), fnN func([]eval.Value) (eval.Value, error)) *effects.EffContext {
	return &effects.EffContext{
		FnCaller: func(_ eval.Value, arg eval.Value) (eval.Value, error) {
			return fn1(arg)
		},
		FnCallerN: func(_ eval.Value, args []eval.Value) (eval.Value, error) {
			return fnN(args)
		},
	}
}

func TestArraySlice(t *testing.T) {
	arr := eval.NewArray([]eval.Value{
		&eval.IntValue{Value: 10},
		&eval.IntValue{Value: 20},
		&eval.IntValue{Value: 30},
		&eval.IntValue{Value: 40},
	})
	cases := []struct {
		start, end int
		want       []int
	}{
		{1, 3, []int{20, 30}},
		{-5, 2, []int{10, 20}},
		{2, 99, []int{30, 40}},
		{3, 1, []int{}},
		{10, 20, []int{}},
		{-5, -1, []int{}},
		{0, 4, []int{10, 20, 30, 40}},
	}
	for _, tc := range cases {
		got, err := arraySliceImpl(nil, []eval.Value{arr, &eval.IntValue{Value: tc.start}, &eval.IntValue{Value: tc.end}})
		if err != nil {
			t.Fatalf("slice(%d, %d): %v", tc.start, tc.end, err)
		}
		out := got.(*eval.ArrayValue)
		if out.Len() != len(tc.want) {
			t.Fatalf("slice(%d, %d): len=%d, want %d", tc.start, tc.end, out.Len(), len(tc.want))
		}
		for i, w := range tc.want {
			e, _ := out.Get(int64(i))
			if e.(*eval.IntValue).Value != w {
				t.Errorf("slice(%d, %d)[%d] = %v, want %d", tc.start, tc.end, i, e, w)
			}
		}
	}

	// Packed float array stays packed when non-empty.
	farr := eval.NewFloatArray([]float64{1.5, 2.5, 3.5})
	fsub, err := arraySliceImpl(nil, []eval.Value{farr, &eval.IntValue{Value: 1}, &eval.IntValue{Value: 3}})
	if err != nil {
		t.Fatal(err)
	}
	fs, packed := fsub.(*eval.ArrayValue).Floats()
	if !packed || len(fs) != 2 || fs[0] != 2.5 || fs[1] != 3.5 {
		t.Fatalf("float slice = %v (packed=%v), want [2.5, 3.5] packed", fs, packed)
	}
}

func TestArrayHOFs(t *testing.T) {
	arr := eval.NewArray([]eval.Value{
		&eval.IntValue{Value: 3},
		&eval.IntValue{Value: 1},
		&eval.IntValue{Value: 4},
		&eval.IntValue{Value: 1},
		&eval.IntValue{Value: 5},
	})
	dummy := &eval.UnitValue{}

	// map (also packs all-float output)
	ctxMap := mockHOFCtx(func(v eval.Value) (eval.Value, error) {
		return &eval.FloatValue{Value: float64(v.(*eval.IntValue).Value) * 0.5}, nil
	}, nil)
	mapped, err := arrayMapImpl(ctxMap, []eval.Value{dummy, arr})
	if err != nil {
		t.Fatal(err)
	}
	fs, packed := mapped.(*eval.ArrayValue).Floats()
	if !packed || len(fs) != 5 || fs[0] != 1.5 || fs[4] != 2.5 {
		t.Fatalf("map float packing: %v (packed=%v)", fs, packed)
	}

	// foldl left-to-right order
	ctxFold := mockHOFCtx(nil, func(args []eval.Value) (eval.Value, error) {
		return &eval.IntValue{Value: args[0].(*eval.IntValue).Value*10 + args[1].(*eval.IntValue).Value}, nil
	})
	folded, err := arrayFoldlImpl(ctxFold, []eval.Value{dummy, &eval.IntValue{Value: 0}, arr})
	if err != nil || folded.(*eval.IntValue).Value != 31415 {
		t.Fatalf("foldl = %v, err=%v; want 31415", folded, err)
	}

	// filter
	ctxFilter := mockHOFCtx(func(v eval.Value) (eval.Value, error) {
		return &eval.BoolValue{Value: v.(*eval.IntValue).Value >= 3}, nil
	}, nil)
	filtered, err := arrayFilterImpl(ctxFilter, []eval.Value{dummy, arr})
	if err != nil {
		t.Fatal(err)
	}
	assertIntArray(t, filtered, 3, 4, 5)

	// filter non-bool error
	ctxBadFilter := mockHOFCtx(func(_ eval.Value) (eval.Value, error) {
		return &eval.IntValue{Value: 1}, nil
	}, nil)
	if _, err := arrayFilterImpl(ctxBadFilter, []eval.Value{dummy, arr}); err == nil || !strings.Contains(err.Error(), "bool") {
		t.Fatalf("expected bool error, got %v", err)
	}

	// sortBy stability check using (key, tag) tuples
	items := eval.NewArray([]eval.Value{
		&eval.TupleValue{Elements: []eval.Value{&eval.IntValue{Value: 2}, &eval.StringValue{Value: "a"}}},
		&eval.TupleValue{Elements: []eval.Value{&eval.IntValue{Value: 1}, &eval.StringValue{Value: "b"}}},
		&eval.TupleValue{Elements: []eval.Value{&eval.IntValue{Value: 2}, &eval.StringValue{Value: "c"}}},
		&eval.TupleValue{Elements: []eval.Value{&eval.IntValue{Value: 1}, &eval.StringValue{Value: "d"}}},
	})
	ctxSort := mockHOFCtx(nil, func(args []eval.Value) (eval.Value, error) {
		k1 := args[0].(*eval.TupleValue).Elements[0].(*eval.IntValue).Value
		k2 := args[1].(*eval.TupleValue).Elements[0].(*eval.IntValue).Value
		return &eval.IntValue{Value: k1 - k2}, nil
	})
	sorted, err := arraySortByImpl(ctxSort, []eval.Value{dummy, items})
	if err != nil {
		t.Fatal(err)
	}
	wantTags := []string{"b", "d", "a", "c"}
	sarr := sorted.(*eval.ArrayValue)
	for i, wt := range wantTags {
		e, _ := sarr.Get(int64(i))
		got := e.(*eval.TupleValue).Elements[1].(*eval.StringValue).Value
		if got != wt {
			t.Errorf("sortBy[%d] tag = %q, want %q", i, got, wt)
		}
	}

	// sortBy comparator error short-circuits
	calls := 0
	ctxErrSort := mockHOFCtx(nil, func(_ []eval.Value) (eval.Value, error) {
		calls++
		return nil, fmt.Errorf("boom")
	})
	if _, err := arraySortByImpl(ctxErrSort, []eval.Value{dummy, arr}); err == nil || !strings.Contains(err.Error(), "boom") {
		t.Fatalf("expected boom error, got %v", err)
	}
	if calls != 1 {
		t.Errorf("expected comparator to short-circuit after 1 call, got %d", calls)
	}
}

func TestArrayMatvecMatmulAntiFMA(t *testing.T) {
	e := math.Ldexp(1, -27)
	// Row dot product equals 0 without FMA, non-zero with FMA.
	matvec := lookupImpl(t, "_array_f_matvec")
	got, err := matvec(nil, []eval.Value{
		eval.NewFloatArray([]float64{1, 1 + e}),
		&eval.IntValue{Value: 1},
		&eval.IntValue{Value: 2},
		eval.NewFloatArray([]float64{-1, 1 - e}),
	})
	if err != nil {
		t.Fatal(err)
	}
	fs, packed := got.(*eval.ArrayValue).Floats()
	if !packed || len(fs) != 1 || fs[0] != 0 {
		t.Fatalf("matvec anti-FMA: got %v (packed=%v), want [0]", fs, packed)
	}

	matmul := lookupImpl(t, "_array_f_matmul")
	mgot, err := matmul(nil, []eval.Value{
		eval.NewFloatArray([]float64{1, 1 + e}),
		&eval.IntValue{Value: 1},
		&eval.IntValue{Value: 2},
		eval.NewFloatArray([]float64{-1, 1 - e}),
		&eval.IntValue{Value: 1},
	})
	if err != nil {
		t.Fatal(err)
	}
	mfs, mpacked := mgot.(*eval.ArrayValue).Floats()
	if !mpacked || len(mfs) != 1 || mfs[0] != 0 {
		t.Fatalf("matmul anti-FMA: got %v (packed=%v), want [0]", mfs, mpacked)
	}
}
