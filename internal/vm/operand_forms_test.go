package vm

import (
	"errors"
	"math"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/bytecode"
)

var immediateOps = []bytecode.OpCode{
	bytecode.OpAddI, bytecode.OpSubI, bytecode.OpMulI, bytecode.OpDivI, bytecode.OpModI, bytecode.OpBandI, bytecode.OpShlI, bytecode.OpShrI,
	bytecode.OpEqI, bytecode.OpLtI, bytecode.OpLeI, bytecode.OpGtI, bytecode.OpGeI,
}

// cause is an error's text without the opcode name and position, which differ
// between the two forms by design.
func cause(err error, op bytecode.OpCode) string {
	if err == nil {
		return ""
	}
	msg := err.Error()
	var ve *VMError
	if errors.As(err, &ve) {
		msg = ve.Msg
	}
	return strings.ReplaceAll(msg, op.String()+" ", "")
}

// TST-OPFORM-01: OP_I gives the value and error of LOAD_CONST + OP, for every
// scalar, a non-scalar, and the constants where signs and wrapping matter.
func TestImmediateFormsMatchRegisterForms(t *testing.T) {
	lhss := []bytecode.Value{
		i64(0), i64(1), i64(-1), i64(7), i64(-7), i64(127), i64(-128), i64(math.MaxInt64), i64(math.MinInt64),
		bytecode.NewFloat(1.5), bytecode.NewBool(true), bytecode.NewString("x"), bytecode.Unit(), ints(1, 2),
	}
	errs, vals := 0, 0
	for _, op := range immediateOps {
		base, swap, ok := op.ImmBase()
		if !ok {
			t.Fatalf("%s has no register form", op)
		}
		b, c := uint8(0), uint8(1)
		if swap {
			b, c = c, b
		}
		for _, imm := range []int8{-128, -7, -1, 0, 1, 2, 7, 63, 64, 127} {
			long := &bytecode.FuncPrototype{Name: "f", NumParams: 1, NumRegs: 3, Instructions: []bytecode.Instruction{
				bytecode.EncodeABx(bytecode.OpLoadConst, 1, 0), bytecode.EncodeABC(base, 2, b, c), bytecode.EncodeABC(bytecode.OpReturn, 2, 0, 0)}}
			short := &bytecode.FuncPrototype{Name: "f", NumParams: 1, NumRegs: 3, Instructions: []bytecode.Instruction{
				bytecode.EncodeABC(op, 2, 0, uint8(imm)), bytecode.EncodeABC(bytecode.OpReturn, 2, 0, 0)}}
			for _, lhs := range lhss {
				img := bytecode.NewImage()
				addConstants(img, long, i64(int64(imm)))
				img.AddPrototype(long)
				img.AddPrototype(short)
				if err := img.Validate(); err != nil {
					t.Fatal(err)
				}
				want, wantErr := NewVM(img).Run(long, []bytecode.Value{lhs})
				got, gotErr := NewVM(img).Run(short, []bytecode.Value{lhs})
				if got != want && !(got.Tag == want.Tag && got.Equal(want)) || cause(gotErr, op) != cause(wantErr, base) {
					t.Errorf("%s %s, %d = %s (%v), register form %s (%v)", op, lhs, imm, got, gotErr, want, wantErr)
				}
				if wantErr != nil {
					errs++
				} else {
					vals++
				}
			}
			long.Constants = nil
		}
	}
	if errs < 100 || vals < 1000 {
		t.Errorf("only %d values and %d errors compared", vals, errs)
	}
}

