// Package types implements Hindley-Milner type inference for AILANG's Core AST.
//
// # CoreTypeInfo Contract (M-DX4)
//
// CoreTypeInfo (CoreTI) is a mapping from Core NodeID to inferred Type. It is the
// source of truth for type-guided code generation during lowering.
//
// **Contract**:
//   - CoreTI is TOTAL for all Core nodes after type checking completes
//   - Types may be type variables (TVar) before specialization/monomorphization
//   - Lowering of overloaded operators requires non-TVar heads (concrete types)
//   - If a Core node has no CoreTI entry, that is a COMPILER BUG
//
// **Phase Requirements**:
//   - Pre-monomorphization: CoreTI may contain TVars for polymorphic code (VALID)
//   - Post-monomorphization: Specialized bodies should have concrete types
//   - Post-VarResolution (v0.3.18+): Monomorphic Var nodes get concrete types
//   - Lowering phase: Operators need concrete heads; TVars trigger fallback
//
// **Validation**:
//   - ValidateCoreTypeInfo (internal/pipeline) checks 100% coverage before lowering
//   - Validation accepts TVars as valid (checks presence, not concreteness)
//   - Use --debug-compile flag to see telemetry of CoreTI hits/misses during lowering
//
// **Why TVars Remain After Type Inference (v0.3.18)**:
//
// After Hindley-Milner unification and ApplySubstitution, some Var nodes may still
// have TVars in CoreTI. This happens because:
//
//  1. Let-bound variables: The substitution tracks Let bindings but doesn't always
//     resolve Var references to their binding's concrete type
//  2. Polymorphic preservation: Lambda parameters intentionally keep TVars until
//     call-site specialization (M-POLY-B)
//
// The VarResolver (internal/pipeline/resolve_vars.go) is a WORKAROUND that propagates
// monomorphic types from Let bindings to Var usages. It only propagates concrete types
// (Int, Float, String, Bool, List) and preserves polymorphism for lambda params.
//
// **Future (M-POLY-B, v0.4.1+)**: Var-bound polymorphic lambdas will be re-elaborated
// after monomorphization, which will naturally resolve all operator types in specialized
// bodies. The VarResolver is a pragmatic bridge until then.
//
// **Debug**:
//   - ailang debug ast <file> --show-types --compact: Inspect CoreTI for a file
//   - ailang run --debug-compile <file>: See lowering telemetry (CoreTI coverage)
//   - Look for "Var type resolution complete" in debug output
//
// See: design_docs/planned/v0_3_18/M-DX4-SPRINT-PLAN.md
package types

import (
	"fmt"
	"strings"

	"github.com/sunholo-data/ailang/internal/ast"
	"github.com/sunholo-data/ailang/internal/config"
	"github.com/sunholo-data/ailang/internal/core"
	"github.com/sunholo-data/ailang/internal/typedast"
)

