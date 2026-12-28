package vm

import (
	"fmt"

	"github.com/sunholo-data/ailang/internal/builtins"
	"github.com/sunholo-data/ailang/internal/bytecode"
)

// Native polymorphic std/array builtins. Like the list ports in
// builtins_list_poly.go these cannot use the generic adapter (elements may be
// ADTs or closures). Semantics, including which results use the packed float
// store, mirror internal/builtins/array.go and array_float.go; the parity test
// in builtins_array_poly_test.go holds them together.

// packedOrBoxed builds an array from elems, taking ownership: packed when they
// are all floats (as eval.NewArray does) or all ints, boxed otherwise.
func packedOrBoxed(elems []bytecode.Value) bytecode.Value {
	if packed, ok := pack(elems); ok {
		return packed
	}
	return bytecode.NewArray(elems)
}

// pack copies elems into an unboxed array when they are all floats or all ints.
// It only reads elems. The empty array is always boxed.
func pack(elems []bytecode.Value) (bytecode.Value, bool) {
	if len(elems) == 0 {
		return bytecode.Value{}, false
	}
	switch elems[0].Tag {
	case bytecode.TagFloat:
		fs := make([]float64, len(elems))
		for i := range elems {
			if elems[i].Tag != bytecode.TagFloat {
				return bytecode.Value{}, false
			}
			fs[i] = elems[i].Float()
		}
		return bytecode.NewFloatArray(fs), true
	case bytecode.TagInt:
		ns := make([]int64, len(elems))
		for i := range elems {
			if elems[i].Tag != bytecode.TagInt {
				return bytecode.Value{}, false
			}
			ns[i] = elems[i].Int
		}
		return bytecode.NewIntArray(ns), true
	}
	return bytecode.Value{}, false
}

func arrayArg(name string, args []bytecode.Value, i int) (*bytecode.ArrayObj, error) {
	if args[i].Tag != bytecode.TagArray {
		return nil, fmt.Errorf("%s: expected Array, got %s", name, args[i].Tag)
	}
	return args[i].AsArray(), nil
}

// boxedElems returns the elements as a fresh slice the caller may modify.
func boxedElems(a *bytecode.ArrayObj) []bytecode.Value {
	out := make([]bytecode.Value, a.Len())
	for i := range out {
		out[i] = a.At(i)
	}
	return out
}

// builtinArrayEmpty implements __array_empty: () -> Array[a].
func builtinArrayEmpty(_ []bytecode.Value) (bytecode.Value, error) {
	return bytecode.NewArray([]bytecode.Value{}), nil
}

// builtinArrayMake implements __array_make: (int, a) -> Array[a].
func builtinArrayMake(args []bytecode.Value) (bytecode.Value, error) {
	if err := arity("array_make", args, 2); err != nil {
		return bytecode.Value{}, err
	}
	n, err := intArg("array_make", args, 0)
	if err != nil {
		return bytecode.Value{}, err
	}
	if n < 0 {
		return bytecode.Value{}, fmt.Errorf("array_make: size cannot be negative, got %d", n)
	}
	if args[1].Tag == bytecode.TagFloat {
		fs := make([]float64, n)
		for i := range fs {
			fs[i] = args[1].Float()
		}
		if n == 0 {
			return bytecode.NewArray([]bytecode.Value{}), nil
		}
		return bytecode.NewFloatArray(fs), nil
	}
	if args[1].Tag == bytecode.TagInt && n > 0 {
		ns := make([]int64, n)
		for i := range ns {
			ns[i] = args[1].Int
		}
		return bytecode.NewIntArray(ns), nil
	}
	elems := make([]bytecode.Value, n)
	for i := range elems {
		elems[i] = args[1]
	}
	return bytecode.NewArray(elems), nil
}

func arrayIndex(name string, args []bytecode.Value) (bytecode.Value, error) {
	if err := arity(name, args, 2); err != nil {
		return bytecode.Value{}, err
	}
	a, err := arrayArg(name, args, 0)
	if err != nil {
		return bytecode.Value{}, err
	}
	i, err := intArg(name, args, 1)
	if err != nil {
		return bytecode.Value{}, err
	}
	if i < 0 || i >= a.Len() {
		return bytecode.Value{}, fmt.Errorf("%s: index %d out of bounds (array length: %d)", name, i, a.Len())
	}
	return a.At(i), nil
}