// A comparison takes a branch on its own register at once, and still stores
// its result. A branch on another register is not its branch.
func TestCompareAndBranch(t *testing.T) {
	run := func(cond uint8, n int64) string {
		p := &bytecode.FuncPrototype{Name: "f", NumParams: 2, NumRegs: 5, Instructions: []bytecode.Instruction{
			bytecode.EncodeABC(bytecode.OpLtI, 2, 0, 5),
			bytecode.EncodeASBx(bytecode.OpJumpIfFalse, cond, 2),
			bytecode.EncodeABC(bytecode.OpMakeTuple, 3, 1, 2), // taken when true: (r1, r2)
			bytecode.EncodeABC(bytecode.OpReturn, 3, 0, 0),
			bytecode.EncodeABC(bytecode.OpReturn, 2, 0, 0),
		}}
		v, err := runProto(t, p, []bytecode.Value{i64(n), bytecode.NewBool(true)})
		if err != nil {
			t.Fatal(err)
		}
		return v.String()
	}
	for _, c := range []struct {
		cond uint8
		n    int64
		want string
	}{{2, 1, "(true, true)"}, {2, 9, "false"}, {1, 1, "(true, true)"}, {1, 9, "(true, false)"}} {
		if got := run(c.cond, c.n); got != c.want {
			t.Errorf("branch on r%d with n=%d gives %s, want %s", c.cond, c.n, got, c.want)
		}
	}
}

type fakeInterop struct{ got string }

func (f *fakeInterop) CallEvalFunc(name string, args []bytecode.Value) (bytecode.Value, error) {
	f.got = name + bytecode.NewTuple(args).String()
	return i64(args[0].Int * 10), nil
}

// TST-OPFORM-03: direct calls keep the recursion limit, reach evaluator-only
// functions through the bridge, and are validated.
func TestDirectCallEdges(t *testing.T) {
	for _, op := range []bytecode.OpCode{bytecode.OpCallDirect, bytecode.OpTailCallDirect} {
		img := bytecode.NewImage()
		caller := &bytecode.FuncPrototype{Name: "caller", NumParams: 1, NumRegs: 3, NestedProtos: []int{1}, Instructions: []bytecode.Instruction{
			bytecode.EncodeABC(bytecode.OpMove, 2, 0, 0), bytecode.EncodeABC(op, 1, 1, 0), bytecode.EncodeABC(bytecode.OpReturn, 1, 0, 0)}}
		img.AddPrototype(caller)
		img.AddPrototype(&bytecode.FuncPrototype{Name: "slow", NumParams: 1, EvalOnly: true, EvalReason: "test"})
		if err := img.Validate(); err != nil {
			t.Fatal(err)
		}
		machine := NewVM(img)
		if _, err := machine.Run(caller, []bytecode.Value{i64(4)}); err == nil || !strings.Contains(err.Error(), "no interop bridge") {
			t.Errorf("%s without a bridge: %v", op, err)
		}
		bridge := &fakeInterop{}
		machine.Interop = bridge
		if v, err := machine.Run(caller, []bytecode.Value{i64(4)}); err != nil || v != i64(40) || bridge.got != "slow(4)" {
			t.Errorf("%s through the bridge: %s %v, called %q", op, v, err, bridge.got)
		}
		img.Prototypes[1].NumParams = 2
		if img.Validate() == nil {
			t.Errorf("%s with the wrong argument count passed validation", op)
		}
	}
	// Twice the limit, not endless: without the limit this returns, and fails
	// here, instead of filling the machine's memory.
	deep := &bytecode.FuncPrototype{Name: "deep", NumParams: 1, NumRegs: 3, NestedProtos: []int{0}, Instructions: []bytecode.Instruction{
		bytecode.EncodeABC(bytecode.OpEqI, 1, 0, 0), bytecode.EncodeASBx(bytecode.OpJumpIfFalse, 1, 1), bytecode.EncodeABC(bytecode.OpReturn, 0, 0, 0),
		bytecode.EncodeABC(bytecode.OpSubI, 2, 0, 1), bytecode.EncodeABC(bytecode.OpCallDirect, 1, 1, 0), bytecode.EncodeABC(bytecode.OpReturn, 1, 0, 0)}}
	if _, err := runProto(t, deep, []bytecode.Value{i64(2 * DefaultMaxStack)}); !errors.Is(err, ErrStackOverflow) {
		t.Errorf("deep recursion: %v, want a stack overflow", err)
	}
	framed := bytecode.NewImage()
	deep.Frame = &bytecode.FrameMode{RandMode: "seeded"}
	deep.Instructions[4] = bytecode.EncodeABC(bytecode.OpTailCallDirect, 1, 1, 0)
	framed.AddPrototype(deep)
	if err := framed.Validate(); err == nil || !strings.Contains(err.Error(), "TAIL_CALL") {
		t.Errorf("a tail call out of a budget or mode frame passed validation: %v", err)
	}
}
