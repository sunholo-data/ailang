package repl

import (
	"fmt"
	"sort"
	"sync"

	"github.com/sunholo-data/ailang/internal/ast"
	"github.com/sunholo-data/ailang/internal/config"
	"github.com/sunholo-data/ailang/internal/core"
	"github.com/sunholo-data/ailang/internal/elaborate"
	"github.com/sunholo-data/ailang/internal/eval"
	"github.com/sunholo-data/ailang/internal/iface"
	"github.com/sunholo-data/ailang/internal/lexer"
	"github.com/sunholo-data/ailang/internal/link"
	"github.com/sunholo-data/ailang/internal/parser"
	"github.com/sunholo-data/ailang/internal/pipeline"
	"github.com/sunholo-data/ailang/internal/runtime"
	"github.com/sunholo-data/ailang/internal/types"
	"github.com/sunholo-data/ailang/internal/types/exhaust"
)

// LoadModule compiles and registers a module from source code.
// Returns the list of exported names on success.
func (mr *ModuleRegistry) LoadModule(name, sourceCode string) ([]string, error) {
	// Step 1: Parse
	l := lexer.New(sourceCode, name+".ail")
	p := parser.New(l)
	program := p.Parse()

	if len(p.Errors()) > 0 {
		return nil, fmt.Errorf("parse error: %s", p.Errors()[0])
	}
	// Resolve relative imports (./foo, ../bar) against this module's canonical
	// path before any import-consuming pass runs (#2597).
	mr.resolveRelativeImports(name, program.File)
	// MOD018 (#2548 review): a loaded script is not importable.
	if err := mr.checkScriptImports(name, program.File); err != nil {
		return nil, err
	}
	// IMP010 (#2559): reject imports of symbols not exported by a loaded module.
	if err := mr.checkImportedSymbols(program.File); err != nil {
		return nil, err
	}

	// #1114: enforce the same IFC gate the CLI enforces — the CLI runs it on
	// every compile (pipeline_module_compile.go), but this path historically
	// skipped it, so a module the CLI rejects with an information-flow
	// violation loaded and published its exports in the browser WASM REPL.
	// #1134: imported exports' IFC contracts are in scope, exactly as in the CLI.
	// The same walk reports the labelled call sites the trace must redact
	// (M-TRACE-LABEL-AWARE); they are stamped on the lowered Core below.
	// M-V1-NOMINAL-TYPE-IDENTITY: this loader resolves type names with the same
	// rules as the CLI pipeline (registry_type_scope.go); the module's own types
	// are declared in module `name`. The IFC gate reads imported types' labels
	// through the same scope, so it is built first.
	scope, err := mr.typeScope(name, program.File)
	if err != nil {
		return nil, err
	}
	ifcImports := mr.ifcImports(name, program.File, scope)
	var traceSites map[ast.Pos]string
	if program.File != nil {
		var ifcErrs []*types.TypeCheckError
		if ifcErrs, traceSites = types.CheckModuleIFCWithImportsAndTraceSites(program.File, ifcImports); len(ifcErrs) > 0 {
			return nil, fmt.Errorf("information-flow violation in %s: %w", name, ifcErrs[0])
		}
	}
	ifcSummaries, err := ifcExportSummaries(program.File, ifcImports)
	if err != nil {
		return nil, fmt.Errorf("information-flow analysis in %s: %w", name, err)
	}

	// Step 2: Elaborate to Core
	// Use ElaborateFile for modules (has module declaration) to get proper Meta map with IsExport flags
	// Use Elaborate for REPL-style code (bare expressions)
	elaborator := elaborate.NewElaborator()
	elaborator.SetTypeScope(scope)
	// CRITICAL: Add builtins to global environment so stdlib wrappers can reference them
	// Without this, calls like _string_intToStr are elaborated as Var instead of VarGlobal,
	// causing "undefined variable" errors when the closure is later executed.
	elaborator.AddBuiltinsToGlobalEnv()

	// CRITICAL: Register constructors from previously loaded modules for import resolution
	// Without this, imports like "import std/option (Option, Some, None)" fail because
	// the elaborator doesn't know that None/Some are constructors (they become unresolved Var nodes).
	// M-V1-NOMINAL-TYPE-IDENTITY: the table holds one entry per (module,
	// constructor); constructorsInScope decides what each bare name means here
	// with the CLI's rule, and marks a name two modules offer as ambiguous.
	mr.mu.RLock()
	chosenCtors, ambiguousCtors, err := mr.constructorsInScope(name, program.File)
	if err != nil {
		mr.mu.RUnlock()
		return nil, err
	}
	for bind, ctor := range chosenCtors {
		elaborator.RegisterImportedConstructorAs(bind, ctor.CtorName, ctor.Module, ctor.TypeName, ctor.Arity, ctor.TypeParamCount)
	}
	for ctorName, cands := range ambiguousCtors {
		elaborator.MarkAmbiguousConstructor(ctorName, cands)
	}
	// M-WASM-TYPECHECK-FLOAT-DIVERGENCE: aliases from previously loaded modules
	// reach the TYPE CHECKER below (keyed by their defining module), not the
	// elaborator: the elaborator's alias table is this module's own, and an
	// imported alias registered there was re-exported as if declared here.
	mr.mu.RUnlock()

	// CRITICAL: Handle module aliases for qualified access (e.g., cache.get)
	// Without this, "import std/sharedmem as cache" fails when code uses "cache.get(...)"
	// This mirrors the pattern in pipeline_module.go lines 360-372.
	globalRefs := make(map[string]core.GlobalRef)
	if program.File != nil {
		for _, imp := range program.File.Imports {
			// Handle module alias (import std/x as cache -> cache.get)
			if imp.ModuleAlias != "" {
				mr.mu.RLock()
				mod, ok := mr.modules[imp.Path]
				mr.mu.RUnlock()
				if ok {
					// Add all exports with qualified names (cache.get, cache.put, etc.)
					for exportName := range mod.Exports {
						qualifiedName := fmt.Sprintf("%s.%s", imp.ModuleAlias, exportName)
						globalRefs[qualifiedName] = mr.resolveExportRef(imp.Path, exportName)
					}
				}
			}

			// CRITICAL: Handle direct symbol imports (import std/option (wrap) -> wrap)
			// Without this, imported symbols like 'wrap' are elaborated as local Var
			// instead of VarGlobal, causing "undefined variable" at runtime.
			for _, symName := range imp.Symbols {
				// Determine the name to bind (use alias if present)
				// e.g., import std/list (length as listLength) -> bind "listLength"
				bindName := symName
				if imp.SymbolAliases != nil {
					if alias, ok := imp.SymbolAliases[symName]; ok {
						bindName = alias
					}
				}
				globalRefs[bindName] = mr.resolveExportRef(imp.Path, symName)
			}
		}
	}
	// CRITICAL: Merge globalRefs INTO the existing globalEnv (which contains builtins)
	// DO NOT call SetGlobalEnv() as it REPLACES the map, losing builtins added by AddBuiltinsToGlobalEnv()
	// Instead, use MergeGlobalEnv() which adds to the existing map
	if len(globalRefs) > 0 {
		elaborator.MergeGlobalEnv(globalRefs)
	}

	var coreProg *core.Program
	if program.File != nil && program.File.Module != nil {
		// Module with explicit module declaration - use ElaborateFile for Meta population
		coreProg, err = elaborator.ElaborateFile(program.File)
	} else {
		// REPL-style code or bare expressions
		coreProg, err = elaborator.Elaborate(program)
	}
	if err != nil {
		return nil, fmt.Errorf("elaboration error: %w", err)
	}

	if len(coreProg.Decls) == 0 && !hasReexports(program.File) {
		return nil, fmt.Errorf("module %s has no declarations", name)
	}

	elabCtors := elaborator.GetConstructors()
	elabAliases := elaborator.GetTypeAliases()
	elabAliasParams := elaborator.GetTypeAliasParams()
	localCtors := buildCachedCtors(elabCtors)
	exports := make(map[string]*Export)
	internalValues := make(map[string]eval.Value)
	var numVariantMissing map[string]string
	binding, err := bindingDecls(program.File, coreProg.Decls)
	if err != nil {
		return nil, err
	}
	normalizeModuleBindingDecls(coreProg.Decls, binding)

	if len(coreProg.Decls) > 0 {
		// Step 3: Type check
		typeEnv := types.NewTypeEnvWithBuiltins()
		typeEnv = pipeline.InjectPrelude(typeEnv)

		// Use NewCoreTypeChecker's instance set (Num/Fractional defaults, builtin
		// instances) plus every `deriving (Eq)` instance in the registry (#2410).
		instEnv := mr.instanceEnvFor(name, elaborator)
		typeChecker := types.NewCoreTypeCheckerWithInstances(instEnv)

		// CRITICAL: Populate globalTypes with builtin type schemes
		// Without this, VarGlobal references to builtins (e.g., $builtin._str_len)
		// fail with "undefined global variable" during type checking.
		// The same step as the CLI pipeline and the REPL prompt (#2409).
		pipeline.RegisterBuiltinGlobalTypes(typeChecker)

		// CRITICAL: Register global types for module alias exports
		// Without this, VarGlobal references to aliased imports (e.g., cache.get -> std/sharedmem.get)
		// fail with "undefined global variable" during type checking.
		// This pairs with the globalRefs registration above for the elaborator.
		for _, ref := range globalRefs {
			key := fmt.Sprintf("%s.%s", ref.Module, ref.Name)
			mr.mu.RLock()
			mod, ok := mr.modules[ref.Module]
			mr.mu.RUnlock()
			if ok {
				if export, exists := mod.Exports[ref.Name]; exists && export.Scheme != nil {
					typeChecker.SetGlobalType(key, export.Scheme)
				}
			}
		}

		// CRITICAL: Register ADT constructor factory types ($adt.make_X_Y)
		// Without this, VarGlobal references to constructors fail with "undefined global variable".
		// This mirrors the pattern in pipeline_module.go lines 407-504.
		ctorTypes := make(map[string]string)
		ctorModules := make(map[string]string)
		adtTypeParams := make(map[string]int)

		// Helper function to build and register $adt factory type for a constructor
		registerAdtFactory := func(module string, ctorName string, typeName string, arity int, typeParamCount int, typeParamNames []string, fieldTypes []types.Type) {
			if adtKey := types.NominalKey(module, typeName); true {
				if _, exists := adtTypeParams[adtKey]; !exists {
					adtTypeParams[adtKey] = typeParamCount
				}
			}

			// Build $adt.make_TypeName_CtorName@module factory type
			factoryKey := core.ADTFactoryKey(module, typeName, ctorName)

			// M-POLY-ADT / M-TAPP-FIX / M-TYPE-LIST-SOUND round 3: build the factory
			// scheme via the shared helper, which remaps declared param vars to the
			// ADT's result-type vars (t0, t1, ...) across the ENTIRE field type so
			// compound fields ([a], (a,a), Option[a]) stay tied to the result type.
			typeChecker.SetGlobalType(factoryKey, types.BuildConstructorFactoryScheme(
				module,
				typeName,
				arity,
				typeParamCount,
				typeParamNames,
				fieldTypes,
			))
		}

		// Register $adt factory types for IMPORTED constructors (from previously loaded modules)
		// Every loaded module's factories are in scope under their own
		// module-qualified keys; the bare-name tables below hold only the
		// constructor each name means in this module.
		mr.mu.RLock()
		for _, ctor := range mr.constructors {
			registerAdtFactory(ctor.Module, ctor.CtorName, ctor.TypeName, ctor.Arity, ctor.TypeParamCount, ctor.TypeParamNames, ctor.FieldTypes)
		}
		mr.mu.RUnlock()
		for bind, ctor := range chosenCtors {
			if _, amb := ambiguousCtors[bind]; !amb && bind == ctor.CtorName {
				ctorTypes[bind], ctorModules[bind] = ctor.TypeName, ctor.Module
			}
		}

		// Register $adt factory types for LOCAL constructors (from this module)
		for ctorName, ctorInfo := range elabCtors {
			registerAdtFactory(ctorInfo.Module, ctorName, ctorInfo.TypeName, ctorInfo.Arity, ctorInfo.TypeParamCount, ctorInfo.TypeParamNames, ctorInfo.FieldTypes)
			ctorTypes[ctorName], ctorModules[ctorName] = ctorInfo.TypeName, ctorInfo.Module
		}

		// Set constructor types and ADT type params for pattern matching
		typeChecker.SetConstructorTypes(ctorTypes)
		typeChecker.SetConstructorModules(ctorModules)
		typeChecker.SetAmbiguousConstructors(ambiguousCtors)
		typeChecker.SetADTTypeParams(adtTypeParams)
		typeChecker.SetMatchUniverse(mr.matchUniverse(name, elabCtors))         // #2410: TC_MATCH_002
		typeChecker.SetDiagnosticConstructorTypes(mr.diagnosticCtorTypes(name)) // #2530: TC_MATCH_001

		// CRITICAL: Register type aliases for unification
		// Without this, record type aliases like "type Invoice = {...}" fail with
		// "cannot unify type constructor Invoice with *types.TRecordOpen"
		// This mirrors the pattern in pipeline_module.go lines 558-563.
		aliasBodies := make(map[string]types.Type) // the alias env deriving (Eq) fields are checked in
		for aliasName, target := range elabAliases {
			typeChecker.RegisterTypeAlias(types.NominalKey(name, aliasName), target)
			aliasBodies[types.NominalKey(name, aliasName)] = target
		}
		for aliasName, params := range elabAliasParams {
			typeChecker.RegisterTypeAliasParams(types.NominalKey(name, aliasName), params)
		}
		for aliasName := range elaborator.GetNewtypeADTs() {
			typeChecker.RegisterNewtypeADT(types.NominalKey(name, aliasName))
		}
		// M-WASM-TYPECHECK-FLOAT-DIVERGENCE: Also register type aliases from
		// previously loaded modules on the type-checker. The elaborator received
		// them above (so signatures resolve in the AST); the type-checker needs
		// them too so unification can expand the alias when comparing types.
		// Mirrors pipeline_module_compile.go lines 201-205 (CLI path).
		// M-V1-NOMINAL-TYPE-IDENTITY: keyed by defining module, so a local alias
		// and a loaded module's same-named alias are two entries.
		mr.mu.RLock()
		for modName, mod := range mr.modules {
			if modName == name {
				continue // reloading this module: its own aliases are registered above
			}
			for aliasName, target := range mod.TypeAliases {
				typeChecker.RegisterTypeAlias(types.NominalKey(modName, aliasName), target)
				aliasBodies[types.NominalKey(modName, aliasName)] = target
			}
			for aliasName, params := range mod.TypeAliasParams {
				typeChecker.RegisterTypeAliasParams(types.NominalKey(modName, aliasName), params)
			}
			for aliasName := range mod.Newtypes {
				typeChecker.RegisterNewtypeADT(types.NominalKey(modName, aliasName))
			}
		}
		mr.mu.RUnlock()
		if err := checkDerivedEqFields(instEnv, elaborator, aliasBodies); err != nil {
			return nil, fmt.Errorf("type error in %s: %w", name, err)
		}

		// M-WASM-TYPECHECK-FLOAT-DIVERGENCE: Propagate parameter and return type
		// annotations from the elaborator so declared signatures like
		// `func f(x: Point) -> float` actually constrain inference. Without this,
		// the type-checker infers parameter types from usage and produces overly
		// polymorphic schemes whose free type variables leak across modules.
		// Mirrors pipeline_module_compile.go lines 207-219 (CLI path).
		if paramAnnots := elaborator.GetParamTypeAnnotations(); len(paramAnnots) > 0 {
			typeChecker.SetParamTypeAnnotations(paramAnnots)
		}
		typeChecker.SetLiteralLambdas(elaborator.GetLiteralLambdas()) // #2238
		// #2325: the declared-lambda rows ValidateEffects enforces come from the
		// elaborator's effect annotations, as on the CLI (pipeline_module_compile.go).
		typeChecker.SetEffectAnnotationsFull(elaborator.GetEffectAnnotationsFull())
		// M-V1-RIGID-SIGNATURES (#2273): signature type variables are rigid.
		typeChecker.SetRigidSignatures(elaborator.GetRigidSignatures())
		if returnAnnots := elaborator.GetReturnTypeAnnotations(); len(returnAnnots) > 0 {
			typeChecker.SetReturnTypeAnnotations(returnAnnots)
		}
		// M-TYPE-LIST-ELEMENT-SOUNDNESS: let annotations constrain inference here
		// as on the CLI path (pipeline_module_compile.go); without them a module
		// the CLI rejects for `let xs: [string] = [42]` loaded in the registry.
		if letAnnots := elaborator.GetLetTypeAnnotations(); len(letAnnots) > 0 {
			typeChecker.SetLetTypeAnnotations(letAnnots)
		}

		// CRITICAL: Add exported function types from previously loaded modules
		// Without this, function imports like "import std/list (map)" fail because
		// the type checker doesn't know the type of `map` when type checking std/json.
		mr.mu.RLock()
		for _, mod := range mr.modules {
			for exportName, export := range mod.Exports {
				if export.Scheme != nil {
					// Add to type environment for import resolution
					typeEnv = typeEnv.ExtendScheme(exportName, export.Scheme)
				}
			}
		}
		mr.mu.RUnlock()

		if names := moduleFuncNames(program.File); len(names) > 0 {
			typeChecker.SetModuleFuncNames(names) // #2530: #327 interim diagnostic
		}

		// Type check each declaration and collect types
		// Handle both Let and LetRec declarations
		declTypes := make(map[string]*types.Scheme)
		typeChecker.SetModuleDeclarationMode(true) // M-SOUND-NUMERIC-LITERALS: see types.literalWithhold
		typeChecker.SetNumericVariants(true)       // #2530 / #2378: PlanNumericVariants below
		for i, decl := range coreProg.Decls {
			var declName string
			var names []string
			switch d := decl.(type) {
			case *core.Let:
				declName = d.Name
				names = []string{d.Name}
			case *core.LetRec:
				if len(d.Bindings) > 0 {
					declName = d.Bindings[0].Name
				}
				for _, b := range d.Bindings {
					names = append(names, b.Name)
				}
			default:
				continue
			}

			_, updatedEnv, _, _, err := typeChecker.InferWithConstraints(decl, typeEnv)
			if err != nil {
				return nil, fmt.Errorf("type error in %s: %w", declName, err)
			}
			// Non-binding script expressions (e.g. `{ let k = 99; 0 }`) are
			// type-checked but must not overwrite module bindings' schemes (#2559).
			if binding != nil && !binding[i] {
				continue
			}
			typeEnv = updatedEnv

			for _, bname := range names {
				if scheme := extractDeclScheme(typeEnv, bname); scheme != nil {
					declTypes[bname] = scheme
				}
			}
		}
		typeChecker.FinalizeSubstitutions()
		// #2410: the CLI's post-inference checks (pipeline_module_compile.go).
		if err := verifyRegistryModule(name, program.File, coreProg, typeChecker, typeEnv); err != nil {
			return nil, err
		}

		// #2378 / #2530: plan numeric variants before dictionary elaboration and
		// install them after elaboration, before core.UniqueProgramLocals.
		variants, err := pipeline.PlanNumericVariants(coreProg, typeChecker, mr.importedHas)
		if err != nil {
			return nil, fmt.Errorf("type error in %s: %w", name, err)
		}
		numVariantMissing = variants.Missing()

		// Step 4: Dictionary elaboration
		resolved := typeChecker.GetResolvedConstraints()
		elaboratedProg, err := elaborate.ElaborateWithDictionaries(coreProg, resolved)
		if err != nil {
			return nil, fmt.Errorf("dictionary elaboration error: %w", err)
		}
		elaboratedProg, err = variants.Install(elaboratedProg, typeChecker)
		if err != nil {
			return nil, fmt.Errorf("type error in %s: %w", name, err)
		}

		// Step 4.5: Monomorphization (matches native pipeline Phase 3.5)
		// Without this, polymorphic functions remain unspecialized and operator
		// lowering can't determine concrete types for dictionary dispatch.
		// This fixes: import shadowing (Bug 1) and eq_Int dispatch in helper lambdas (Bug 2).
		// Local names unique per declaration first, as in the native pipelines
		// (#2401): monomorphisation copies let-bound lambda bodies to their call
		// sites and resolves aliases by name, which is only capture-free when no
		// binder shadows another. Without it, a module loaded here (the wasm
		// playground's ailangLoadModule, the REPL's :import) kept the capture.
		elaboratedProg = core.UniqueProgramLocals(elaboratedProg)
		specializer := pipeline.NewSpecializer(&typeChecker.CoreTI)
		specializedProg, err := specializer.Specialize(elaboratedProg)
		if err != nil {
			return nil, fmt.Errorf("monomorphization error: %w", err)
		}

		// Step 4.6: Var Type Resolution (matches native pipeline Phase 3.5.5)
		// Resolves remaining type variables in Var nodes after monomorphization.
		varResolver := pipeline.NewVarResolver(typeChecker.CoreTI)
		varResolver.Resolve(specializedProg)

		// Step 5: Op lowering
		lowerer := pipeline.NewOpLowerer(typeEnv, typeChecker.CoreTI)
		// Pass resolved constraints so the lowerer knows concrete types for == , <, etc.
		// Without this, the lowerer defaults to eq_Int for all equality operations.
		lowerer.SetResolvedConstraints(typeChecker.GetResolvedConstraints())
		loweredProg, err := lowerer.Lower(specializedProg)
		if err != nil {
			return nil, fmt.Errorf("op lowering error: %w", err)
		}
		core.MarkTraceRedactions(loweredProg, traceSites)

		// Step 6: Link dictionaries
		linker := link.NewLinker()
		registerPreludeInstances(linker) // Register standard instances

		linkedDecls := make([]core.CoreExpr, 0, len(loweredProg.Decls))
		for _, decl := range loweredProg.Decls {
			linked, err := linker.Link(decl)
			if err != nil {
				return nil, fmt.Errorf("linking error: %w", err)
			}
			linkedDecls = append(linkedDecls, linked)
		}

		// Step 7: Evaluate to get values
		evaluator := eval.NewCoreEvaluator()
		builtinRegistry := runtime.NewBuiltinRegistry(evaluator)
		// Use RegistryResolver to resolve imports from previously loaded modules
		// This enables cross-module imports like "import std/json (js, encode)"
		registryResolver := NewRegistryResolver(mr, builtinRegistry)
		registryResolver.localCtors = localCtors
		evaluator.SetGlobalResolver(registryResolver)
		// Enable binop shim so comparison ops deferred by op lowering (unknown type)
		// can dispatch based on runtime operand types (M-WASM-DICTIONARY-DISPATCH)
		evaluator.SetExperimentalBinopShim(true)

		// First, check if there are any explicit exports in the module
		progMeta := elaboratedProg.Meta
		hasExplicitExports := false
		for _, meta := range progMeta {
			if meta != nil && meta.IsExport {
				hasExplicitExports = true
				break
			}
		}

		// A script's top-level expressions are evaluated but bind and export
		// nothing; only its module bindings do (bindingDecls, #2548 review).
		bindingIdx := 0
		for _, decl := range linkedDecls {
			names := declBindingNames(decl)
			isVariant := len(names) > 0 && progMeta[names[0]] != nil && progMeta[names[0]].VariantOf != ""
			if binding != nil && !isVariant {
				isBind := binding[bindingIdx]
				bindingIdx++
				if !isBind {
					if _, err := evaluator.Eval(decl); err != nil {
						return nil, fmt.Errorf("eval error: %w", err)
					}
					continue
				}
			}
			if len(names) == 0 {
				continue
			}

			// Evaluate the declaration (a statement `let x = v` of a file without
			// declarations elaborates to `let x = v in ()`: its value is v's).
			val, err := evaluator.Eval(bindingExpr(decl))
			if err != nil {
				return nil, fmt.Errorf("eval error: %w", err)
			}

			// For Let nodes, store the value directly in the environment
			// Note: LetRec bindings are now propagated to parent env in evalCoreLetRec (Phase 2.5)
			_, isLet := decl.(*core.Let)
			if isLet && len(names) == 1 {
				evaluator.Env().Set(names[0], val)
			}

			// Process each declared name
			for _, declName := range names {
				var bindingVal eval.Value
				if isLet && len(names) == 1 {
					bindingVal = val
				} else {
					var found bool
					bindingVal, found = evaluator.Env().Get(declName)
					if !found {
						return nil, fmt.Errorf("binding %s not found after evaluation", declName)
					}
				}

				meta := progMeta[declName]
				if meta != nil && meta.VariantOf != "" {
					internalValues[declName] = bindingVal
					continue
				}
				shouldExport := !hasExplicitExports || (meta != nil && meta.IsExport)
				if shouldExport {
					exports[declName] = &Export{
						Name:   declName,
						Value:  bindingVal,
						Scheme: declTypes[declName],
						IFC:    exportIFC(ifcSummaries, declName, declTypes[declName]),
					}
				}
			}
		}
	}

	// Register module and cache its constructors for future imports
	mr.mu.Lock()
	reexports, err := mr.buildRegistryReexportsLocked(name, program.File, exports, elabCtors)
	if err != nil {
		mr.mu.Unlock()
		return nil, err
	}
	// M-WASM-TYPECHECK-FLOAT-DIVERGENCE: snapshot the elaborator's local type
	// aliases so future modules importing from this one can resolve declared
	// signatures (e.g. `st: CommonsState`). Without this snapshot the alias
	// vanishes after LoadModule returns.
	localAliases := make(map[string]types.Type, len(elabAliases))
	for k, v := range elabAliases {
		localAliases[k] = v
	}
	localAliasParams := make(map[string][]string, len(elabAliasParams))
	for k, v := range elabAliasParams {
		localAliasParams[k] = append([]string(nil), v...)
	}
	newtypes := make(map[string]bool)
	for n := range elaborator.GetNewtypeADTs() {
		newtypes[n] = true
	}
	mr.modules[name] = &RegisteredModule{
		Name:              name,
		Source:            sourceCode,
		Exports:           exports,
		TypeAliases:       localAliases,
		TypeAliasParams:   localAliasParams,
		TypeNames:         elaborate.LocalTypeNames(program.File),
		Newtypes:          newtypes,
		Script:            elaborate.ScriptExpr(program.File),
		IFCTypes:          iface.PublishedIFCTypes(scope, program.File, ifcImports.Types),
		Reexports:         reexports,
		InternalValues:    internalValues,
		NumVariantMissing: numVariantMissing,
	}
	registryDerivedEq.Store(derivedEqKey{mr, name}, elaborator.GetDerivedEqTypes())
	// Cache constructors from this module for future import resolution
	for key, ctor := range localCtors {
		mr.constructors[key] = ctor
	}
	mr.mu.Unlock()

	// Return export names
	exportNames := make([]string, 0, len(exports))
	for name := range exports {
		exportNames = append(exportNames, name)
	}
	return exportNames, nil
}

