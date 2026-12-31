package runtime

import (
	"fmt"
	"path/filepath"
	"sync"

	"github.com/sunholo-data/ailang/internal/ast"
	"github.com/sunholo-data/ailang/internal/core"
	"github.com/sunholo-data/ailang/internal/elaborate"
	"github.com/sunholo-data/ailang/internal/eval"
	"github.com/sunholo-data/ailang/internal/iface"
	"github.com/sunholo-data/ailang/internal/loader"
	"github.com/sunholo-data/ailang/internal/types"
)

// ModuleRuntime manages module instances and orchestrates evaluation
//
// The ModuleRuntime is responsible for:
//   - Loading modules via the ModuleLoader
//   - Creating ModuleInstance objects
//   - Caching evaluated modules
//   - Evaluating modules in dependency order (topological sort)
//   - Linking imported modules
//   - Detecting circular imports
//   - Providing builtin function registry
//
// Thread-safety: The runtime uses sync.Once within each ModuleInstance
// to ensure each module is evaluated exactly once.
type ModuleRuntime struct {
	loader       *loader.ModuleLoader       // For loading and type-checking modules
	settings     settings                   // What the run configures, and the evaluator once there is one
	instances    map[string]*ModuleInstance // Cache: path → instance
	basePath     string                     // Base path for resolving modules
	visiting     map[string]bool            // Track modules being visited (for cycle detection)
	pathStack    []string                   // Current DFS path (for cycle error messages)
	nullaryCache sync.Map                   // Cache for nullary constructors (None, True, False) - key: "modPath::Type::Ctor"
}

// NewModuleRuntime creates a new module runtime
//
// The runtime is initialized with a base path for module resolution and
// creates a fresh module loader.
//
// Parameters:
//   - basePath: The directory to use as the root for module resolution
//
// Returns:
//   - A new ModuleRuntime ready to load and evaluate modules
//
// Example:
//
//	rt := NewModuleRuntime("/path/to/project")
//	inst, err := rt.LoadAndEvaluate("examples/demo")
func NewModuleRuntime(basePath string) *ModuleRuntime {
	// Clean the base path
	cleanPath := filepath.Clean(basePath)

	return &ModuleRuntime{
		loader:    loader.NewModuleLoader(cleanPath),
		instances: make(map[string]*ModuleInstance),
		basePath:  cleanPath,
		visiting:  make(map[string]bool),
		pathStack: make([]string, 0),
	}
}

// PreloadModule adds a pre-loaded module to the loader's cache
//
// This is used to inject modules that were already loaded and elaborated
// by the pipeline, avoiding redundant loading and elaboration.
//
// Parameters:
//   - path: The module path
//   - loaded: The LoadedModule with Core AST already populated
func (rt *ModuleRuntime) PreloadModule(path string, loaded *loader.LoadedModule) {
	rt.loader.Preload(path, loaded)
}

// LoadAndEvaluate loads a module and all its dependencies, then evaluates them
//
// This is the main entry point for module execution. It performs the following steps:
//  1. Check cache for already-evaluated modules
//  2. Load the module (parse, type-check, build interface)
//  3. Create a ModuleInstance
//  4. Recursively load and evaluate dependencies (topological sort)
//  5. Evaluate this module (populate bindings and exports)
//
// The evaluation order is deterministic: dependencies are evaluated before
// dependents (depth-first search).
//
// Parameters:
//   - modulePath: The module path to load (e.g., "stdlib/std/io")
//
// Returns:
//   - The evaluated ModuleInstance
//   - An error if loading or evaluation fails
//
// Example:
//
//	inst, err := rt.LoadAndEvaluate("examples/hello")
//	if err != nil {
//	    log.Fatal("Failed to evaluate module:", err)
//	}
//	main, _ := inst.GetExport("main")
func (rt *ModuleRuntime) LoadAndEvaluate(modulePath string) (*ModuleInstance, error) {
	return rt.load(modulePath, rt.instances, rt.evaluateModule)
}

