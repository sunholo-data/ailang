package vm

import (
	"math"
	"math/rand"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/bytecode"
)

// runABC runs one three-register instruction on lhs and rhs.
func runABC(t *testing.T, op bytecode.OpCode, lhs, rhs bytecode.Value) (bytecode.Value, error) {
	t.Helper()
	proto := &bytecode.FuncPrototype{Name: "f", NumParams: 2, NumRegs: 3, Instructions: []bytecode.Instruction{
		bytecode.EncodeABC(op, 2, 0, 1), bytecode.EncodeABC(bytecode.OpReturn, 2, 0, 0),
	}}
	img := &bytecode.BytecodeImage{Prototypes: []*bytecode.FuncPrototype{proto}}
	return NewVM(img).Run(proto, []bytecode.Value{lhs, rhs})
}

func sameFloat(a, b float64) bool {
	return math.Float64bits(a) == math.Float64bits(b) || math.IsNaN(a) && math.IsNaN(b)
}

// TST-FLOAT-02: the inline path gives the bits arith and compare give.
func TestFloatFastPathMatchesArith(t *testing.T) {
	xs := []float64{0, math.Copysign(0, -1), 1, -1, 0.1, math.NaN(), math.Inf(1), math.Inf(-1),
		math.SmallestNonzeroFloat64, -math.SmallestNonzeroFloat64, 1e-310, math.MaxFloat64}
	r := rand.New(rand.NewSource(1))
	for i := 0; i < 40; i++ {
		xs = append(xs, math.Float64frombits(r.Uint64()), r.NormFloat64())
	}
	for _, x := range xs {
		for _, y := range xs {
			a, b := bytecode.NewFloat(x), bytecode.NewFloat(y)
			for _, op := range []bytecode.OpCode{bytecode.OpAdd, bytecode.OpSub, bytecode.OpMul, bytecode.OpDiv, bytecode.OpMod} {
				want, _ := arith(op, a, b)
				got, err := runABC(t, op, a, b)
				if err != nil || got.Tag != bytecode.TagFloat || !sameFloat(got.Float(), want.Float()) {
					t.Fatalf("%v %s %v = %v, %v; want %v", x, op, y, got, err, want)
				}
			}
			for _, op := range []bytecode.OpCode{bytecode.OpLt, bytecode.OpLe} {
				want, _ := compare(op, a, b)
				got, err := runABC(t, op, a, b)
				if err != nil || got.Tag != bytecode.TagBool || got.Bool != want {
					t.Fatalf("%v %s %v = %v, %v; want %v", x, op, y, got, err, want)
				}
			}
		}
	}
}

// TST-FLOAT-03: mixed operands still fail as they did.
func TestFloatFastPathRefusesMixedOperands(t *testing.T) {
	for _, op := range []bytecode.OpCode{bytecode.OpAdd, bytecode.OpSub, bytecode.OpMul, bytecode.OpDiv, bytecode.OpMod, bytecode.OpLt, bytecode.OpLe} {
		_, err := runABC(t, op, bytecode.NewInt(1), bytecode.NewFloat(1))
		if err == nil || !strings.Contains(err.Error(), "mismatch") {
			t.Errorf("%s on int and float: %v, want a mismatch error", op, err)
		}
	}
}