// derivedEqKey names one registry's module in registryDerivedEq.
type derivedEqKey struct {
	mr     *ModuleRegistry
	module string
}

// registryDerivedEq records the `deriving (Eq)` types of every module a
// registry has loaded, so a module compiled later can compare their values
// (#2410; the CLI keeps them in the interface's DerivedEq list).
var registryDerivedEq sync.Map // derivedEqKey -> []string

// instanceEnvFor is NewCoreTypeChecker's instance environment plus the Eq
// instance of every derived-Eq type: this module's and each loaded module's,
// keyed by its defining module (M-V1-NOMINAL-TYPE-IDENTITY).
func (mr *ModuleRegistry) instanceEnvFor(name string, elaborator *elaborate.Elaborator) *types.InstanceEnv {
	env := types.NewInstanceEnv()
	if !config.NoPrelude() {
		env = types.LoadBuiltinInstances()
	}
	env.SetDefault("Num", &types.TCon{Name: "int"})
	env.SetDefault("Fractional", &types.TCon{Name: "float"})
	mr.mu.RLock()
	for modName := range mr.modules {
		if v, ok := registryDerivedEq.Load(derivedEqKey{mr, modName}); ok && modName != name {
			for _, typeName := range v.([]string) {
				_ = env.AddDerivedEqForADT(modName, typeName)
			}
		}
	}
	mr.mu.RUnlock()
	for _, typeName := range elaborator.GetDerivedEqTypes() {
		_ = env.AddDerivedEqForADT(name, typeName)
	}
	return env
}

