package testing

// Module-scoped environments for the test harness
// (design: m-test-harness-module-scoped-envs; #1461, #1516).
//
// `ailang run` evaluates each module in its own environment (link.Resolver),
// so a module's private helpers are visible only inside that module. The test
// harness evaluates test bodies, inline/cluster harnesses and contract
// harnesses by injecting every loaded module's functions into one evaluator.
// It used to bind every function under its BARE name in that one shared
// environment, so the module that sorted last silently replaced every
// same-named function of every other module — a private `helper` in another
// imported module (#1461), or a private `isErr` in the module under test
// replaced by std/result's export (#1516).
//
// Scoping rule (one rule for all four harness paths):
//
//   - Each loaded module gets its own child environment of the shared env.
//     Its functions are bound there under their bare names, and their closures
//     capture it, so intra-module references (bare core.Var) resolve within
//     the module.
//   - Cross-module references are module-qualified (core.VarGlobal) and
//     resolve through "<module>.<name>" keys in the shared env, via
//     CombinedResolver.
//   - Only the module under test ("root") also exposes its bare names in the
//     shared env, because test bodies and harness expressions are elaborated
//     in the root module's scope and reference its functions by bare name.

import (
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/sunholo-data/ailang/internal/ast"
	"github.com/sunholo-data/ailang/internal/core"
	"github.com/sunholo-data/ailang/internal/eval"
	"github.com/sunholo-data/ailang/internal/loader"
	"github.com/sunholo-data/ailang/internal/pipeline"
	"github.com/sunholo-data/ailang/internal/runtime"
)

// cacheModules records the modules of a pipeline run for later harness
// evaluation, and identifies the root module (the module under test) by
// identity: the pipeline's root Core program is the same pointer as the root
// module's LoadedModule.Core. Comparing paths would be fragile — the root may
// be a harness temp file, a synthetic `_test/<base>` module or a relaxed
// module whose declared path differs from its canonical one.
func (e *Executor) cacheModules(res *pipeline.Result) {
	e.modules = res.Modules
	e.rootModule = ""
	if res.Artifacts.Core == nil {
		return
	}
	for path, mod := range res.Modules {
		if mod != nil && mod.Core == res.Artifacts.Core {
			e.rootModule = path
			return
		}
	}
}

// newHarnessEvaluator builds the evaluator every harness path uses: module
// bindings injected with module scoping, a CombinedResolver over them, and the
// source file's ADT constructors. A top-level value binding that fails to
// evaluate is an error, as it is for `ailang run`.
func (e *Executor) newHarnessEvaluator() (*eval.CoreEvaluator, error) {
	evaluator := e.newEvaluator()
	builtins := runtime.NewBuiltinRegistry(evaluator)
	env := evaluator.Env()
	own, valueLets := e.injectModuleBindings(env, builtins)
	evaluator.SetGlobalResolver(&CombinedResolver{
		Builtins:       builtins,
		Env:            env,
		Modules:        e.modules,
		ModuleBindings: own,
	})
	e.injectADTConstructors(evaluator)
	if err := e.evaluateValueLets(evaluator, valueLets); err != nil {
		return nil, err
	}
	return evaluator, nil
}

// moduleValueLet is a non-lambda, non-reexport top-level `let` binding deferred
// until resolvers and constructors are installed on the harness evaluator.
type moduleValueLet struct {
	scope *moduleScope
	name  string
	value core.CoreExpr
}

// evaluateValueLets evaluates top-level value bindings (`let MOD = 1000000007`,
// `let table = map(\i. get(base, i), ...)`) as `ailang run` does
// (runtime.extractBindings): in declaration order, INSIDE the module's own
// scope so a binding sees the module's earlier ones by bare name, every
// imported module before its importers, and the first error stops the build.
//
// They used to be evaluated in the shared environment, where only the module
// under test's bare names exist, and an error was dropped: in an imported
// module `let table = base` left `table` unbound, and the test failed later
// with "undefined variable: table" while `ailang run` worked.
func (e *Executor) evaluateValueLets(ev *eval.CoreEvaluator, lets []moduleValueLet) error {
	if len(lets) == 0 {
		return nil
	}
	byModule := make(map[string][]moduleValueLet)
	for _, vl := range lets {
		byModule[vl.scope.path] = append(byModule[vl.scope.path], vl)
	}
	shared := ev.Env()
	defer ev.SetEnv(shared)
	done := make(map[string]bool, len(e.modules))
	var visit func(path string) error
	visit = func(path string) error {
		if done[path] {
			return nil
		}
		done[path] = true
		if mod := e.modules[path]; mod != nil {
			for _, imp := range mod.Imports {
				if err := visit(imp); err != nil {
					return err
				}
			}
		}
		for _, vl := range byModule[path] {
			ev.SetEnv(vl.scope.env)
			val, err := ev.Eval(vl.value)
			ev.SetEnv(shared)
			if err != nil {
				return fmt.Errorf("failed to evaluate let %s in module %s: %w", vl.name, path, err)
			}
			vl.scope.bind(shared, vl.name, val)
		}
		return nil
	}
	paths := make([]string, 0, len(byModule))
	for path := range byModule {
		paths = append(paths, path)
	}
	sort.Strings(paths)
	for _, path := range paths {
		if err := visit(path); err != nil {
			return err
		}
	}
	return nil
}

