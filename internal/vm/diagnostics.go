package vm

import (
	"fmt"

	"github.com/sunholo-data/ailang/internal/bytecode"
	"github.com/sunholo-data/ailang/internal/core"
)

// errWrap is errAt for an instruction that failed with err: the message is
// prefix + err's text and err is kept as the VMError's Cause.
func (vm *VM) errWrap(frame *Frame, prefix string, err error, inst bytecode.Instruction) *VMError {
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

func (e *VMError) Error() string {
	loc := ""
	switch {
	case e.File != "" && e.Line > 0:
		loc = fmt.Sprintf("%s:%d", e.File, e.Line)
	case e.Line > 0:
		loc = fmt.Sprintf("line %d", e.Line)
	}
	if loc != "" {
		return fmt.Sprintf("vm: %s (in %s at %s, ip %d, op %s)", e.Msg, core.DisplayFuncName(e.Func), loc, e.IP, e.OpString)
	}
	return fmt.Sprintf("vm: %s (in %s at ip %d, op %s)", e.Msg, core.DisplayFuncName(e.Func), e.IP, e.OpString)
}
