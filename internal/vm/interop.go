package vm

import (
	"errors"
	"fmt"
	"sync/atomic"

	"github.com/sunholo-data/ailang/internal/builtins"
	"github.com/sunholo-data/ailang/internal/bytecode"
	"github.com/sunholo-data/ailang/internal/core"
	"github.com/sunholo-data/ailang/internal/eval"
	"github.com/sunholo-data/ailang/internal/types"
)

// Calls between the VM and the evaluator (M-VM-FULL-COVERAGE).
//
// The VM calls the evaluator for a function the compiler could not compile
// (EvalInterop) and for a function value that came from there (hostFunc). The
// evaluator, or a Go built-in, calls the VM for a VM closure (callFromHost).
// The calls may nest to any depth, in any order.
//
// Three things must hold across a crossing:
//   - The recursion limit counts the program's calls on both engines together.
//     Whoever is called starts from the caller's depth.
//   - An error keeps its identity, and exit() unwinds as a panic: every
//     crossing restores its state in a defer.
//   - The VM has one stack, so only one goroutine may run it. A host that
//     holds a VM function may call it from any goroutine, but only while the
//     VM waits for the host, and one call at a time. Otherwise the call fails
//     with an error (enter), also when the program has ended.
//
// A handler that a host keeps for later (_dom_subscribe, _msg_subscribe) needs
// nothing more: an event only adds the handler and its argument to
// effects.CogContext's queue, on whatever goroutine it arrives, and _cog_drain
// empties that queue. The program calls _cog_drain itself, so the VM then waits
// for the host. Events still in the queue when the program ends are dropped.
//
// The host may keep a function for a later built-in, as onEvent does with the
// handler that runEventLoop calls. The rule above is about the time of the call,
// not about which built-in makes it: the function carries its VM and its
// captured values, and the call takes the depth, the budget and the capabilities
// of the built-in that makes it. When the program has ended no built-in is
// left to wait for, so the call fails, unless the VM has Later.
//
// A tail call to the other engine replaces the caller, as it does within one, so
// a loop that crosses on every round runs in constant space (pendingCall). But
// each crossing converts every value it carries.

// EvalInterop is the VM-side view of the evaluator's functions. The VM uses it
// for a call whose target prototype is marked EvalOnly: the function is in the
// program but the bytecode compiler could not compile it. The implementation
// finds the function by its bytecode.FuncPrototype.Name and passes it to
// VM.CallEvaluator. No arguments at all means the value of a top-level binding.
//
// The VM adds the call site's source location to an error.
type EvalInterop interface {
	CallEvalFunc(name string, args []bytecode.Value) (bytecode.Value, error)
}

// interopState is the part of a VM that calls between engines use.
type interopState struct {
	// Evaluator runs evaluator functions. Set together with Interop.
	Evaluator *eval.CoreEvaluator
	// running is false while the VM waits for a host call, and outside Run.
	running atomic.Bool
	// ended is true after Run. Only whoever holds running writes it.
	ended atomic.Bool
	// Later, if not nil, runs a function of this VM that a Go host calls when the
	// program has ended: it calls run with another VM for the same program.
	// Without it such a call is an error.
	Later func(run func(*VM) (eval.Value, error)) (eval.Value, error)
	// CheckArg, if not nil, checks an argument that Go code passes to a function of
	// the program, and may return another value for it. Compiled code relies on the
	// declared types.
	CheckArg func(arg eval.Value, t types.Type, where string) (eval.Value, error)
	// HostResult, if not nil, does the same for the result of an effect built-in.
	HostResult func(spec *builtins.BuiltinSpec, result eval.Value) (eval.Value, error)
	// pending is a call an evaluator function ended with, to be made by
	// whoever called that function (settle, finishTail).
	pending *pendingCall
}

// pendingCall is a tail call from the evaluator to a function of this VM.
type pendingCall struct {
	closure bytecode.Value
	args    []bytecode.Value
}

// hostFunc is the prototype of a closure that runs on the evaluator.
type hostFunc struct {
	fn eval.Value
}

func (*hostFunc) ProtoName() string    { return "<function>" }
func (*hostFunc) NumRegisters() uint8  { return 0 }
func (*hostFunc) NumParameters() uint8 { return 0 }

// vmFunc is the eval.BuiltinFunction.Foreign of a function that runs on a VM.
type vmFunc struct {
	vm      *VM
	closure bytecode.Value
}

func (f *vmFunc) CallFrame() eval.CallFrame {
	if p, ok := f.closure.AsClosure().Proto.(*bytecode.FuncPrototype); ok {
		return protoCallFrame(p)
	}
	return eval.CallFrame{Name: f.closure.AsClosure().Proto.ProtoName()}
}