// builtinArrayGet implements __array_get: (Array[a], int) -> a.
func builtinArrayGet(args []bytecode.Value) (bytecode.Value, error) {
	return arrayIndex("array_get", args)
}

// builtinArrayUnsafeGet implements __array_unsafe_get (same contract as get).
func builtinArrayUnsafeGet(args []bytecode.Value) (bytecode.Value, error) {
	return arrayIndex("array_unsafe_get", args)
}

// builtinArrayLength implements __array_length: Array[a] -> int.
func builtinArrayLength(args []bytecode.Value) (bytecode.Value, error) {
	if err := arity("array_length", args, 1); err != nil {
		return bytecode.Value{}, err
	}
	a, err := arrayArg("array_length", args, 0)
	if err != nil {
		return bytecode.Value{}, err
	}
	return bytecode.NewInt(int64(a.Len())), nil
}

// builtinArraySet implements __array_set: (Array[a], int, a) -> Array[a],
// copy-on-write; out of bounds is an error.
func builtinArraySet(args []bytecode.Value) (bytecode.Value, error) {
	if err := arity("array_set", args, 3); err != nil {
		return bytecode.Value{}, err
	}
	a, err := arrayArg("array_set", args, 0)
	if err != nil {
		return bytecode.Value{}, err
	}
	i, err := intArg("array_set", args, 1)
	if err != nil {
		return bytecode.Value{}, err
	}
	if i < 0 || i >= a.Len() {
		return bytecode.Value{}, fmt.Errorf("array_set: index %d out of bounds (array length: %d)", i, a.Len())
	}
	if a.Floats != nil && args[2].Tag == bytecode.TagFloat {
		fs := append([]float64(nil), a.Floats...)
		fs[i] = args[2].Float()
		return bytecode.NewFloatArray(fs), nil
	}
	if a.Ints != nil && args[2].Tag == bytecode.TagInt {
		ns := append([]int64(nil), a.Ints...)
		ns[i] = args[2].Int
		return bytecode.NewIntArray(ns), nil
	}
	elems := boxedElems(a)
	elems[i] = args[2]
	return packedOrBoxed(elems), nil
}

// builtinArrayFromList implements __array_from_list: [a] -> Array[a].
// Floats and ints are packed. Otherwise a list that owns its whole buffer (a map
// result) lends it to the array: neither is ever mutated. Any other is copied, so an array never keeps a
// larger buffer alive.
func builtinArrayFromList(args []bytecode.Value) (bytecode.Value, error) {
	if err := arity("array_from_list", args, 1); err != nil {
		return bytecode.Value{}, err
	}
	xs, err := listArg("array_from_list", args, 0)
	if err != nil {
		return bytecode.Value{}, err
	}
	if packed, ok := pack(xs); ok {
		return packed, nil
	}
	if !args[0].WholeList() {
		xs = append([]bytecode.Value{}, xs...)
	}
	return bytecode.NewArray(xs), nil
}

// builtinArrayToList implements __array_to_list: Array[a] -> [a].
func builtinArrayToList(args []bytecode.Value) (bytecode.Value, error) {
	if err := arity("array_to_list", args, 1); err != nil {
		return bytecode.Value{}, err
	}
	a, err := arrayArg("array_to_list", args, 0)
	if err != nil {
		return bytecode.Value{}, err
	}
	return bytecode.NewList(boxedElems(a)), nil
}

// builtinArrayAppend implements __array_append: (Array[a], a) -> Array[a].
func builtinArrayAppend(args []bytecode.Value) (bytecode.Value, error) {
	if err := arity("array_append", args, 2); err != nil {
		return bytecode.Value{}, err
	}
	a, err := arrayArg("array_append", args, 0)
	if err != nil {
		return bytecode.Value{}, err
	}
	if a.Floats != nil && args[1].Tag == bytecode.TagFloat {
		fs := append(append(make([]float64, 0, len(a.Floats)+1), a.Floats...), args[1].Float())
		return bytecode.NewFloatArray(fs), nil
	}
	if a.Ints != nil && args[1].Tag == bytecode.TagInt {
		ns := append(append(make([]int64, 0, len(a.Ints)+1), a.Ints...), args[1].Int)
		return bytecode.NewIntArray(ns), nil
	}
	return packedOrBoxed(append(boxedElems(a), args[1])), nil
}

