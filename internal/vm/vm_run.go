package vm

import (
	"fmt"

	"github.com/sunholo-data/ailang/internal/bytecode"
)

// Run executes proto with the given args and returns the result. Used as the
// VM's primary entry point. The entry frame's ReturnReg is unused.
func (vm *VM) Run(proto *bytecode.FuncPrototype, args []bytecode.Value) (bytecode.Value, error) {
	if proto == nil {
		return bytecode.Value{}, &VMError{Msg: "nil entry prototype", Func: "<entry>"}
	}
	if len(args) != int(proto.NumParams) {
		return bytecode.Value{}, &VMError{
			Msg:  fmt.Sprintf("entry expected %d args, got %d", proto.NumParams, len(args)),
			Func: proto.Name,
		}
	}
	frame := vm.acquireFrame(proto, 0, nil)
	copy(frame.Regs, args)
	base := len(vm.Stack)
	vm.Stack = append(vm.Stack, frame)
	defer func() { clear(vm.Stack); vm.Stack, vm.callbacks = vm.Stack[:0], 0 }()
	if err := vm.enterFrameModes(frame); err != nil {
		return bytecode.Value{}, &VMError{Msg: err.Error(), Func: proto.Name}
	}
	result, err := vm.run(frame)
	if err != nil {
		vm.unwindFrameModes(base, err)
	}
	return result, err
}

// setInt, setBool and setFloat store a scalar result in a register without writing its
// pointer word when that is already nil, which most scalar registers' is. The
// stored value is identical to NewInt, NewBool or NewFloat: every other field is zeroed.
func setInt(dst *bytecode.Value, n int64) {
	dst.Tag, dst.Bool, dst.Int, dst.Flt = bytecode.TagInt, false, n, 0
	if dst.Obj != nil {
		dst.Obj = nil
	}
}

func setBool(dst *bytecode.Value, b bool) {
	dst.Tag, dst.Bool, dst.Int, dst.Flt = bytecode.TagBool, b, 0, 0
	if dst.Obj != nil {
		dst.Obj = nil
	}
}

func setFloat(dst *bytecode.Value, x float64) {
	dst.Tag, dst.Bool, dst.Int, dst.Flt = bytecode.TagFloat, false, 0, x
	if dst.Obj != nil {
		dst.Obj = nil
	}
}
