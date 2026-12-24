package vm

import (
	"fmt"

	"github.com/sunholo-data/ailang/internal/builtins"
	"github.com/sunholo-data/ailang/internal/bytecode"
)

// Native VM ports of the iterative std/list search/fold builtins (#1518,
// #1501). They mirror internal/builtins/list_iterative_search.go exactly;
// list_hof_parity_test.go pins the two engines together.

// listPredicateIndexVM returns the index of the first element of args[1] for
// which the closure args[0] returns true, or -1. Shared by any/findIndex.
func listPredicateIndexVM(name string, caller ClosureCaller, args []bytecode.Value) (int, error) {
	var argv callArgs // one buffer for every callback (#1501)
	if len(args) != 2 {
		return 0, fmt.Errorf("%s: expected 2 args, got %d", name[1:], len(args))
	}
	if args[1].Tag != bytecode.TagList {
		return 0, fmt.Errorf("%s: arg 1 must be list, got %s", name[1:], args[1].Tag)
	}
	elems := args[1].View()
	for i := range elems.Len() {
		v, err := caller.CallClosure(args[0], argv.of1(elems.At(i)))
		if err != nil {
			return 0, builtins.CallbackErr(err, "%s: callback error at index %d", name[1:], i)
		}
		if v.Tag != bytecode.TagBool {
			return 0, fmt.Errorf("%s: predicate must return bool, got %s at index %d", name[1:], v.Tag, i)
		}
		if v.Bool {
			return i, nil
		}
	}
	return -1, nil
}

// hofBuiltinListAny implements __list_any: (a -> bool, [a]) -> bool.
func hofBuiltinListAny(caller ClosureCaller, args []bytecode.Value) (bytecode.Value, error) {
	i, err := listPredicateIndexVM("__list_any", caller, args)
	if err != nil {
		return bytecode.Value{}, err
	}
	return bytecode.NewBool(i >= 0), nil
}

// hofBuiltinListFindIndex implements __list_findIndex: (a -> bool, [a]) -> Option[int].
func hofBuiltinListFindIndex(caller ClosureCaller, args []bytecode.Value) (bytecode.Value, error) {
	i, err := listPredicateIndexVM("__list_findIndex", caller, args)
	if err != nil {
		return bytecode.Value{}, err
	}
	if i < 0 {
		return bytecode.NewADT(bytecode.OptionType, optionTagNone), nil
	}
	return bytecode.NewADT(bytecode.OptionType, optionTagSome, bytecode.NewInt(int64(i))), nil
}

// hofBuiltinListFoldr implements __list_foldr: ((a, b) -> b, b, [a]) -> b,
// combining right-to-left.
func hofBuiltinListFoldr(caller ClosureCaller, args []bytecode.Value) (bytecode.Value, error) {
	var argv callArgs // one buffer for every callback (#1501)
	if len(args) != 3 {
		return bytecode.Value{}, fmt.Errorf("_list_foldr: expected 3 args, got %d", len(args))
	}
	fn, acc := args[0], args[1]
	if args[2].Tag != bytecode.TagList {
		return bytecode.Value{}, fmt.Errorf("_list_foldr: arg 2 must be list, got %s", args[2].Tag)
	}
	elems := args[2].View()
	var err error
	for i := elems.Len() - 1; i >= 0; i-- {
		acc, err = caller.CallClosure(fn, argv.of2(elems.At(i), acc))
		if err != nil {
			return bytecode.Value{}, builtins.CallbackErr(err, "_list_foldr: callback error at index %d", i)
		}
	}
	return acc, nil
}

