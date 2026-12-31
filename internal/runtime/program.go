package runtime

import (
	"errors"
	"fmt"
	"slices"
	"sort"

	"github.com/sunholo-data/ailang/internal/bytecode"
	"github.com/sunholo-data/ailang/internal/bytecode/compiler"
	"github.com/sunholo-data/ailang/internal/core"
	"github.com/sunholo-data/ailang/internal/effects"
	"github.com/sunholo-data/ailang/internal/eval"
	"github.com/sunholo-data/ailang/internal/gen/lower"
	"github.com/sunholo-data/ailang/internal/gen/stmt"
	"github.com/sunholo-data/ailang/internal/iface"
	"github.com/sunholo-data/ailang/internal/loader"
	"github.com/sunholo-data/ailang/internal/types"
	"github.com/sunholo-data/ailang/internal/vm"
)

// Loading a program on the bytecode VM (M-VM-SINGLE-ENGINE Phase 2) has two
// steps. CompileProgram makes the Code: it depends on nothing but the source.
// LoadProgram then computes the top-level values, in the order and with the
// errors of LoadAndEvaluate, and gives a Program. Neither changes afterwards.

// Code is a program compiled to bytecode: an entry module, and all it imports.
type Code struct {
	Image *bytecode.BytecodeImage
	// Source is what Image was made from, for compiling functions further.
	Source *stmt.Program
	// Module is the identity of the entry module, the prefix of its prototypes.
	Module string

	path   string                   // the entry module, as the loader knows it
	ids    map[*core.Program]string // each compiled module's identity
	values map[string]int           // the prototype of each top-level value
}

// ErrNotCompiled is the error of a program that names something its Code does not
// have. It says nothing about the program: the evaluator can still load it.
var ErrNotCompiled = errors.New("not in the compiled program")

// CompileProgram compiles the functions that the named exports of a module
// reach, and every top-level value of the module and of its imports. modules are
// the results of the pipeline, and must have been preloaded into rt. The program
// checks contracts if the effect context of rt says so now.
func (rt *ModuleRuntime) CompileProgram(modulePath string, modules map[string]*loader.LoadedModule, exports ...string) (*Code, error) {
	if ctx := rt.EffContext(); ctx != nil && ctx.IsContractCheckingEnabled() {
		return rt.compileProgram(modulePath, modules, lower.AddContracts, exports)
	}
	return rt.compileProgram(modulePath, modules, nil, exports)
}

// CompileWithClauses is CompileProgram for a caller that calls contract clauses
// itself: exports may name them (lower.ClauseName), and the functions check nothing.
func (rt *ModuleRuntime) CompileWithClauses(modulePath string, modules map[string]*loader.LoadedModule, exports ...string) (*Code, error) {
	return rt.compileProgram(modulePath, modules, lower.ContractClauses, exports)
}

func (rt *ModuleRuntime) compileProgram(modulePath string, modules map[string]*loader.LoadedModule,
	contracts func([]stmt.FuncDecl, *core.Program, types.CoreTypeInfo) []stmt.FuncDecl, exports []string) (*Code, error) {
	source, err := lowerModules(modules, modulePath, contracts)
	if err != nil {
		return nil, err
	}
	code := &Code{Source: source, path: modulePath, ids: make(map[*core.Program]string, len(modules)), values: map[string]int{}}
	ids := make([]string, 0, len(modules))
	for id := range modules {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		if m := modules[id]; m != nil && m.Core != nil && code.ids[m.Core] == "" {
			code.ids[m.Core] = id
		}
	}
	entry, err := rt.loader.Load(modulePath)
	if err != nil {
		return nil, fmt.Errorf("failed to load module %s: %w", modulePath, err)
	}
	if code.Module = code.ids[entry.Core]; code.Module == "" {
		return nil, fmt.Errorf("module %s: %w", modulePath, ErrNotCompiled)
	}

	roots := make([]string, 0, len(exports))
	for _, name := range exports {
		roots = append(roots, code.Module+"."+name)
	}
	// Only the modules that the entry module needs are loaded. An error here will
	// be the same one in LoadProgram, after what can be computed before it.
	needed := map[string]bool{}
	_, _ = rt.load(modulePath, map[string]*ModuleInstance{}, func(inst *ModuleInstance) error {
		needed[code.ids[inst.Core]] = true
		return nil
	})
	for i := range source.FuncDecls {
		if fd := &source.FuncDecls[i]; fd.Value && needed[fd.Module] {
			roots = append(roots, fd.Module+"."+fd.Name)
		}
	}
	if code.Image, err = compiler.CompileReachable(source, roots...); err != nil {
		return nil, err
	}
	// The compiler makes the first prototypes from the declarations, in order.
	for i := range source.FuncDecls {
		if fd := &source.FuncDecls[i]; fd.Value && code.Image.Prototypes[i].EvalReason != compiler.NotCompiled {
			code.values[fd.Module+"."+fd.Name] = i
		}
	}
	return code, nil
}