// CoreTypeChecker type checks Core AST and produces TypedAST
type CoreTypeChecker struct {
	instanceEnv         *InstanceEnv      // Type class instances
	defaultingConfig    *DefaultingConfig // Numeric defaulting configuration
	debugMode           bool              // Enable debug output
	useRecordsV2        bool              // Emit TRecord2 instead of TRecord (AILANG_RECORDS_V2)
	errors              []error
	resolvedConstraints map[uint64]*ResolvedConstraint    // NodeID → resolved constraint
	globalTypes         map[string]*Scheme                // Global types for imports (module.name -> Scheme)
	instantiations      []Instantiation                   // Track polymorphic instantiations for debugging
	trackInstantiations bool                              // Whether to track instantiations
	varCounter          int                               // Counter for generating fresh variable names
	inferFreshCounter   int                               // M-TVAR-COLLISION-FIX: Persistent counter for InferenceContext freshCounter (prevents TVar name collisions across InferWithConstraints calls)
	effectAnnots        map[uint64][]string               // Effect annotations from elaboration (NodeID → effects)
	effectAnnotsFull    map[uint64][]ast.EffectAnnotation // M-CAPABILITY-BUDGETS: Full effect annotations with budgets
	// declaredLambdaEffects records the ORIGINAL source-declared effect row of
	// each explicitly-annotated lambda (keyed by lambda NodeID), captured before
	// inference overwrites the CoreTI effect row with resolved effects. Read by
	// the effect validator to enforce closed inline-lambda annotations against
	// their body effects. M-EFFECT-ROW-SHOW-INTERP (#386).
	declaredLambdaEffects map[uint64]*Row
	applicationEffects    map[uint64]ApplicationEffects
	returnTypeAnnots      map[uint64]Type            // Return type annotations from elaboration (Lambda NodeID → return type)
	CoreTI                CoreTypeInfo               // Core NodeID → inferred types (principal types for lowering)
	constructorTypes      map[string]string          // M-DX25.4: Constructor name → ADT type name (e.g., "Up" → "Direction")
	diagnosticCtorTypes   map[string]string          // M-MATCH-XCHECK-ERROR-QUALITY: transitively-known Constructor → ADT (diagnostics ONLY, never in scope)
	adtTypeParams         map[string]int             // M-TAPP-FIX: ADT NominalKey → number of type params (e.g., "std/option::Option" → 1)
	ctorADTModule         map[string]string          // constructor → its ADT's defining module (typechecker_nominal.go)
	newtypes              map[string]bool            // aliasEnv keys that are newtype ADTs (typechecker_nominal.go)
	ambiguousCtors        map[string][]CtorCandidate // constructors two imports offer (ambiguous_ctor.go)
	// aliasEnv maps type alias names to their underlying types
	// M-BUGFIX: Used for alias expansion during unification
	aliasEnv map[string]Type
	// aliasParams: parameterized-alias name -> ordered param names (M-XMOD-ALIAS-POLY);
	// missing = nullary. Passed to the Unifier so `Box[int]` instantiates its body.
	aliasParams   map[string][]string
	aliasCaptures map[string]string // M-TYPE-NAME-SHADOW (alias_capture.go)
	// M-FIX-FLOAT-OP: Lambda NodeID -> parameter annotations (keeps float annotations through elaboration)
	paramTypeAnnots map[uint64][]Type
	literalLambdas  map[uint64]bool // #2238: function literals, annotations enforced as equalities
	// M-TYPE-LIST-ELEMENT-SOUNDNESS: core.Let NodeID -> annotation, so `let xs: [string] = [42]` is checked
	letTypeAnnots map[uint64]Type
	matchState                  // M-V1-MATCH-EXHAUSTIVENESS state (match_exhaustiveness.go)
	predicateRoot core.CoreExpr // #2248: InferPredicate's root, which must type as bool
	rigidState                  // M-V1-RIGID-SIGNATURES (#2273) state (rigid_sig.go)
	holeState                   // M-AI-PREFERRED-LANGUAGE M3 typed holes (typechecker_holes.go)
	DebugSink     TypeDebugSink // M-DX11: debug sink for type inference events
	// M-PERF-DOCPARSE: Deferred CoreTI substitution — applied once via FinalizeSubstitutions().
	pendingCoreTISub Substitution
	// M-TYPECHECK-NO-AUTO-UNWRAP-RESULT (v0.20.0): when set, downgrades the
	// new RecordAccessOnTaggedUnionError to a non-fatal warning so existing
	// programs can compile during the migration window. Removed in v0.21.0.
	allowUnsafeFieldAccess bool
	// M-TYPECHECK-NO-AUTO-UNWRAP-RESULT (v0.20.0): deferred record-access
	// checks. Populated during inference (when receiver is still a TVar
	// because of let-generalization / instantiation), drained by
	// VerifyTaggedUnionFieldAccesses after FinalizeSubstitutions runs and
	// CoreTI carries resolved types. This is the gate that catches the
	// motoko_ext_compaction_ai 0.1.3 bug shape (`let r = step(); r.field`)
	// — early gates in inferRecordAccess can't catch it because the
	// receiver type isn't resolved yet at constraint-emission time.
	deferredFieldAccesses []deferredFieldAccess
	// moduleFuncNames is the set of module-level function names declared in the
	// current module (populated from the surface AST before the decl loop). Used
	// ONLY by inferVar to enrich the "undefined variable: X" message when X is a
	// genuine module-level function that the resolver failed to bind in a given
	// syntactic position — the interim truth-telling diagnostic for #327
	// (record-update-local-resolution). Retired when the real fix ships.
	moduleFuncNames     map[string]bool
	moduleMode          // moduleDeclMode, notDeclRoot: typechecker_module_mode.go
	numericVariantState // #2378: numeric_variants.go
}

// deferredFieldAccess records a single `expr.field` site for post-
// inference verification. Recorded by inferRecordAccess, drained by
// VerifyTaggedUnionFieldAccesses.
type deferredFieldAccess struct {
	receiverID uint64 // CoreTI key for the receiver expression's resolved type
	field      string // field name being accessed
	position   string // source position (for the error message)
}

// SetAllowUnsafeFieldAccess toggles the migration flag for the
// M-TYPECHECK-NO-AUTO-UNWRAP-RESULT gate. When true, the type-checker
// permits .field access on multi-constructor ADT receivers (the pre-
// v0.20.0 behavior). Intended for one-version migration grace.
func (tc *CoreTypeChecker) SetAllowUnsafeFieldAccess(allow bool) {
	tc.allowUnsafeFieldAccess = allow
}