// checkDerivedEqFields requires Eq of every field of a `deriving (Eq)` type,
// as pipeline.registerDerivedEq does (M-EQ-DERIVE-CONTAINERS R-D5).
func checkDerivedEqFields(env *types.InstanceEnv, elaborator *elaborate.Elaborator, aliases map[string]types.Type) error {
	derived := elaborator.GetDerivedEqTypes()
	sort.Strings(derived)
	fields := elaborator.GetDerivedEqFields()
	for _, typeName := range derived {
		for _, f := range fields[typeName] {
			if err := env.CheckDerivedEqField(f.Type, aliases); err != nil {
				return fmt.Errorf("cannot derive Eq for %s: %s has type %s, which has no ==: %w", typeName, f.Where, f.Type, err)
			}
		}
	}
	return nil
}

// matchUniverse is every loaded ADT's full constructor list plus this
// module's own (authoritative for its types), for TC_MATCH_002.
func (mr *ModuleRegistry) matchUniverse(name string, local map[string]*elaborate.ConstructorInfo) types.MatchUniverse {
	u := make(types.MatchUniverse)
	mr.mu.RLock()
	for _, c := range mr.constructors {
		if c.Module != name {
			key := types.NominalKey(c.Module, c.TypeName)
			u[key] = append(u[key], exhaust.CtorSig{Name: c.CtorName, Arity: c.Arity})
		}
	}
	mr.mu.RUnlock()
	for ctorName, info := range local {
		if info != nil && !info.IsImported {
			key := types.NominalKey(name, info.TypeName)
			u[key] = append(u[key], exhaust.CtorSig{Name: ctorName, Arity: info.Arity})
		}
	}
	for _, sigs := range u {
		sort.Slice(sigs, func(i, j int) bool { return sigs[i].Name < sigs[j].Name })
	}
	return u
}

