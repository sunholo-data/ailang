package builtins

import (
	"fmt"

	"github.com/sunholo-data/ailang/internal/effects"
	"github.com/sunholo-data/ailang/internal/eval"
	"github.com/sunholo-data/ailang/internal/types"
)

// _map_from_list_with: ((v, v) -> v, [(k, v)]) -> Map[k, v]
// (M-MAP-FROM-LIST-WITH). Like _map_from_list, but a repeated key keeps
// combine(old, new), called in list order, instead of only its last value.
func init() {
	err := RegisterEffectBuiltin(BuiltinSpec{
		Module:  "std/map",
		Name:    "_map_from_list_with",
		NumArgs: 2,
		IsPure:  true,
		Type:    makeMapFromListWithType,
		Impl:    mapFromListWithImpl,
		Metadata: &BuiltinMetadata{
			Description: "Build a map from key-value tuples, combining the values of repeated keys",
			LongDesc:    "Each later value x for a key replaces the stored acc with combine(acc, x), in list order. Built mutably internally, returns an immutable map. O(n log n).",
			Params: []ParamDoc{
				{Name: "combine", Description: "Pure function (old, new) -> value"},
				{Name: "pairs", Description: "List of (key, value) tuples"},
			},
			Returns:   "New map with one entry per distinct key",
			Since:     "v1.4.1",
			Stability: StabilityExperimental,
			Tags:      []string{"map", "create", "group", "count"},
			Category:  "map",
		},
	})
	if err != nil {
		panic(fmt.Sprintf("failed to register map_from_list_with: %v", err))
	}
}

func makeMapFromListWithType() types.Type {
	T := types.NewBuilder()
	k, v := T.Var("k"), T.Var("v")
	combine := T.Func(v, v).Returns(v).Build()
	pair := &types.TTuple{Elements: []types.Type{k, v}}
	return T.Func(combine, T.List(pair)).Returns(T.Map(k, v)).Build()
}

func mapFromListWithImpl(ctx *effects.EffContext, args []eval.Value) (eval.Value, error) {
	list, ok := args[1].(*eval.ListValue)
	if !ok {
		return nil, fmt.Errorf("map_from_list_with: expected List, got %T", args[1])
	}
	if ctx == nil || ctx.FnCallerN == nil {
		return nil, fmt.Errorf("map_from_list_with: FnCallerN not set (evaluator not wired)")
	}
	entries := make(map[string]*eval.MapEntry)
	for i, elem := range list.Elements {
		tuple, ok := elem.(*eval.TupleValue)
		if !ok || len(tuple.Elements) != 2 {
			return nil, fmt.Errorf("map_from_list_with: element %d is not a 2-tuple, got %T", i, elem)
		}
		key, err := eval.MapKey(tuple.Elements[0])
		if err != nil {
			return nil, fmt.Errorf("map_from_list_with: element %d: %w", i, err)
		}
		entry, seen := entries[key]
		if !seen {
			entries[key] = &eval.MapEntry{Key: tuple.Elements[0], Value: tuple.Elements[1]}
			continue
		}
		v, err := ctx.FnCallerN(args[0], []eval.Value{entry.Value, tuple.Elements[1]})
		if err != nil {
			return nil, callbackErr(err, "map_from_list_with: combine failed at element %d", i)
		}
		entry.Value = v // entry was made above, so no other value sees this write
	}
	return eval.NewMapFromGoMap(entries), nil
}
