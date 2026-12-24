package runner

import (
	"fmt"
	"strings"

	"github.com/sunholo-data/ailang/internal/bytecode"
	"github.com/sunholo-data/ailang/internal/eval"
	"github.com/sunholo-data/ailang/internal/runtime"
	"github.com/sunholo-data/ailang/internal/vm"
)

// bytecodeBridge implements vm.EvalInterop for `ailang run`: it finds the
// evaluator's value of a function the bytecode compiler marked EvalOnly. The VM
// converts the arguments and the result (internal/vm/interop.go).
type bytecodeBridge struct {
	rt      *runtime.ModuleRuntime
	inst    *runtime.ModuleInstance
	machine *vm.VM
}

// connectEvaluator lets machine call the functions of the entry module inst
// and its imports on evaluator.
func connectEvaluator(machine *vm.VM, rt *runtime.ModuleRuntime, inst *runtime.ModuleInstance, evaluator *eval.CoreEvaluator) {
	machine.Interop = &bytecodeBridge{rt: rt, inst: inst, machine: machine}
	machine.Evaluator = evaluator
}

// CallEvalFunc implements vm.EvalInterop. GetBinding (not GetExport), so that
// private functions resolve too.
func (b *bytecodeBridge) CallEvalFunc(name string, args []bytecode.Value) (bytecode.Value, error) {
	fn, err := b.resolveFunc(name)
	if err != nil {
		return bytecode.Value{}, fmt.Errorf("resolve %q: %w", name, err)
	}
	return b.machine.CallEvaluator(fn, args)
}

// resolveFunc looks for the full name in the entry instance, then for the
// function in the instance of the module it names, then for the bare name in
// the entry instance. Returns an error if no module instance in the runtime holds
// the binding under any of the tried spellings.
func (b *bytecodeBridge) resolveFunc(name string) (eval.Value, error) {
	// 1. Entry instance, full name — handles the legacy bare-name case and
	//    any function already bound under its canonical form.
	if v, err := b.inst.GetBinding(name); err == nil {
		return v, nil
	}

	// 2. Canonical "module/path.name" → look up that module's instance.
	if dot := strings.LastIndex(name, "."); dot > 0 {
		modPath := name[:dot]
		bare := name[dot+1:]
		if b.rt != nil {
			if modInst := b.rt.GetInstance(modPath); modInst != nil {
				if v, err := modInst.GetBinding(bare); err == nil {
					return v, nil
				}
			}
		}
		// 3. Fall back to the bare tail name in the entry instance (e.g.
		//    cross-module helper registered bare during Phase 1 compat).
		if v, err := b.inst.GetBinding(bare); err == nil {
			return v, nil
		}
		return nil, fmt.Errorf("binding not found in module %q or entry instance", modPath)
	}

	return nil, fmt.Errorf("binding %q not found in entry instance", name)
}
