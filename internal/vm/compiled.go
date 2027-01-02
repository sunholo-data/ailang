package vm

import (
	"context"
	"fmt"

	"github.com/sunholo-data/ailang/internal/bytecode"
	"github.com/sunholo-data/ailang/internal/core"
)

// CompiledFunc is a function in machine code (internal/kernel). It has no
// effects, so a call that it cannot finish can be made again on the VM.
type CompiledFunc interface {
	Call(ctx context.Context, args []bytecode.Value, depth, limit int) (bytecode.Value, CompiledOutcome, error)
}

// CompiledOutcome says how a CompiledFunc ended.
type CompiledOutcome int

const (
	CompiledDone    CompiledOutcome = iota
	CompiledLast                    // done, but do not call it again
	CompiledSkipped                 // not entered
	CompiledFault                   // the program has an error in this call
	CompiledLimit                   // it met a limit that the VM may not have
	CompiledStopped                 // the run's context is done
)

// callElsewhere makes a direct call that may not be for the dispatch loop: to
// an evaluator-only function, or to one in machine code. done is false when the
// dispatch loop must make the call.
func (vm *VM) callElsewhere(frame *Frame, proto *bytecode.FuncPrototype, inst bytecode.Instruction, tail bool) (v bytecode.Value, done bool, err error) {
	if proto.EvalOnly {
		v, err = vm.callForeign(frame, &bytecode.ClosureObj{Proto: proto}, inst)
		return v, true, err
	}
	idx := frame.Proto.NestedProtos[inst.C()]
	if vm.calls > vm.sampleAt {
		vm.sample(proto)
	}
	f, err := vm.compiledFor(idx)
	if err != nil {
		return v, true, vm.errWrap(frame, "", err, inst)
	}
	if f == nil || !tail && vm.stackFull() {
		return v, false, nil
	}
	depth := len(vm.Stack) - vm.callbacks
	if !tail {
		depth++
	}
	var ctx context.Context
	if vm.Effects != nil {
		ctx = vm.Effects.GoCtx
	}
	args := frame.Regs[int(inst.A())+1 : int(inst.A())+1+int(inst.B())]
	v, outcome, err := f.Call(ctx, args, depth, vm.MaxStack)
	if outcome != CompiledDone {
		vm.leaveCompiled(idx)
	}
	switch {
	case err != nil:
		return v, true, vm.errWrap(frame, "", err, inst)
	case outcome == CompiledDone || outcome == CompiledLast:
		return v, true, nil
	case outcome == CompiledSkipped:
		return v, false, nil
	}
	v, err = vm.callAgain(proto, args, tail)
	if err == nil && outcome == CompiledFault {
		err = vm.errAt(frame, fmt.Sprintf("internal error: compiled code of %s failed where the VM does not (set AILANG_COMPILE=off, and please report it)", core.DisplayFuncName(proto.Name)), inst)
	}
	return v, true, err
}

// callAgain makes on the VM a call that compiled code gave up on. The VM's
// result or error is then the program's, word for word.
func (vm *VM) callAgain(proto *bytecode.FuncPrototype, args []bytecode.Value, tail bool) (bytecode.Value, error) {
	if tail { // the caller's frame is still there, and must not count
		vm.callbacks++
		defer func() { vm.callbacks-- }()
	}
	base := len(vm.Stack)
	frame := vm.acquireFrame(proto, 0, nil)
	if tail && base > 0 {
		prev := vm.Stack[base-1]
		frame.replacesCaller = true
		if prev.Proto != nil && prev.Proto != proto {
			frame.tailCaller = prev.Proto
		} else {
			frame.tailCaller = prev.tailCaller
		}
	}
	copy(frame.Regs, args)
	vm.Stack = append(vm.Stack, frame)
	defer func() {
		if len(vm.Stack) > base {
			vm.Stack = vm.Stack[:base]
		}
	}()
	return vm.run(frame)
}
