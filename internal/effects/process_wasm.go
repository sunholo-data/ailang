//go:build js

package effects

import (
	"fmt"

	"github.com/sunholo-data/ailang/internal/eval"
)

func init() {
	RegisterOp("Process", "exec", processExecWasm)
	RegisterOp("Process", "execWith", processExecWithWasm)
}

// ResolveAllowlist is a no-op on WASM (os/exec not available).
func (pc *ProcessContext) ResolveAllowlist(allowlistStr string) error {
	return nil
}

func processExecWasm(ctx *EffContext, args []eval.Value) (eval.Value, error) {
	if len(args) != 2 {
		return nil, fmt.Errorf("exec: expected 2 arguments (cmd, args), got %d", len(args))
	}
	return wasmProcessSpawnFailed(), nil
}

func processExecWithWasm(ctx *EffContext, args []eval.Value) (eval.Value, error) {
	if len(args) != 1 {
		return nil, fmt.Errorf("execWith: expected 1 argument (opts), got %d", len(args))
	}
	return wasmProcessSpawnFailed(), nil
}

func wasmProcessSpawnFailed() eval.Value {
	procErr := &eval.TaggedValue{
		ModulePath: "std/process",
		TypeName:   "ProcessError",
		CtorName:   "SpawnFailed",
		Fields:     []eval.Value{&eval.StringValue{Value: "process execution unavailable on js/wasm"}},
	}
	return &eval.TaggedValue{
		ModulePath: "std/result",
		TypeName:   "Result",
		CtorName:   "Err",
		Fields:     []eval.Value{procErr},
	}
}
