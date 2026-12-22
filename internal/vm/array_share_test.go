package vm

import (
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/bytecode"
)

// TST-GRID-03: Array.fromList may share storage only with a list that owns its
// whole buffer. Sharing a slice of a longer list would keep the rest alive.
func TestArrayFromListSharesOnlyWholeLists(t *testing.T) {
	fromList := nativeBuiltin(t, "__array_from_list")
	shares := func(xs bytecode.Value) bool {
		t.Helper()
		arr, err := fromList([]bytecode.Value{xs})
		if err != nil {
			t.Fatal(err)
		}
		return &arr.AsArray().Elems[0] == &xs.AsList()[0]
	}
	// Strings, because float and int lists are packed instead of shared.
	texts := make([]bytecode.Value, 100)
	for i := range texts {
		texts[i] = bytecode.NewString("s")
	}
	whole := bytecode.NewWholeList(texts)
	if !shares(whole) {
		t.Error("whole list was copied; it should be shared")
	}
	for _, op := range []string{"__list_take", "__list_drop"} {
		part, err := nativeBuiltin(t, op)([]bytecode.Value{i64(50), whole})
		if err != nil {
			t.Fatal(err)
		}
		if shares(part) {
			t.Errorf("%s of a whole list was shared; it pins the longer buffer", op)
		}
	}
	if shares(whole.Obj.(*bytecode.ListObj).Cons(bytecode.NewString("h"))) {
		t.Error("cons result was shared; its buffer has spare capacity")
	}
	if shares(bytecode.NewList(texts)) {
		t.Error("a list not marked whole was shared")
	}
}

// Writing to an array built from a shared list must not change the list.
func TestArraySetAfterSharingLeavesListAlone(t *testing.T) {
	xs, err := nativeBuiltin(t, "__list_range")([]bytecode.Value{i64(0), i64(4)})
	if err != nil {
		t.Fatal(err)
	}
	arr, err := nativeBuiltin(t, "__array_from_list")([]bytecode.Value{xs})
	if err != nil {
		t.Fatal(err)
	}
	write := bytecode.NewTuple([]bytecode.Value{i64(1), i64(99)})
	for ir, args := range map[string][]bytecode.Value{
		"__array_set":         {arr, i64(0), i64(99)},
		"__array_append":      {arr, i64(99)},
		"__array_update_many": {arr, bytecode.NewList([]bytecode.Value{write})},
	} {
		if _, err := nativeBuiltin(t, ir)(args); err != nil {
			t.Fatalf("%s: %v", ir, err)
		}
	}
	if !runtimeEq(xs, ints(0, 1, 2, 3)) || !runtimeEq(arr, boxed(0, 1, 2, 3)) {
		t.Errorf("source changed: list %s, array %s", xs, arr)
	}
}

// Lists, tails and arrays share storage, so no builtin may write to an input.
// Every native and higher-order list and array builtin runs on inputs with
// spare capacity behind them; both the visible elements and the spare slots
// must be unchanged, whether the call succeeds or fails.
func TestBuiltinsNeverWriteTheirInputs(t *testing.T) {
	const n, spare = 6, 4
	backing := func(from int64) []bytecode.Value {
		vs := make([]bytecode.Value, n+spare)
		for i := range vs {
			vs[i] = i64(from - int64(i)) // descending, so a sort in place would show
		}
		return vs
	}
	machine := NewVM(bytecode.NewImage())
	subtract := bytecode.NewClosure(&bytecode.FuncPrototype{Name: "sub", NumParams: 2, NumRegs: 3, Instructions: []bytecode.Instruction{
		bytecode.EncodeABC(bytecode.OpSub, 2, 0, 1), // as a comparator, sorts ascending
		bytecode.EncodeABC(bytecode.OpReturn, 2, 0, 0),
	}}, nil)
	identity := bytecode.NewClosure(&bytecode.FuncPrototype{Name: "id", NumParams: 1, NumRegs: 1, Instructions: []bytecode.Instruction{
		bytecode.EncodeABC(bytecode.OpReturn, 0, 0, 0),
	}}, nil)
	predicate := bytecode.NewClosure(&bytecode.FuncPrototype{Name: "same", NumParams: 1, NumRegs: 2, Instructions: []bytecode.Instruction{
		bytecode.EncodeABC(bytecode.OpEq, 1, 0, 0),
		bytecode.EncodeABC(bytecode.OpReturn, 1, 0, 0),
	}}, nil)

	run := map[string]func([]bytecode.Value) (bytecode.Value, error){}
	for i, name := range bytecode.BuiltinNames {
		if strings.HasPrefix(name, "__list_") || strings.HasPrefix(name, "__array_") || name == "_concat_List" {
			run[name] = BuiltinTable[i]
		}
	}
	for i, name := range bytecode.HOFBuiltinNames {
		if strings.HasPrefix(name, "__list_") || strings.HasPrefix(name, "__array_") {
			run[name] = func(args []bytecode.Value) (bytecode.Value, error) { return HOFBuiltinTable[i](machine, args) }
		}
	}
	if len(run) < 25 {
		t.Fatalf("only %d builtins found; the name filter is wrong", len(run))
	}

	succeeded := map[string]bool{}
	for name, fn := range run {
		// Try every shape of up to three arguments; type errors are fine.
		makers := []func(b []bytecode.Value) bytecode.Value{
			func(b []bytecode.Value) bytecode.Value { return bytecode.NewList(b[:n]) },
			func(b []bytecode.Value) bytecode.Value { return bytecode.NewArray(b[:n]) },
			func([]bytecode.Value) bytecode.Value { return i64(1) },
			func([]bytecode.Value) bytecode.Value { return subtract },
			func([]bytecode.Value) bytecode.Value { return identity },
			func([]bytecode.Value) bytecode.Value { return predicate },
		}
		m := len(makers)
		for shape := 0; shape < m+m*m+m*m*m; shape++ {
			k, code := 1, shape
			if shape >= m+m*m {
				k, code = 3, shape-m-m*m
			} else if shape >= m {
				k, code = 2, shape-m
			}
			args, backs := make([]bytecode.Value, k), make([][]bytecode.Value, k)
			for i := range args {
				backs[i] = backing(int64(100 * (i + 1)))
				args[i] = makers[code%m](backs[i])
				code /= m
			}
			if _, err := fn(args); err == nil {
				succeeded[name] = true
			}
			for i, b := range backs {
				for j, want := range backing(int64(100 * (i + 1))) {
					if b[j] != want {
						t.Fatalf("%s wrote slot %d of argument %d (visible length %d)", name, j, i, n)
					}
				}
			}
		}
	}
	for _, name := range []string{"_concat_List", "__list_reverse", "__list_map", "__list_filter", "__list_sortBy", "__list_foldl", "__array_set", "__array_append", "__array_from_list"} {
		if !succeeded[name] {
			t.Errorf("%s never succeeded, so it was not really exercised", name)
		}
	}
}