// verifyRegistryModule runs the CLI's post-inference checks on a module
// loaded here: match exhaustiveness (TC_MATCH_002), contract clauses as bool
// predicates (TC_CONTRACT_001) and pure ones (TC_CONTRACT_002), and declared
// effects (pure func ⇒ no IO).
func verifyRegistryModule(name string, file *ast.File, prog *core.Program, tc *types.CoreTypeChecker, env *types.TypeEnv) error {
	if _, err := tc.VerifyMatchExhaustiveness(prog.Decls...); err != nil {
		return err
	}
	for _, decl := range prog.Decls {
		tc.FillOperatorMethods(decl)
	}
	contracts, err := checkRegistryContracts(name, prog, tc, env)
	if err != nil {
		return err
	}
	if _, err := tc.VerifyMatchExhaustiveness(contracts...); err != nil {
		return err
	}
	// #2297: a contract clause is a pure predicate (TC_CONTRACT_002), with or
	// without a module header.
	if err := pipeline.CheckContractEffects(file, prog, tc); err != nil {
		return fmt.Errorf("effect checking failed in %s: %w", name, err)
	}
	if file == nil || file.Module == nil {
		return nil
	}
	if err := pipeline.ValidateEffectsWithCalls(file, prog, tc.CoreTI, tc.ApplicationEffects, tc.DeclaredLambdaEffectRow, tc.EffectValueType, tc.ContractExtras); err != nil {
		return fmt.Errorf("effect checking failed in %s: %w", name, err)
	}
	return nil
}

