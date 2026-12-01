package vm

import (
	"fmt"

	"github.com/sunholo-data/ailang/internal/bytecode"
)

func (vm *VM) bitwiseOperandError(frame *Frame, inst bytecode.Instruction, left, right bytecode.ValueTag) *VMError {
	return vm.errAt(frame, fmt.Sprintf("%s expected int operands, got %s and %s", inst.Op(), left, right), inst)
}

func shiftBits(op bytecode.OpCode, value int64, count uint64) int64 {
	switch op {
	case bytecode.OpShl:
		return value << count
	case bytecode.OpShr:
		return value >> count
	default: // OpUshr
		return int64(uint64(value) >> count)
	}
}
