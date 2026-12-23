package vm

import (
	"math"
	"testing"

	"github.com/sunholo-data/ailang/internal/bytecode"
	"github.com/sunholo-data/ailang/internal/eval"
)

// TST-COMPACT-03: a float shares its field with integers, so every operation
// that looks at a value must still treat it as a float, as the evaluator does.
func TestFloatsAreNotTheirBits(t *testing.T) {
	xs := []float64{0, math.Copysign(0, -1), 1, -1, 0.1, 5e-324, math.MaxFloat64, math.Inf(1), math.Inf(-1),
		math.NaN(), math.Float64frombits(0x7ff8000000000002), math.Float64frombits(1), math.Float64frombits(0xffffffffffffffff)}
	for _, x := range xs {
		v := bytecode.NewFloat(x)
		if math.Float64bits(v.Float()) != math.Float64bits(x) {
			t.Errorf("%v comes back as %v", x, v.Float())
		}
		ev, err := BytecodeToEval(v)
		if err != nil || math.Float64bits(ev.(*eval.FloatValue).Value) != math.Float64bits(x) {
			t.Errorf("%v reaches the evaluator as %v, %v", x, ev, err)
		}
		vmKey, vmErr := bytecode.MapKey(v)
		evKey, evErr := eval.MapKey(ev)
		if vmKey != evKey || (vmErr == nil) != (evErr == nil) {
			t.Errorf("map key of %v: VM %q %v, evaluator %q %v", x, vmKey, vmErr, evKey, evErr)
		}
		if asInt := bytecode.NewInt(v.Int); asInt.Equal(v) {
			t.Errorf("%v equals the integer with its bits", x)
		}
		for _, y := range xs {
			w := bytecode.NewFloat(y)
			for name, pair := range map[string][2]bytecode.Value{
				"float": {v, w},
				"list":  {bytecode.NewList([]bytecode.Value{v}), bytecode.NewList([]bytecode.Value{w})},
				"tuple": {bytecode.NewTuple([]bytecode.Value{v}), bytecode.NewTuple([]bytecode.Value{w})},
			} {
				if eq, err := runtimeEqChecked(pair[0], pair[1]); err != nil || eq != (x == y) {
					t.Errorf("%s: %v == %v is %v, %v", name, x, y, eq, err)
				}
			}
		}
	}
}
