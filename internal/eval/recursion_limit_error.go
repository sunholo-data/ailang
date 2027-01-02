package eval

import (
	"fmt"
	"strings"

	"github.com/sunholo-data/ailang/internal/core"
)

// FrameSite identifies a function declaration for recursion-limit diagnostics (#2991).
type FrameSite struct {
	Module string
	Name   string
	File   string
	Line   int
}

type frameKey struct {
	module string
	name   string
	file   string
	line   int
}

func (s FrameSite) key() frameKey {
	return frameKey{module: s.Module, name: s.Name, file: s.File, line: s.Line}
}

// FrameStep is one active stack slot: Site is the function currently running in
// the slot, and TailCaller (when non-zero) is the last distinct function that
// tail-called into this slot before Site replaced its frame.
type FrameStep struct {
	Site       FrameSite
	TailCaller FrameSite
}

// FunctionSite extracts the diagnostic FrameSite of an evaluator FunctionValue.
// calleeName is the call-site expression name (from core.CalleeName) used only
// when fn carries no declared binding name (e.g. an anonymous lambda or a
// hand-built FunctionValue in unit tests).
func FunctionSite(fn *FunctionValue, calleeName string) FrameSite {
	if fn == nil {
		return FrameSiteFromProto(calleeName, "", 0)
	}
	mod := fn.Module
	name := fn.Name
	if name == "" && calleeName != "" {
		parsed := FrameSiteFromProto(calleeName, fn.File, fn.Line)
		if mod == "" {
			mod = parsed.Module
		}
		name = parsed.Name
	}
	if isSyntheticName(name) {
		return FrameSite{}
	}
	return FrameSite{
		Module: mod,
		Name:   core.DisplayFuncName(name),
		File:   fn.File,
		Line:   fn.Line,
	}
}

// FrameSiteFromProto parses a bytecode FuncPrototype name (such as "mod.fn",
// "mod.outer$letrec$go$1", or "mod.outer$lambda2") into a user-facing FrameSite.
// Synthetic wrappers ($script, $prelude.*, $builtin.*) return the zero FrameSite.
func FrameSiteFromProto(protoName, file string, line int) FrameSite {
	if protoName == "" || strings.HasPrefix(protoName, "$prelude.") || strings.HasPrefix(protoName, "$builtin.") {
		return FrameSite{}
	}
	mod, raw := "", protoName
	if idx := strings.LastIndexByte(protoName, '.'); idx >= 0 {
		mod, raw = protoName[:idx], protoName[idx+1:]
	}
	if isSyntheticName(raw) {
		return FrameSite{}
	}
	if li := strings.LastIndex(raw, "$lambda"); li >= 0 && allDigits(raw[li+len("$lambda"):]) {
		return FrameSite{Module: mod, Name: "<lambda>", File: file, Line: line}
	}
	if li := strings.LastIndex(raw, "$letrec$"); li >= 0 {
		after := raw[li+len("$letrec$"):]
		if di := strings.LastIndexByte(after, '$'); di > 0 && allDigits(after[di+1:]) {
			after = after[:di]
		}
		return FrameSite{Module: mod, Name: core.DisplayFuncName(after), File: file, Line: line}
	}
	return FrameSite{Module: mod, Name: core.DisplayFuncName(raw), File: file, Line: line}
}

