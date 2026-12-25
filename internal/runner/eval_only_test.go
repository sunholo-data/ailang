package runner

import (
	"strconv"
	"strings"

	"github.com/sunholo-data/ailang/internal/bytecode/compiler"
)

// evalOnlyMark in a test program stands for a string literal that makes the
// function whose body holds it run on the evaluator
// (compiler.RefuseFunctionsHolding).
const evalOnlyMark = "@EVALUATOR_ONLY@"

func init() { compiler.RefuseFunctionsHolding(evalOnlyMark) }

func forceEvaluator(source string) string {
	return strings.ReplaceAll(source, evalOnlyMark, strconv.Quote(evalOnlyMark))
}
