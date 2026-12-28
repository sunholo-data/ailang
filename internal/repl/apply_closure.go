package repl

import (
	"fmt"

	"github.com/sunholo-data/ailang/internal/eval"
	"github.com/sunholo-data/ailang/internal/vm"
)

// ApplyClosure calls a function that an AILANG program passed to its host. The WASM
// bridge uses it to call AILANG callbacks from JavaScript. The arguments may be
// those of several functions, if each returns the next.
func (r *REPL) ApplyClosure(fn eval.Value, args []eval.Value) (eval.Value, error) {
	if fn == nil {
		return nil, fmt.Errorf("ApplyClosure: nil function")
	}
	if len(args) == 0 {
		return vm.CallHostValue(fn, []eval.Value{&eval.UnitValue{}})
	}
	for i := 0; i < len(args); {
		arity := 1
		if f := vm.FuncOf(fn); f != nil {
			arity = max(arity, f.Arity())
		}
		if left := len(args) - i; arity > left {
			return nil, fmt.Errorf("ApplyClosure: error applying arg %d: function expects %d arguments, got %d", i, arity, left)
		}
		result, err := vm.CallHostValue(fn, args[i:i+arity])
		if err != nil {
			return nil, fmt.Errorf("ApplyClosure: error applying arg %d: %w", i, err)
		}
		fn, i = result, i+arity
	}
	return fn, nil
}
