package vm

import (
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/bytecode"
)

// _record_set is the by-name record update the compiler emits when a
// record's static type is unknown (ailang#1354, #1355). It must match the
// evaluator: replace the named field, or add it when absent.

func recXY(x, y int64) bytecode.Value {
	return bytecode.NewRecord([]bytecode.RecordField{
		{Name: "y", Value: bytecode.NewInt(y)},
		{Name: "x", Value: bytecode.NewInt(x)},
	})
}

func TestBuiltinRecordSet_ReplacesAndAdds(t *testing.T) {
	got, err := builtinRecordSet([]bytecode.Value{recXY(1, 2), bytecode.NewString("x"), bytecode.NewInt(99)})
	if err != nil {
		t.Fatal(err)
	}
	f := got.AsRecord()
	if len(f) != 2 || f[0].Name != "x" || f[0].Value.Int != 99 || f[1].Name != "y" || f[1].Value.Int != 2 {
		t.Errorf("replace: got %+v, want {x: 99, y: 2}", f)
	}

	got, err = builtinRecordSet([]bytecode.Value{recXY(1, 2), bytecode.NewString("a"), bytecode.NewInt(7)})
	if err != nil {
		t.Fatal(err)
	}
	f = got.AsRecord()
	if len(f) != 3 || f[0].Name != "a" || f[0].Value.Int != 7 {
		t.Errorf("add: got %+v, want sorted {a: 7, x: 1, y: 2}", f)
	}

	// The input record is not mutated.
	base := recXY(1, 2)
	if _, err := builtinRecordSet([]bytecode.Value{base, bytecode.NewString("x"), bytecode.NewInt(5)}); err != nil {
		t.Fatal(err)
	}
	if base.AsRecord()[0].Value.Int != 1 {
		t.Error("builtinRecordSet mutated its input record")
	}
}

func TestBuiltinRecordSet_RejectsBadArgs(t *testing.T) {
	for name, args := range map[string][]bytecode.Value{
		"arity":      {recXY(1, 2), bytecode.NewString("x")},
		"not record": {bytecode.NewInt(1), bytecode.NewString("x"), bytecode.NewInt(2)},
		"not string": {recXY(1, 2), bytecode.NewInt(0), bytecode.NewInt(2)},
	} {
		if _, err := builtinRecordSet(args); err == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
}

// #2294: _record_get auto-unwraps a single-field ADT wrapping a record
// (newtype pattern), matching evalCoreRecordAccess in internal/eval.
func TestBuiltinRecordGet_NewtypeRecordADT(t *testing.T) {
	wrapped := bytecode.UntypedADT(0, "W", []bytecode.Value{recXY(42, 7)})
	got, err := builtinRecordGet([]bytecode.Value{wrapped, bytecode.NewString("x")})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.Tag != bytecode.TagInt || got.Int != 42 {
		t.Fatalf("got %+v, want Int(42)", got)
	}

	// Missing field on wrapped record reports field-not-found.
	if _, err := builtinRecordGet([]bytecode.Value{wrapped, bytecode.NewString("z")}); err == nil || !strings.Contains(err.Error(), `field "z" not found`) {
		t.Fatalf("expected field-not-found error, got %v", err)
	}

	// Non-newtype ADTs must NOT unwrap: multi-field, non-record payload,
	// nullary, and double-wrapped ADTs all fail just like the evaluator.
	for name, val := range map[string]bytecode.Value{
		"multi-field":    bytecode.UntypedADT(0, "Pair", []bytecode.Value{recXY(1, 2), bytecode.NewInt(3)}),
		"non-record":     bytecode.UntypedADT(0, "Some", []bytecode.Value{bytecode.NewInt(1)}),
		"nullary":        bytecode.UntypedADT(0, "None", nil),
		"double-wrapped": bytecode.UntypedADT(0, "W2", []bytecode.Value{wrapped}),
	} {
		if _, err := builtinRecordGet([]bytecode.Value{val, bytecode.NewString("x")}); err == nil {
			t.Errorf("%s: expected error, got nil", name)
		}
	}
}