// Release drops what only compiling and loading need, and is larger than the
// program itself. Afterwards c can be run, but not loaded again.
func (c *Code) Release() { c.Source, c.ids = nil, nil }

// Export returns the prototype of a function of the entry module, or nil.
func (c *Code) Export(name string) *bytecode.FuncPrototype {
	if i := c.function(c.Module, name); i >= 0 && c.Image.Prototypes[i].EvalReason != compiler.NotCompiled {
		return c.Image.Prototypes[i]
	}
	return nil
}

// function returns the prototype index of a binding, or -1.
func (c *Code) function(module, name string) int {
	for i := range c.Source.FuncDecls {
		if fd := &c.Source.FuncDecls[i]; fd.Name == name && fd.Module == module {
			return i
		}
	}
	return -1
}

// EvalOnly lists the functions that Code leaves to the evaluator, of those that
// the prototypes roots and the top-level values reach. Such a program cannot be
// loaded on the VM.
func (c *Code) EvalOnly(roots ...*bytecode.FuncPrototype) []bytecode.EvalOnlyEntry {
	idx := make([]int, 0, len(roots)+len(c.values))
	for _, p := range roots {
		idx = append(idx, c.Image.ProtoIndex(p))
	}
	for _, i := range c.values {
		idx = append(idx, i)
	}
	return c.Image.EvalOnlyReachable(idx)
}

// Program is a loaded program: the bytecode, the interfaces and the values of
// all top-level bindings. It never changes, and any number of VMs may run it at
// the same time. What one run changes is in its VM and in its effect context.
type Program struct {
	*Code
	// Interfaces are those of the entry module and of all it imports, by the
	// path that the program uses for them.
	Interfaces map[string]*iface.Iface
	// Effects reports that loading called an operation that checks a capability,
	// or that a trace recorded its function calls. The operation can only be Debug,
	// which any function may use without declaring it. A host that runs the program
	// again must then load it again, for the output or the trace.
	Effects bool

	entry     string                             // the entry module, by its path in Interfaces
	functions map[string]*bytecode.FuncPrototype // the compiled ones of the entry module
	loaded    *vm.Program
}

// NewVM returns a VM for one run of p, or for a sequence of them. ctx is the
// effect context, which no other running VM may use. maxDepth is the recursion
// limit, 0 for the default.
func (p *Program) NewVM(ctx *effects.EffContext, maxDepth int) *vm.VM {
	m := p.loaded.NewVM()
	attach(m, ctx, maxDepth)
	return m
}

func attach(m *vm.VM, ctx *effects.EffContext, maxDepth int) {
	if maxDepth > 0 {
		m.MaxStack = maxDepth
	}
	if ctx == nil {
		ctx = effects.NewEffContext(nil)
	}
	m.Effects = ctx
	// Go code that is handed a function calls it on the VM that it came from.
	ctx.SetFnCaller(func(fn, arg eval.Value) (eval.Value, error) { return vm.CallHostValue(fn, []eval.Value{arg}) })
	ctx.SetFnCallerN(vm.CallHostValue)
}