// load loads a module after everything it imports, and calls evaluate once for
// each. instances holds what was loaded before.
func (rt *ModuleRuntime) load(modulePath string, instances map[string]*ModuleInstance, evaluate func(*ModuleInstance) error) (*ModuleInstance, error) {
	// 1. Check cache (fast path)
	if inst, ok := instances[modulePath]; ok {
		// Return cached instance if already evaluated
		if inst.IsEvaluated() {
			return inst, inst.GetEvaluationError()
		}
	}

	// 2. Check for circular imports
	if rt.visiting[modulePath] {
		// Build cycle path for error message
		cyclePath := make([]string, 0, len(rt.pathStack)+1)
		foundStart := false
		for _, p := range rt.pathStack {
			if p == modulePath {
				foundStart = true
			}
			if foundStart {
				cyclePath = append(cyclePath, p)
			}
		}
		cyclePath = append(cyclePath, modulePath)

		// Format: A → B → C → A
		cycleStr := ""
		for i, p := range cyclePath {
			if i > 0 {
				cycleStr += " → "
			}
			cycleStr += p
		}

		return nil, fmt.Errorf("circular import detected: %s", cycleStr)
	}

	// Mark as visiting and add to path stack
	rt.visiting[modulePath] = true
	rt.pathStack = append(rt.pathStack, modulePath)

	// Ensure cleanup on exit
	defer func() {
		rt.visiting[modulePath] = false
		rt.pathStack = rt.pathStack[:len(rt.pathStack)-1]
	}()

	// 3. Load module (parse, type-check, build interface)
	loaded, err := rt.loader.Load(modulePath)
	if err != nil {
		return nil, fmt.Errorf("failed to load module %s: %w", modulePath, err)
	}

	// 3b. Elaborate AST to Core if not already done
	// (Pipeline preloads modules with Core already populated)
	if loaded.Core == nil && loaded.File != nil {
		elaborator := elaborate.NewElaboratorWithPath(loaded.Path)
		elaborator.SetModuleLoader(rt.loader) // Share the runtime's loader for consistent module resolution
		elaborator.AddBuiltinsToGlobalEnv()
		elaborator.MergeGlobalEnv(rt.fallbackCtorRefs(loaded))
		coreProgram, err := elaborator.ElaborateFile(loaded.File)
		if err != nil {
			return nil, fmt.Errorf("failed to elaborate module %s: %w", modulePath, err)
		}
		loaded.Core = coreProgram
	}

	// 3c. Build minimal interface if not already done
	// (Pipeline provides complete type-checked interface)
	if loaded.Iface == nil {
		minimal, err := rt.buildMinimalInterface(loaded)
		if err != nil {
			return nil, fmt.Errorf("IFC interface for %s: %w", modulePath, err)
		}
		loaded.Iface = minimal
	}

	// 4. Create module instance
	inst := NewModuleInstance(loaded)
	instances[modulePath] = inst

	// 5. Recursively load and evaluate dependencies (topological sort)
	for _, importPath := range loaded.Imports {
		depInst, err := rt.load(importPath, instances, evaluate)
		if err != nil {
			inst.initErr = fmt.Errorf("failed to load dependency %s: %w", importPath, err)
			return nil, inst.initErr
		}
		inst.Imports[importPath] = depInst
	}

	// 6. Evaluate this module (thread-safe via sync.Once)
	inst.initOnce.Do(func() {
		inst.initErr = evaluate(inst)
		inst.done = true
	})

	return inst, inst.initErr
}

// fallbackCtorModule prefixes the GlobalRef module of an imported constructor
// that the fallback elaborator in LoadAndEvaluate cannot resolve (#324).
const fallbackCtorModule = "$fallback-ctor/"

// fallbackCtorRefs maps each constructor that loaded imports to a GlobalRef
// the resolver refuses with an error naming the fix.
//
// The fallback elaborator runs for modules that were not preloaded from a
// pipeline result. It does not register imported constructors (nor run
// OpLowering or type checking), so `Some(x)` in a module that imports `Some`
// used to elaborate to a plain variable and fail at call time with a bare
// "undefined variable: Some". Routing the name through this ref keeps every
// module that never uses the constructor working, and makes one that does
// fail with an explanation instead. Production callers
// (internal/runner/entrypoint.go, internal/embed) preload pipeline-compiled
// modules first, so their modules skip the fallback.
func (rt *ModuleRuntime) fallbackCtorRefs(loaded *loader.LoadedModule) map[string]core.GlobalRef {
	refs := make(map[string]core.GlobalRef)
	for _, imp := range loaded.File.Imports {
		dep, err := rt.loader.Load(imp.Path)
		if err != nil || dep == nil {
			continue // the elaborator reports the load failure itself
		}
		for _, sym := range imp.Symbols {
			if _, isCtor := dep.Constructors[sym]; !isCtor {
				continue
			}
			bindName := sym
			if alias, ok := imp.SymbolAliases[sym]; ok {
				bindName = alias
			}
			refs[bindName] = core.GlobalRef{Module: fallbackCtorModule + loaded.Path, Name: sym}
		}
	}
	return refs
}

