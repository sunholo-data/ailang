package vm

import (
	"fmt"

	"github.com/sunholo-data/ailang/internal/builtins"
	"github.com/sunholo-data/ailang/internal/bytecode"
)

func builtinMapFromList(args []bytecode.Value) (bytecode.Value, error) {
	if err := arity("map_from_list", args, 1); err != nil {
		return bytecode.Value{}, err
	}
	if args[0].Tag != bytecode.TagList {
		return bytecode.Value{}, fmt.Errorf("map_from_list: expected List, got %s", args[0].Tag)
	}
	b := bytecode.NewMapBuilder(args[0].View().Len())
	for i, e := range args[0].AsList() {
		if e.Tag != bytecode.TagTuple {
			return bytecode.Value{}, fmt.Errorf("map_from_list: element %d is not a tuple, got %s", i, e.Tag)
		}
		pair := e.AsTuple()
		if len(pair) != 2 {
			return bytecode.Value{}, fmt.Errorf("map_from_list: element %d is not a 2-tuple (has %d elements)", i, len(pair))
		}
		if err := b.Put(&pair[0], &pair[1]); err != nil {
			return bytecode.Value{}, fmt.Errorf("map_from_list: element %d: %w", i, err)
		}
	}
	return b.Done(), nil
}

func mapProjection(name string, args []bytecode.Value, project func(k, v *bytecode.Value) bytecode.Value) (bytecode.Value, error) {
	if err := arity(name, args, 1); err != nil {
		return bytecode.Value{}, err
	}
	m, err := mapArg(name, args)
	if err != nil {
		return bytecode.Value{}, err
	}
	values := make([]bytecode.Value, 0, m.Len())
	m.Walk(func(k, v *bytecode.Value) { values = append(values, project(k, v)) })
	return bytecode.NewList(values), nil
}

func builtinMapKeys(args []bytecode.Value) (bytecode.Value, error) {
	return mapProjection("map_keys", args, func(k, _ *bytecode.Value) bytecode.Value { return *k })
}
func builtinMapValues(args []bytecode.Value) (bytecode.Value, error) {
	return mapProjection("map_values", args, func(_, v *bytecode.Value) bytecode.Value { return *v })
}
func builtinMapToList(args []bytecode.Value) (bytecode.Value, error) {
	return mapProjection("map_to_list", args, func(k, v *bytecode.Value) bytecode.Value { return bytecode.NewTuple([]bytecode.Value{*k, *v}) })
}

// hofBuiltinMapFromListWith implements __map_from_list_with:
// ((v, v) -> v, [(k, v)]) -> Map[k, v]. A repeated key keeps combine(old, new),
// called in list order. Mirrors the evaluator's _map_from_list_with.
func hofBuiltinMapFromListWith(caller ClosureCaller, args []bytecode.Value) (bytecode.Value, error) {
	var argv callArgs // one buffer for every callback (#1501)
	if err := arity("map_from_list_with", args, 2); err != nil {
		return bytecode.Value{}, err
	}
	pairs, err := listArg("map_from_list_with", args, 1)
	if err != nil {
		return bytecode.Value{}, err
	}
	b := bytecode.NewMapBuilder(0) // the keys are often few
	for i, e := range pairs {
		if e.Tag != bytecode.TagTuple || len(e.AsTuple()) != 2 {
			return bytecode.Value{}, fmt.Errorf("map_from_list_with: element %d is not a 2-tuple, got %s", i, e.Tag)
		}
		pair := e.AsTuple()
		held, err := b.PutNew(&pair[0], &pair[1])
		if err != nil {
			return bytecode.Value{}, fmt.Errorf("map_from_list_with: element %d: %w", i, err)
		}
		if held == nil {
			continue
		}
		if *held, err = caller.CallClosure(args[0], argv.of2(*held, pair[1])); err != nil {
			return bytecode.Value{}, builtins.CallbackErr(err, "map_from_list_with: combine failed at element %d", i)
		}
	}
	return b.Done(), nil
}
