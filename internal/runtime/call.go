package runtime

import (
	"errors"
	"fmt"
	"os"
	"sort"

	"github.com/sunholo-data/ailang/internal/bytecode"
	"github.com/sunholo-data/ailang/internal/effects"
	"github.com/sunholo-data/ailang/internal/eval"
	"github.com/sunholo-data/ailang/internal/types"
	"github.com/sunholo-data/ailang/internal/vm"
)

// Call calls an exported function of the entry module of p for a Go host. Any
// number of calls may run at the same time: each has a VM of its own, and a
// clone of ctx, which closes when the call ends. prepare, if not nil, gets that
// clone first. A function in the result may be called later, which is a call of
// the same kind.
//
// It behaves as CallEntrypointPrepared does on the evaluator.
func (p *Program) Call(ctx *effects.EffContext, maxDepth int, name string, args []eval.Value, prepare func(effCtx interface{})) (eval.Value, error) {
	proto, err := p.exportedFunction(name)
	if err != nil {
		return nil, err
	}
	arity, params := proto.Arity(), p.params(name)
	if len(args) == 0 && arity == 1 && (len(params) == 0 || isUnit(params[0])) {
		args = []eval.Value{&eval.UnitValue{}} // it declares no parameters, and has one for ()
	}
	if len(args) < arity {
		return nil, fmt.Errorf("function expects %d arguments, got %d", arity, len(args))
	}
	result, err := p.onVM(ctx, maxDepth, prepare, func(m *vm.VM) (eval.Value, error) {
		in := make([]bytecode.Value, arity)
		for i := range in {
			arg := args[i]
			if i < len(params) {
				if arg, err = (hostTypes{program: p}).value(arg, params[i], fmt.Sprintf("argument %d", i+1)); err != nil {
					return nil, err
				}
			}
			if in[i], err = m.FromEval(arg); err != nil {
				return nil, fmt.Errorf("argument %d: %w", i+1, err)
			}
		}
		out, err := m.Run(proto, in)
		if err != nil {
			return nil, err
		}
		return m.ToEval(out)
	})
	// `f = g` is a value, which is a function. And a function may return the one
	// that takes the rest of the arguments.
	if _, isValue := p.values[p.Module+"."+name]; err == nil && (isValue || len(args) > arity) {
		return vm.CallHostValue(result, args[arity:])
	}
	return result, err
}

// onVM runs f with a new VM for p, whose effect context is a clone of ctx.
func (p *Program) onVM(ctx *effects.EffContext, maxDepth int, prepare func(effCtx interface{}), f func(*vm.VM) (eval.Value, error)) (eval.Value, error) {
	var own interface{}
	if ctx != nil {
		own = ctx.Clone()
	}
	return inCallContext(own, true, prepare, func() (eval.Value, error) {
		context, _ := own.(*effects.EffContext)
		m := p.NewVM(context, maxDepth)
		m.Later = func(run func(*vm.VM) (eval.Value, error)) (eval.Value, error) {
			return p.onVM(ctx, maxDepth, nil, run)
		}
		m.CheckArg = hostTypes{program: p, inferred: true}.value
		return f(m)
	})
}

// HasFunction reports an error unless the entry module exports a function name.
func (p *Program) HasFunction(name string) error {
	_, err := p.exportedFunction(name)
	return err
}

// exportedFunction returns the prototype of an exported function.
func (p *Program) exportedFunction(name string) (*bytecode.FuncPrototype, error) {
	exports := p.Interfaces[p.entry].Exports
	item := exports[name]
	if item == nil {
		names := make([]string, 0, len(exports))
		for n := range exports {
			names = append(names, n)
		}
		return nil, fmt.Errorf("function %s not found in module %s: %w", name, p.entry, noExport(name, p.entry, names))
	}
	if item.Type != nil {
		if _, isFunc := item.Type.Type.(*types.TFunc2); !isFunc {
			return nil, fmt.Errorf("%s is not a function (it has type %s)", name, item.Type.Type)
		}
	}
	proto := p.functions[name]
	if proto == nil {
		return nil, fmt.Errorf("function %s: %w", name, ErrNotCompiled)
	}
	return proto, nil
}

func isUnit(t types.Type) bool {
	con, ok := t.(*types.TCon)
	return ok && (con.Name == "()" || con.Name == "unit" || con.Name == "Unit")
}

// params returns the types of the parameters that an export declares.
func (p *Program) params(name string) []types.Type {
	if item := p.Interfaces[p.entry].Exports[name]; item != nil && item.Type != nil {
		if fn, ok := item.Type.Type.(*types.TFunc2); ok {
			return fn.Params
		}
	}
	return nil
}

// noExport is the error for a name that a module does not export.
func noExport(name, module string, available []string) error {
	if len(available) == 0 {
		return fmt.Errorf("module %s has no exports", module)
	}
	sort.Strings(available)
	return fmt.Errorf("export %s not found in module %s (available: %v)", name, module, available)
}

// inCallContext runs one call of a host. ctx is the call's effect context. If
// the call owns it, its workers are closed when the call ends, also by a panic:
// a context borrowed from the host must never be torn down here.
func inCallContext(ctx interface{}, owned bool, prepare func(effCtx interface{}), call func() (eval.Value, error)) (result eval.Value, err error) {
	if closer, ok := ctx.(interface{ CloseWorkers() error }); ok && owned {
		defer func() {
			primaryPanic := recover()
			cleanupErr := closer.CloseWorkers()
			if primaryPanic != nil {
				if cleanupErr != nil {
					fmt.Fprintf(os.Stderr, "worker cleanup: %v\n", cleanupErr)
				}
				panic(primaryPanic)
			}
			if cleanupErr != nil {
				err = errors.Join(err, fmt.Errorf("worker cleanup: %w", cleanupErr))
				result = nil
			}
		}()
	}
	if prepare != nil && ctx != nil {
		prepare(ctx)
	}
	if binder, ok := ctx.(interface{ BindWorkerScope() }); ok {
		binder.BindWorkerScope()
	}
	return call()
}