// evaluateModule evaluates a module's Core AST to populate bindings
//
// This method is called exactly once per module (protected by sync.Once).
// It performs the following steps:
//  1. Set up a GlobalResolver for cross-module references
//  2. Iterate over top-level declarations in the Core AST
//  3. Evaluate each declaration (currently only LetRec is supported)
//  4. Populate the Bindings map
//  5. Filter Exports based on the module interface
//
// Parameters:
//   - inst: The ModuleInstance to evaluate
//
// Returns:
//   - nil if evaluation succeeds
//   - An error if evaluation fails
//
// Note: This method is not exported because it should only be called
// internally by LoadAndEvaluate.
func (rt *ModuleRuntime) evaluateModule(inst *ModuleInstance) error {
	// 1. Set up global resolver for cross-module references
	evaluator := rt.GetEvaluator()
	evaluator.SetGlobalResolver(newModuleGlobalResolver(inst, rt))

	// M-CAPABILITY-BUDGETS: Set CoreTypeInfo for effect budget enforcement
	if inst.CoreTI != nil {
		if cti, ok := inst.CoreTI.(types.CoreTypeInfo); ok {
			evaluator.SetCoreTypeInfo(cti)
		}
	}

	// 2. Iterate over top-level declarations in the Core AST
	if empty, err := checkCore(inst); empty || err != nil {
		return err
	}

	// M-MODULE-SCOPE: Isolate each module's internal bindings in a child environment.
	// Without this, non-exported functions with the same name in different modules
	// collide in the shared flat namespace (e.g., docx_parser.joinParagraphTexts
	// gets overwritten by pptx_parser.joinParagraphTexts).
	//
	// How it works:
	// 1. Create a child env for this module's bindings (both internal + exported)
	// 2. Closures capture this child env via evalCoreLambda — they reference
	//    their own module's internal functions correctly
	// 3. After evaluation, promote EXPORTS to the parent env so subsequent
	//    modules can resolve imported names via Var lookup
	// 4. Internal (non-exported) bindings stay in the child env only
	//
	// Builtins remain accessible via the parent chain (child → parent).
	parentEnv := evaluator.Env()
	moduleEnv := parentEnv.NewChildEnvironment()
	evaluator.SetEnv(moduleEnv)
	defer evaluator.SetEnv(parentEnv)

	// Process declarations - recursively extract nested Let bindings
	for _, decl := range inst.Core.Decls {
		if err := eachBinding(inst.Path, decl, rt.evaluatorDefiner(inst)); err != nil {
			return err
		}
	}

	// 5. Filter Exports based on the module interface
	if err := checkExports(inst, func(name string) bool { _, ok := inst.Bindings[name]; return ok }); err != nil {
		return err
	}
	if inst.Iface != nil && inst.Iface.Exports != nil {
		for exportName := range inst.Iface.Exports {
			val := inst.Bindings[exportName]

			// Add to exports map
			inst.Exports[exportName] = val

			// M-MODULE-SCOPE: Promote exports to parent env so that importing
			// modules can resolve them via Var lookup (the elaborator may produce
			// Var references for imported names, not just VarGlobal).
			parentEnv.Set(exportName, val)
		}
		// #2378: an exported binding's numeric variants (inc$numF) are exported
		// with it; an importer's float use is renamed to one. The interface
		// does not list them: they are derived from the exported type.
		for name, val := range inst.Bindings {
			if base, ok := types.NumVariantBase(name); ok && inst.Iface.Exports[base] != nil {
				inst.Exports[name] = val
				parentEnv.Set(name, val)
			}
		}
	}

	return nil
}

// checkCore reports a module that has nothing to define, and whether that is
// an error.
func checkCore(inst *ModuleInstance) (empty bool, err error) {
	if inst.Core == nil {
		return false, fmt.Errorf("module %s has no Core AST (loader issue)", inst.Path)
	}
	if len(inst.Core.Decls) > 0 {
		return false, nil
	}
	// Empty module is valid only if there are no exports
	if len(inst.Iface.Exports) > 0 {
		return true, fmt.Errorf("module %s has %d exports but no Core declarations", inst.Path, len(inst.Iface.Exports))
	}
	return true, nil
}

