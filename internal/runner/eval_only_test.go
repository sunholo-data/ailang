package runner

import "strings"

// evalOnlyMark in a test program stands for a tuple literal with more elements
// than a VM function has registers. A function whose body holds one always runs
// on the evaluator, whatever built-ins the VM gains.
const evalOnlyMark = "@EVALUATOR_ONLY@"

func forceEvaluator(source string) string {
	return strings.ReplaceAll(source, evalOnlyMark, "("+strings.Repeat("0, ", 259)+"0)")
}