// closureToEval wraps a closure as an evaluator function, or unwraps one that
// came from the evaluator.
func (c converter) closureToEval(v bytecode.Value) (eval.Value, error) {
	if c.anyFunc {
		return &eval.BuiltinFunction{Name: v.AsClosure().Proto.ProtoName()}, nil
	}
	if c.vm == nil || c.noFuncs {
		return nil, fmt.Errorf("bridge: a function value cannot be passed here")
	}
	if h, ok := v.AsClosure().Proto.(*hostFunc); ok && !c.host {
		return h.fn, nil
	}
	return c.vm.hostCallable(v, nil), nil
}

// functionFromEval wraps an evaluator function as a closure, or unwraps one
// that came from this VM.
func (c converter) functionFromEval(fn eval.Value) (bytecode.Value, error) {
	if c.vm == nil {
		return bytecode.Value{}, fmt.Errorf("bridge: a function value cannot be passed here")
	}
	if b, ok := fn.(*eval.BuiltinFunction); ok {
		if home, ok := b.Foreign.(*vmFunc); ok && home.vm == c.vm {
			return home.closure, nil
		}
	}
	return bytecode.NewClosure(&hostFunc{fn: fn}, nil), nil
}

// hostCallable is the evaluator's view of a VM closure. result converts what
// the closure returns to the built-in that has the function as an argument; nil means
// the ordinary conversion, which is also the one for a call after the program ended.
func (vm *VM) hostCallable(closure bytecode.Value, result func(bytecode.Value) (eval.Value, error)) *eval.BuiltinFunction {
	if result == nil {
		result = vm.ToEval
	}
	return &eval.BuiltinFunction{
		Name:    closure.AsClosure().Proto.ProtoName(),
		Foreign: &vmFunc{vm: vm, closure: closure},
		Fn: func(args []eval.Value) (eval.Value, error) {
			v, err := vm.callFromHost(closure, args, result)
			if errors.Is(err, errEnded) && vm.Later != nil {
				return vm.Later(func(m *VM) (eval.Value, error) { return m.runClosure(closure, args) })
			}
			return v, err
		},
	}
}

// Export returns a value of the program for Go code. vm has not run and is not to:
// each call of a function in the value gets a VM from Later.
func (vm *VM) Export(v bytecode.Value) (eval.Value, error) {
	vm.ended.Store(true)
	return vm.ToEval(v)
}

// FuncOf returns the compiled function that a function value is, which Go code got
// from a program. It is nil for another value.
func FuncOf(v eval.Value) *bytecode.FuncPrototype {
	if b, ok := v.(*eval.BuiltinFunction); ok {
		if f, ok := b.Foreign.(*vmFunc); ok {
			p, _ := f.closure.AsClosure().Proto.(*bytecode.FuncPrototype)
			return p
		}
	}
	return nil
}

// runClosure is Run for a closure of the same program.
func (vm *VM) runClosure(closure bytecode.Value, args []eval.Value) (eval.Value, error) {
	argv, err := vm.hostArgs(closure, args)
	if err != nil {
		return nil, err
	}
	defer vm.end()
	if proto, ok := closure.AsClosure().Proto.(*bytecode.FuncPrototype); ok {
		if _, err := vm.startTrace(proto); err != nil {
			return nil, err
		}
	}
	vm.running.Store(true)
	out, err := vm.CallClosure(closure, argv)
	if err != nil {
		return nil, err
	}
	return vm.ToEval(out)
}

// errEnded is the error for a function that is called too late.
var errEnded = errors.New("a function was called after its program ended")

// callFromHost runs a VM closure for the evaluator or a Go built-in.
func (vm *VM) callFromHost(closure bytecode.Value, args []eval.Value, result func(bytecode.Value) (eval.Value, error)) (eval.Value, error) {
	leave, err := vm.enter()
	if err != nil {
		return nil, err
	}
	defer leave()

	argv, err := vm.hostArgs(closure, args)
	if err != nil {
		return nil, err
	}
	out, err := vm.CallClosure(closure, argv)
	if err != nil {
		return nil, err
	}
	return result(out)
}