// definer defines the bindings of a module on one engine.
type definer struct {
	let    func(*core.Let) error
	letRec func(*core.LetRec) error
}

// eachBinding calls def for each Let and LetRec of a top-level declaration, in
// order, also when they are nested:
//
//	let f1 = ... in (let f2 = ... in Var(...))
//
// An error gets the name of the declaration and of the module.
func eachBinding(module string, expr core.CoreExpr, def definer) error {
	for expr != nil {
		switch e := expr.(type) {
		case *core.LetRec:
			if err := def.letRec(e); err != nil {
				return fmt.Errorf("failed to evaluate let rec in module %s: %w", module, err)
			}
			expr = e.Body
		case *core.Let:
			if err := def.let(e); err != nil {
				return fmt.Errorf("failed to evaluate let %s in module %s: %w", e.Name, module, err)
			}
			expr = e.Body
		case *core.Var, *core.Lit:
			// The result expression of a module, or a constant (used in stdlib
			// equation-form exports). They bind nothing.
			return nil
		default:
			return fmt.Errorf("unexpected module-level expression type %T in module %s", e, module)
		}
	}
	return nil
}

// evaluatorDefiner puts the bindings of inst into inst.Bindings and into the
// evaluator's environment, so that later ones can refer to them.
func (rt *ModuleRuntime) evaluatorDefiner(inst *ModuleInstance) definer {
	evaluator := rt.GetEvaluator()
	define := func(name string, val eval.Value) {
		if fn, ok := val.(*eval.FunctionValue); ok {
			if fn.Name == "" || fn.Name == name {
				if inst.Path != "" {
					fn.Name = inst.Path + "." + name
				} else {
					fn.Name = name
				}
			}
			// M-VERIFY-CONTRACTS: Attach contracts to FunctionValues
			if inst.Core != nil && inst.Core.Meta != nil {
				if meta, ok := inst.Core.Meta[name]; ok && len(meta.Contracts) > 0 {
					attachContracts(fn, name, meta.Contracts)
				}
			}
		}
		inst.Bindings[name] = val
		evaluator.Env().Set(name, val)
	}
	return definer{
		let: func(e *core.Let) error {
			val, err := evaluator.Eval(e.Value)
			if err == nil {
				define(e.Name, val)
			}
			return err
		},
		letRec: func(e *core.LetRec) error {
			bindings, err := evaluator.EvalLetRecBindings(e)
			for name, val := range bindings {
				define(name, val)
			}
			return err
		},
	}
}

// GetInstance retrieves a module instance from the cache
//
// This is useful for debugging and testing.
//
// Parameters:
//   - modulePath: The module path to look up
//
// Returns:
//   - The cached ModuleInstance if found
//   - nil if not found
func (rt *ModuleRuntime) GetInstance(modulePath string) *ModuleInstance {
	return rt.instances[modulePath]
}

// HasInstance checks if a module instance is cached
//
// Parameters:
//   - modulePath: The module path to check
//
// Returns:
//   - true if the module is cached, false otherwise
func (rt *ModuleRuntime) HasInstance(modulePath string) bool {
	_, ok := rt.instances[modulePath]
	return ok
}

// DeleteInstance removes a cached module instance, forcing re-evaluation on next load.
// This is used by hot reload to invalidate stale modules.
func (rt *ModuleRuntime) DeleteInstance(modulePath string) {
	delete(rt.instances, modulePath)
}

// GetLoader returns the module loader for cache management.
func (rt *ModuleRuntime) GetLoader() *loader.ModuleLoader {
	return rt.loader
}

// ListInstances returns a list of all cached module paths
//
// This is useful for debugging and testing.
//
// Returns:
//   - A slice of module paths in the cache
func (rt *ModuleRuntime) ListInstances() []string {
	paths := make([]string, 0, len(rt.instances))
	for path := range rt.instances {
		paths = append(paths, path)
	}
	return paths
}

