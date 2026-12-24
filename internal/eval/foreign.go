package eval

import (
	"errors"
	"fmt"
	"strings"
)

// Calls between the evaluator and another engine (the bytecode VM,
// internal/vm/interop.go). One program may run on both: each hands the other
// function values, and a call may cross many times before it returns.

// applyForeign calls a function value that belongs to another engine, as an
// ordinary call of the program: it counts towards the recursion limit, which a
// builtin's call of its function argument does not.
func (e *CoreEvaluator) applyForeign(fn *BuiltinFunction, args []Value) (Value, error) {
	e.recursionDepth++
	defer func() { e.recursionDepth-- }()
	if e.recursionDepth > e.maxRecursionDepth {
		return nil, &RecursionLimitError{Limit: e.maxRecursionDepth}
	}
	return fn.Fn(args)
}

// applyRest applies what is left of an over-applied call to the function the
// first arguments produced.
func (e *CoreEvaluator) applyRest(fn Value, args []Value) (Value, error) {
	switch f := fn.(type) {
	case *FunctionValue:
		return e.applyFunction(f, args)
	case *BuiltinFunction:
		return f.Fn(args)
	}
	return nil, fmt.Errorf("intermediate result is not a function")
}

// RecursionDepth returns how many calls deep the program is.
func (e *CoreEvaluator) RecursionDepth() int { return e.recursionDepth }

// SetRecursionDepth sets that number and returns the old one, for another
// engine whose built-in is about to call functions of the program.
func (e *CoreEvaluator) SetRecursionDepth(depth int) int {
	previous := e.recursionDepth
	e.recursionDepth = depth
	return previous
}

// ForeignTail is a call in tail position whose callee runs on another engine.
// Such a call replaces its frame, so when the frame was entered from that engine
// (CallAtDepth), the engine makes the call itself after the evaluator returned.
// A loop that crosses engines in tail position thus runs in constant space, as
// it does on one engine.
type ForeignTail struct {
	Fn   *BuiltinFunction
	Args []Value
}

// foreignTail carries a ForeignTail from evalCoreApp to applyFunctionValue and
// CallAtDepth in place of a result, as tailCall does within the evaluator.
type foreignTail struct{ call ForeignTail }

func (*foreignTail) Type() string   { return "tailcall" }
func (*foreignTail) String() string { return "<tail call>" }

// CallAtDepth calls fn for another engine that has already made depth calls. If
// fn ends in a tail call to that engine, it returns the call instead of a value.
// Unlike CallValueN it makes the module that defines fn resolvable first, since
// no evaluator frame below it has done so.
func (e *CoreEvaluator) CallAtDepth(fn Value, args []Value, depth int) (Value, *ForeignTail, error) {
	previous := e.SetRecursionDepth(depth)
	defer e.SetRecursionDepth(previous)

	var v Value
	var err error
	f, ok := fn.(*FunctionValue)
	if ok && isZeroArgUnitInjection(f, args) {
		args = []Value{&UnitValue{}}
	}
	if !ok || len(args) != len(f.Params) {
		v, err = e.CallValueN(fn, args)
	} else {
		v, err = e.applyFunctionValue(f, args, "", frameContract{wrapResolver: true, yieldForeign: true})
	}
	if tail, ok := v.(*foreignTail); ok && err == nil {
		return nil, &tail.call, nil
	}
	return v, nil, err
}

// placedError is an error of another engine whose text also names the place
// where it happened.
type placedError interface {
	error
	TextWithoutPlace() string
}

// ErrorText is err's text for a program to read. A built-in that turns a failed
// callback into a value of the program must use it instead of err.Error(): the
// VM adds a function and a line to its errors, the evaluator does not, and the
// program's data must not depend on the engine.
func ErrorText(err error) string {
	text := err.Error()
	var placed placedError
	if !errors.As(err, &placed) {
		return text
	}
	return strings.Replace(text, placed.Error(), placed.TextWithoutPlace(), 1)
}

// Handle is a value that another engine left in its own form because the host
// can only pass it on. EvalValue converts it, for a trace.
type Handle interface {
	Value
	EvalValue() Value
}