// Instantiation records a polymorphic type instantiation for debugging
type Instantiation struct {
	Location     string   // File position "line:col"
	VarName      string   // Variable name
	FreshVars    []string // Fresh type variables generated
	Instantiated Type     // The instantiated monotype
}

// DumpInstantiations returns a JSON-serializable map of instantiations
func (tc *CoreTypeChecker) DumpInstantiations() map[string]interface{} {
	if !tc.trackInstantiations {
		return nil
	}

	result := make(map[string]interface{})
	result["instantiations"] = make([]map[string]interface{}, 0, len(tc.instantiations))

	for _, inst := range tc.instantiations {
		entry := map[string]interface{}{
			"location": inst.Location,
			"var":      inst.VarName,
			"fresh":    inst.FreshVars,
			"type":     inst.Instantiated.String(),
		}
		result["instantiations"] = append(result["instantiations"].([]map[string]interface{}), entry)
	}

	return result
}

// EnableInstantiationTracking turns on tracking of polymorphic instantiations
func (tc *CoreTypeChecker) EnableInstantiationTracking() {
	tc.trackInstantiations = true
	tc.instantiations = make([]Instantiation, 0)
}

// ResolvedConstraint records a resolved class constraint at a specific node
// This is used by the elaborator to insert dictionary passing
type ResolvedConstraint struct {
	NodeID    uint64 // Core node ID where constraint was resolved
	ClassName string // "Num", "Eq", "Ord", etc.
	Type      Type   // Normalized ground type (Int, Float, etc.)
	Method    string // Method name for operators: "add", "eq", "lt", etc.
}

// NewCoreTypeChecker creates a new Core type checker
func NewCoreTypeChecker() *CoreTypeChecker {
	var instanceEnv *InstanceEnv

	// Auto-import std/prelude instances unless explicitly disabled
	if config.NoPrelude() {
		// Explicit mode: start with empty environment
		instanceEnv = NewInstanceEnv()
	} else {
		// Default mode: pre-load Eq, Ord, Num, Show instances
		// This eliminates the need for "import std/prelude (Ord, Eq)"
		instanceEnv = LoadBuiltinInstances()
	}

	// Set up default types for numeric literals
	instanceEnv.SetDefault("Num", &TCon{Name: "int"})
	instanceEnv.SetDefault("Fractional", &TCon{Name: "float"})

	// Check environment flag for records v2
	useRecordsV2 := config.RecordsV2()

	return &CoreTypeChecker{
		instanceEnv:         instanceEnv,
		defaultingConfig:    NewDefaultingConfig(), // Standard defaulting config
		debugMode:           false,
		useRecordsV2:        useRecordsV2,
		errors:              []error{},
		resolvedConstraints: make(map[uint64]*ResolvedConstraint),
		globalTypes:         make(map[string]*Scheme),
		effectAnnots:        make(map[uint64][]string),
		effectAnnotsFull:    make(map[uint64][]ast.EffectAnnotation), // M-CAPABILITY-BUDGETS
		returnTypeAnnots:    make(map[uint64]Type),
		CoreTI:              NewCoreTypeInfo(),
		constructorTypes:    make(map[string]string),
		adtTypeParams:       make(map[string]int),      // M-TAPP-FIX: Initialize ADT type params
		aliasEnv:            make(map[string]Type),     // M-BUGFIX: Initialize alias environment
		aliasParams:         make(map[string][]string), // M-XMOD-ALIAS-POLY: Initialize alias params
		paramTypeAnnots:     make(map[uint64][]Type),   // M-FIX-FLOAT-OP: Initialize param annotations
		letTypeAnnots:       make(map[uint64]Type),     // M-TYPE-LIST-ELEMENT-SOUNDNESS: let annotations
		DebugSink:           NoOpDebugSink{},           // M-DX11: Default to no-op (zero overhead)
	}
}

// NewCoreTypeCheckerWithInstances creates a type checker with preloaded instances
func NewCoreTypeCheckerWithInstances(instances *InstanceEnv) *CoreTypeChecker {
	// Check environment flag for records v2
	useRecordsV2 := config.RecordsV2()

	return &CoreTypeChecker{
		instanceEnv:         instances,
		defaultingConfig:    NewDefaultingConfig(),
		debugMode:           false,
		useRecordsV2:        useRecordsV2,
		errors:              []error{},
		resolvedConstraints: make(map[uint64]*ResolvedConstraint),
		globalTypes:         make(map[string]*Scheme),
		effectAnnots:        make(map[uint64][]string),
		effectAnnotsFull:    make(map[uint64][]ast.EffectAnnotation), // M-CAPABILITY-BUDGETS
		returnTypeAnnots:    make(map[uint64]Type),
		CoreTI:              NewCoreTypeInfo(),
		constructorTypes:    make(map[string]string),
		adtTypeParams:       make(map[string]int),      // M-TAPP-FIX: Initialize ADT type params
		aliasEnv:            make(map[string]Type),     // M-BUGFIX: Initialize alias environment
		aliasParams:         make(map[string][]string), // M-XMOD-ALIAS-POLY: Initialize alias params
		paramTypeAnnots:     make(map[uint64][]Type),   // M-FIX-FLOAT-OP: Initialize param annotations
		letTypeAnnots:       make(map[uint64]Type),     // M-TYPE-LIST-ELEMENT-SOUNDNESS: let annotations
		DebugSink:           NoOpDebugSink{},           // M-DX11: Default to no-op (zero overhead)
	}
}

