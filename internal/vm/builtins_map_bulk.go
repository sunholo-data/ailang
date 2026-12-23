package vm

import (
	"fmt"

	"github.com/sunholo-data/ailang/internal/builtins"
	"github.com/sunholo-data/ailang/internal/bytecode"
	"github.com/sunholo-data/ailang/internal/pcoll"
)

func builtinMapFromList(args []bytecode.Value) (bytecode.Value, error) {
	if err := arity("map_from_list", args, 1); err != nil {
		return bytecode.Value{}, err
	}
	if args[0].Tag != bytecode.TagList {
		return bytecode.Value{}, fmt.Errorf("map_from_list: expected List, got %s", args[0].Tag)
	}
	entries := make([]pcoll.Entry[*bytecode.MapEntry], 0, args[0].View().Len())
	for i, e := range args[0].AsList() {
		if e.Tag != bytecode.TagTuple {
			return bytecode.Value{}, fmt.Errorf("map_from_list: element %d is not a tuple, got %s", i, e.Tag)
		}
		pair := e.AsTuple()
		if len(pair) != 2 {
			return bytecode.Value{}, fmt.Errorf("map_from_list: element %d is not a 2-tuple (has %d elements)", i, len(pair))
		}
		k, err := bytecode.MapKey(pair[0])
		if err != nil {
			return bytecode.Value{}, fmt.Errorf("map_from_list: element %d: %w", i, err)
		}
		entries = append(entries, pcoll.Entry[*bytecode.MapEntry]{Key: k, Val: &bytecode.MapEntry{Key: pair[0], Value: pair[1]}})
	}
	return bytecode.NewMapFromEntries(entries), nil
}

func mapProjection(name string, args []bytecode.Value, project func(*bytecode.MapEntry) bytecode.Value) (bytecode.Value, error) {
	if err := arity(name, args, 1); err != nil {
		return bytecode.Value{}, err
	}
	m, err := mapArg(name, args)
	if err != nil {
		return bytecode.Value{}, err
	}
	values := make([]bytecode.Value, 0, m.Len())
	m.ForEach(func(_ string, e *bytecode.MapEntry) bool {
		values = append(values, project(e))
		return true
	})
	return bytecode.NewList(values), nil
}

func builtinMapKeys(args []bytecode.Value) (bytecode.Value, error) {
	return mapProjection("map_keys", args, func(e *bytecode.MapEntry) bytecode.Value { return e.Key })
}
func builtinMapValues(args []bytecode.Value) (bytecode.Value, error) {
	return mapProjection("map_values", args, func(e *bytecode.MapEntry) bytecode.Value { return e.Value })
}
func builtinMapToList(args []bytecode.Value) (bytecode.Value, error) {
	return mapProjection("map_to_list", args, func(e *bytecode.MapEntry) bytecode.Value { return bytecode.NewTuple([]bytecode.Value{e.Key, e.Value}) })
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
	entries := make(map[string]*bytecode.MapEntry)
	for i, e := range pairs {
		if e.Tag != bytecode.TagTuple || len(e.AsTuple()) != 2 {
			return bytecode.Value{}, fmt.Errorf("map_from_list_with: element %d is not a 2-tuple, got %s", i, e.Tag)
		}
		pair := e.AsTuple()
		k, err := bytecode.MapKey(pair[0])
		if err != nil {
			return bytecode.Value{}, fmt.Errorf("map_from_list_with: element %d: %w", i, err)
		}
		entry, seen := entries[k]
		if !seen {
			entries[k] = &bytecode.MapEntry{Key: pair[0], Value: pair[1]}
			continue
		}
		if entry.Value, err = caller.CallClosure(args[0], argv.of2(entry.Value, pair[1])); err != nil {
			return bytecode.Value{}, builtins.CallbackErr(err, "map_from_list_with: combine failed at element %d", i)
		}
	}
	return bytecode.NewMap(entries), nil
}
