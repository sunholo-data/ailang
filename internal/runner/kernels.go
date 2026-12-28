package runner

import (
	"context"
	"fmt"
	"io"
	"os"
	"slices"

	"github.com/sunholo-data/ailang/internal/bytecode"
	"github.com/sunholo-data/ailang/internal/config"
	"github.com/sunholo-data/ailang/internal/kernel"
	"github.com/sunholo-data/ailang/internal/pipeline"
	"github.com/sunholo-data/ailang/internal/vm"
)

// hotCalls is how many calls a program makes before its functions over numbers
// are compiled to machine code. Compiling takes one to a few milliseconds.
const hotCalls = 20_000

// envCompileTrace enables stderr logging of per-function kernel compilation
// decisions (compiled vs refused: <reason>) when set to "1".
const envCompileTrace = "AILANG_COMPILE_TRACE"

func writeKernelTrace(w io.Writer, m *kernel.Module, err error) {
	if err != nil {
		fmt.Fprintf(w, "compile-trace: error: %v\n", err)
		return
	}
	if m == nil {
		return
	}
	names := make([]string, 0, len(m.Funcs)+len(m.Refused))
	for name := range m.Funcs {
		names = append(names, name)
	}
	for name := range m.Refused {
		if _, ok := m.Funcs[name]; !ok {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	for _, name := range names {
		if _, ok := m.Funcs[name]; ok {
			fmt.Fprintf(w, "compile-trace: %s: compiled\n", name)
		} else {
			fmt.Fprintf(w, "compile-trace: %s: refused: %s\n", name, m.Refused[name])
		}
	}
}

// compileHot lets machine move over to machine code while it runs, unless
// AILANG_COMPILE is off. The function it returns frees that code.
func compileHot(machine *vm.VM, e *entryImage) (func(), error) {
	mode, err := config.Compile()
	if err != nil || mode == "off" {
		return func() {}, err
	}
	if err := kernel.Available(); err != nil {
		return nil, err
	}
	return attachKernels(machine, e, mode == "always", kernel.Options{}), nil
}

func attachKernels(machine *vm.VM, e *entryImage, always bool, o kernel.Options) func() {
	var m *kernel.Module
	calls := hotCalls
	if always {
		calls, o.All = 0, true
	}
	machine.CompileAfter(calls, func() ([]vm.CompiledFunc, error) {
		names := map[string]bool{}
		for _, p := range e.Image.Prototypes {
			names[p.Name] = true
		}
		o.Types = e.Image.ADTTypes
		o.Keep = func(name string) bool { return names[name] }
		var err error
		m, err = kernel.Compile(e.Source, o)
		if os.Getenv(envCompileTrace) == "1" {
			writeKernelTrace(os.Stderr, m, err)
		}
		if err != nil || len(m.Funcs) == 0 {
			return nil, err
		}
		fs := make([]vm.CompiledFunc, len(e.Image.Prototypes))
		for i, p := range e.Image.Prototypes {
			if f := m.Funcs[p.Name]; f != nil && int(p.NumParams) == f.Params() {
				fs[i] = compiledFunc{f, always}
			}
		}
		return fs, nil
	})
	return func() { m.Close() }
}

// compiledFunc is a kernel.Func as the VM knows it.
type compiledFunc struct {
	*kernel.Func
	always bool
}

func (f compiledFunc) Call(ctx context.Context, args []bytecode.Value, depth, limit int) (bytecode.Value, vm.CompiledOutcome, error) {
	v, out, err := f.Func.Call(ctx, args, depth, limit)
	switch out {
	case kernel.Done:
		if f.always || f.Worthwhile() {
			return v, vm.CompiledDone, err
		}
		return v, vm.CompiledLast, err
	case kernel.Skipped:
		return v, vm.CompiledSkipped, err
	case kernel.Limit:
		return v, vm.CompiledLimit, err
	case kernel.Stopped:
		return v, vm.CompiledStopped, err
	}
	return v, vm.CompiledFault, err
}

// ExplainCompiled says for every function in res why it is not compiled to
// machine code, or "" if it can be.
func ExplainCompiled(res pipeline.Result) (map[string]string, error) {
	prog, err := lowerResult(res, "disasm")
	if err != nil {
		return nil, err
	}
	return kernel.Explain(prog), nil
}
