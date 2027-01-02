package eval

import (
	"errors"
	"fmt"
	"strings"

	"github.com/sunholo-data/ailang/internal/core"
)

// CallFrame describes one function activation on the call stack for runtime
// diagnostics such as RT_REC_003.
type CallFrame struct {
	Name string
	File string
	Line int
}

// RecursionLimitError is RT_REC_003: the AILANG call depth passed
// --max-recursion-depth.
//
// It is a type, not a formatted string, so that code which wraps callback
// errors can recognise it and pass it through unchanged. Recursion that re-enters
// the evaluator through a builtin callback (map, foldl, sortBy...) fails at the
// innermost call; wrapping it once per level buried this one line under 50,000
// "callback error at index 0:" prefixes (1.9 MB of stderr, 21 s to build) (#1317).
type RecursionLimitError struct {
	Limit  int
	Func   CallFrame
	Caller CallFrame
}

const recursionLimitAdvice = "First check for infinite recursion (ensure every recursive call strictly shrinks its argument toward a base case, e.g. [x] => [x] for divide-and-conquer). If recursing intentionally over deep inputs, make the recursive call the last thing the function does (a tail call runs in constant depth: carry partial results in an accumulator argument; AILANG has no @tail-recursive attribute), use an iterative std/list helper such as map, filter or foldl (to build a list, use map/filter/mapAccumL, or cons onto an accumulator with :: and reverse it; do not append with ++, which copies the list every step, so that loop is O(n^2)), try a smaller input, or raise the ceiling with --max-recursion-depth"

func (e *RecursionLimitError) Error() string {
	return fmt.Sprintf("RT_REC_003: max recursion depth %d exceeded%s. %s",
		e.Limit, formatRecursionWhere(e.Func, e.Caller), recursionLimitAdvice)
}

// TextWithoutPlace returns RT_REC_003 without function names or source locations,
// for program data (Err(text), HandlerError(text)) via ErrorText.
func (e *RecursionLimitError) TextWithoutPlace() string {
	return fmt.Sprintf("RT_REC_003: max recursion depth %d exceeded. %s", e.Limit, recursionLimitAdvice)
}

// NewRecursionLimitError constructs an RT_REC_003 error naming callee and the
// first caller in frames (bottom to top) outside the active recursion cycle.
func NewRecursionLimitError(limit int, frames []CallFrame, callee CallFrame) *RecursionLimitError {
	normCallee := normalizeCallFrame(callee)
	if normCallee.Name == "" && len(frames) > 0 {
		normCallee = normalizeCallFrame(frames[len(frames)-1])
	}
	return &RecursionLimitError{
		Limit:  limit,
		Func:   normCallee,
		Caller: findRecursionCaller(frames, normCallee),
	}
}

// FillRecursionCaller populates Caller on an enclosed *RecursionLimitError from
// frames (bottom to top) when the overflowing engine saw only frames inside the
// cycle (e.g. mutual recursion crossing the VM/evaluator boundary). Reports
// whether Caller was newly filled.
func FillRecursionCaller(frames []CallFrame, err error) bool {
	var rec *RecursionLimitError
	if !errors.As(err, &rec) || rec.Caller.Name != "" || len(frames) == 0 {
		return false
	}
	caller := findRecursionCaller(frames, rec.Func)
	if caller.Name == "" {
		return false
	}
	rec.Caller = caller
	return true
}

// CallFrameOfValue extracts a CallFrame from a callable Value (either an
// evaluator *FunctionValue or a foreign-engine *BuiltinFunction).
func CallFrameOfValue(v Value) CallFrame {
	switch f := v.(type) {
	case *FunctionValue:
		return callFrameOf(f, "")
	case *BuiltinFunction:
		return foreignCallFrame(f)
	default:
		return CallFrame{}
	}
}

type foreignFrame interface {
	CallFrame() CallFrame
}

func callFrameOf(fn *FunctionValue, callName string) CallFrame {
	var f CallFrame
	if fn != nil {
		f.Name = fn.Name
		f.File = fn.File
		f.Line = fn.Line
	}
	if f.Name == "" {
		// Real compiled/elaborated anonymous lambdas have a source position and no
		// declaration name; match the VM's "<lambda>" display name. Synthetic
		// unit-test FunctionValues (no File/Line) fall back to callName if present.
		if f.File == "" && f.Line == 0 && callName != "" {
			f.Name = callName
		} else {
			f.Name = "<lambda>"
		}
	}
	f.Name = displayFrameName(f.Name)
	return f
}

