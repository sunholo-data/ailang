package eval

import (
	"fmt"
	"strings"

	"github.com/sunholo-data/ailang/internal/core"
)

const recursionLimitAdvice = "First check for infinite recursion (ensure every recursive call strictly shrinks its argument toward a base case, e.g. [x] => [x] for divide-and-conquer). If recursing intentionally over deep inputs, make the recursive call the last thing the function does (a tail call runs in constant depth: carry partial results in an accumulator argument; AILANG has no @tail-recursive attribute), use an iterative std/list helper such as map, filter or foldl (to build a list, use map/filter/mapAccumL, or cons onto an accumulator with :: and reverse it; do not append with ++, which copies the list every step, so that loop is O(n^2)), try a smaller input, or raise the ceiling with --max-recursion-depth"

// evalCallFrame tracks one active evaluator frame for RT_REC_003 attribution.
type evalCallFrame struct {
	fn       *FunctionValue
	name     string
	callFile string
	callLine int
}

func evalFrameName(fn *FunctionValue, callName string) string {
	if fn != nil && fn.Name != "" {
		return fn.Name
	}
	return callName
}

func (e *CoreEvaluator) setTopCallSite(app *core.App) {
	if len(e.callStack) == 0 || app == nil {
		return
	}
	pos := app.OriginalSpan()
	if pos.Line <= 0 {
		pos = app.Span()
	}
	if pos.Line > 0 {
		top := &e.callStack[len(e.callStack)-1]
		top.callFile = pos.File
		top.callLine = pos.Line
	}
}

func (e *CoreEvaluator) recursionLimitError(fallbackName string) *RecursionLimitError {
	frames := make([]RecursionFrame, 0, len(e.callStack))
	for _, cf := range e.callStack {
		fn := FormatRecursionFuncName(cf.name)
		if fn == "" {
			continue
		}
		key := fn
		if cf.fn != nil {
			key = fmt.Sprintf("%p", cf.fn)
		}
		frames = append(frames, RecursionFrame{
			Key:  key,
			Func: fn,
			File: cf.callFile,
			Line: cf.callLine,
		})
	}
	if len(frames) == 0 {
		if fn := FormatRecursionFuncName(fallbackName); fn != "" {
			frames = append(frames, RecursionFrame{Key: fn, Func: fn})
		}
	}
	return NewRecursionLimitError(e.maxRecursionDepth, frames)
}

// RecursionFrame identifies one active call frame on the evaluator or VM stack
// when the recursion guard fires (#2991).
type RecursionFrame struct {
	Key  string // stable identity key for cycle detection (falls back to Func)
	Func string // display function name (e.g. "deep.count" or "sum")
	File string // source file path, if known
	Line int    // 1-based source line of the call, if known
}

func (f RecursionFrame) key() string {
	if f.Key != "" {
		return f.Key
	}
	return f.Func
}

// String formats the frame as "fn (file:line)", "fn (line N)", or "fn".
func (f RecursionFrame) String() string {
	switch {
	case f.File != "" && f.Line > 0:
		return fmt.Sprintf("%s (%s:%d)", f.Func, f.File, f.Line)
	case f.Line > 0:
		return fmt.Sprintf("%s (line %d)", f.Func, f.Line)
	default:
		return f.Func
	}
}

// FormatRecursionFuncName converts an internal compiler or evaluator function
// name into the author-facing name shown in RT_REC_003 diagnostics, or "" for
// synthetic compiler wrappers ($script, $prelude.*, $builtin.*) that are not
// user calls.
func FormatRecursionFuncName(raw string) string {
	if raw == "" || raw == "$script" || strings.HasSuffix(raw, ".$script") ||
		strings.HasPrefix(raw, "$prelude.") || strings.HasPrefix(raw, "$builtin.") {
		return ""
	}
	name := core.DisplayFuncName(raw)
	if idx := strings.LastIndex(name, "$letrec$"); idx >= 0 {
		local := name[idx+len("$letrec$"):]
		if d := strings.LastIndexByte(local, '$'); d > 0 && allDigits(local[d+1:]) {
			local = local[:d]
		}
		return local
	}
	if strings.Contains(name, "$lambda") {
		return "<lambda>"
	}
	return name
}

func allDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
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
	Frame  RecursionFrame // innermost active frame that hit the recursion ceiling
	Caller RecursionFrame // first caller outside the recursion cycle, if any
}

// NewRecursionLimitError attributes an RT_REC_003 overflow to the active
// recursing frame and the first caller outside the repeating cycle (#2991).
func NewRecursionLimitError(limit int, stack []RecursionFrame) *RecursionLimitError {
	frames := make([]RecursionFrame, 0, len(stack))
	for _, f := range stack {
		if f.Func != "" {
			frames = append(frames, f)
		}
	}
	if len(frames) == 0 {
		return &RecursionLimitError{Limit: limit}
	}
	top := frames[len(frames)-1]
	topKey := top.key()
	cycle := map[string]bool{topKey: true}
	for k := len(frames) - 2; k >= 0; k-- {
		if frames[k].key() == topKey {
			for j := k; j < len(frames); j++ {
				cycle[frames[j].key()] = true
			}
			break
		}
	}
	first := len(frames) - 1
	for j := 0; j < len(frames); j++ {
		if cycle[frames[j].key()] {
			first = j
			break
		}
	}
	var caller RecursionFrame
	if first > 0 {
		caller = frames[first-1]
	}
	return &RecursionLimitError{
		Limit:  limit,
		Frame:  top,
		Caller: caller,
	}
}

// TextWithoutPlace returns the engine- and path-independent RT_REC_003 text for
// program data values (eval.ErrorText).
func (e *RecursionLimitError) TextWithoutPlace() string {
	return fmt.Sprintf("RT_REC_003: max recursion depth %d exceeded. %s", e.Limit, recursionLimitAdvice)
}

func (e *RecursionLimitError) Error() string {
	if e.Frame.Func == "" {
		return e.TextWithoutPlace()
	}
	where := " in " + e.Frame.String()
	if e.Caller.Func != "" {
		where += ", called from " + e.Caller.String()
	}
	return fmt.Sprintf("RT_REC_003: max recursion depth %d exceeded%s. %s", e.Limit, where, recursionLimitAdvice)
}
