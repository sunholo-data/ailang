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
// A recursion-limit error is wrapped once, where it was raised. Its text has
// no position, and it may cross a hundred thousand callback frames.
func (vm *VM) errWrap(frame *Frame, prefix string, err error, inst bytecode.Instruction) *VMError {
	if inner, ok := err.(*VMError); ok {
		if _, limit := inner.Cause.(*eval.RecursionLimitError); limit {
			return inner
		}
	}
	if dz, ok := err.(*ailerrors.DivByZeroError); ok && dz.Pos == "" {
		dz.Pos = frame.Proto.DivPos[frame.IP]
	}
	e := vm.errAt(frame, prefix+err.Error(), inst)
	e.Cause = err
	return e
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

func protoSite(p *bytecode.FuncPrototype) eval.FrameSite {
	if p == nil {
		return eval.FrameSite{}
	}
	line := p.Line
	if line == 0 && len(p.LineInfo) > 0 {
		line = p.LineInfo[0]
	}
	return eval.FrameSiteFromProto(p.Name, p.File, line)
}

func (vm *VM) frameSteps() []eval.FrameStep {
	steps := make([]eval.FrameStep, 0, len(vm.Stack)+1)
	for _, f := range vm.Stack {
		if f == nil || f.Proto == nil {
			continue
		}
		step := eval.FrameStep{
			Site:       protoSite(f.Proto),
			TailCaller: protoSite(f.tailCaller),
		}
		if f.replacesCaller && len(steps) > 0 {
			steps[len(steps)-1] = step
		} else {
			steps = append(steps, step)
		}
	}
	return steps
}

// recursionLimit is RT_REC_003, the evaluator's own error for the same limit.
func (vm *VM) recursionLimit(callee *bytecode.FuncPrototype) error {
	steps := vm.frameSteps()
	if callee != nil {
		steps = append(steps, eval.FrameStep{Site: protoSite(callee)})
	}
	return eval.NewRecursionLimitError(vm.MaxStack, steps)
}

func (vm *VM) recursionLimitEval(fn eval.Value) error {
	steps := vm.frameSteps()
	switch f := fn.(type) {
	case *eval.FunctionValue:
		steps = append(steps, eval.FrameStep{Site: eval.FunctionSite(f, "")})
	case *eval.BuiltinFunction:
		steps = append(steps, eval.FrameStep{Site: eval.FrameSiteFromProto(f.Name, "", 0)})
	}
	return eval.NewRecursionLimitError(vm.MaxStack, steps)
}