// SetDebugSink sets the debug sink for type inference events.
// Pass a VerboseDebugSink to collect events for later formatting.
func (tc *CoreTypeChecker) SetDebugSink(sink TypeDebugSink) {
	if sink == nil {
		tc.DebugSink = NoOpDebugSink{}
	} else {
		tc.DebugSink = sink
	}
}

// RegisterTypeAlias registers a type alias for expansion during unification
// M-BUGFIX: This allows `type Coord = {x: int, y: int}` to work with ADT variants (name: NominalKey).
func (tc *CoreTypeChecker) RegisterTypeAlias(name string, target Type) {
	if tc.aliasEnv == nil {
		tc.aliasEnv = make(map[string]Type)
	}
	tc.aliasEnv[name] = target
}

// GetAliasEnv returns the type alias environment for use in unification
// M-BUGFIX: Used to create UnifierWithAliases
func (tc *CoreTypeChecker) GetAliasEnv() map[string]Type {
	return tc.aliasEnv
}

// RegisterTypeAliasParams records the type-parameter names for a parameterized
// alias (M-XMOD-ALIAS-POLY), so the unifier can instantiate applied uses
// (`Box[int]`). Empty params are ignored (a missing entry means nullary).
func (tc *CoreTypeChecker) RegisterTypeAliasParams(name string, params []string) {
	if len(params) == 0 {
		return
	}
	if tc.aliasParams == nil {
		tc.aliasParams = make(map[string][]string)
	}
	tc.aliasParams[name] = params
}

// GetAliasParams returns the parameterized-alias param env (M-XMOD-ALIAS-POLY).
func (tc *CoreTypeChecker) GetAliasParams() map[string][]string {
	return tc.aliasParams
}

// SetGlobalTypes sets the global types for import resolution
func (tc *CoreTypeChecker) SetGlobalTypes(types map[string]*Scheme) {
	tc.globalTypes = types
}

// SetGlobalType sets a single global type scheme
func (tc *CoreTypeChecker) SetGlobalType(key string, scheme *Scheme) {
	if tc.globalTypes == nil {
		tc.globalTypes = make(map[string]*Scheme)
	}
	tc.globalTypes[key] = scheme
}

// SetConstructorTypes sets the constructor → ADT type mappings.
// M-DX25.4: Used to infer correct types for pattern matching on ADTs.
func (tc *CoreTypeChecker) SetConstructorTypes(ctors map[string]string) {
	tc.constructorTypes = ctors
}

// SetDiagnosticConstructorTypes sets a diagnostic-only constructor → ADT map.
//
// M-MATCH-XCHECK-ERROR-QUALITY: this registry is sourced from ALL transitively-
// loaded module interfaces (not just direct imports), and is used ONLY to
// enumerate an ADT's constructors in error messages (see lookupADTConstructors).
// It is deliberately kept separate from constructorTypes so it NEVER brings
// constructors into scope — a user who hasn't imported std/option still cannot
// call Some(x); we merely name Some/None in the "did you mean" suggestion when
// the scrutinee's ADT is known only transitively.
func (tc *CoreTypeChecker) SetDiagnosticConstructorTypes(ctors map[string]string) {
	tc.diagnosticCtorTypes = ctors
}

// RegisterConstructorType registers a single constructor → ADT type mapping.
// M-DX25.4: Used to infer correct types for pattern matching on ADTs.
func (tc *CoreTypeChecker) RegisterConstructorType(ctorName, typeName string) {
	if tc.constructorTypes == nil {
		tc.constructorTypes = make(map[string]string)
	}
	tc.constructorTypes[ctorName] = typeName
}