// moduleScope is one module's environment during injection.
type moduleScope struct {
	path   string
	env    *eval.Environment     // child of the shared env; bare names live here
	own    map[string]eval.Value // the module's own bindings, without parents
	isRoot bool
}

// bind binds name in the module's own scope, under its qualified key in the
// shared env, and — for the root module only — under its bare name in the
// shared env.
func (s *moduleScope) bind(shared *eval.Environment, name string, v eval.Value) {
	s.env.Set(name, v)
	s.own[name] = v
	if s.path != "" {
		shared.Set(s.path+"."+name, v)
	}
	if s.isRoot {
		shared.Set(name, v)
	}
}

// injectModuleBindings binds every loaded module's functions for harness
// evaluation, scoped per module (see the file comment). It returns each
// module's own bindings (module path → bare name → value) for
// CombinedResolver's module-scoped fallback.
//
// Non-recursive lambdas (core.Let) close over their module's environment.
// Recursive groups (core.LetRec) get a group environment of IndirectValue
// cells under the module environment, as evalCoreLetRec builds, so self and
// mutual recursion resolve to the group's own functions.
// Re-exports (`let concat = VarGlobal{std/list, concat}`) are resolved after
// every module's functions are bound, because module order is lexical, not
// dependency order.
func (e *Executor) injectModuleBindings(env *eval.Environment, builtins *runtime.BuiltinRegistry) (map[string]map[string]eval.Value, []moduleValueLet) {
	own := make(map[string]map[string]eval.Value, len(e.modules))
	if len(e.modules) == 0 {
		return own, nil
	}

	type reexport struct {
		scope *moduleScope
		name  string
		ref   core.GlobalRef
	}
	var reexports []reexport
	var valueLets []moduleValueLet

	// Deterministic module order regardless of Go's map iteration order.
	sortedPaths := make([]string, 0, len(e.modules))
	for modPath := range e.modules {
		sortedPaths = append(sortedPaths, modPath)
	}
	sort.Strings(sortedPaths)

	for _, modulePath := range sortedPaths {
		mod := e.modules[modulePath]
		if mod == nil || mod.Core == nil {
			continue
		}
		scope := &moduleScope{
			path:   modulePath,
			env:    env.NewChildEnvironment(),
			own:    make(map[string]eval.Value),
			isRoot: modulePath == e.rootModule,
		}
		own[modulePath] = scope.own

		for _, decl := range mod.Core.Decls {
			switch d := decl.(type) {
			case *core.Let:
				if lambda, ok := d.Value.(*core.Lambda); ok {
					scope.bind(env, d.Name, &eval.FunctionValue{
						Params: lambda.Params,
						Body:   lambda.Body,
						Env:    scope.env,
						Typed:  true,
					})
				} else if vg, ok := d.Value.(*core.VarGlobal); ok {
					reexports = append(reexports, reexport{scope: scope, name: d.Name, ref: vg.Ref})
				} else if d.Value != nil {
					valueLets = append(valueLets, moduleValueLet{scope: scope, name: d.Name, value: d.Value})
				}

			case *core.LetRec:
				recEnv := scope.env.NewChildEnvironment()
				cells := make(map[string]*eval.RefCell, len(d.Bindings))
				for _, binding := range d.Bindings {
					cell := &eval.RefCell{}
					cells[binding.Name] = cell
					recEnv.Set(binding.Name, &eval.IndirectValue{Cell: cell})
				}
				for _, binding := range d.Bindings {
					lambda, ok := binding.Value.(*core.Lambda)
					if !ok {
						continue
					}
					funcVal := &eval.FunctionValue{
						Params: lambda.Params,
						Body:   lambda.Body,
						Env:    recEnv, // the group's own env, for self/mutual recursion
						Typed:  true,
					}
					cells[binding.Name].Val = funcVal
					cells[binding.Name].Init = true
					scope.bind(env, binding.Name, funcVal)
				}
			}
		}
	}

	// Resolve re-exports to a fixpoint: a re-export of a re-export becomes
	// resolvable once the inner one is bound. A target that never resolves
	// stays unbound, and a use of it fails loudly in CombinedResolver.
	lookup := func(ref core.GlobalRef) (eval.Value, bool) {
		if ref.Module == "$builtin" {
			return builtins.Get(ref.Name)
		}
		if v, ok := env.Get(ref.Module + "." + ref.Name); ok {
			return v, true
		}
		v, ok := own[ref.Module][ref.Name]
		return v, ok
	}
	for len(reexports) > 0 {
		var pending []reexport
		for _, re := range reexports {
			if v, ok := lookup(re.ref); ok && v != nil {
				re.scope.bind(env, re.name, v)
			} else {
				pending = append(pending, re)
			}
		}
		if len(pending) == len(reexports) {
			break
		}
		reexports = pending
	}
	return own, valueLets
}

