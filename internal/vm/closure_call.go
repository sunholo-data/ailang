package vm

import (
	"fmt"

	"github.com/sunholo-data/ailang/internal/bytecode"
	"github.com/sunholo-data/ailang/internal/core"
	"github.com/sunholo-data/ailang/internal/eval"
)

// Closure calls from Go (CallClosure, used by HOF builtins), and
// over-application: calling a closure with more arguments than it declares.
//
// The type checker accepts a curried lambda where a multi-parameter function
// is expected, so `foldl(\acc. \x. acc + x, 0, xs)` hands foldl a one-parameter
// closure that it calls with two arguments. The evaluator applies the first
// parameter's worth of arguments and then the rest to the function that comes
// back (eval_operations.go, "Apply remaining args to the intermediate
// result"). The VM refused with `expects 1 args, got 2`, and under --bytecode
// that arrived after earlier output, so the run could not be replayed and
// failed. overApply gives the VM the evaluator's rule. Calling with FEWER
// arguments than declared is an error on both engines and stays one.

// overApply calls closure when len(args) is more than NumParams. The first
// Arity arguments go to closure, the rest, if any, to its result. A function
// with WideParams has NumParams 0, so every call of it from Go comes here.
func (vm *VM) overApply(closure bytecode.Value, args []bytecode.Value) (bytecode.Value, error) {
	proto := closure.AsClosure().Proto.(*bytecode.FuncPrototype) // checked by the callers
	n := proto.Arity()
	if n > len(args) {
		return bytecode.Value{}, fmt.Errorf("CallClosure: %s expects %d args, got %d",
			core.DisplayFuncName(proto.Name), n, len(args))
	}
	if n == len(args) {
		if proto.EvalOnly {
			result, _, err := vm.callOut(closure.AsClosure(), args)
			return vm.settle(result, err)
		}
		return vm.CallClosure(bytecode.NewClosure(proto, bindWide(closure.AsClosure(), args)), nil)
	}
	head, err := vm.CallClosure(closure, args[:n])
	if err != nil {
		return bytecode.Value{}, err
	}
	if head.Tag != bytecode.TagClosure {
		return bytecode.Value{}, fmt.Errorf("%s expects %d args, got %d (intermediate result is not a function)", proto.Name, n, len(args))
	}
	return vm.CallClosure(head, args[n:])
}

// overApplyCall is overApply for a call the program makes itself. That is an
// ordinary call to the recursion limit, not a callback, so it cancels the
// callback CallClosure counts.
func (vm *VM) overApplyCall(closure bytecode.Value, args []bytecode.Value) (bytecode.Value, error) {
	vm.callbacks--
	result, err := vm.overApply(closure, args)
	vm.callbacks++
	return result, err
}

// frameArgs copies the n call arguments that follow the callee slot at base.
// The copy matters: the nested calls overApply makes must not see a register
// the current frame later overwrites.
func frameArgs(frame *Frame, base uint8, n int) []bytecode.Value {
	args := make([]bytecode.Value, n)
	copy(args, frame.Regs[int(base)+1:int(base)+1+n])
	return args
}

// CallClosure invokes a closure value with the given arguments and returns
// the result. Used by HOF builtins to call their function arguments.
// This pushes a new frame onto the VM stack, runs it, and returns. The frame is
// a callback frame: it does not count towards the recursion limit.
func (vm *VM) CallClosure(closure bytecode.Value, args []bytecode.Value) (bytecode.Value, error) {
	if closure.Tag != bytecode.TagClosure {
		return bytecode.Value{}, fmt.Errorf("CallClosure: expected closure, got %s", closure.Tag)
	}
	c := closure.AsClosure()
	proto, ok := c.Proto.(*bytecode.FuncPrototype)
	if !ok {
		if _, foreign := c.Proto.(*hostFunc); !foreign {
			return bytecode.Value{}, fmt.Errorf("CallClosure: non-FuncPrototype")
		}
		result, _, err := vm.callOut(c, args)
		return vm.settle(result, err)
	}
	if vm.trace.forms != nil {
		proto = vm.trace.form(proto)
	}
	if len(args) > int(proto.NumParams) {
		return vm.overApply(closure, args)
	}
	if int(proto.NumParams) != len(args) {
		return bytecode.Value{}, fmt.Errorf("CallClosure: %s expects %d args, got %d",
			core.DisplayFuncName(proto.Name), proto.NumParams, len(args))
	}
	if proto.EvalOnly {
		result, _, err := vm.callOut(c, args)
		return vm.settle(result, err)
	}
	if vm.Interrupt.Raised() {
		return bytecode.Value{}, eval.ErrInterrupted
	}
	// Counted here and not in a wrapper: this runs once per list element.
	vm.callbacks++
	if vm.calls++; vm.calls > vm.sampleAt {
		vm.sample(nil)
	}
	if vm.stackFull() {
		vm.callbacks--
		return bytecode.Value{}, vm.recursionLimit()
	}
	// Push frame with Caller=nil so OpReturn returns the value directly
	// to vm.run, which returns it to us. The frame comes from the free list
	// and goes back to it on RETURN: a HOF builtin calls this once per
	// element, so it must not allocate (#1501).
	base := len(vm.Stack)
	frame := vm.acquireFrame(proto, 0, nil)
	copy(frame.Regs, args)
	for i, cap := range c.Captures {
		frame.Regs[int(proto.NumParams)+i] = cap
	}
	vm.Stack = append(vm.Stack, frame)
	err := vm.enterFrameModes(frame)
	var result bytecode.Value
	if err == nil {
		result, err = vm.run(frame)
	}
	vm.callbacks--
	if err != nil {
		// Pop the dynamic frames the abandoned frames pushed (frame_mode.go).
		vm.unwindFrameModes(base, err)
		// A fault unwinds with its frames still pushed; drop them so the
		// caller's stack depth is what it was before this call. They are
		// not recycled (releaseFrame is only for frames RETURN popped).
		clear(vm.Stack[base:])
		vm.Stack = vm.Stack[:base]
	}
	return result, err
}
