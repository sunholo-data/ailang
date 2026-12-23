package vm

import (
	"fmt"

	"github.com/sunholo-data/ailang/internal/bytecode"
	"github.com/sunholo-data/ailang/internal/core"
	ailerrors "github.com/sunholo-data/ailang/internal/errors"
)

// Slow paths of the opcodes with a constant operand and of direct calls
// (M-VM-OPERAND-FORMS). The dispatch loop handles the integer case inline.

// immediateSlow runs a constant-operand instruction whose fast path did not
// apply, by running the register form it abbreviates, so both give the same
// value and the same error. It writes R[A]; the caller advances.
func (vm *VM) immediateSlow(frame *Frame, inst bytecode.Instruction) error {
	base, swap, ok := inst.Op().ImmBase()
	if !ok {
		return vm.errAt(frame, "not a constant-operand instruction", inst)
	}
	lhs, rhs := frame.Regs[inst.B()], bytecode.NewInt(inst.Imm())
	if swap {
		lhs, rhs = rhs, lhs
	}
	var res bytecode.Value
	var err error
	switch base {
	case bytecode.OpEq:
		var eq bool
		eq, err = runtimeEqChecked(lhs, rhs)
		res = bytecode.NewBool(eq)
	case bytecode.OpLt, bytecode.OpLe:
		var b bool
		b, err = compare(base, lhs, rhs)
		res = bytecode.NewBool(b)
	case bytecode.OpBand, bytecode.OpShl, bytecode.OpShr:
		if lhs.Tag != bytecode.TagInt {
			return vm.bitwiseOperandError(frame, inst, lhs.Tag, rhs.Tag)
		}
		if base == bytecode.OpBand {
			res = bytecode.NewInt(lhs.Int & rhs.Int)
		} else if err = ailerrors.CheckShiftAmount(rhs.Int); err == nil {
			res = bytecode.NewInt(shiftBits(base, lhs.Int, uint64(rhs.Int)))
		}
	default:
		res, err = arith(base, lhs, rhs)
	}
	if err != nil {
		return vm.errWrap(frame, "", err, inst)
	}
	frame.Regs[inst.A()] = res
	return nil
}

// directCallee returns the prototype a CALL_DIRECT or TAIL_CALL_DIRECT names.
func (vm *VM) directCallee(frame *Frame, inst bytecode.Instruction) (*bytecode.FuncPrototype, error) {
	proto := vm.Image.Prototypes[frame.Proto.NestedProtos[inst.C()]]
	if proto.NumParams != inst.B() || proto.NumCaptures != 0 {
		return nil, vm.errAt(frame, fmt.Sprintf("%s: %s takes %d args and %d captures, got %d args", inst.Op(), core.DisplayFuncName(proto.Name), proto.NumParams, proto.NumCaptures, inst.B()), inst)
	}
	return proto, nil
}

// callEvalOnly hands a call to an evaluator-only function to the interop
// bridge. No frame is pushed; the arguments follow the callee slot R[A].
func (vm *VM) callEvalOnly(frame *Frame, proto *bytecode.FuncPrototype, inst bytecode.Instruction) (bytecode.Value, error) {
	if vm.Interop == nil {
		return bytecode.Value{}, vm.errAt(frame, fmt.Sprintf("%s: %s is evaluator-only (%s) but no interop bridge is wired", inst.Op(), core.DisplayFuncName(proto.Name), core.DisplayFuncName(proto.EvalReason)), inst)
	}
	result, err := vm.Interop.CallEvalFunc(proto.Name, frameArgs(frame, inst.A(), int(inst.B())))
	if err != nil {
		return bytecode.Value{}, vm.errWrap(frame, inst.Op().String()+" via eval interop: ", err, inst)
	}
	return result, nil
}

// returnValue pops frame and hands v to its caller, as RETURN does. It returns
// the caller, or nil when frame was the entry frame.
func (vm *VM) returnValue(frame *Frame, v bytecode.Value) *Frame {
	vm.Stack = vm.Stack[:len(vm.Stack)-1]
	caller := frame.Caller
	if caller != nil {
		caller.Regs[frame.ReturnReg] = v
	}
	vm.releaseFrame(frame)
	return caller
}
