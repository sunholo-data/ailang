package pipeline

import (
	"context"
	"fmt"
	"github.com/sunholo-data/ailang/internal/config"
	"runtime"
	"sort"
	"strings"
	"time"

	"github.com/sunholo-data/ailang/internal/core"
	"github.com/sunholo-data/ailang/internal/elaborate"
	"github.com/sunholo-data/ailang/internal/eval"
	"github.com/sunholo-data/ailang/internal/link"
	"github.com/sunholo-data/ailang/internal/loader"
	"github.com/sunholo-data/ailang/internal/pkg"
	"github.com/sunholo-data/ailang/internal/telemetry"
	"github.com/sunholo-data/ailang/internal/types"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

// modulePipelineState carries the per-invocation orchestration state for one
// compile run, spanning load -> validate/topo -> compile-loop -> cache ->
// resolve -> evaluate. It holds only existing per-invocation values (Result,
// Config, loader/linker, compiled units, cache counters, canonical root, root
// debug handles) and no global state.
type modulePipelineState struct {
	ctx          context.Context
	pipelineSpan trace.Span
	cfg          Config
	src          Source
	cacheDeps    cacheDependencies
	afterLoad    []func(map[string]*loader.LoadedModule)

	result *Result

	modLoader     *loader.ModuleLoader
	modLinker     *link.ModuleLinker
	modules       map[string]*loader.LoadedModule
	sortedModules []link.ModuleID
	rootCanonical string

	compiledUnits   map[string]*CompileUnit
	moduleCache     *cacheRuntime
	workingDir      string // read once per run for the keys; see displayPath
	cacheHits       int
	cacheMisses     int
	callerEnv       bool // the caller filled in TypeEnv or InstEnv
	rootTypeChecker *types.CoreTypeChecker
	rootDebugSink   *types.VerboseDebugSink
	resolver        *link.Resolver
}

// newModulePipelineState initializes the per-call state for a module run.
func newModulePipelineState(ctx context.Context, cfg Config, src Source, cacheDeps cacheDependencies, afterLoad []func(map[string]*loader.LoadedModule)) *modulePipelineState {
	return &modulePipelineState{
		ctx:       ctx,
		cfg:       cfg,
		src:       src,
		cacheDeps: cacheDeps,
		afterLoad: afterLoad,
		result:    &Result{PhaseTimings: make(map[string]int64)},
	}
}

// startModulePipelineSpan opens the root compilation span for a module run.
func startModulePipelineSpan(ctx context.Context, src Source) (context.Context, trace.Span) {
	childCtx, span := telemetry.StartSpan(ctx, compilerTracer, "compile: "+src.Filename,
		trace.WithAttributes(
			attribute.String("file.path", src.Filename),
			attribute.Int("file.size_bytes", len(src.Code)),
		),
	)
	return childCtx, span
}

// finishModulePipelineSpan records the memory delta and ends the pipeline span.
func finishModulePipelineSpan(span trace.Span, startMem *runtime.MemStats) {
	var endMem runtime.MemStats
	runtime.ReadMemStats(&endMem)
	memoryDeltaBytes := int64(endMem.TotalAlloc - startMem.TotalAlloc)
	allocsCount := int64(endMem.Mallocs - startMem.Mallocs)
	span.SetAttributes(
		attribute.Int64("compile.memory_delta_bytes", memoryDeltaBytes),
		attribute.Int64("compile.allocs_count", allocsCount),
		attribute.Int64("compile.heap_alloc_bytes", int64(endMem.HeapAlloc)),
	)
	span.End()
}

// initEnvironments fills only the nil configuration environments, exactly as
// the pre-extraction coordinator did.
func (st *modulePipelineState) initEnvironments() {
	st.callerEnv = st.cfg.TypeEnv != nil || st.cfg.InstEnv != nil
	if st.cfg.TypeEnv == nil {
		st.cfg.TypeEnv = types.NewTypeEnvWithBuiltins()
	}
	if st.cfg.InstEnv == nil {
		st.cfg.InstEnv = types.LoadBuiltinInstances()
	}
	if st.cfg.DictReg == nil {
		st.cfg.DictReg = types.NewDictionaryRegistry()
	}
	if st.cfg.EvalEnv == nil {
		st.cfg.EvalEnv = eval.NewEnvironment()
	}
	if st.cfg.Instances == nil {
		st.cfg.Instances = make(map[string]core.DictValue)
	}
}

// run executes the ordered coordinator phases. Every early return surfaces the
// current Result, so partially-populated results are preserved on error.
func (st *modulePipelineState) run() (Result, error) {
	ctx, span := startModulePipelineSpan(st.ctx, st.src)
	st.ctx, st.pipelineSpan = ctx, span
	var startMem runtime.MemStats
	runtime.ReadMemStats(&startMem)
	defer func() { finishModulePipelineSpan(span, &startMem) }()

	st.initEnvironments()

	if err := st.loadModules(); err != nil {
		return *st.result, err
	}
	if err := st.validateAndSort(); err != nil {
		return *st.result, err
	}
	if err := st.compileAllAndFinalize(); err != nil {
		return *st.result, err
	}
	if err := st.registerResolver(); err != nil {
		return *st.result, err
	}
	if err := st.evaluateAndAssemble(); err != nil {
		return *st.result, err
	}
	return *st.result, nil
}

// loadModules sets up the loader/package resolver, loads all modules, invokes
// only the first post-load callback, and records the load phase timing.
func (st *modulePipelineState) loadModules() error {
	start := time.Now()
	_, loadSpan := telemetry.StartSpan(st.ctx, compilerTracer, "compile.load",
		trace.WithAttributes(
			attribute.String("root.module", st.src.Filename),
		),
	)

	// ModuleLoader basePath determines where relative imports ("./foo") are
	// resolved. When cfg.PackageDir is set (e.g. by the named-test harness),
	// use that dir instead of "." so sibling imports resolve correctly.
	loaderBaseDir := "."
	if st.cfg.PackageDir != "" {
		loaderBaseDir = st.cfg.PackageDir
	}
	modLoader := loader.NewModuleLoader(loaderBaseDir)
	modLoader.SetStrictSyntaxMode(st.cfg.StrictSyntaxMode)

	pkgSearchDir := packageSearchDir(st.cfg.PackageDir, loaderBaseDir, st.src.Filename)
	pkgResolver, pkgCtx, err := tryLoadPackageResolver(pkgSearchDir)
	if err != nil {
		loadErr := fmt.Errorf("package resolution setup failed: %w", err)
		loadSpan.RecordError(loadErr)
		loadSpan.SetStatus(codes.Error, "package resolution setup failed")
		loadSpan.End()
		st.pipelineSpan.RecordError(loadErr)
		return loadErr
	}
	if pkgResolver == nil {
		var selfCtx *packageContext
		pkgResolver, selfCtx = tryLoadSelfOnlyPackageResolver(pkgSearchDir)
		if selfCtx != nil {
			pkgCtx = selfCtx
		}
	}
	// This run's package, for every check after loading (ceilings, MOD010,
	// MOD013, warnings). Per run, never shared: see packageContext.
	st.cfg.pkg = pkgCtx
	if pl, ok := pkgResolver.(*pkg.PackageLoader); ok {
		st.result.PkgAssets = lockedAssetTargets(pl)
	}
	if pkgResolver == nil {
		modLoader.SetPackageResolverAbsentReason(packageResolverAbsentReason(pkgSearchDir))
	}
	if pkgResolver != nil {
		modLoader.SetPackageResolver(pkgResolver)
		if len(pkgCtx.prefixMap()) > 0 {
			modLoader.SetModulePrefixMap(pkgCtx.prefixMap())
		}
		if pkgCtx.name() != "" {
			modLoader.SetCurrentPackageName(pkgCtx.name())
		}
	}

	st.modules, err = modLoader.LoadAll([]string{st.src.Filename})
	if err != nil {
		loadErr := fmt.Errorf("module loading error: %w", err)
		loadSpan.RecordError(loadErr)
		loadSpan.SetStatus(codes.Error, "module loading failed")
		loadSpan.End()
		st.pipelineSpan.RecordError(loadErr)
		return loadErr
	}
	emitScopeWarnings(modLoader.ScopeWarnings())
	if len(st.afterLoad) > 0 && st.afterLoad[0] != nil {
		st.afterLoad[0](st.modules)
	}

	loadSpan.SetAttributes(attribute.Int("modules.count", len(st.modules)))
	loadSpan.End()
	st.result.PhaseTimings["load"] = time.Since(start).Milliseconds()
	st.modLoader = modLoader
	return nil
}

// validateAndSort runs the collision/overlap diagnostics and the topological
// sort, recording the topo phase timing.
func (st *modulePipelineState) validateAndSort() error {
	if err := detectModulePathCollisions(st.modules); err != nil {
		st.pipelineSpan.RecordError(err)
		return err
	}
	if err := detectModulePrefixOverlap(st.cfg.pkg.prefixMap(), st.cfg.pkg.name()); err != nil {
		st.pipelineSpan.RecordError(err)
		return err
	}

	if err := detectScriptImports(st.modules); err != nil {
		st.pipelineSpan.RecordError(err)
		return err
	}

	start := time.Now()
	_, topoSpan := telemetry.StartSpan(st.ctx, compilerTracer, "compile.topo_sort")

	modLinker := link.NewModuleLinker(st.modLoader)
	link.RegisterBuiltinModule(modLinker)
	st.rootCanonical = loader.CanonicalModuleID(st.src.Filename)
	sortedModules, err := modLinker.TopoSortFromRoot(st.rootCanonical, st.modules)
	if err != nil {
		topoErr := fmt.Errorf("dependency cycle: %w", err)
		topoSpan.RecordError(topoErr)
		topoSpan.SetStatus(codes.Error, "dependency cycle detected")
		topoSpan.End()
		st.pipelineSpan.RecordError(topoErr)
		return topoErr
	}

	// One module file, one identity (M1b): checked here, after the cycle check,
	// because an entry file imported back by its own closure is a second
	// identity AND a cycle, and the cycle is the error worth reading.
	if conflicts := st.modLoader.IdentityConflicts(); len(conflicts) > 0 {
		idErr := fmt.Errorf("LDR003: %s; import it by one spelling — its published path pkg/<vendor>/<name>/<module>, "+
			"its module_prefix form, or (in the root package) its path — not through a symlink or a second path to the same file",
			strings.Join(conflicts, "; "))
		topoSpan.RecordError(idErr)
		topoSpan.End()
		st.pipelineSpan.RecordError(idErr)
		return idErr
	}

	topoSpan.SetAttributes(attribute.Int("modules.sorted", len(sortedModules)))
	topoSpan.End()
	st.result.PhaseTimings["topo"] = time.Since(start).Milliseconds()
	st.modLinker = modLinker
	st.sortedModules = sortedModules
	return nil
}

// compileAllAndFinalize runs the caching compile loop for every sorted module,
// then the sorted post-compile warning detectors, ADT registration, cache save
// and summary, ending the compile span and recording its timing.
func (st *modulePipelineState) compileAllAndFinalize() error {
	var phaseLog []string
	for _, m := range st.sortedModules {
		phaseLog = append(phaseLog, string(m))
	}
	if st.cfg.TraceDefaulting {
		fmt.Printf("PHASE ORDER: ELAB+TC+IFACE: %v; EVAL: %s\n", phaseLog, st.src.Filename)
	}

	start := time.Now()
	_, compileSpan := telemetry.StartSpan(st.ctx, compilerTracer, "compile.modules",
		trace.WithAttributes(
			attribute.Int("modules.count", len(st.sortedModules)),
		),
	)

	st.compiledUnits = make(map[string]*CompileUnit)
	st.moduleCache = st.newPipelineModuleCache()
	st.workingDir = workingDir()
	defer st.finishCache()

	for _, modID := range st.sortedModules {
		unit := &CompileUnit{ID: string(modID), Surface: st.modules[string(modID)].File}
		if err := st.compileOneModule(modID, unit); err != nil {
			return err
		}
	}

	argOrderModIDs := make([]string, 0, len(st.compiledUnits))
	for modID := range st.compiledUnits {
		argOrderModIDs = append(argOrderModIDs, modID)
	}
	sort.Strings(argOrderModIDs)
	pkgName := st.cfg.pkg.name()
	for _, modID := range argOrderModIDs {
		if IsExternalDependencyModule(modID, pkgName) {
			continue
		}
		st.result.Warnings = append(st.result.Warnings, DetectArgOrderWarnings(st.compiledUnits[modID].Core)...)
		st.result.Warnings = append(st.result.Warnings, DetectTakeAfterFlatMap(st.compiledUnits[modID].Core)...)
		st.result.Warnings = append(st.result.Warnings, DetectJSONIntArm(st.compiledUnits[modID])...)
		st.result.Warnings = append(st.result.Warnings, DetectMapKeyWarnings(st.compiledUnits[modID])...)
		st.result.Warnings = append(st.result.Warnings,
			DetectStrictFallbacks(st.compiledUnits[modID].Surface, st.compiledUnits[modID].Core)...)
	}
	// Needs every unit at once: the deprecation lives in the defining module,
	// the use in another.
	st.result.Warnings = append(st.result.Warnings, DetectDeprecatedUses(st.compiledUnits, pkgName)...)
	st.result.Warnings = append(st.result.Warnings, DetectMovedImports(st.compiledUnits, pkgName)...)
	// Needs the imported modules' interfaces, restored on a cache hit too.
	st.result.Warnings = append(st.result.Warnings, DetectTypeNameWarnings(st.compiledUnits, st.modLinker.GetIface, pkgName)...)

	link.RegisterAdtModule(st.modLinker)

	compileSpan.SetAttributes(attribute.Int("modules.compiled", len(st.compiledUnits)))
	compileSpan.End()
	st.result.PhaseTimings["compile"] = time.Since(start).Milliseconds()
	return nil
}

// newPipelineModuleCache builds the per-run cache runtime unless the cache is
// disabled. The returned runtime may have a nil store after a failed init.
//
// AILANG_NO_CACHE is read HERE, not by each caller: it used to be honored only
// by `ailang run` (internal/runner), so `ailang check` and eleven other entry
// points ignored the escape hatch (M-COMPILE-CACHE-DIRTY-BUILD-KEY, #1275).
//
// Environments that the caller filled in change what a module means, and no key
// can hold them, so such a run is not cached either.
func (st *modulePipelineState) newPipelineModuleCache() *cacheRuntime {
	if st.cfg.NoCache || config.NoCache() || st.callerEnv || cachesNothing(st.cfg) {
		return nil
	}
	return newCacheRuntime(st.cacheDeps)
}

// compileOneModule compiles a single sorted module: it validates the module
// path, attempts a verified cache hit and, only if that does not serve the
// unit, falls through to a fresh single-module compile.
//
// MOD010 runs before the cache lookup: the cache key does not carry the relax
// decision, so a unit cached under --relax-modules would otherwise let a later
// strict run pass without the check (#1572).
func (st *modulePipelineState) compileOneModule(modID link.ModuleID, unit *CompileUnit) error {
	mod := st.modules[string(modID)]
	if !st.isTransientRoot(string(modID)) {
		if err := validateModulePath(mod, string(modID), &st.cfg); err != nil {
			return err
		}
	}
	// Validate before cache lookup: runner compiles can cache a module with
	// invalid rows, but a later check must still reject those rows.
	if !st.cfg.SkipTestRowValidation {
		if err := validateTestRows(mod.File); err != nil {
			return err
		}
	}
	// Before the cache lookup, so a cached module is refused too.
	if err := checkBuiltinShadow(mod.File); err != nil {
		return err
	}
	recordTypeDeclSites(st.cfg.InstEnv, modID, mod.File)
	key, cacheable := st.prepareCacheLookup(mod, string(modID))
	if cacheable && st.serveFromCache(mod, unit, key) {
		return nil
	}
	return st.compileFreshModule(mod, string(modID), unit, key)
}

// checksTestBodies reports whether modID's test blocks, properties and inline
// rows are type-checked (#2232): only for the module being checked, run or
// tested as the root. They are not part of any program, so a dependency's
// ill-typed test never fails its importers; `check` of the dependency itself
// (or `check --package`, which checks every file as a root) reports it.
//
// The test harness's own compiles (SkipTestRowValidation) skip it too: the
// harness compiles each body itself and fails that test alone.
func (st *modulePipelineState) checksTestBodies(modID string) bool {
	return !st.cfg.SkipTestRowValidation && (modID == st.rootCanonical || modID == st.src.Filename)
}

// isTransientRoot reports whether modID is the root of a TransientRoot run,
// whose file path is a harness temp copy rather than a module location.
func (st *modulePipelineState) isTransientRoot(modID string) bool {
	return st.cfg.TransientRoot && modID == st.rootCanonical
}

// compileFreshModule performs the fresh single-module compile path (MOD010
// already ran in compileOneModule): import resolution, elaboration,
// typechecking/lowering, interface construction, fresh artifact publication
// and unit registration.
func (st *modulePipelineState) compileFreshModule(mod *loader.LoadedModule, modID string, unit *CompileUnit, cacheKey string) error {
	reach := st.depClosure(modID)
	imports := resolveModuleImports(mod.File, modID, st.modLinker, st.cfg, reach)
	if len(imports.Collisions) > 0 {
		return imports.Collisions[0]
	}
	// M-V1-NOMINAL-TYPE-IDENTITY: one resolver decides which declaration every
	// bare type name of this module denotes (local first, then explicit
	// imports, prelude, direct dependencies, the import closure). It replaces
	// M-TYPE-NAME-SHADOW's name-keyed shadowing: every imported table is keyed
	// by defining module, so a local `Row` and an imported `Row` never share an
	// entry and an imported alias body can no longer be captured.
	scope := buildTypeScope(mod.File, modID, imports, st.modLinker, reach)
	// The IFC gate and the export summaries read imported types' declared
	// labels through the same scope.
	imports.IFC.Types = ifcImportedTypes(scope, st.modLinker, reach, modID, imports)

	elaborator := elaborate.NewElaboratorWithPath(modID)
	elaborator.SetTypeScope(scope)
	elaborator.SetModuleLoader(st.modLoader)
	elaborator.AddBuiltinsToGlobalEnv()
	elaborator.MergeGlobalEnv(imports.GlobalRefs)
	for ctorName, info := range imports.ImportedCtorInfos {
		elaborator.RegisterImportedConstructorAs(ctorName, info.CanonicalName, info.Module, info.TypeName, info.Arity, info.TypeParamCount)
	}
	for ctorName, cands := range imports.AmbiguousCtors {
		elaborator.MarkAmbiguousConstructor(ctorName, cands)
	}
	elaborator.SetClosureConstructors(imports.MatchUniverse) // diagnostics only

	var err error
	unit.Core, err = elaborator.ElaborateFile(mod.File)
	if err != nil {
		return err
	}
	unit.Constructors = convertConstructors(elaborator.GetConstructors())
	buildConstructorFactoryTypes(modID, unit.Constructors, imports.ExternalTypes)

	unit.importedHas = st.importedHas // #2378: which numeric variants a dependency compiled
	compileResult, err := typeCheckAndLowerModule(unit, modID, st.rootCanonical, imports, elaborator, st.cfg, st.checksTestBodies(modID))
	if err != nil {
		return withLowerTypeNote(err, mod.File)
	}

	if !IsExternalDependencyModule(string(modID), st.cfg.pkg.name()) {
		st.result.Warnings = append(st.result.Warnings, compileResult.Warnings...)
	}
	unit.MatchWarnings = compileResult.MatchWarnings

	if compileResult.TypeChecker != nil {
		st.rootTypeChecker = compileResult.TypeChecker
		st.rootDebugSink = compileResult.DebugSink
	}

	aliases := qualifiedAliasEnv(modID, imports, elaborator)
	if err := buildAndRegisterInterface(unit, modID, compileResult.ModuleTypeEnv, st.modLinker, scope, aliases, elaborator.GetDerivedEqTypes(), imports.IFC, mod.Reexports); err != nil {
		return err
	}
	if err := validateDeprecationTargets(mod.File, unit.Iface, st.modLinker.GetIface); err != nil {
		return err
	}
	if err := validateReexportCeiling(st.cfg.pkg, unit.Iface, modID); err != nil {
		return err
	}

	st.publishFreshModule(modID, cacheKey, unit)
	st.compiledUnits[modID] = unit
	return nil
}

// registerResolver registers all compiled modules with the shared resolver and
// wires the provided builtin lookup onto it.
func (st *modulePipelineState) registerResolver() error {
	resolver := st.modLinker.Resolver()
	st.resolver = resolver
	for modID, unit := range st.compiledUnits {
		resolver.RegisterCompiledModule(modID, unit)
	}
	if st.cfg.GlobalResolver != nil {
		resolver.SetBuiltinLookup(func(name string) (eval.Value, bool) {
			ref := core.GlobalRef{Module: "$builtin", Name: name}
			val, err := st.cfg.GlobalResolver.ResolveValue(ref)
			if err != nil || val == nil {
				return nil, false
			}
			return val, true
		})
	}
	return nil
}

// evaluateAndAssemble locates the root (canonical ID first, original filename
// fallback), configures the evaluator, evaluates the first declaration ONLY in
// ModeEval, and assembles the result.
func (st *modulePipelineState) evaluateAndAssemble() error {
	start := time.Now()
	rootKey := st.rootCanonical
	rootUnit := st.compiledUnits[rootKey]
	if rootUnit == nil {
		rootKey = st.src.Filename
		rootUnit = st.compiledUnits[rootKey]
		if rootUnit == nil {
			return fmt.Errorf("root module not found: %s (canonical: %s)", st.src.Filename, st.rootCanonical)
		}
	}
	st.result.RootModuleKey = rootKey

	if st.cfg.Mode == ModeEval {
		coreEval := eval.NewCoreEvaluator()
		coreEval.SetGlobalResolver(st.resolver)
		if rootUnit != nil && rootUnit.CoreTI != nil {
			coreEval.SetCoreTypeInfo(rootUnit.CoreTI)
		}
		if st.cfg.ExperimentalBinopShim && !st.cfg.RequireLowering && !st.cfg.FailOnShim {
			coreEval.SetExperimentalBinopShim(true)
		}
		if len(rootUnit.Core.Decls) > 0 {
			value, err := coreEval.Eval(rootUnit.Core.Decls[0])
			if err != nil {
				return fmt.Errorf("evaluation error: %w", err)
			}
			st.result.Value = value
		}
	}
	st.result.PhaseTimings["evaluate"] = time.Since(start).Milliseconds()

	st.result.Artifacts.AST = rootUnit.Surface
	st.result.Artifacts.Core = rootUnit.Core
	st.result.Artifacts.CoreTI = rootUnit.CoreTI
	st.result.Artifacts.MatchUniverse = rootUnit.MatchUniverse
	st.result.Interface = rootUnit.Iface

	st.result.TypeChecker = st.rootTypeChecker
	st.result.DebugSink = st.rootDebugSink
	st.result.Modules = assembleModuleResult(st.compiledUnits)
	st.result.DictReg = st.cfg.DictReg

	return nil
}

// importedHas reports whether the compiled module defines a top-level binding
// named name; known is false when the module is not compiled in this run.
func (st *modulePipelineState) importedHas(module, name string) (has, known bool, why string) {
	unit := st.compiledUnits[module]
	if unit == nil || unit.Core == nil {
		return false, false, ""
	}
	for _, d := range unit.Core.Decls {
		switch x := d.(type) {
		case *core.Let:
			if x.Name == name {
				return true, true, ""
			}
		case *core.LetRec:
			for _, b := range x.Bindings {
				if b.Name == name {
					return true, true, ""
				}
			}
		}
	}
	return false, true, unit.Core.NumVariantMissing[name]
}