// enter takes the VM for a call from the host and returns the function that
// gives it back. The VM's stack, depth, dynamic frames and budget scope are
// then as they were, also when the call failed or panicked.
func (vm *VM) enter() (func(), error) {
	if vm.ended.Load() {
		return nil, errEnded // several goroutines may ask at once, and each can go on with Later
	}
	if !vm.running.CompareAndSwap(false, true) {
		return nil, fmt.Errorf("a function was called while its program was running: " +
			"the host may call it only while the program waits for a built-in, and from one goroutine at a time")
	}
	if vm.ended.Load() {
		vm.running.Store(false)
		return nil, errEnded
	}
	base, callbacks := len(vm.Stack), vm.callbacks
	if vm.Evaluator != nil {
		// CallClosure's frame then has the evaluator's depth.
		vm.callbacks = base - 1 - vm.Evaluator.RecursionDepth()
	}
	charge := 0
	if vm.Effects != nil {
		// The host built-in charged its own operation. What the function does
		// is charged on its own.
		charge = vm.Effects.SaveAndResetBudgetChargeScope()
	}
	return func() {
		if len(vm.Stack) > base { // a panic: CallClosure cleans up after an error
			vm.unwindFrameModes(base, errAbandoned)
			clear(vm.Stack[base:])
			vm.Stack = vm.Stack[:base]
		}
		vm.callbacks = callbacks
		if vm.Effects != nil {
			vm.Effects.RestoreBudgetChargeScope(charge)
		}
		vm.running.Store(false)
	}, nil
}

// errAbandoned marks frames a panic abandons, so that no @min check runs.
var errAbandoned = errors.New("abandoned by a panic")

// awaitHost gives up the VM for a call to the host, which may call back. It
// returns the function that takes the VM again.
func (vm *VM) awaitHost() func() {
	was := vm.running.Swap(false)
	return func() { vm.running.Store(was) }
}

// depth is the number of program calls below the running frame.
func (vm *VM) depth() int { return max(0, len(vm.Stack)-vm.callbacks-1) }

// CallEvaluator calls an evaluator function with VM values, for an EvalInterop.
// fn that is not a function is the value of a top-level binding, which takes no
// arguments. The result only stands once the VM has looked at vm.pending.
func (vm *VM) CallEvaluator(fn eval.Value, args []bytecode.Value) (bytecode.Value, error) {
	if vm.Evaluator == nil {
		if b, ok := fn.(*eval.BuiltinFunction); ok {
			return vm.callGo(b, args)
		}
		return bytecode.Value{}, fmt.Errorf("no evaluator is configured to call a function with")
	}
	f, isFunc := fn.(*eval.FunctionValue)
	if len(args) == 0 && !(isFunc && len(f.Params) == 0) {
		return vm.FromEval(fn)
	}
	depth := vm.depth()
	if depth > vm.MaxStack {
		return bytecode.Value{}, vm.recursionLimitFrame(eval.CallFrameOfValue(fn))
	}
	if isFunc {
		args = unitArgs(args, len(f.Params))
	}
	argv, err := vm.toEvalArgs(args)
	if err != nil {
		return bytecode.Value{}, err
	}
	result, tail, err := func() (eval.Value, *eval.ForeignTail, error) {
		defer vm.awaitHost()()
		result, tail, err := vm.Evaluator.CallAtDepth(fn, argv, depth)
		if tail != nil {
			if home, ok := tail.Fn.Foreign.(*vmFunc); !ok || home.vm != vm {
				result, err = tail.Fn.Fn(tail.Args) // another VM's function
				tail = nil
			}
		}
		return result, tail, err
	}()
	if err != nil {
		vm.fillRecursionCaller(err)
		return bytecode.Value{}, err
	}
	if tail != nil {
		next := &pendingCall{closure: tail.Fn.Foreign.(*vmFunc).closure}
		if next.args, err = vm.hostArgs(next.closure, tail.Args); err != nil {
			return bytecode.Value{}, err
		}
		vm.pending = next
		return bytecode.Value{}, nil
	}
	return vm.FromEval(result)
}

func (vm *VM) toEvalArgs(args []bytecode.Value) ([]eval.Value, error) {
	argv := make([]eval.Value, len(args))
	for i, a := range args {
		v, err := vm.ToEval(a)
		if err != nil {
			return nil, fmt.Errorf("argument %d: %w", i+1, err)
		}
		argv[i] = v
	}
	return argv, nil
}

// callGo calls a Go function, or a function of another VM, that a host passed.
func (vm *VM) callGo(fn *eval.BuiltinFunction, args []bytecode.Value) (bytecode.Value, error) {
	argv, err := vm.toEvalArgs(args)
	if err != nil {
		return bytecode.Value{}, err
	}
	result, err := func() (eval.Value, error) {
		defer vm.awaitHost()()
		return fn.Fn(argv)
	}()
	if err != nil {
		return bytecode.Value{}, err
	}
	return vm.FromEval(result)
}