// lookupADTConstructors returns the list of constructor names registered
// for the given ADT type name. Reverses the constructorTypes map. Returns
// nil if the ADT name isn't known.
//
// M-MATCH-ADT-XCHECK (v0.18.10): used by NewMatchForeignConstructorError
// to enumerate the valid constructors of both the scrutinee's ADT and the
// foreign constructor's ADT in the error message.
func (tc *CoreTypeChecker) lookupADTConstructors(adtName string) []string {
	var out []string
	for ctor, adt := range tc.constructorTypes {
		if adt == adtName {
			out = append(out, ctor)
		}
	}
	// M-MATCH-XCHECK-ERROR-QUALITY: the primary map only holds directly-imported
	// + local constructors. When the scrutinee's ADT is known only transitively
	// (e.g. std/json returns Option but the user imported only std/result), fall
	// back to the diagnostic registry so the suggestion list isn't empty. Only
	// used when the primary scan found nothing for this ADT — direct/local
	// constructors always win.
	if len(out) == 0 {
		for ctor, adt := range tc.diagnosticCtorTypes {
			if adt == adtName {
				out = append(out, ctor)
			}
		}
	}
	return out
}

// SetADTTypeParams sets ADT NominalKey(module, name) → number of type parameters.
// M-TAPP-FIX: Used to generate proper TApp types in pattern matching.
func (tc *CoreTypeChecker) SetADTTypeParams(params map[string]int) {
	tc.adtTypeParams = params
}

// RegisterADTTypeParams registers a single ADT → type param count mapping.
// M-TAPP-FIX: Used to generate proper TApp types in pattern matching.
func (tc *CoreTypeChecker) RegisterADTTypeParams(typeName string, paramCount int) {
	if tc.adtTypeParams == nil {
		tc.adtTypeParams = make(map[string]int)
	}
	tc.adtTypeParams[typeName] = paramCount
}

// SetDebugMode enables debug output for defaulting traces
func (tc *CoreTypeChecker) SetDebugMode(debug bool) {
	tc.debugMode = debug
}

// EnableTraceDefaulting enables defaulting trace output
func (tc *CoreTypeChecker) EnableTraceDefaulting(enable bool) {
	tc.debugMode = enable
}

// SetDefaultingConfig sets a custom defaulting configuration
func (tc *CoreTypeChecker) SetDefaultingConfig(config *DefaultingConfig) {
	tc.defaultingConfig = config
}

// SetEffectAnnotations sets effect annotations from elaboration
func (tc *CoreTypeChecker) SetEffectAnnotations(annots map[uint64][]string) {
	tc.effectAnnots = annots
}

// SetEffectAnnotationsFull sets full effect annotations with budgets from elaboration
// M-CAPABILITY-BUDGETS: This preserves @limit=N budget annotations through elaboration
func (tc *CoreTypeChecker) SetEffectAnnotationsFull(annots map[uint64][]ast.EffectAnnotation) {
	tc.effectAnnotsFull = annots
}

// SetParamTypeAnnotations sets parameter type annotations from elaboration
// M-FIX-FLOAT-OP: This preserves float parameter annotations through elaboration
func (tc *CoreTypeChecker) SetParamTypeAnnotations(annots map[uint64][]Type) {
	tc.paramTypeAnnots = annots
}

// SetReturnTypeAnnotations sets return type annotations from elaboration
// M-FIX-FLOAT-OP: This ensures PI() -> float ACTUALLY constrains inference to return float
func (tc *CoreTypeChecker) SetReturnTypeAnnotations(annots map[uint64]Type) {
	tc.returnTypeAnnots = annots
}

// RecBindingAnnotKey is the let-annotation key of a letrec binding whose
// bound value has node ID valueID (`letrec f: T = v`, #2372). A letrec may
// bind several names, so its annotations are keyed by value, in a key space
// (top bit set) disjoint from the core.Let node IDs a let annotation uses: a
// value that is itself an annotated let keeps its own annotation.
func RecBindingAnnotKey(valueID uint64) uint64 { return valueID | 1<<63 }

// SetLetTypeAnnotations sets let-binding type annotations from elaboration
// M-TYPE-LIST-ELEMENT-SOUNDNESS: ensures `let xs: [string] = [42]` is type-checked
// instead of having its annotation silently dropped during elaboration.
func (tc *CoreTypeChecker) SetLetTypeAnnotations(annots map[uint64]Type) {
	tc.letTypeAnnots = annots
}