// LoadProgram computes the top-level values of code on a VM. The effect context
// and the recursion limit are those of rt. prepare, if not nil, is called with
// that VM first; what it returns is called when the VM is done.
//
// The error text is LoadAndEvaluate's. An ErrNotCompiled is not the program's.
func (rt *ModuleRuntime) LoadProgram(code *Code, prepare func(*vm.VM) (func(), error)) (*Program, error) {
	machine := vm.NewVM(code.Image)
	attach(machine, rt.EffContext(), rt.settings.maxDepth)
	if prepare != nil {
		done, err := prepare(machine)
		if err != nil {
			return nil, err
		}
		defer done()
	}
	l := &programLoader{code: code, vm: vm.NewLoader(machine), program: &Program{Code: code, Interfaces: map[string]*iface.Iface{}}}
	before := machine.Effects.EffectAttempts()
	entry, err := rt.load(code.path, map[string]*ModuleInstance{}, l.module)
	if err != nil {
		return nil, err
	}
	l.program.entry = entry.Path
	l.program.functions = map[string]*bytecode.FuncPrototype{}
	for name := range entry.Iface.Exports {
		if proto := code.Export(name); proto != nil {
			l.program.functions[name] = proto
		}
	}
	for name, i := range code.values {
		if !l.vm.Has(i) {
			return nil, fmt.Errorf("the value of %s: %w", name, ErrNotCompiled)
		}
	}
	l.program.Effects = machine.Effects.EffectAttempts() != before || machine.Effects.RecordsFunctionCalls()
	l.program.loaded = l.vm.Program()
	return l.program, nil
}

// programLoader loads modules as evaluateModule does, on the VM.
type programLoader struct {
	code    *Code
	vm      *vm.Loader
	program *Program
}

func (l *programLoader) module(inst *ModuleInstance) error {
	l.program.Interfaces[inst.Path] = inst.Iface
	if empty, err := checkCore(inst); empty || err != nil {
		return err
	}
	id, ok := l.code.ids[inst.Core]
	if !ok {
		return fmt.Errorf("module %s: %w", inst.Path, ErrNotCompiled)
	}
	bound := map[string]bool{}
	def := definer{
		let: func(e *core.Let) error {
			bound[e.Name] = true
			return l.define(id, e.Name)
		},
		letRec: func(e *core.LetRec) error {
			names := make([]string, len(e.Bindings))
			for i, b := range e.Bindings {
				names[i], bound[b.Name] = b.Name, true
			}
			return l.define(id, names...)
		},
	}
	for _, decl := range inst.Core.Decls {
		if err := eachBinding(inst.Path, decl, def); err != nil {
			return err
		}
	}
	return checkExports(inst, func(name string) bool { return bound[name] })
}

// define computes the values among the bindings of one declaration.
func (l *programLoader) define(module string, names ...string) error {
	isValue := func(name string) bool { _, ok := l.code.values[module+"."+name]; return ok }
	if !slices.ContainsFunc(names, isValue) {
		return nil // most declarations: the image has the functions already
	}
	group := make([]vm.Binding, len(names))
	for n, name := range names {
		group[n] = vm.Binding{Proto: l.code.function(module, name), Value: isValue(name)}
	}
	if err := l.vm.Define(group...); err != nil {
		return loadError{err}
	}
	return nil
}

// loadError is an error of a top-level value. It leaves out the place that the
// VM adds, because the text around it says which value failed. RT_REC_003 keeps
// its recursing function and caller because both engines attach them equally.
type loadError struct{ error }

func (e loadError) Error() string {
	var rec *eval.RecursionLimitError
	if errors.As(e.error, &rec) {
		return e.error.Error()
	}
	return eval.ErrorText(e.error)
}
func (e loadError) Unwrap() error { return e.error }

// BindingArity returns the number of parameters of a top-level function of
// prog, which must have been elaborated from a func.
func BindingArity(prog *core.Program, name string) (int, error) {
	arity, err := 0, fmt.Errorf("value is not a function")
	find := func(bound string, value core.CoreExpr) {
		if lam, ok := value.(*core.Lambda); ok && bound == name {
			arity, err = len(lam.Params), nil
		}
	}
	for _, decl := range prog.Decls {
		_ = eachBinding("", decl, definer{
			let: func(e *core.Let) error { find(e.Name, e.Value); return nil },
			letRec: func(e *core.LetRec) error {
				for _, b := range e.Bindings {
					find(b.Name, b.Value)
				}
				return nil
			},
		})
	}
	return arity, err
}

// checkExports reports an export of inst that has no binding. The numeric
// variants of an export (inc$numF, #2378) are not in the interface.
func checkExports(inst *ModuleInstance, bound func(string) bool) error {
	if inst.Iface == nil {
		return nil
	}
	for name := range inst.Iface.Exports {
		if !bound(name) {
			return fmt.Errorf("exported binding '%s' not found in module %s bindings", name, inst.Path)
		}
	}
	return nil
}