// builtinArraySlice implements __array_slice: (Array[a], int, int) -> Array[a]
// with start/end clamped safely to [0, len].
func builtinArraySlice(args []bytecode.Value) (bytecode.Value, error) {
	if err := arity("slice", args, 3); err != nil {
		return bytecode.Value{}, err
	}
	a, err := arrayArg("slice", args, 0)
	if err != nil {
		return bytecode.Value{}, err
	}
	start, err := intArg("slice", args, 1)
	if err != nil {
		return bytecode.Value{}, err
	}
	end, err := intArg("slice", args, 2)
	if err != nil {
		return bytecode.Value{}, err
	}
	n := a.Len()
	s := max(0, min(start, n))
	e := max(0, min(end, n))
	if e <= s {
		return bytecode.NewArray([]bytecode.Value{}), nil
	}
	if a.Floats != nil {
		fs := make([]float64, e-s)
		copy(fs, a.Floats[s:e])
		return bytecode.NewFloatArray(fs), nil
	}
	if a.Ints != nil {
		ns := make([]int64, e-s)
		copy(ns, a.Ints[s:e])
		return bytecode.NewIntArray(ns), nil
	}
	out := make([]bytecode.Value, e-s)
	copy(out, a.Elems[s:e])
	return packedOrBoxed(out), nil
}

// builtinArrayUpdateMany implements __array_update_many:
// (Array[a], [(int, a)]) -> Array[a]; later writes win, out of bounds is an
// error, one copy.
func builtinArrayUpdateMany(args []bytecode.Value) (bytecode.Value, error) {
	if err := arity("updateMany", args, 2); err != nil {
		return bytecode.Value{}, err
	}
	a, err := arrayArg("updateMany", args, 0)
	if err != nil {
		return bytecode.Value{}, err
	}
	writes, err := listArg("updateMany", args, 1)
	if err != nil {
		return bytecode.Value{}, err
	}
	out := boxedElems(a)
	for _, w := range writes {
		if w.Tag != bytecode.TagTuple || len(w.AsTuple()) != 2 || w.AsTuple()[0].Tag != bytecode.TagInt {
			return bytecode.Value{}, fmt.Errorf("updateMany: each write must be an (int, value) pair, got %s", w.Tag)
		}
		i := int(w.AsTuple()[0].Int)
		if i < 0 || i >= len(out) {
			return bytecode.Value{}, fmt.Errorf("updateMany: index %d out of bounds (array length: %d)", i, len(out))
		}
		out[i] = w.AsTuple()[1]
	}
	return packedOrBoxed(out), nil
}

// hofBuiltinArrayAccumulate implements __array_accumulate:
// (Array[a], [(int, a)], (a, a) -> a) -> Array[a]. One copy, then
// out[i] = combine(out[i], x) for each write in list order; out of bounds is
// an error. Mirrors the evaluator's _array_accumulate.
func hofBuiltinArrayAccumulate(caller ClosureCaller, args []bytecode.Value) (bytecode.Value, error) {
	var argv callArgs // one buffer for every callback (#1501)
	if err := arity("accumulate", args, 3); err != nil {
		return bytecode.Value{}, err
	}
	a, err := arrayArg("accumulate", args, 0)
	if err != nil {
		return bytecode.Value{}, err
	}
	writes, err := listArg("accumulate", args, 1)
	if err != nil {
		return bytecode.Value{}, err
	}
	combine := args[2]
	out := boxedElems(a)
	for j, w := range writes {
		if w.Tag != bytecode.TagTuple || len(w.AsTuple()) != 2 || w.AsTuple()[0].Tag != bytecode.TagInt {
			return bytecode.Value{}, fmt.Errorf("accumulate: write %d must be an (int, value) pair, got %s", j, w.Tag)
		}
		pair := w.AsTuple()
		i := int(pair[0].Int)
		if i < 0 || i >= len(out) {
			return bytecode.Value{}, fmt.Errorf("accumulate: index %d out of bounds (array length: %d)", i, len(out))
		}
		v, err := caller.CallClosure(combine, argv.of2(out[i], pair[1]))
		if err != nil {
			return bytecode.Value{}, builtins.CallbackErr(err, "accumulate: combine failed at write %d", j)
		}
		out[i] = v
	}
	return packedOrBoxed(out), nil
}
