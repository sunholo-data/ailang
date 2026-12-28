package builtins

import (
	"fmt"
	"sort"

	"github.com/sunholo-data/ailang/internal/effects"
	"github.com/sunholo-data/ailang/internal/eval"
	"github.com/sunholo-data/ailang/internal/types"
)

// Core-2 polymorphic bulk and higher-order operations on Array[a].
//
// slice clamps start/end safely to [0, len]. map, foldl, filter, and sortBy
// match std/list's parameter ordering and comparator conventions, preserve
// packed float storage when all result elements are floats, and are
// effect-polymorphic in the callback's row tail.

func init() {
	registerArraySlice()
	registerArrayMap()
	registerArrayFoldl()
	registerArrayFilter()
	registerArraySortBy()
}

// arrayFromEvalSlice packs into an unboxed float array when non-empty and
// every element is a float, matching eval.NewArray's convention.
func arrayFromEvalSlice(elems []eval.Value) *eval.ArrayValue {
	if len(elems) == 0 {
		return eval.NewArray([]eval.Value{})
	}
	if _, ok := elems[0].(*eval.FloatValue); ok {
		fs := make([]float64, len(elems))
		allFloat := true
		for i, e := range elems {
			f, ok := e.(*eval.FloatValue)
			if !ok {
				allFloat = false
				break
			}
			fs[i] = f.Value
		}
		if allFloat {
			return eval.NewFloatArray(fs)
		}
	}
	return eval.NewArray(elems)
}

func registerArraySlice() {
	registerArrayBuiltinSince("_array_slice",
		"Return a contiguous sub-array [start, end) with bounds clamped to [0, length]",
		"v1.7.0",
		3,
		func() types.Type {
			T := types.NewBuilder()
			a := T.Var("a")
			arr := &types.TArray{Element: a}
			return T.Func(arr, T.Int(), T.Int()).Returns(arr).Build()
		},
		arraySliceImpl)
}

func arraySliceImpl(_ *effects.EffContext, args []eval.Value) (eval.Value, error) {
	arr, ok := args[0].(*eval.ArrayValue)
	if !ok {
		return nil, fmt.Errorf("slice: arg 0 must be an Array, got %T", args[0])
	}
	startVal, ok := args[1].(*eval.IntValue)
	if !ok {
		return nil, fmt.Errorf("slice: arg 1 (start) must be int, got %T", args[1])
	}
	endVal, ok := args[2].(*eval.IntValue)
	if !ok {
		return nil, fmt.Errorf("slice: arg 2 (end) must be int, got %T", args[2])
	}
	n := arr.Len()
	s := max(0, min(startVal.Value, n))
	e := max(0, min(endVal.Value, n))
	if e <= s {
		return eval.NewArray([]eval.Value{}), nil
	}
	if floats, packed := arr.Floats(); packed {
		out := make([]float64, e-s)
		copy(out, floats[s:e])
		return eval.NewFloatArray(out), nil
	}
	src := arr.Elements()
	out := make([]eval.Value, e-s)
	copy(out, src[s:e])
	return arrayFromEvalSlice(out), nil
}

func registerArrayMap() {
	registerArrayBuiltinSince("_array_map",
		"Apply a function to each element of an array left-to-right, returning a new array",
		"v1.7.0",
		2,
		func() types.Type {
			T := types.NewBuilder()
			a := T.Var("a")
			b := T.Var("b")
			arrA := &types.TArray{Element: a}
			arrB := &types.TArray{Element: b}
			fn := T.Func(a).Returns(b).RowTail(effectPolyRow).Build()
			return T.Func(fn, arrA).Returns(arrB).RowTail(effectPolyRow).Build()
		},
		arrayMapImpl)
}

func arrayMapImpl(ctx *effects.EffContext, args []eval.Value) (eval.Value, error) {
	fn := args[0]
	arr, ok := args[1].(*eval.ArrayValue)
	if !ok {
		return nil, fmt.Errorf("map: arg 1 must be an Array, got %T", args[1])
	}
	if ctx == nil || ctx.FnCaller == nil {
		return nil, fmt.Errorf("map: FnCaller not set (evaluator not wired)")
	}
	n := arr.Len()
	out := make([]eval.Value, n)
	for i := 0; i < n; i++ {
		elem, _ := arr.Get(int64(i))
		v, err := ctx.FnCaller(fn, elem)
		if err != nil {
			return nil, CallbackErr(err, "_array_map: callback error at index %d", i)
		}
		out[i] = v
	}
	return arrayFromEvalSlice(out), nil
}