// InferWithConstraints infers type with constraints for a Core expression
// Returns: typed expression, updated env, qualified type, constraints, error
func (tc *CoreTypeChecker) inferWithConstraints(expr core.CoreExpr, env *TypeEnv) (typedast.TypedNode, *TypeEnv, Type, []Constraint, error) {
	// M-BUGFIX: Create unifier with alias environment for type alias expansion
	var unifier *Unifier
	if len(tc.aliasEnv) > 0 || len(tc.aliasCaptures) > 0 {
		// M-XMOD-ALIAS-POLY: param env so applied aliases (`Box[int]`) instantiate.
		unifier = NewUnifierWithAliasesAndParams(tc.aliasEnv, tc.aliasParams)
		unifier.SetAliasCaptures(tc.aliasCaptures)
		unifier.SetNewtypes(tc.newtypes)
	} else {
		unifier = NewUnifier()
	}

	// Create inference context
	ctx := &InferenceContext{
		env:                  env,
		unifier:              unifier,
		constraints:          []TypeConstraint{},
		freshCounter:         tc.inferFreshCounter, // M-TVAR-COLLISION-FIX: Use persistent counter to avoid TVar name collisions across declarations
		path:                 []string{},
		qualifiedConstraints: []ClassConstraint{},
		debugSink:            tc.DebugSink, // M-DX11: Wire provenance tracking
		// M-TYPE-LIST-SOUND round 3 + M-EQ-DERIVE-CONTAINERS: generalization
		// withholds only vars bound inside this decl (see InferenceContext).
		baseEnvFreeVars: tc.baseFor(expr, env).ownedVars().types, // memoised, never modified
		baseEnv:         tc.baseFor(expr, env),                   // #2297: a clause's base is below its parameters
		declRoot:        tc.declRootFor(expr),                    // nil for an InferBody body
	}
	// M-DX11-PHASE2: Wire debugSink to Unifier for OnSubstitute events
	unifier.SetDebugSink(tc.DebugSink)
	unifier.work = tc.newDeclWork(expr.Span()) // #2329: work bounded by size
	// M-TYPECHECK-NO-AUTO-UNWRAP-RESULT (v0.20.0): wire the constructor →
	// ADT-name registry so the unifier can produce the prescriptive
	// match-discipline error when a tagged-union ADT fails to unify with
	// TRecordOpen. nil-safe: SetConstructorTypes(nil) just disables the
	// gate (legacy generic error message).
	if !tc.allowUnsafeFieldAccess {
		unifier.SetConstructorTypes(tc.constructorTypes)
	}

	// Infer type (returns updated env); a predicate root must type as bool (#2248)
	typedNode, updatedEnv, err := tc.inferCore(ctx, expr)
	if err != nil {
		return nil, nil, nil, nil, tc.explainNumericFailure(ctx, err) // #2378
	}
	tc.constrainPredicateRoot(ctx, expr, typedNode)
	inferredType := typedNode.GetType()

	// Apply substitution if we have one
	var finalType Type
	if typ, ok := inferredType.(Type); ok {
		finalType = typ
	} else {
		finalType = &TCon{Name: "Unknown"}
	}

	sub, unsolved, err := tc.solveDeclConstraintsRigid(ctx) // solve (+ #2273's InferWithRigid check), then default
	if err != nil {
		return nil, nil, nil, nil, tc.explainNumericFailure(ctx, err) // #2378
	}

	// Apply defaulting to unsolved constraints
	defaultingSub, defaultedType, defaultedConstraints, err := tc.defaultAmbiguitiesTopLevel(finalType, unsolved)
	if err != nil {
		return nil, nil, nil, nil, fmt.Errorf("defaulting failed: %w", err)
	}
	tc.markDefaulted(sub, defaultingSub, unsolved) // #2273: the nodes defaulting pins in a generic body
	if len(defaultingSub) > 0 {
		sub = composeSubstitutions(defaultingSub, sub)
		finalType = defaultedType
		unsolved = defaultedConstraints
	}

	// M-TVAR-COLLISION-FIX: the next declaration starts from a unique counter (no TVar name collisions).
	tc.inferFreshCounter = ctx.freshCounter

	// M-DX4 FIX: Apply FULL substitution (unification + defaulting) to CoreTypeInfo
	// This ensures CoreTI has concrete types (Int, Float, etc.) instead of type variables.
	// Must apply the composed substitution to resolve chains (e.g., α37 → α38 → Float).
	sub = ctx.closeOpenedLambdaTails(sub) // #1958 F-B
	tc.applyApplicationSubstitution(sub)
	tc.guardDeclarationSizes(expr, tc.declNodes) // #2308/#2329: before anything walks them

	// Apply final substitution to typed node
	typedNode = tc.applySubstitutionToTyped(sub, typedNode)

	// Resolve ground constraints
	ground, nonGround, err := tc.partitionAndReduce(unsolved)
	if err != nil {
		return nil, updatedEnv, nil, nil, err
	}
	if err := tc.resolveGroundConstraints(ground, expr); err != nil {
		return nil, updatedEnv, nil, nil, tc.explainNumericFailure(ctx, err) // #2378
	}

	// Fill in operator methods
	tc.FillOperatorMethods(expr)

	// Convert ClassConstraints to Constraints for return value
	constraints := make([]Constraint, len(nonGround))
	for i, cc := range nonGround {
		constraints[i] = Constraint{
			Class: cc.Class,
			Type:  cc.Type,
		}
	}

	// Return with updated env, constraints and defaulted type
	return typedNode, updatedEnv, finalType, constraints, nil
}

