package vm_test

import (
	"github.com/sunholo-data/ailang/internal/eval"
	"github.com/sunholo-data/ailang/internal/runtime"
	"github.com/sunholo-data/ailang/internal/vm"
)

// internal/runtime imports internal/vm, so the tests inside the package get the
// evaluator's built-ins from here.
func init() {
	vm.EvaluatorBuiltin = func(e *eval.CoreEvaluator, name string) (eval.Value, bool) {
		return runtime.NewBuiltinRegistry(e).Get(name)
	}
}