// checkRegistryContracts mirrors pipeline.typeCheckContracts: each clause is
// inferred over its function's parameters (and `result`, in ensures).
func checkRegistryContracts(name string, prog *core.Program, tc *types.CoreTypeChecker, env *types.TypeEnv) ([]core.CoreExpr, error) {
	params := make(map[string][]string)
	for _, decl := range prog.Decls {
		switch d := decl.(type) {
		case *core.Let:
			if lam, ok := d.Value.(*core.Lambda); ok {
				params[d.Name] = lam.Params
			}
		case *core.LetRec:
			for _, b := range d.Bindings {
				if lam, ok := b.Value.(*core.Lambda); ok {
					params[b.Name] = lam.Params
				}
			}
		}
	}
	var fns []string
	for fn, meta := range prog.Meta {
		if meta != nil && len(meta.Contracts) > 0 {
			fns = append(fns, fn)
		}
	}
	sort.Strings(fns)
	var checked []core.CoreExpr
	for _, fn := range fns {
		sig := tc.RigidSignatureOf(fn)
		var fnType types.Type
		if binding, err := env.Lookup(fn); err == nil {
			if scheme, ok := binding.(*types.Scheme); ok {
				fnType = scheme.Type
				if sig != nil {
					fnType = sig.Instantiate(scheme)
				}
			}
		}
		for _, c := range prog.Meta[fn].Contracts {
			if c.Expr == nil {
				continue
			}
			cenv := env
			if f, ok := fnType.(*types.TFunc2); ok {
				for i, p := range params[fn] {
					if i < len(f.Params) {
						cenv = cenv.Extend(p, f.Params[i])
					}
				}
				if c.Kind == core.EnsuresKind && f.Return != nil {
					cenv = cenv.Extend("result", f.Return)
				}
			}
			if _, err := tc.InferClause(c.Expr, cenv, env, sig); err != nil {
				return nil, fmt.Errorf("type error in %s: %s: %s clause of %s at %s does not type-check (a contract is a bool predicate over the parameters): %w",
					name, pipeline.CodeContract, c.Kind, fn, c.Location, err)
			}
			tc.FillOperatorMethods(c.Expr)
			checked = append(checked, c.Expr)
		}
	}
	return checked, nil
}
