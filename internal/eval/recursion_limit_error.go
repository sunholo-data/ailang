package eval

import "fmt"

// RecursionLimitError is RT_REC_003: the AILANG call depth passed
// --max-recursion-depth.
//
// It is a type, not a formatted string, so that code which wraps callback
// errors can recognise it and pass it through unchanged. Recursion that re-enters
// the evaluator through a builtin callback (map, foldl, sortBy...) fails at the
// innermost call; wrapping it once per level buried this one line under 50,000
// "callback error at index 0:" prefixes (1.9 MB of stderr, 21 s to build) (#1317).
type RecursionLimitError struct {
	Limit int
}

func (e *RecursionLimitError) Error() string {
	return fmt.Sprintf("RT_REC_003: max recursion depth %d exceeded. First check for infinite recursion (ensure every recursive call strictly shrinks its argument toward a base case, e.g. [x] => [x] for divide-and-conquer). If recursing intentionally over deep inputs, make the recursive call the last thing the function does (a tail call runs in constant depth: carry partial results in an accumulator argument; AILANG has no @tail-recursive attribute), use an iterative std/list helper such as map, filter or foldl (to build a list, use map/filter/mapAccumL, or cons onto an accumulator with :: and reverse it; do not append with ++, which copies the list every step, so that loop is O(n^2)), try a smaller input, or raise the ceiling with --max-recursion-depth", e.Limit)
}
