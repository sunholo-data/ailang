package runner

import (
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/bytecode"
	"github.com/sunholo-data/ailang/internal/eval"
	"github.com/sunholo-data/ailang/internal/vm"
)

// TestBridge_RoundTrip_Tier1 verifies that every Tier-1 value shape can be
// converted bytecode → eval → bytecode and back to a structurally equal
// value. This is the M-BYTECODE-2D M3 acceptance test for the value bridge.
func TestBridge_RoundTrip_Tier1(t *testing.T) {
	cases := []struct {
		name string
		v    bytecode.Value
	}{
		{"int_zero", bytecode.NewInt(0)},
		{"int_pos", bytecode.NewInt(42)},
		{"int_neg", bytecode.NewInt(-1234567890123)},
		{"float_zero", bytecode.NewFloat(0.0)},
		{"float_pi", bytecode.NewFloat(3.14159)},
		{"float_neg", bytecode.NewFloat(-2.5e10)},
		{"bool_true", bytecode.NewBool(true)},
		{"bool_false", bytecode.NewBool(false)},
		{"unit", bytecode.Unit()},
		{"string_empty", bytecode.NewString("")},
		{"string_ascii", bytecode.NewString("hello world")},
		{"string_unicode", bytecode.NewString("héllo 世界 🌍")},
		{"list_empty", bytecode.NewList(nil)},
		{"list_int", bytecode.NewList([]bytecode.Value{
			bytecode.NewInt(1), bytecode.NewInt(2), bytecode.NewInt(3),
		})},
		{"list_mixed_nested", bytecode.NewList([]bytecode.Value{
			bytecode.NewString("a"),
			bytecode.NewList([]bytecode.Value{bytecode.NewBool(true), bytecode.NewBool(false)}),
		})},
		{"tuple_pair", bytecode.NewTuple([]bytecode.Value{
			bytecode.NewInt(7), bytecode.NewString("seven"),
		})},
		{"tuple_triple", bytecode.NewTuple([]bytecode.Value{
			bytecode.NewBool(true), bytecode.NewFloat(1.5), bytecode.Unit(),
		})},
		{"record_basic", bytecode.NewRecord([]bytecode.RecordField{
			{Name: "name", Value: bytecode.NewString("Alice")},
			{Name: "age", Value: bytecode.NewInt(30)},
		})},
		{"record_nested", bytecode.NewRecord([]bytecode.RecordField{
			{Name: "items", Value: bytecode.NewList([]bytecode.Value{bytecode.NewInt(1), bytecode.NewInt(2)})},
			{Name: "header", Value: bytecode.NewRecord([]bytecode.RecordField{
				{Name: "title", Value: bytecode.NewString("hi")},
			})},
		})},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ev, err := vm.BytecodeToEval(tc.v)
			if err != nil {
				t.Fatalf("BytecodeToEval: %v", err)
			}
			back, err := vm.EvalToBytecode(ev)
			if err != nil {
				t.Fatalf("EvalToBytecode: %v", err)
			}
			if !back.Equal(tc.v) {
				t.Errorf("round-trip mismatch:\n  in:  %s\n  out: %s", tc.v, back)
			}
		})
	}
}

// Without a VM there is nothing to run a function on and no declaration of the
// program's types, so the package-level conversions refuse both.
func TestBridgeRefusesWhatItCannotName(t *testing.T) {
	if _, err := vm.BytecodeToEval(bytecode.NewClosure(&bytecode.FuncPrototype{Name: "stub"}, nil)); err == nil {
		t.Error("BytecodeToEval accepted a closure")
	}
	if _, err := vm.EvalToBytecode(&eval.FunctionValue{Params: []string{"x"}}); err == nil {
		t.Error("EvalToBytecode accepted a function")
	}
	if _, err := vm.BytecodeToEval(bytecode.UntypedADT(0, "Some", nil)); err == nil || !strings.Contains(err.Error(), "ADT") {
		t.Errorf("an ADT without a type: %v", err)
	}
	if _, err := vm.EvalToBytecode(&eval.TaggedValue{TypeName: "Option", CtorName: "Some"}); err == nil {
		t.Error("EvalToBytecode accepted a type without a module")
	}
}