// GetResolvedConstraints returns the map of resolved constraints
// Used by the elaborator for dictionary passing transformation
func (tc *CoreTypeChecker) GetResolvedConstraints() map[uint64]*ResolvedConstraint {
	// CRITICAL: Final groundness check before export to elaborator
	for nodeID, rc := range tc.resolvedConstraints {
		if !isGround(rc.Type) {
			panic(fmt.Sprintf("CRITICAL BUG: exporting non-ground ResolvedConstraint[%d] with type %s - this should never happen after defaulting", nodeID, rc.Type))
		}
	}
	return tc.resolvedConstraints
}

// CheckCoreProgram type checks a Core program and produces TypedAST
func (tc *CoreTypeChecker) CheckCoreProgram(prog *core.Program) (*typedast.TypedProgram, error) {
	typed := &typedast.TypedProgram{
		Decls: make([]typedast.TypedNode, 0),
	}

	// Create global environment with builtins
	globalEnv := NewTypeEnvWithBuiltins()

	for _, decl := range prog.Decls {
		typedNode, env, err := tc.CheckCoreExpr(decl, globalEnv)
		if err != nil {
			tc.errors = append(tc.errors, err)
			continue
		}
		typed.Decls = append(typed.Decls, typedNode)
		globalEnv = env // Update environment with new bindings
	}

	// Report all errors
	if len(tc.errors) > 0 {
		return nil, tc.formatErrors()
	}

	return typed, nil
}

// CheckCoreExpr type checks a Core expression (exported for testing)
func (tc *CoreTypeChecker) checkCoreExpr(expr core.CoreExpr, env *TypeEnv) (typedast.TypedNode, *TypeEnv, error) {
	ctx := NewInferenceContext()
	ctx.env = env
	ctx.freshCounter = tc.inferFreshCounter // M-TVAR-COLLISION-FIX: Use persistent counter
	ctx.SetDebugSink(tc.DebugSink)          // M-DX11: Wire provenance tracking
	// M-TYPE-LIST-SOUND round 3: see InferWithConstraints for rationale.
	ctx.baseEnvFreeVars = env.ownedVars().types // memoised, never modified
	ctx.baseEnv = env

	// Infer type and effects
	typedNode, newEnv, err := tc.inferCore(ctx, expr)
	if err != nil {
		return nil, env, err
	}

	// Solve type equality constraints first
	sub, unsolved, err := ctx.solveDeclConstraints()
	if err != nil {
		return nil, env, err
	}

	if tc.debugMode {
		fmt.Printf("[debug] Unification substitution: %v\n", sub)
		fmt.Printf("[debug] Unsolved after unification: ")
		for _, c := range unsolved {
			fmt.Printf("%s[%s] ", c.Class, c.Type)
		}
		fmt.Println()
	}

	// CRITICAL: Apply defaulting at top-level/REPL generalization boundary
	// This happens AFTER unification, BEFORE constraint partitioning
	if tc.debugMode {
		fmt.Printf("[debug] Unsolved constraints before defaulting: %d\n", len(unsolved))
		for _, c := range unsolved {
			fmt.Printf("  - %s[%s]\n", c.Class, c.Type)
		}
	}

	// Apply spec-compliant defaulting at this generalization boundary
	// For top-level expressions, also default non-ambiguous numeric literals
	exprType := typedNode.GetType().(Type)
	defaultingSub, _, defaultedConstraints, err := tc.defaultAmbiguitiesTopLevel(exprType, unsolved)
	if err != nil {
		return nil, newEnv, fmt.Errorf("defaulting failed: %w", err)
	}

	// Apply defaulting substitution everywhere if any defaults were applied
	if len(defaultingSub) > 0 {
		// Compose with existing substitution
		sub = composeSubstitutions(defaultingSub, sub)

		// Use defaulted values (constraints are already substituted by defaultAmbiguities)
		// exprType = defaultedType // Not used after this point
		unsolved = defaultedConstraints

		if tc.debugMode {
			fmt.Printf("[debug] Applied defaulting substitution: %v\n", defaultingSub)
			fmt.Printf("[debug] Defaulted constraints: ")
			for _, c := range defaultedConstraints {
				fmt.Printf("%s[%s] ", c.Class, c.Type)
			}
			fmt.Println()
		}
	} else if tc.debugMode {
		fmt.Println("[debug] No defaulting applied")
	}

	// M-TVAR-COLLISION-FIX: Save freshCounter back for CheckCoreExpr path
	tc.inferFreshCounter = ctx.freshCounter

	// M-DX4 FIX V2: Apply FULL substitution (unification + defaulting) to CoreTypeInfo
	// Must be AFTER composition so we have the complete substitution with chains resolved
	sub = ctx.closeOpenedLambdaTails(sub) // #1958 F-B
	tc.applyApplicationSubstitution(sub)

	// Apply the complete substitution (unification + defaulting) to the typed node
	typedNode = tc.applySubstitutionToTyped(sub, typedNode)

	// Partition (constraints from defaulting are already substituted; don't re-apply)
	ground, nonGround, err := tc.partitionAndReduce(unsolved)
	if err != nil {
		return nil, env, err
	}

	// Resolve ground constraints using instance environment
	if err := tc.resolveGroundConstraints(ground, expr); err != nil {
		return nil, env, err
	}

	// Non-ground constraints become part of qualified type schemes
	// (will be handled during generalization)
	if len(nonGround) > 0 {
		// Store for later use in type scheme
		ctx.qualifiedConstraints = nonGround
	}

	// Apply substitution to typed node
	typedNode = tc.applySubstitutionToTyped(sub, typedNode)

	// Fill in operator methods for resolved constraints
	tc.FillOperatorMethods(expr)

	return typedNode, newEnv, nil
}

