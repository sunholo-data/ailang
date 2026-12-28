package vm

import (
	"fmt"

	"github.com/sunholo-data/ailang/internal/bytecode"
	"github.com/sunholo-data/ailang/internal/eval"
)

// Contracts on the VM (M-RUNTIME-CONTRACT-PARITY M7). A program compiled for
// --verify-contracts has the clauses of a function on its prototype, each as a
// function of its own. They run where a frame's modes do: requires after these
// are pushed, ensures before the frame returns. As on the evaluator
// (eval.checkPreconditions), a clause does not count towards the recursion
// limit, and a function with ensures keeps its frame during a tail call.

// checkRequires checks the requires clauses of f, which starts, and keeps the
// arguments for its ensures clauses. They cannot be read from f when it returns:
// the wide form of a function moves them away (enterWide).
func (vm *VM) checkRequires(f *Frame, m *bytecode.FrameMode) error {
	if len(m.Requires) == 0 && len(m.Ensures) == 0 {
		return nil
	}
	args := f.Regs[:f.Proto.NumParams]
	if f.Proto.WideParams > 0 {
		args = f.Regs[f.Proto.NumCaptures].AsTuple()
	}
	if len(m.Ensures) > 0 {
		vm.contractArgs = append(vm.contractArgs, args...)
	}
	if !vm.Effects.IsContractCheckingEnabled() {
		return nil
	}
	for i := range m.Requires {
		c := &m.Requires[i]
		ok, err := vm.checkClause(c, args, "precondition")
		if err == nil {
			err = vm.Effects.CheckRequires(c.Function, ok, c.Message, c.Location)
		}
		if err != nil {
			vm.forgetEnter(f)
			return contractFailed(err)
		}
	}
	return nil
}

// checkEnsures checks the ensures clauses of f, which returns result.
func (vm *VM) checkEnsures(f *Frame, result bytecode.Value) error {
	if len(f.modes.Ensures) == 0 || !vm.Effects.IsContractCheckingEnabled() {
		return nil
	}
	first := len(vm.contractArgs) - f.Proto.Arity()
	for i := range f.modes.Ensures {
		c := &f.modes.Ensures[i]
		// The result goes behind the arguments, where a contract inside the
		// clause keeps its own. The clause has copied everything by then.
		ok, err := vm.checkClause(c, append(vm.contractArgs[first:], result), "postcondition")
		if err == nil {
			err = vm.Effects.CheckEnsures(c.Function, ok, c.Message, c.Location)
		}
		if err != nil {
			vm.forgetEnter(f)
			return contractFailed(err)
		}
	}
	return nil
}

// dropContractArgs forgets the arguments that checkRequires kept for f.
func (vm *VM) dropContractArgs(f *Frame, m *bytecode.FrameMode) {
	if len(m.Ensures) == 0 {
		return
	}
	n := len(vm.contractArgs) - f.Proto.Arity()
	clear(vm.contractArgs[n:])
	vm.contractArgs = vm.contractArgs[:n]
}

// checkClause calls the function of a clause. Like any function, that copies
// args before it runs: into its registers, or into the slots of the wide form.
func (vm *VM) checkClause(c *bytecode.ContractClause, args []bytecode.Value, what string) (bool, error) {
	v, err := vm.CallClosure(vm.zeroCapClosure(c.Proto, vm.Image.Prototypes[c.Proto]), args)
	if err != nil {
		return false, &contractError{what + " evaluation error at " + c.Location + ": " + eval.ErrorText(err), err}
	}
	if v.Tag != bytecode.TagBool {
		return false, fmt.Errorf("%s at %s must return bool, got %s", what, c.Location, v.Tag)
	}
	return v.Bool, nil
}

// contractError is a violation, or an error while a clause was computed. Its text
// names the place of the clause, so the VM adds none (positioned).
type contractError struct {
	text string
	err  error
}

func (e *contractError) Error() string { return e.text }
func (e *contractError) Unwrap() error { return e.err }

func contractFailed(err error) error {
	if ce, ok := err.(*contractError); ok {
		return ce
	}
	return &contractError{err.Error(), err}
}

// forgetEnter makes a trace show no return for the function that runs in f: a
// call whose contract fails has none. The functions it replaced still have one.
func (vm *VM) forgetEnter(f *Frame) {
	if h := vm.heldBy(f); h != nil && len(h.names) > 0 {
		h.names = h.names[:len(h.names)-1]
	}
}

// contractForall is the bounded quantifier of a contract:
// $contract_forall(lo, hi, \i. body), as eval.evalCoreForall.
func contractForall(caller ClosureCaller, args []bytecode.Value) (bytecode.Value, error) {
	if len(args) != 3 || args[0].Tag != bytecode.TagInt || args[1].Tag != bytecode.TagInt || args[2].Tag != bytecode.TagClosure {
		return bytecode.Value{}, fmt.Errorf("forall: want two ints and a function, got %v", args)
	}
	lo, hi := args[0].Int, args[1].Int
	if err := eval.CheckForallRange(lo, hi); err != nil {
		return bytecode.Value{}, err
	}
	var argv callArgs
	for i := lo; i < hi; i++ {
		v, err := caller.CallClosure(args[2], argv.of1(bytecode.NewInt(i)))
		if err != nil {
			return bytecode.Value{}, err
		}
		if v.Tag != bytecode.TagBool {
			return bytecode.Value{}, fmt.Errorf("forall body must return bool, got %s", v.Tag)
		}
		if !v.Bool {
			return v, nil
		}
	}
	return bytecode.NewBool(true), nil
}
