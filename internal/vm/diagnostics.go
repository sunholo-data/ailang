package vm

import (
	"errors"
	"fmt"
	"strings"

	"github.com/sunholo-data/ailang/internal/bytecode"
	"github.com/sunholo-data/ailang/internal/core"
	ailerrors "github.com/sunholo-data/ailang/internal/errors"
	"github.com/sunholo-data/ailang/internal/eval"
)

// errWrap is errAt for an instruction that failed with err: the message is
// prefix + err's text and err is kept as the VMError's Cause.
//
// A division by zero gets the position the compiler recorded for it.
//
// A recursion-limit error and an interrupt are wrapped once, where they were
// raised. They may cross a hundred thousand callback frames.
func (vm *VM) errWrap(frame *Frame, prefix string, err error, inst bytecode.Instruction) *VMError {
	if inner, ok := err.(*VMError); ok {
		if _, limit := inner.Cause.(*eval.RecursionLimitError); limit || inner.Cause == eval.ErrInterrupted {
			return inner
		}
	}
	if rle, ok := err.(*eval.RecursionLimitError); ok && rle.Frame.Func != "" && rle.Caller.Func == "" {
		for i := len(vm.Stack) - 1; i >= 0; i-- {
			if caller, ok := vm.recursionFrameAt(i); ok && caller.Key != rle.Frame.Key {
				rle.Caller = caller
				break
			}
		}
	}
	if dz, ok := err.(*ailerrors.DivByZeroError); ok && dz.Pos == "" {
		dz.Pos = frame.Proto.DivPos[frame.IP]
	}
	e := vm.errAt(frame, prefix+err.Error(), inst)
	e.Cause = err
	return e
}

// notCallable is why the closure call inst cannot be made: the run is to stop
// (Interrupt), or callee is no function.
func (vm *VM) notCallable(frame *Frame, callee bytecode.Value, inst bytecode.Instruction) error {
	if vm.Interrupt.Raised() {
		return vm.errWrap(frame, "", eval.ErrInterrupted, inst)
	}
	op := inst.Op()
	if op == bytecode.OpWide {
		op = bytecode.OpCall
	}
	return vm.errAt(frame, fmt.Sprintf("%s on non-closure (%s)", op, callee.Tag), inst)
}

// errAt builds a VMError with source-location info from the current frame.
func (vm *VM) errAt(frame *Frame, msg string, inst bytecode.Instruction) *VMError {
	line := 0
	if frame.IP >= 0 && frame.IP < len(frame.Proto.LineInfo) {
		line = frame.Proto.LineInfo[frame.IP]
	}
	return &VMError{
		Msg:      msg,
		Func:     frame.Proto.Name,
		File:     frame.Proto.File,
		Line:     line,
		IP:       frame.IP,
		OpString: inst.Op().String(),
	}
}

// VMError is a runtime error from the VM. It carries the source location of
// the faulting instruction (when available) and the instruction itself for
// debug.
type VMError struct {
	Msg      string
	Func     string
	File     string
	Line     int
	IP       int
	OpString string
	// Cause is the error the instruction failed with, when there was one
	// (an arithmetic fault, a builtin or eval-interop error). Unwrap exposes
	// it, so a typed error such as RT001's *errors.DivByZeroError stays
	// reachable with errors.As through the VM frame (#1449).
	Cause error
}

// Unwrap returns the underlying cause, or nil.
func (e *VMError) Unwrap() error { return e.Cause }

// TextWithoutPlace is Error's text without the " (in f at file:line)" that Error
// adds, at any depth, for eval.ErrorText.
func (e *VMError) TextWithoutPlace() string {
	if e.Cause == nil {
		return e.Msg
	}
	return strings.Replace(e.Msg, e.Cause.Error(), eval.ErrorText(e.Cause), 1)
}

