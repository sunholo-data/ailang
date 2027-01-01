package embed

// The modules of an Engine (M-VM-SINGLE-ENGINE Phase 5). A loaded module is a
// program on the bytecode VM: the module, all it imports, and the values of
// their top-level bindings, computed once. It never changes, so any number of
// calls run on it at the same time, each on a VM of its own, and a call that is
// running when the module is replaced ends on the program that it began with.
//
// A module with a function that the compiler leaves to the evaluator is loaded
// there too, for the exports that need it. That is logged.

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/sunholo-data/ailang/internal/bytecode"
	"github.com/sunholo-data/ailang/internal/eval"
	"github.com/sunholo-data/ailang/internal/iface"
	"github.com/sunholo-data/ailang/internal/loader"
	"github.com/sunholo-data/ailang/internal/pipeline"
	"github.com/sunholo-data/ailang/internal/runtime"
	"github.com/sunholo-data/ailang/internal/types"
)

// tempDir begins the names of the directories for programs of this package's own.
const tempDir = "ailang-embed-"

// module is a loaded module. It does not change.
type module struct {
	iface     *iface.Iface
	contracts bool     // it was compiled to check contracts
	files     []string // the source files of the module, first, and of all it imports

	runtime *runtime.ModuleRuntime // nil if the evaluator runs nothing
	program *runtime.Program       // nil if the evaluator runs all of it
	// inst is the module on the evaluator, and onEvaluator the exports that run
	// there. Without a program that is all of them.
	inst        *runtime.ModuleInstance
	onEvaluator map[string]bool
}