func isSyntheticName(name string) bool {
	return name == "" || name == "$script" ||
		strings.HasPrefix(name, "$prelude.") || strings.HasPrefix(name, "$builtin.")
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

// NewRecursionLimitError constructs an RT_REC_003 error from the active call
// stack (outermost first, ending with the call that exceeded limit), identifying
// the function that recursed and the first caller outside the recursion cycle.
func NewRecursionLimitError(limit int, steps []FrameStep) *RecursionLimitError {
	clean := make([]FrameStep, 0, len(steps))
	for _, step := range steps {
		if isSyntheticName(step.Site.Name) {
			continue
		}
		if isSyntheticName(step.TailCaller.Name) {
			step.TailCaller = FrameSite{}
		}
		clean = append(clean, step)
	}
	if len(clean) == 0 {
		return &RecursionLimitError{Limit: limit}
	}

	firstIdx := make(map[frameKey]int, 8)
	lastIdx := make(map[frameKey]int, 8)
	for i, step := range clean {
		k := step.Site.key()
		if _, ok := firstIdx[k]; !ok {
			firstIdx[k] = i
		}
		lastIdx[k] = i
	}

	recIdx := len(clean) - 1
	foundCycle := false
	for i := len(clean) - 1; i >= 0; i-- {
		if firstIdx[clean[i].Site.key()] < i {
			recIdx = i
			foundCycle = true
			break
		}
	}
	rec := clean[recIdx].Site

	entry := recIdx
	if foundCycle {
		entry = firstIdx[rec.key()]
		for entry > 0 {
			prevKey := clean[entry-1].Site.key()
			if lastIdx[prevKey] > entry-1 {
				entry = firstIdx[prevKey]
				continue
			}
			break
		}
	}

	appearsInCycle := func(k frameKey) bool {
		if idx, ok := lastIdx[k]; ok && idx >= entry {
			return true
		}
		for i := entry + 1; i < len(clean); i++ {
			if clean[i].TailCaller.Name != "" && clean[i].TailCaller.key() == k {
				return true
			}
		}
		return false
	}

	var caller FrameSite
	if tc := clean[entry].TailCaller; tc.Name != "" && tc.Name != "<lambda>" && !appearsInCycle(tc.key()) {
		caller = tc
	} else {
		for i := entry - 1; i >= 0; i-- {
			if s := clean[i].Site; s.Name != "" && s.Name != "<lambda>" && !appearsInCycle(s.key()) {
				caller = s
				break
			}
			if tc := clean[i].TailCaller; tc.Name != "" && tc.Name != "<lambda>" && !appearsInCycle(tc.key()) {
				caller = tc
				break
			}
		}
	}

	return &RecursionLimitError{
		Limit:  limit,
		Func:   rec,
		Caller: caller,
	}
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
	Func   FrameSite
	Caller FrameSite
}

func isLogicalModulePath(m string) bool {
	if m == "" || m == "<repl>" || strings.HasSuffix(m, ".ail") {
		return false
	}
	if strings.HasPrefix(m, "/") || strings.HasPrefix(m, ".") || strings.Contains(m, "\\") || (len(m) >= 2 && m[1] == ':') {
		return false
	}
	return true
}

func formatFrameSite(s FrameSite, qualify bool) string {
	name := s.Name
	if qualify {
		name = s.Module + "." + name
	}
	switch {
	case s.File != "" && s.Line > 0:
		return fmt.Sprintf("%s (%s:%d)", name, s.File, s.Line)
	case s.File != "":
		return fmt.Sprintf("%s (%s)", name, s.File)
	case s.Line > 0:
		return fmt.Sprintf("%s (line %d)", name, s.Line)
	default:
		return name
	}
}

func (e *RecursionLimitError) Error() string {
	where := ""
	if e.Func.Name != "" {
		qualifyFunc := e.Caller.Name != "" && e.Func.Module != e.Caller.Module &&
			isLogicalModulePath(e.Func.Module) && !strings.HasPrefix(e.Func.Name, "<")
		where = " in " + formatFrameSite(e.Func, qualifyFunc)
		if e.Caller.Name != "" {
			where += ", called from " + formatFrameSite(e.Caller, false)
		}
	}
	return fmt.Sprintf("RT_REC_003: max recursion depth %d exceeded%s. First check for infinite recursion (ensure every recursive call strictly shrinks its argument toward a base case, e.g. [x] => [x] for divide-and-conquer). If recursing intentionally over deep inputs, make the recursive call the last thing the function does (a tail call runs in constant depth: carry partial results in an accumulator argument; AILANG has no @tail-recursive attribute), use an iterative std/list helper such as map, filter or foldl (to build a list, use map/filter/mapAccumL, or cons onto an accumulator with :: and reverse it; do not append with ++, which copies the list every step, so that loop is O(n^2)), try a smaller input, or raise the ceiling with --max-recursion-depth", e.Limit, where)
}