// Error is the text a user or a model sees. It is the evaluator's text for the
// same failure (M-VM-DEFAULT), followed by the function and line when the
// message does not already say where it happened. Detail adds the instruction.
func (e *VMError) Error() string {
	if positioned(e.Cause) {
		return e.Msg
	}
	fn := core.DisplayFuncName(e.Func)
	switch {
	case e.File != "" && e.Line > 0:
		return fmt.Sprintf("%s (in %s at %s:%d)", e.Msg, fn, e.File, e.Line)
	case e.Line > 0:
		return fmt.Sprintf("%s (in %s at line %d)", e.Msg, fn, e.Line)
	}
	return fmt.Sprintf("%s (in %s)", e.Msg, fn)
}

// Detail names the faulting instruction, for --verbose.
func (e *VMError) Detail() string {
	return fmt.Sprintf("vm: %s stopped at ip %d, op %s", core.DisplayFuncName(e.Func), e.IP, e.OpString)
}

// positioned reports whether err's own text says where it happened, or needs
// no position: a frame around it must not add a second one.
func positioned(err error) bool {
	var dz *ailerrors.DivByZeroError
	var mf *ailerrors.MatchFailureError
	var inner *VMError
	var limit *eval.RecursionLimitError
	var contract *contractError
	// The VMError first: it is the nearest one in a chain of nested callbacks,
	// and each search for something absent walks the whole chain.
	return errors.As(err, &inner) || errors.As(err, &limit) || errors.As(err, &contract) ||
		errors.As(err, &dz) && dz.Pos != "" || errors.As(err, &mf) && mf.Pos != ""
}

// maxCallbacks bounds the callback frames, which MaxStack does not count.
const maxCallbacks = 10_000

// stackFull reports whether one more call would pass the recursion limit. Like
// the evaluator it counts neither the entry frame nor the frames of functions
// a builtin calls, such as map's argument, so both engines stop at the same
// depth. Callback frames use the Go stack, so they have a bound of their own;
// the evaluator has none and crashes on endless recursion through callbacks.
func (vm *VM) stackFull() bool {
	return len(vm.Stack)-vm.callbacks > vm.MaxStack || vm.callbacks > max(maxCallbacks, vm.MaxStack)
}

// isWrapper reports whether proto is the function the compiler puts around a
// prelude function or a builtin used as a value ($prelude.println, $builtin.x).
// The evaluator calls those directly, so their frame does not count towards the
// limit. Ask only when stackFull: the names are compared.
func isWrapper(proto *bytecode.FuncPrototype) bool {
	return strings.HasPrefix(proto.Name, "$prelude.") || strings.HasPrefix(proto.Name, "$builtin.")
}

func (vm *VM) recursionFrameAt(i int) (eval.RecursionFrame, bool) {
	f := vm.Stack[i]
	if f == nil || f.Proto == nil {
		return eval.RecursionFrame{}, false
	}
	fn := eval.FormatRecursionFuncName(f.Proto.Name)
	if fn == "" {
		return eval.RecursionFrame{}, false
	}
	ip := f.IP
	if i+1 < len(vm.Stack) && vm.Stack[i+1] != nil && vm.Stack[i+1].Caller == f {
		ip = f.IP - 1
	}
	line := 0
	if ip >= 0 && ip < len(f.Proto.LineInfo) {
		line = f.Proto.LineInfo[ip]
	}
	return eval.RecursionFrame{
		Key:  f.Proto.Name,
		Func: fn,
		File: f.Proto.File,
		Line: line,
	}, true
}

// recursionLimit is RT_REC_003, the evaluator's own error for the same limit.
func (vm *VM) recursionLimit() error {
	frames := make([]eval.RecursionFrame, 0, len(vm.Stack))
	for i := range vm.Stack {
		if rf, ok := vm.recursionFrameAt(i); ok {
			frames = append(frames, rf)
		}
	}
	return eval.NewRecursionLimitError(vm.MaxStack, frames)
}