func registerArrayFoldl() {
	registerArrayBuiltinSince("_array_foldl",
		"Left fold over an array with an accumulator (iterative)",
		"v1.7.0",
		3,
		func() types.Type {
			T := types.NewBuilder()
			a := T.Var("a")
			b := T.Var("b")
			arrA := &types.TArray{Element: a}
			fn := T.Func(b, a).Returns(b).RowTail(effectPolyRow).Build()
			return T.Func(fn, b, arrA).Returns(b).RowTail(effectPolyRow).Build()
		},
		arrayFoldlImpl)
}

func arrayFoldlImpl(ctx *effects.EffContext, args []eval.Value) (eval.Value, error) {
	fn := args[0]
	acc := args[1]
	arr, ok := args[2].(*eval.ArrayValue)
	if !ok {
		return nil, fmt.Errorf("foldl: arg 2 must be an Array, got %T", args[2])
	}
	if ctx == nil || ctx.FnCallerN == nil {
		return nil, fmt.Errorf("foldl: FnCallerN not set (evaluator not wired)")
	}
	n := arr.Len()
	for i := 0; i < n; i++ {
		elem, _ := arr.Get(int64(i))
		var err error
		acc, err = ctx.FnCallerN(fn, []eval.Value{acc, elem})
		if err != nil {
			return nil, CallbackErr(err, "_array_foldl: callback error at index %d", i)
		}
	}
	return acc, nil
}

func registerArrayFilter() {
	registerArrayBuiltinSince("_array_filter",
		"Keep array elements satisfying a predicate, preserving order",
		"v1.7.0",
		2,
		func() types.Type {
			T := types.NewBuilder()
			a := T.Var("a")
			arrA := &types.TArray{Element: a}
			pred := T.Func(a).Returns(&types.TCon{Name: "bool"}).RowTail(effectPolyRow).Build()
			return T.Func(pred, arrA).Returns(arrA).RowTail(effectPolyRow).Build()
		},
		arrayFilterImpl)
}

func arrayFilterImpl(ctx *effects.EffContext, args []eval.Value) (eval.Value, error) {
	pred := args[0]
	arr, ok := args[1].(*eval.ArrayValue)
	if !ok {
		return nil, fmt.Errorf("filter: arg 1 must be an Array, got %T", args[1])
	}
	if ctx == nil || ctx.FnCaller == nil {
		return nil, fmt.Errorf("filter: FnCaller not set (evaluator not wired)")
	}
	n := arr.Len()
	out := make([]eval.Value, 0, n)
	for i := 0; i < n; i++ {
		elem, _ := arr.Get(int64(i))
		v, err := ctx.FnCaller(pred, elem)
		if err != nil {
			return nil, CallbackErr(err, "_array_filter: callback error at index %d", i)
		}
		bv, ok := v.(*eval.BoolValue)
		if !ok {
			return nil, fmt.Errorf("_array_filter: predicate must return bool, got %T at index %d", v, i)
		}
		if bv.Value {
			out = append(out, elem)
		}
	}
	return arrayFromEvalSlice(out), nil
}

func registerArraySortBy() {
	registerArrayBuiltinSince("_array_sortBy",
		"Stable sort of an array using a comparator function (cmp(a, b) < 0 means a precedes b)",
		"v1.7.0",
		2,
		func() types.Type {
			T := types.NewBuilder()
			a := T.Var("a")
			arrA := &types.TArray{Element: a}
			cmp := T.Func(a, a).Returns(T.Int()).RowTail(effectPolyRow).Build()
			return T.Func(cmp, arrA).Returns(arrA).RowTail(effectPolyRow).Build()
		},
		arraySortByImpl)
}

func arraySortByImpl(ctx *effects.EffContext, args []eval.Value) (eval.Value, error) {
	cmp := args[0]
	arr, ok := args[1].(*eval.ArrayValue)
	if !ok {
		return nil, fmt.Errorf("sortBy: arg 1 must be an Array, got %T", args[1])
	}
	if ctx == nil || ctx.FnCallerN == nil {
		return nil, fmt.Errorf("sortBy: FnCallerN not set (evaluator not wired)")
	}
	n := arr.Len()
	result := make([]eval.Value, n)
	copy(result, arr.Elements())
	// sort.SliceStable cannot return an error, so record the first comparator
	// failure and short-circuit remaining comparisons (matches _list_sortBy).
	var cmpErr error
	sort.SliceStable(result, func(i, j int) bool {
		if cmpErr != nil {
			return false
		}
		v, err := ctx.FnCallerN(cmp, []eval.Value{result[i], result[j]})
		if err != nil {
			cmpErr = CallbackErr(err, "_array_sortBy: comparator error")
			return false
		}
		iv, ok := v.(*eval.IntValue)
		if !ok {
			cmpErr = fmt.Errorf("_array_sortBy: comparator must return int, got %T", v)
			return false
		}
		return iv.Value < 0
	})
	if cmpErr != nil {
		return nil, cmpErr
	}
	return arrayFromEvalSlice(result), nil
}