// buildMinimalInterface creates a minimal interface from loader exports
// This is used when modules are loaded without full type checking (e.g., in tests)
func (rt *ModuleRuntime) buildMinimalInterface(loaded *loader.LoadedModule) (*iface.Iface, error) {
	exports := make(map[string]*iface.IfaceItem)
	summaries, err := types.AnalyzeModuleIFC(loaded.File, nil)
	if err != nil {
		return nil, err
	}

	for name := range loaded.Exports {
		summary := summaries[name]
		if summary == nil {
			summary = types.EmptyIFCSummary()
		}
		exports[name] = &iface.IfaceItem{
			IFC:    summary,
			Name:   name,
			Type:   nil, // No type info available without type checking
			Purity: false,
			Ref: core.GlobalRef{
				Module: loaded.Path,
				Name:   name,
			},
		}
	}

	// Build constructor map from loaded module's constructor info
	constructors := make(map[string]*iface.ConstructorScheme)
	if loaded.Constructors != nil {
		for ctorName, typeName := range loaded.Constructors {
			// Find arity and type params from the type declaration
			arity := 0
			typeParamCount := 0
			if typeDecl, ok := loaded.Types[typeName]; ok {
				typeParamCount = len(typeDecl.TypeParams)
				// Check if this is an algebraic type (sum type)
				if algType, ok := typeDecl.Definition.(*ast.AlgebraicType); ok {
					for _, ctor := range algType.Constructors {
						if ctor.Name == ctorName {
							arity = len(ctor.Fields)
							break
						}
					}
				}
			}

			// M-TAPP-FIX: Create type vars for ADT type parameters
			var adtTypeVars []types.Type
			for i := 0; i < typeParamCount; i++ {
				adtTypeVars = append(adtTypeVars, &types.TVar2{Name: fmt.Sprintf("t%d", i), Kind: types.Star})
			}

			// Create placeholder field types
			fieldTypes := make([]types.Type, arity)
			for i := 0; i < arity; i++ {
				if i < typeParamCount {
					// Use ADT type var for simple cases
					fieldTypes[i] = adtTypeVars[i]
				} else {
					fieldTypes[i] = &types.TVar2{Name: fmt.Sprintf("a%d", i), Kind: types.Star}
				}
			}

			// M-TAPP-FIX: Build correct result type
			var resultType types.Type
			if typeParamCount > 0 {
				resultType = &types.TApp{
					Constructor: &types.TCon{Name: typeName, Module: loaded.Path},
					Args:        adtTypeVars,
				}
			} else {
				// M-V1-NOMINAL-TYPE-IDENTITY: the run-time twin of the
				// pipeline's factory scheme carries the defining module too.
				resultType = &types.TCon{Name: typeName, Module: loaded.Path}
			}

			constructors[ctorName] = &iface.ConstructorScheme{
				TypeName:   typeName,
				CtorName:   ctorName,
				FieldTypes: fieldTypes,
				ResultType: resultType,
				Arity:      arity,
			}
		}
	}

	return &iface.Iface{
		Schema:       iface.SchemaVersion,
		Module:       loaded.Path,
		Exports:      exports,
		Constructors: constructors,
		Types:        make(map[string]*iface.TypeExport),
	}, nil
}

// attachContracts attaches contract specifications to a FunctionValue
// M-VERIFY-CONTRACTS: Called during module evaluation to connect
// contracts from core.DeclMeta to the FunctionValue at runtime.
// name is the declaring function: it is carried on every spec so a violation
// reads "ensures failed in half at …" (it read "failed in  at" — nothing set
// the name outside tests).
func attachContracts(fn *eval.FunctionValue, name string, contracts []*core.Contract) {
	if base, ok := types.NumVariantBase(name); ok {
		name = base // a numeric variant's contracts are its binding's (#2378)
	}
	for _, c := range contracts {
		spec := &eval.ContractSpec{
			Kind:     c.Kind.String(), // "requires", "ensures", or "invariant"
			Expr:     c.Expr,
			Message:  c.Message,
			Location: c.Location,
			Function: name,
		}
		switch c.Kind {
		case core.RequiresKind:
			fn.Preconditions = append(fn.Preconditions, spec)
		case core.EnsuresKind:
			fn.Postconditions = append(fn.Postconditions, spec)
		case core.InvariantKind:
			// Invariants are treated as both pre and post conditions
			fn.Preconditions = append(fn.Preconditions, spec)
			fn.Postconditions = append(fn.Postconditions, spec)
		}
	}
}