// bindPreludeAndImportedCtors binds, under their bare names in the shared env,
// the constructors a test row's expected value may name besides the module's
// own (INLINE-TESTS-SCOPE): the implicit prelude's Some/None and Ok/Err unless
// the module declares a colliding type or constructor, then each constructor
// the module imports, under its alias (`import m (Foo as MyFoo)`) when given.
func (e *Executor) bindPreludeAndImportedCtors(env *eval.Environment) {
	local := make(map[string]bool)
	for _, decl := range e.sourceFile.Decls {
		if td, ok := decl.(*ast.TypeDecl); ok {
			local[td.Name] = true
			if adt, ok := td.Definition.(*ast.AlgebraicType); ok {
				for _, c := range adt.Constructors {
					local[c.Name] = true
				}
			}
		}
	}
	for _, modPath := range loader.PreludeModules() {
		syms := loader.PreludeSymbols(modPath) // [Type, Ctor...]
		if !slices.ContainsFunc(syms, func(s string) bool { return local[s] }) {
			for _, ctor := range syms[1:] {
				e.bindModuleCtor(env, modPath, ctor, ctor)
			}
		}
	}
	for _, imp := range e.sourceFile.Imports {
		for _, sym := range imp.Symbols {
			bindName := sym
			if alias, ok := imp.SymbolAliases[sym]; ok && alias != "" {
				bindName = alias
			}
			e.bindModuleCtor(env, imp.Path, sym, bindName)
		}
	}
}

// findLoadedModule locates the loaded module (and its key in e.modules) for an
// import path from e.sourceFile, matching exact keys as well as relative (./m)
// or prefixed spellings via the module's interface identity.
func (e *Executor) findLoadedModule(importPath string) (string, *loader.LoadedModule) {
	if mod, ok := e.modules[importPath]; ok && mod != nil {
		return importPath, mod
	}
	suffix := "/" + strings.TrimPrefix(importPath, "./")
	for path, m := range e.modules {
		if m != nil && m.Iface != nil && (m.Iface.Module == importPath || strings.HasSuffix(path, suffix)) {
			return path, m
		}
	}
	return "", nil
}

// inlineRowImportRefs maps each imported value/function symbol (or its alias)
// in e.sourceFile to its module-qualified GlobalRef in e.modules, excluding
// locally defined names and constructors (which bindPreludeAndImportedCtors
// binds directly). Used by astExprToCoreWithImports so inline test inputs and
// expected values resolve imported stdlib and sibling functions identically to
// elaborated module bodies without polluting the shared evaluator environment.
func (e *Executor) inlineRowImportRefs() map[string]core.GlobalRef {
	if e.sourceFile == nil || len(e.sourceFile.Imports) == 0 || len(e.modules) == 0 {
		return nil
	}
	local := make(map[string]bool)
	for _, fn := range e.sourceFile.Funcs {
		if fn != nil {
			local[fn.Name] = true
		}
	}
	for _, decl := range e.sourceFile.Decls {
		switch d := decl.(type) {
		case *ast.FuncDecl:
			local[d.Name] = true
		case *ast.Let:
			local[d.Name] = true
		}
	}
	var refs map[string]core.GlobalRef
	for _, imp := range e.sourceFile.Imports {
		modKey, mod := e.findLoadedModule(imp.Path)
		if mod == nil || mod.Iface == nil {
			continue
		}
		for _, sym := range imp.Symbols {
			if mod.Iface.Constructors != nil && mod.Iface.Constructors[sym] != nil {
				continue
			}
			if mod.Iface.Exports == nil || mod.Iface.Exports[sym] == nil {
				continue
			}
			bindName := sym
			if alias, ok := imp.SymbolAliases[sym]; ok && alias != "" {
				bindName = alias
			}
			if local[bindName] {
				continue
			}
			if refs == nil {
				refs = make(map[string]core.GlobalRef)
			}
			refs[bindName] = core.GlobalRef{Module: modKey, Name: sym}
		}
	}
	return refs
}

// bindModuleCtor binds constructor ctor of the loaded module importPath as
// bindName, if that module's interface exports such a constructor.
func (e *Executor) bindModuleCtor(env *eval.Environment, importPath, ctor, bindName string) {
	_, mod := e.findLoadedModule(importPath)
	if mod == nil || mod.Iface == nil {
		return
	}
	cs, ok := mod.Iface.Constructors[ctor]
	if !ok || cs == nil {
		return
	}
	if cs.Arity == 0 {
		env.Set(bindName, &eval.TaggedValue{ModulePath: mod.Iface.Module, TypeName: cs.TypeName, CtorName: ctor, Fields: []eval.Value{}})
		return
	}
	env.Set(bindName, &eval.ConstructorClosure{TypeName: cs.TypeName, CtorName: ctor, Arity: cs.Arity})
}
