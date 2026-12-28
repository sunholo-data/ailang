package vm

import (
	"fmt"
	"sort"

	"github.com/sunholo-data/ailang/internal/builtins"
	"github.com/sunholo-data/ailang/internal/bytecode"
)

// Native VM implementations of Core-2 higher-order std/array builtins.
// Semantics match internal/builtins/array_ops.go exactly.

// hofBuiltinArrayMap implements __array_map: (a -> b, Array[a]) -> Array[b].
func hofBuiltinArrayMap(caller ClosureCaller, args []bytecode.Value) (bytecode.Value, error) {
	var argv callArgs
	if err := arity("_array_map", args, 2); err != nil {
		return bytecode.Value{}, err
	}
	fn := args[0]
	a, err := arrayArg("map", args, 1)
	if err != nil {
		return bytecode.Value{}, err
	}
	n := a.Len()
	out := make([]bytecode.Value, n)
	for i := 0; i < n; i++ {
		v, err := caller.CallClosure(fn, argv.of1(a.At(i)))
		if err != nil {
			return bytecode.Value{}, builtins.CallbackErr(err, "_array_map: callback error at index %d", i)
		}
		out[i] = v
	}
	return packedOrBoxed(out), nil
}

// hofBuiltinArrayFoldl implements __array_foldl: ((b, a) -> b, b, Array[a]) -> b.
func hofBuiltinArrayFoldl(caller ClosureCaller, args []bytecode.Value) (bytecode.Value, error) {
	var argv callArgs
	if err := arity("_array_foldl", args, 3); err != nil {
		return bytecode.Value{}, err
	}
	fn, acc := args[0], args[1]
	a, err := arrayArg("foldl", args, 2)
	if err != nil {
		return bytecode.Value{}, err
	}
	n := a.Len()
	for i := 0; i < n; i++ {
		acc, err = caller.CallClosure(fn, argv.of2(acc, a.At(i)))
		if err != nil {
			return bytecode.Value{}, builtins.CallbackErr(err, "_array_foldl: callback error at index %d", i)
		}
	}
	return acc, nil
}

// hofBuiltinArrayFilter implements __array_filter: (a -> bool, Array[a]) -> Array[a].
func hofBuiltinArrayFilter(caller ClosureCaller, args []bytecode.Value) (bytecode.Value, error) {
	var argv callArgs
	if err := arity("_array_filter", args, 2); err != nil {
		return bytecode.Value{}, err
	}
	pred := args[0]
	a, err := arrayArg("filter", args, 1)
	if err != nil {
		return bytecode.Value{}, err
	}
	n := a.Len()
	out := make([]bytecode.Value, 0, n)
	for i := 0; i < n; i++ {
		elem := a.At(i)
		v, err := caller.CallClosure(pred, argv.of1(elem))
		if err != nil {
			return bytecode.Value{}, builtins.CallbackErr(err, "_array_filter: callback error at index %d", i)
		}
		if v.Tag != bytecode.TagBool {
			return bytecode.Value{}, fmt.Errorf("_array_filter: predicate must return bool, got %s at index %d", v.Tag, i)
		}
		if v.Bool {
			out = append(out, elem)
		}
	}
	return packedOrBoxed(out), nil
}

// hofBuiltinArraySortBy implements __array_sortBy: ((a, a) -> int, Array[a]) -> Array[a].
// Stable sort matching _list_sortBy and the evaluator's _array_sortBy.
func hofBuiltinArraySortBy(caller ClosureCaller, args []bytecode.Value) (bytecode.Value, error) {
	var argv callArgs
	if err := arity("_array_sortBy", args, 2); err != nil {
		return bytecode.Value{}, err
	}
	cmp := args[0]
	a, err := arrayArg("sortBy", args, 1)
	if err != nil {
		return bytecode.Value{}, err
	}
	result := boxedElems(a)
	var cmpErr error
	sort.SliceStable(result, func(i, j int) bool {
		if cmpErr != nil {
			return false
		}
		v, err := caller.CallClosure(cmp, argv.of2(result[i], result[j]))
		if err != nil {
			cmpErr = builtins.CallbackErr(err, "_array_sortBy: comparator error")
			return false
		}
		if v.Tag != bytecode.TagInt {
			cmpErr = fmt.Errorf("_array_sortBy: comparator must return int, got %s", v.Tag)
			return false
		}
		return v.Int < 0
	})
	if cmpErr != nil {
		return bytecode.Value{}, cmpErr
	}
	return packedOrBoxed(result), nil
}