// hofBuiltinListMapAccumL implements
// __list_mapAccumL: ((s, a) -> (b, s), s, [a]) -> ([b], s).
func hofBuiltinListMapAccumL(caller ClosureCaller, args []bytecode.Value) (bytecode.Value, error) {
	var argv callArgs // one buffer for every callback (#1501)
	if len(args) != 3 {
		return bytecode.Value{}, fmt.Errorf("_list_mapAccumL: expected 3 args, got %d", len(args))
	}
	fn, state := args[0], args[1]
	if args[2].Tag != bytecode.TagList {
		return bytecode.Value{}, fmt.Errorf("_list_mapAccumL: arg 2 must be list, got %s", args[2].Tag)
	}
	elems := args[2].View()
	out := make([]bytecode.Value, elems.Len())
	for i := range out {
		v, err := caller.CallClosure(fn, argv.of2(state, elems.At(i)))
		if err != nil {
			return bytecode.Value{}, builtins.CallbackErr(err, "_list_mapAccumL: callback error at index %d", i)
		}
		if v.Tag != bytecode.TagTuple || len(v.AsTuple()) != 2 {
			return bytecode.Value{}, fmt.Errorf("_list_mapAccumL: step must return a pair (output, state), got %s at index %d", v.Tag, i)
		}
		pair := v.AsTuple()
		out[i], state = pair[0], pair[1]
	}
	return bytecode.NewTuple([]bytecode.Value{bytecode.NewList(out), state}), nil
}

// appendUpTo appends the elements of list to dst until dst holds limit. It
// reads through a view, so a long unwritten range is not built for a prefix.
func appendUpTo(dst []bytecode.Value, list bytecode.Value, limit int) []bytecode.Value {
	view := list.View()
	for i := range min(view.Len(), limit-len(dst)) {
		dst = append(dst, view.At(i))
	}
	return dst
}

// hofBuiltinListTakeMap implements __list_takeMap: (int, a -> b, [a]) -> [b].
// f runs on the first n elements only.
func hofBuiltinListTakeMap(caller ClosureCaller, args []bytecode.Value) (bytecode.Value, error) {
	var argv callArgs // one buffer for every callback (#1501)
	if err := arity("_list_takeMap", args, 3); err != nil {
		return bytecode.Value{}, err
	}
	n, err := intArg("_list_takeMap", args, 0)
	if err != nil {
		return bytecode.Value{}, err
	}
	if args[2].Tag != bytecode.TagList {
		return bytecode.Value{}, fmt.Errorf("_list_takeMap: arg 2 must be list, got %s", args[2].Tag)
	}
	elems := args[2].View()
	out := make([]bytecode.Value, max(0, min(n, elems.Len())))
	for i := range out {
		if out[i], err = caller.CallClosure(args[1], argv.of1(elems.At(i))); err != nil {
			return bytecode.Value{}, builtins.CallbackErr(err, "_list_takeMap: callback error at index %d", i)
		}
	}
	return bytecode.NewWholeList(out), nil
}

// hofBuiltinListTakeFlatMap implements __list_takeFlatMap:
// (int, a -> [b], [a]) -> [b]. f stops being called once n results exist.
func hofBuiltinListTakeFlatMap(caller ClosureCaller, args []bytecode.Value) (bytecode.Value, error) {
	var argv callArgs // one buffer for every callback (#1501)
	if err := arity("_list_takeFlatMap", args, 3); err != nil {
		return bytecode.Value{}, err
	}
	n, err := intArg("_list_takeFlatMap", args, 0)
	if err != nil {
		return bytecode.Value{}, err
	}
	if args[2].Tag != bytecode.TagList {
		return bytecode.Value{}, fmt.Errorf("_list_takeFlatMap: arg 2 must be list, got %s", args[2].Tag)
	}
	elems := args[2].View()
	out := make([]bytecode.Value, 0, max(0, min(n, elems.Len())))
	for i := 0; i < elems.Len() && len(out) < n; i++ {
		v, err := caller.CallClosure(args[1], argv.of1(elems.At(i)))
		if err != nil {
			return bytecode.Value{}, builtins.CallbackErr(err, "_list_takeFlatMap: callback error")
		}
		if v.Tag != bytecode.TagList {
			return bytecode.Value{}, fmt.Errorf("_list_takeFlatMap: callback must return a List, got %s", v.Tag)
		}
		out = appendUpTo(out, v, n)
	}
	return bytecode.NewList(out), nil
}