func foreignCallFrame(fn *BuiltinFunction) CallFrame {
	if fn == nil {
		return CallFrame{}
	}
	if ff, ok := fn.Foreign.(foreignFrame); ok {
		return normalizeCallFrame(ff.CallFrame())
	}
	return normalizeCallFrame(CallFrame{Name: fn.Name})
}

func (e *CoreEvaluator) recursionLimit(callee CallFrame) error {
	return NewRecursionLimitError(e.maxRecursionDepth, e.callStack, callee)
}

func (e *CoreEvaluator) fillRecursionCaller(err error) {
	FillRecursionCaller(e.callStack, err)
}

func normalizeCallFrame(f CallFrame) CallFrame {
	f.Name = displayFrameName(f.Name)
	return f
}

func displayFrameName(name string) string {
	name = core.DisplayFuncName(name)
	if name == "" {
		return ""
	}
	// Local letrec on the bytecode VM is named "<enclosing>$letrec$<local>$<n>".
	if _, rest, ok := strings.Cut(name, "$letrec$"); ok {
		if idx := strings.LastIndexByte(rest, '$'); idx > 0 {
			return rest[:idx]
		}
		return rest
	}
	// Anonymous lambda on the bytecode VM is named "<enclosing>$lambda<n>".
	if idx := strings.LastIndex(name, "$lambda"); idx >= 0 {
		suffix := name[idx+len("$lambda"):]
		if len(suffix) > 0 && isAllDigits(suffix) {
			return "<lambda>"
		}
	}
	return name
}

func isAllDigits(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

func formatCallFrame(f CallFrame) string {
	name := displayFrameName(f.Name)
	if name == "" {
		return ""
	}
	switch {
	case f.File != "" && f.Line > 0:
		return fmt.Sprintf("%s (%s:%d)", name, f.File, f.Line)
	case f.File != "":
		return fmt.Sprintf("%s (%s)", name, f.File)
	case f.Line > 0:
		return fmt.Sprintf("%s (line %d)", name, f.Line)
	default:
		return name
	}
}

func formatRecursionWhere(fn, caller CallFrame) string {
	fnStr := formatCallFrame(fn)
	if fnStr == "" {
		return ""
	}
	if callerStr := formatCallFrame(caller); callerStr != "" {
		return fmt.Sprintf(" in %s, called from %s", fnStr, callerStr)
	}
	return fmt.Sprintf(" in %s", fnStr)
}

// findRecursionCaller walks frames (bottom to top) and returns the first caller
// outside the active recursion cycle ending with callee.
func findRecursionCaller(frames []CallFrame, callee CallFrame) CallFrame {
	if len(frames) == 0 {
		return CallFrame{}
	}
	norm := make([]CallFrame, len(frames))
	for i, f := range frames {
		norm[i] = normalizeCallFrame(f)
	}
	callee = normalizeCallFrame(callee)

	// Step 1: Locate the start of the active cycle at the top of the stack.
	// Normally callee already appears on the stack (direct or mutual recursion).
	// If callee was tail-eliminated on every round, the top frame repeats instead.
	firstIdx := len(norm)
	if callee.Name != "" {
		for i, f := range norm {
			if f == callee {
				firstIdx = i
				break
			}
		}
	}
	if firstIdx == len(norm) {
		top := norm[len(norm)-1]
		for i := 0; i < len(norm)-1; i++ {
			if norm[i] == top {
				firstIdx = i
				break
			}
		}
	}

	// Step 2: Expand the cycle downward while the frame immediately below
	// firstIdx also appears inside the cycle suffix norm[firstIdx:]. This
	// handles mutual recursion entered through a different cycle member.
	if firstIdx < len(norm) {
		inCycle := make(map[CallFrame]bool, 8)
		for _, f := range norm[firstIdx:] {
			inCycle[f] = true
		}
		for firstIdx > 0 && inCycle[norm[firstIdx-1]] {
			cand := norm[firstIdx-1]
			newFirst := firstIdx - 1
			for i := 0; i < firstIdx-1; i++ {
				if norm[i] == cand {
					newFirst = i
					break
				}
			}
			for _, f := range norm[newFirst:firstIdx] {
				inCycle[f] = true
			}
			firstIdx = newFirst
		}
	}

	if firstIdx == 0 {
		return CallFrame{}
	}
	return norm[firstIdx-1]
}