// callOut calls a closure that runs on the evaluator: an evaluator function or
// a function the compiler could not compile. ok is false for any other closure.
func (vm *VM) callOut(closure *bytecode.ClosureObj, args []bytecode.Value) (result bytecode.Value, ok bool, err error) {
	switch p := closure.Proto.(type) {
	case *hostFunc:
		result, err = vm.CallEvaluator(p.fn, args)
		return result, true, err
	case *bytecode.FuncPrototype:
		if !p.EvalOnly || len(args) != p.Arity() {
			return bytecode.Value{}, false, nil
		}
		if vm.Interop == nil {
			return bytecode.Value{}, true, fmt.Errorf("%s is evaluator-only (%s) but no interop bridge is wired",
				core.DisplayFuncName(p.Name), core.DisplayFuncName(p.EvalReason))
		}
		result, err = vm.Interop.CallEvalFunc(p.Name, args)
		return result, true, err
	}
	return bytecode.Value{}, false, nil
}

// settle makes the call an evaluator function ended with, if it did.
func (vm *VM) settle(result bytecode.Value, err error) (bytecode.Value, error) {
	for err == nil && vm.pending != nil {
		next := vm.pending
		vm.pending = nil
		var out bool
		if result, out, err = vm.callOut(next.closure.AsClosure(), next.args); !out {
			return vm.CallClosure(next.closure, next.args)
		}
	}
	return result, err
}

// callForeign runs a call instruction whose callee runs on the evaluator; the
// arguments follow the callee slot R[A]. It is a call of the program itself, not
// a callback, so like overApplyCall it cancels the callback CallClosure counts.
// After a tail call the caller must use finishTail.
func (vm *VM) callForeign(frame *Frame, closure *bytecode.ClosureObj, inst bytecode.Instruction) (bytecode.Value, error) {
	args := frameArgs(frame, inst.A(), int(inst.B()))
	tail := inst.Op() == bytecode.OpTailCall || inst.Op() == bytecode.OpTailCallDirect
	if tail {
		frame.tailReplaced = true
		defer func() { frame.tailReplaced = false }()
	} else {
		vm.callbacks--
	}
	result, ok, err := vm.callOut(closure, args)
	if !tail {
		result, err = vm.settle(result, err)
		vm.callbacks++
	}
	if err != nil {
		return bytecode.Value{}, vm.errWrap(frame, "", err, inst)
	}
	if !ok {
		return bytecode.Value{}, vm.errAt(frame, "call of a closure without a function", inst)
	}
	return result, nil
}

// finishTail ends a tail call that callForeign made. If the evaluator function
// itself ended in a call to a VM function, frame becomes that function's.
// Otherwise frame returns result. It returns the frame to go on with, or nil and
// the result when frame was the entry frame.
func (vm *VM) finishTail(frame *Frame, result bytecode.Value, inst bytecode.Instruction) (*Frame, bytecode.Value, error) {
	if next := vm.pending; next != nil {
		c := next.closure.AsClosure()
		p, ok := c.Proto.(*bytecode.FuncPrototype)
		if ok && !p.EvalOnly && int(p.NumParams) == len(next.args) && (frame.modes == nil || frame.modes == traceOnly) {
			vm.pending = nil
			frame.resetWith(p, next.args, c.Captures)
			if p.Frame != nil {
				if err := vm.enterFrameModes(frame); err != nil {
					return nil, bytecode.Value{}, vm.errWrap(frame, "", err, inst)
				}
			}
			return frame, bytecode.Value{}, nil
		}
		var err error
		if result, err = vm.settle(result, nil); err != nil {
			return nil, bytecode.Value{}, vm.errWrap(frame, "", err, inst)
		}
	}
	return vm.returnValue(frame, result), result, nil
}

// hostArgs converts the arguments of a call from the host to closure.
func (vm *VM) hostArgs(closure bytecode.Value, args []eval.Value) ([]bytecode.Value, error) {
	argv := make([]bytecode.Value, len(args))
	p, ok := closure.AsClosure().Proto.(*bytecode.FuncPrototype)
	for i, a := range args {
		var err error
		if ok && vm.CheckArg != nil && p.Type != nil && i < len(p.Type.Params) {
			if a, err = vm.CheckArg(a, p.Type.Params[i], fmt.Sprintf("argument %d", i+1)); err != nil {
				return nil, err
			}
		}
		if argv[i], err = vm.FromEval(a); err != nil {
			return nil, fmt.Errorf("argument %d: %w", i+1, err)
		}
	}
	if ok {
		argv = unitArgs(argv, p.Arity())
	}
	return argv, nil
}

// unitArgs adjusts the arguments of a call to a function without parameters:
// one engine may give it a unit parameter where the other has none.
func unitArgs(args []bytecode.Value, params int) []bytecode.Value {
	switch {
	case len(args) == 0 && params == 1:
		return []bytecode.Value{bytecode.Unit()}
	case len(args) == 1 && params == 0 && args[0].Tag == bytecode.TagUnit:
		return nil
	}
	return args
}
