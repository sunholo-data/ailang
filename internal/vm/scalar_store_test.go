package vm

import (
	"testing"

	"github.com/sunholo-data/ailang/internal/bytecode"
)

// TST-GRID-06: setInt and setBool must leave exactly the value NewInt and
// NewBool build, whatever the register held. A leftover field would break
// value comparison and keep a dead object alive.
func TestScalarStoresMatchConstructors(t *testing.T) {
	for _, old := range []bytecode.Value{
		{}, bytecode.NewInt(7), bytecode.NewBool(true), bytecode.NewFloat(2.5),
		bytecode.NewString("s"), ints(1, 2), bytecode.Unit(),
	} {
		reg := old
		if setInt(&reg, -3); reg != bytecode.NewInt(-3) {
			t.Errorf("setInt over %v left %#v", old, reg)
		}
		for _, b := range []bool{false, true} {
			reg = old
			if setBool(&reg, b); reg != bytecode.NewBool(b) {
				t.Errorf("setBool(%v) over %v left %#v", b, old, reg)
			}
		}
	}
}
