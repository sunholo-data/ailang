package runner

import (
	"context"
	"fmt"
	"io"
	"maps"
	"os"
	"slices"

	"github.com/sunholo-data/ailang/internal/bytecode"
	"github.com/sunholo-data/ailang/internal/config"
	"github.com/sunholo-data/ailang/internal/kernel"
	"github.com/sunholo-data/ailang/internal/pipeline"
	"github.com/sunholo-data/ailang/internal/vm"
)

// envCompileTrace enables stderr logging of per-function kernel compilation
// decisions (compiled vs refused: <reason>) when set to "1".
const envCompileTrace = config.EnvCompileTrace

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
// AILANG_COMPILE is off: the functions in which the time goes, or with "always"
// everything at once, for tests. The function it returns frees that code.
//
// Compiled code only makes a program faster. So if nobody asked for it, a system
// that cannot run it is no error, and the program stays on the VM.
func compileHot(machine *vm.VM, e *entryImage) (func(), error) {
	mode, asked, err := config.Compile()
	if err != nil || mode == "off" {
		return func() {}, err
	}
	if asked {
		if err := available(); err != nil {
			return nil, err
		}
	}
	heat := &vm.UsualHeat
	if mode == "always" {
		heat = nil
	}
	k := attachKernels(machine, e, heat, kernel.Options{})
	k.optional = !asked
	return k.close, nil
}

// available is kernel.Available. Tests replace it.
var available = kernel.Available

// attachKernels makes machine compile what is hot, or at once everything if heat
// is nil.
func attachKernels(machine *vm.VM, e *entryImage, heat *vm.Heat, o kernel.Options) *kernels {
	k := &kernels{image: e, o: o, always: heat == nil, told: map[string]bool{}}
	if k.always {
		k.o.All = true
		machine.CompileAll(k)
	} else {
		machine.CompileHot(k, *heat)
	}
	return k
}

// kernels compiles functions of one program for one VM.
type kernels struct {
	image  *entryImage
	o      kernel.Options
	always bool
	// optional is set if nobody asked for compiled code. What stops it then
	// makes the program slower and is no error.
	optional bool
	stopped  bool             // after that
	c        *kernel.Compiler // nil until the first question
	index    map[string]int   // of the image's functions, by name
	modules  []*kernel.Module
	told     map[string]bool // refusals that trace has written
}

func (k *kernels) compiler() *kernel.Compiler {
	if k.c == nil {
		k.index = make(map[string]int, len(k.image.Image.Prototypes))
		for i, p := range k.image.Image.Prototypes {
			k.index[p.Name] = i
		}
		k.o.Types = k.image.Image.ADTTypes
		k.o.Keep = func(name string) bool { _, ok := k.index[name]; return ok }
		k.c = kernel.NewCompiler(k.image.Source, k.o)
	}
	return k.c
}

func (k *kernels) Worth(proto int) bool {
	if k.optional && !k.stopped {
		if err := available(); err != nil {
			k.stopped = true
			k.trace(nil, err)
		}
	}
	if k.stopped {
		return false
	}
	worth := k.compiler().Worth(k.image.Image.Prototypes[proto].Name)
	k.trace(&kernel.Module{Refused: k.c.Refused()}, nil)
	return worth
}

func (k *kernels) names(protos []int) []string {
	var names []string
	for _, i := range protos {
		names = append(names, k.image.Image.Prototypes[i].Name)
	}
	return names
}

func (k *kernels) Size(protos []int) int { return k.compiler().Size(k.names(protos)) }

func (k *kernels) Compile(protos []int) (map[int]vm.CompiledFunc, error) {
	c := k.compiler()
	var m *kernel.Module
	var err error
	if protos == nil {
		m, err = c.CompileAll()
	} else {
		m, err = c.Compile(k.names(protos))
	}
	k.trace(m, err)
	if err != nil && k.optional {
		// The system can run compiled code, so this is a fault of the compiler.
		k.stopped = true
		fmt.Fprintf(os.Stderr, "%s %v. The program goes on without compiled code. Please report this: https://github.com/sunholo-data/ailang/issues\n", yellow("Warning:"), err)
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	k.modules = append(k.modules, m)
	fs := map[int]vm.CompiledFunc{}
	for name, f := range m.Funcs {
		if i := k.index[name]; int(k.image.Image.Prototypes[i].NumParams) == f.Params() {
			fs[i] = compiledFunc{f, k.always}
		}
	}
	return fs, nil
}

// trace writes what is new in m to stderr, if AILANG_COMPILE_TRACE asks for it.
func (k *kernels) trace(m *kernel.Module, err error) {
	if !config.CompileTrace() {
		return
	}
	if err == nil {
		told := func(name string, _ string) bool { return k.told[name] }
		refused := maps.Clone(m.Refused)
		maps.DeleteFunc(refused, told)
		for name := range refused {
			k.told[name] = true
		}
		m = &kernel.Module{Funcs: m.Funcs, Refused: refused}
	}
	writeKernelTrace(os.Stderr, m, err)
}

// Limited says in the trace why nothing more is compiled.
func (k *kernels) Limited(modules, spent, budget int) {
	if config.CompileTrace() {
		fmt.Fprintf(os.Stderr, "compile-trace: stopped after %d modules: the next one would go past the budget (%d of %d used)\n", modules, spent, budget)
	}
}

func (k *kernels) close() {
	for _, m := range k.modules {
		m.Close()
	}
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