func (m *module) exports() []string {
	names := make([]string, 0, len(m.iface.Exports))
	for name := range m.iface.Exports {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// UseEvaluator makes the engine run programs on the evaluator, and not on the
// bytecode VM. Results are the same. Call it before a module is loaded.
//
// Deprecated: a later release removes the evaluator from the program.
func (e *Engine) UseEvaluator() {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.evaluator = true
}

// module returns a loaded module, and loads it if it is not.
func (e *Engine) module(path string) (*module, error) {
	contracts := e.checksContracts()
	e.mu.RLock()
	m := e.modules[key(path)]
	e.mu.RUnlock()
	if e.closed.Load() {
		return nil, errClosed
	}
	if m != nil && m.contracts == contracts {
		return m, nil
	}

	e.mu.Lock()
	defer e.mu.Unlock()
	if e.closed.Load() {
		return nil, errClosed
	}
	contracts = e.checksContracts()
	if m := e.modules[key(path)]; m != nil && m.contracts == contracts {
		return m, nil
	}
	m, err := e.load(path, contracts)
	if old := e.outdated[key(path)]; err != nil && old != nil && old.contracts == contracts {
		log.Printf("module %s does not load after a change to a module that it imports, so its previous version still runs: %v", path, err)
		m, err = old, nil
	}
	if err != nil {
		return nil, err
	}
	delete(e.outdated, key(path))
	delete(e.compiled, key(path)) // the compiled modules are large
	e.modules[key(path)] = m
	return m, nil
}

func (e *Engine) checksContracts() bool {
	ctx := e.runtime.EffContext()
	return ctx != nil && ctx.IsContractCheckingEnabled()
}

// load compiles and loads a module. e.mu is held for writing.
func (e *Engine) load(path string, contracts bool) (*module, error) {
	c, ok := e.compiled[key(path)]
	if !ok {
		var err error
		if c, err = e.compile(path); err != nil {
			return nil, err
		}
		e.compiled[key(path)] = c
	}
	c = c.needed()
	m := &module{iface: c.modules[c.entry].Iface, contracts: contracts, files: c.files(), runtime: runtime.NewModuleRuntime(e.basePath)}
	for id, dep := range c.modules {
		m.runtime.PreloadModule(id, dep)
	}
	if ctx := e.runtime.EffContext(); ctx != nil {
		m.runtime.SetEffContext(ctx)
	}
	if e.evaluator {
		var err error
		m.inst, err = m.runtime.LoadAndEvaluate(c.entry)
		return m, err
	}
	reason, err := m.loadProgram(c)
	if err != nil {
		return nil, err
	}
	if reason != nil {
		log.Printf("module %s: %v", path, reason)
		if m.inst, err = m.runtime.LoadAndEvaluate(c.entry); err != nil {
			return nil, err
		}
	} else {
		m.runtime = nil // it holds the compiled modules, which are large
	}
	return m, nil
}

// loadProgram loads a module on the VM. reason says what the evaluator has to
// run, if anything: some exports, or all of it if there is no program. An error is
// one of the module's own.
func (m *module) loadProgram(c compilation) (reason, err error) {
	var functions []string
	for _, name := range m.exports() {
		if item := m.iface.Exports[name]; item.Type != nil {
			if _, ok := item.Type.Type.(*types.TFunc2); ok {
				functions = append(functions, name)
			}
		}
	}
	code, err := m.runtime.CompileProgram(c.entry, c.modules, functions...)
	if err != nil {
		return fmt.Errorf("runs on the evaluator: bytecode compile: %w", err), nil
	}
	if err := code.Image.Validate(); err != nil {
		return fmt.Errorf("runs on the evaluator: bytecode validate: %w", err), nil
	}
	if left := code.EvalOnly(); len(left) > 0 {
		return fmt.Errorf("runs on the evaluator: its top-level values need %s", describe(left)), nil
	}
	program, err := m.runtime.LoadProgram(code, nil)
	if errors.Is(err, runtime.ErrNotCompiled) {
		return fmt.Errorf("runs on the evaluator: %w", err), nil
	}
	if err != nil {
		return nil, err
	}
	m.program = program
	m.onEvaluator = map[string]bool{}
	for _, name := range functions {
		proto := code.Export(name)
		if proto == nil {
			m.onEvaluator[name], reason = true, fmt.Errorf("%s runs on the evaluator: %w", name, runtime.ErrNotCompiled)
		} else if left := code.EvalOnly(proto); len(left) > 0 {
			m.onEvaluator[name], reason = true, fmt.Errorf("%s runs on the evaluator: it needs %s", name, describe(left))
		}
	}
	code.Release()
	return reason, nil
}

func describe(left []bytecode.EvalOnlyEntry) string {
	s := fmt.Sprintf("%s (%s)", left[0].Name, left[0].Reason)
	if len(left) > 1 {
		s += fmt.Sprintf(" and %d more", len(left)-1)
	}
	return s
}

// hasFunction reports an error unless the module exports a function name.
func (m *module) hasFunction(name string) error {
	if m.inst != nil {
		v, err := m.inst.GetExport(name)
		if err != nil {
			return fmt.Errorf("function %s not found in module %s: %w", name, m.inst.Path, err)
		}
		if _, ok := v.(*eval.FunctionValue); !ok {
			return fmt.Errorf("%s is not a function (got %T)", name, v)
		}
		return nil
	}
	return m.program.HasFunction(name)
}

// run calls an exported function.
func (e *Engine) run(m *module, name string, args []eval.Value, prepare func(effCtx interface{})) (eval.Value, error) {
	if m.program == nil || m.onEvaluator[name] {
		return runtime.CallEntrypointPrepared(m.runtime, m.inst, name, args, prepare)
	}
	v, err := m.program.Call(e.runtime.EffContext(), 0, name, args, prepare)
	if err != nil {
		return nil, &callError{err}
	}
	return v, nil
}

// callError is an error of a program, with the text that both engines give it:
// the VM adds the function that failed.
type callError struct{ err error }

func (e *callError) Error() string { return eval.ErrorText(e.err) }
func (e *callError) Unwrap() error { return e.err }

// compilation is a result of the pipeline: an entry module and all it imports,
// by their identities. A module may have another identity in another result,
// where it was imported by another path, so results are never mixed.
type compilation struct {
	entry   string
	modules map[string]*loader.LoadedModule
}

// needed returns c without the modules that its entry module does not import.
func (c compilation) needed() compilation {
	only := map[string]*loader.LoadedModule{}
	var visit func(id string) bool
	visit = func(id string) bool {
		m := c.modules[id]
		if m == nil || only[id] != nil {
			return m != nil
		}
		only[id] = m
		for _, imported := range m.Imports {
			if !visit(imported) {
				return false
			}
		}
		return true
	}
	if !visit(c.entry) {
		return c // an import by a name that is not an identity
	}
	return compilation{c.entry, only}
}

// files returns the source files of the modules, that of the entry module first.
func (c compilation) files() []string {
	files := []string{resolved(c.modules[c.entry].File.Path)}
	for id, m := range c.modules {
		if id != c.entry && m.File != nil {
			files = append(files, resolved(m.File.Path))
		}
	}
	return files
}

// Preload hands the engine a result of the pipeline, so that it does not compile
// those modules again. Each can then be called by its identity in the result, or
// by the path that it declares. A module that was itself the root of a result is
// taken from that one.
func (e *Engine) Preload(result pipeline.Result) {
	e.mu.Lock()
	defer e.mu.Unlock()
	for id, m := range result.Modules {
		if m == nil || m.Core == nil || m.Iface == nil || m.File == nil || strings.HasPrefix(id, "std/") {
			continue // a module of the standard library is rarely called by itself
		}
		c := compilation{id, result.Modules}
		for _, path := range []string{id, m.Path} {
			if _, known := e.compiled[key(path)]; path != "" && (!known || id == result.RootModuleKey) {
				e.compiled[key(path)] = c
			}
		}
	}
}

// compile compiles a module that nobody preloaded.
func (e *Engine) compile(path string) (compilation, error) {
	local := e.localSource(path)
	if source, ok := e.sources[key(path)]; ok {
		local = source
	}
	if _, err := os.Stat(local); err == nil {
		result, err := e.runPipeline(local)
		if err != nil {
			return compilation{}, err
		}
		return compilation{result.RootModuleKey, result.Modules}, nil
	}
	// A module of a package or of the standard library: a program imports it, so
	// that it gets its own identity and what it imports is found.
	if _, err := e.runtime.GetLoader().Load(path); err != nil {
		return compilation{}, err
	}
	dir, err := os.MkdirTemp("", tempDir)
	if err != nil {
		return compilation{}, err
	}
	defer os.RemoveAll(dir)
	importer := filepath.Join(dir, "importer.ail")
	if err := os.WriteFile(importer, []byte("module importer\nimport "+path+" as M\n"), 0o600); err != nil {
		return compilation{}, err
	}
	result, err := e.runPipeline(importer)
	if err != nil {
		return compilation{}, err
	}
	for _, id := range result.Modules[result.RootModuleKey].Imports {
		if loader.CanonicalModuleID(id) == loader.CanonicalModuleID(path) {
			return compilation{id, result.Modules}, nil
		}
	}
	return compilation{}, fmt.Errorf("module %s was not compiled", path)
}

func (e *Engine) runPipeline(file string) (pipeline.Result, error) {
	base := e.basePath
	if wd, err := os.Getwd(); err == nil && resolved(wd) == resolved(base) {
		base = "" // so that errors name files as the caller sees them
	}
	cfg := pipeline.Config{
		Mode:         pipeline.ModeCheck,
		RelaxModules: true, // Allow module path to not match file path exactly
		BaseDir:      base,
	}
	if strings.HasPrefix(filepath.Base(filepath.Dir(file)), tempDir) {
		cfg.TransientRoot, cfg.PackageDir = true, e.basePath
	}
	result, err := pipeline.RunWithContext(context.Background(), cfg, pipeline.Source{Filename: file})
	if err == nil && len(result.Errors) > 0 {
		return result, fmt.Errorf("compilation errors: %v", result.Errors)
	}
	if err != nil {
		return result, fmt.Errorf("compilation error: %w", err)
	}
	return result, nil
}

// InvalidateModule forgets a module, for hot reload: the next call compiles its
// source again. So it does for the modules that import it, but one that does not
// compile with the change keeps its previous version. A call that is running is
// not affected.
func (e *Engine) InvalidateModule(modulePath string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	file := resolved(e.localSource(modulePath))
	for path, m := range e.modules {
		if slices.Contains(m.files, file) {
			if m.files[0] != file {
				e.outdated[path] = m
			}
			e.sources[path] = m.files[0] // the path may not say where it is
			delete(e.modules, path)
		}
	}
	for path, c := range e.compiled {
		if files := c.needed().files(); slices.Contains(files, file) {
			e.sources[path] = files[0]
			delete(e.compiled, path)
		}
	}
}

// key is the one spelling of a module path that the engine uses: a caller may
// also give the name of a source file.
func key(path string) string { return loader.CanonicalModuleID(path) }

// localSource is where the source of a module of this engine's own is.
func (e *Engine) localSource(modulePath string) string {
	if filepath.IsAbs(modulePath) {
		return strings.TrimSuffix(modulePath, ".ail") + ".ail"
	}
	return filepath.Join(e.basePath, filepath.FromSlash(modulePath)+".ail")
}

// resolved is the absolute path of a file, without symbolic links if it exists.
func resolved(path string) string {
	if abs, err := filepath.Abs(path); err == nil {
		path = abs
	}
	if real, err := filepath.EvalSymlinks(path); err == nil {
		return real
	}
	return path
}

// Eval compiles and evaluates an AILANG expression, as `ailang run` does with a
// file that has no module line. Top-level lets may precede it, and the value of
// several expressions is the tuple of their values. It has no capabilities.
func (e *Engine) Eval(code string) (eval.Value, error) {
	if e.closed.Load() {
		return nil, errClosed
	}
	dir, err := os.MkdirTemp("", tempDir)
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	file := filepath.Join(dir, "expression.ail")
	if err := os.WriteFile(file, []byte(code), 0o600); err != nil {
		return nil, err
	}
	result, err := e.runPipeline(file)
	if err != nil {
		return nil, err
	}
	if result.Artifacts.Core == nil || len(result.Artifacts.Core.Decls) == 0 {
		return nil, errors.New("compilation error: there is no expression")
	}
	if result, err = pipeline.ScriptModule(result); err != nil {
		return nil, err
	}
	rt := runtime.NewModuleRuntime(e.basePath)
	for path, loaded := range result.Modules {
		rt.PreloadModule(path, loaded)
	}
	compiled, err := rt.CompileProgram(result.RootModuleKey, result.Modules, pipeline.ScriptEntry)
	if err != nil {
		return nil, err
	}
	if left := compiled.EvalOnly(compiled.Export(pipeline.ScriptEntry)); len(left) > 0 {
		return nil, fmt.Errorf("the bytecode VM cannot run the expression: it needs %s", describe(left))
	}
	program, err := rt.LoadProgram(compiled, nil)
	if err != nil {
		return nil, err
	}
	return recoverProgramExit(func() (eval.Value, error) {
		v, err := program.Call(nil, 0, pipeline.ScriptEntry, nil, nil)
		if err != nil {
			return nil, &callError{err}
		}
		return v, nil
	})
}
