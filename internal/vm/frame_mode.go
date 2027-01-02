package vm

import (
	"fmt"

	"github.com/sunholo-data/ailang/internal/bytecode"
	"github.com/sunholo-data/ailang/internal/core"
)

// Dynamic frames on the VM (#2797).
//
// A function whose signature declares @limit/@min budgets, a Rand mode or a
// Net scope carries it on its prototype (bytecode.FrameMode). The VM pushes
// it onto vm.Effects — the same effect context the evaluator and the bridge
// use — when a frame starts running the function, and pops it when that
// frame leaves: on RETURN, and on an error, by unwinding the frames the error
// abandons. This is the evaluator's applyFunctionValue discipline (push
// budget, rand, net; pop in reverse, with the @min check only on a normal
// exit), so the function and its callers stay on the VM.
//
// A framed function never emits TAIL_CALL (the compiler makes its tail calls
// CALL + RETURN), so a frame holding modes is never replaced; a TAIL_CALL
// INTO a framed function pushes its modes on the reused frame.

// enterFrameModes pushes f.Proto's declared frame, if any, and records it on
// f so leaveFrameModes pops exactly what was pushed. Then it checks the requires
// clauses (contracts.go). After an error f is still to be unwound.
func (vm *VM) enterFrameModes(f *Frame) error {
	m := f.Proto.Frame
	if m == nil {
		return nil
	}
	if vm.Effects == nil {
		return fmt.Errorf("%s declares a %s frame but the VM has no effect context to push it on",
			core.DisplayFuncName(f.Proto.Name), m)
	}
	if m.Replaceable() { // requires clauses only
		return vm.checkRequires(f, m)
	}
	if m.HasBudgets() {
		vm.Effects.PushBudgetFrame(core.DisplayFuncName(f.Proto.Name), m.Limits, m.Mins)
	}
	vm.Effects.PushRandMode(m.RandMode)
	vm.Effects.PushClockMode(m.ClockMode)
	vm.Effects.PushFSMode(m.FSMode)
	vm.Effects.PushNetMode(m.NetMode)
	vm.Effects.PushNetScope(m.NetScope)
	f.modes = m
	return vm.checkRequires(f, m)
}

// leaveFrameModes pops the frame f pushed, if any. bodyErr is nil on a
// normal exit, which runs the frame's @min check; the result is the @min
// violation or nil. On an error exit the check is suppressed and bodyErr is
// returned unchanged.
func (vm *VM) leaveFrameModes(f *Frame, bodyErr error) error {
	m := f.modes
	if m == nil {
		return bodyErr
	}
	f.modes = nil
	if m == traceOnly {
		return bodyErr
	}
	vm.dropContractArgs(f, m)
	vm.Effects.PopNetScope(m.NetScope)
	vm.Effects.PopNetMode(m.NetMode)
	vm.Effects.PopFSMode(m.FSMode)
	vm.Effects.PopClockMode(m.ClockMode)
	vm.Effects.PopRandMode(m.RandMode)
	if m.HasBudgets() {
		return vm.Effects.PopBudgetFrame(core.DisplayFuncName(f.Proto.Name), bodyErr)
	}
	return bodyErr
}

// unwindFrameModes pops, innermost first, the frames still pushed by the
// frames an error abandons: vm.Stack[base:]. The functions that a trace shows
// return nothing then, and after a panic they do not return.
func (vm *VM) unwindFrameModes(base int, err error) {
	for i := len(vm.Stack) - 1; i >= base; i-- {
		if f := vm.Stack[i]; f.modes != nil {
			if err != errAbandoned {
				vm.recordExits(f, nil)
			}
			_ = vm.leaveFrameModes(f, err) // err itself, or it goes on in its place
			vm.release(f)
		}
	}
}

// returnFrameModes is leaveFrameModes on RETURN, with the trace's events before
// it and the end of its label scopes after it (trace.go), as on the evaluator. A
// @min violation becomes the error the frame returns with.
func (vm *VM) returnFrameModes(f *Frame, inst bytecode.Instruction) error {
	if f.modes == nil {
		return nil
	}
	if err := vm.checkEnsures(f, f.Regs[inst.A()]); err != nil {
		return vm.errWrap(f, "", err, inst) // unwindFrameModes does the rest
	}
	vm.recordExits(f, &f.Regs[inst.A()])
	err := vm.leaveFrameModes(f, nil)
	vm.release(f)
	if err != nil {
		return vm.errWrap(f, "", err, inst)
	}
	return nil
}