// inferCore performs type inference on Core expressions
func (tc *CoreTypeChecker) inferCore(ctx *InferenceContext, expr core.CoreExpr) (typedast.TypedNode, *TypeEnv, error) {
	// M-WASM-TYPECHECK-LIMITS: depth-budget guard. No-op on native; on WASM
	// this aborts with a structured WasmTypeCheckerDepthExceededError when
	// recursion exceeds wasmInferDepthBudget — preventing the silent
	// browser-freeze failure mode (see design_docs/planned/v0_22_0/
	// m-wasm-typecheck-limits.md). The native stub in
	// typechecker_wasm_depth_native.go compiles to nothing.
	if err := tc.wasmDepthEnter(ctx); err != nil {
		return nil, ctx.env, err
	}
	defer tc.wasmDepthExit(ctx)

	var typedNode typedast.TypedNode
	var env *TypeEnv
	var err error

	switch e := expr.(type) {
	case *core.Lit:
		typedNode, env, err = tc.inferLit(ctx, e)

	case *core.Var:
		typedNode, env, err = tc.inferVar(ctx, e)

	case *core.VarGlobal:
		typedNode, env, err = tc.inferVarGlobal(ctx, e)

	case *core.Lambda:
		typedNode, env, err = tc.inferLambda(ctx, e)

	case *core.Let:
		typedNode, env, err = tc.inferLet(ctx, e)

	case *core.LetRec:
		typedNode, env, err = tc.inferLetRec(ctx, e)

	case *core.App:
		typedNode, env, err = tc.inferApp(ctx, e)

	case *core.If:
		typedNode, env, err = tc.inferIf(ctx, e)

	case *core.BinOp:
		typedNode, env, err = tc.inferBinOp(ctx, e)

	case *core.UnOp:
		typedNode, env, err = tc.inferUnOp(ctx, e)

	case *core.Record:
		typedNode, env, err = tc.inferRecord(ctx, e)

	case *core.RecordAccess:
		typedNode, env, err = tc.inferRecordAccess(ctx, e)

	case *core.RecordUpdate:
		typedNode, env, err = tc.inferRecordUpdate(ctx, e)

	case *core.List:
		typedNode, env, err = tc.inferList(ctx, e)

	case *core.Array:
		typedNode, env, err = tc.inferArray(ctx, e)

	case *core.Tuple:
		typedNode, env, err = tc.inferTuple(ctx, e)

	case *core.Match:
		typedNode, env, err = tc.inferMatch(ctx, e)

	case *core.Intrinsic:
		typedNode, env, err = tc.inferIntrinsic(ctx, e)

	default: // core.Forall (#2248), else an inference error
		typedNode, env, err = tc.inferCoreOther(ctx, expr)
	}

	// If inference succeeded, store the type in CoreTI for operator lowering
	if err == nil && typedNode != nil && expr != nil {
		// Get the inferred type from the typed node
		if inferredType, ok := typedNode.GetType().(Type); ok {
			// Store mapping: Core NodeID → Type (principal type after inference)
			tc.setCoreTI(expr.ID(), inferredType)
		}
	}

	return typedNode, env, err
}

// formatErrors formats all collected errors
func (tc *CoreTypeChecker) formatErrors() error {
	if len(tc.errors) == 0 {
		return nil
	}

	// Format errors with diagnostics
	var messages []string
	for _, err := range tc.errors {
		messages = append(messages, err.Error())
	}

	return fmt.Errorf("Type checking failed:\n%s", strings.Join(messages, "\n"))
}
