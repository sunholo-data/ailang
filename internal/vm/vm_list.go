package vm

import "github.com/sunholo-data/ailang/internal/bytecode"

// listOpSlow runs LIST_LEN, LIST_GET or LIST_TAIL when the dispatch loop cannot
// (a string's or tuple's length, or an error) through the builtin it stands
// for, so the value and the message are the builtin's.
func (vm *VM) listOpSlow(frame *Frame, inst bytecode.Instruction) error {
	src, n := frame.Regs[inst.B()], bytecode.NewInt(int64(inst.C()))
	var res bytecode.Value
	var err error
	switch inst.Op() {
	case bytecode.OpListLen:
		res, err = builtinLen([]bytecode.Value{src})
	case bytecode.OpListGet:
		res, err = builtinListGet([]bytecode.Value{src, n})
	default:
		res, err = builtinListTail([]bytecode.Value{src, n})
	}
	if err != nil {
		return vm.errWrap(frame, "", err, inst)
	}
	frame.Regs[inst.A()] = res
	frame.IP++
	return nil
}
