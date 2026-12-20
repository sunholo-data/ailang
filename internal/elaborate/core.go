package elaborate

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/sunholo-data/ailang/internal/ast"
	"github.com/sunholo-data/ailang/internal/builtins"
	"github.com/sunholo-data/ailang/internal/core"
	"github.com/sunholo-data/ailang/internal/loader"
	"github.com/sunholo-data/ailang/internal/types"
)

// Elaborator transforms surface AST to Core ANF
type Elaborator struct {
	typeAnnotationErr error // latched by recursive annotation conversion
	nextID            uint64
	surfaceSpans      map[uint64]ast.Pos  // Map Core IDs to surface positions
	effectAnnots      map[uint64][]string // Map Core IDs to effect annotations from AST
	freshVarNum       int                 // For generating fresh variable names
	moduleLoader      *loader.ModuleLoader
	filePath          string                      // Current file path for relative imports
	globalEnv         map[string]core.GlobalRef   // Global environment for imports (name -> GlobalRef)
	constructors      map[string]*ConstructorInfo // Available constructors (name -> info)
	// typeAliases stores type aliases for expansion during type checking
	// M-BUGFIX: Maps alias names to their underlying types (e.g., "Coord" -> {x: int, y: int})
	typeAliases map[string]types.Type
	// aliasParams stores the type-parameter names for PARAMETERIZED aliases
	// (M-XMOD-ALIAS-POLY). Maps alias name -> ordered param names
	// (e.g. "Box" -> ["a"] for `type Box[a] = {items: [a]}`). A missing entry
	// means the alias is nullary (arity 0). Kept as a sibling map so the
	// existing typeAliases[name] -> body path is unchanged.
	aliasParams map[string][]string
	// M-FIX-FLOAT-OP: Parameter type annotations from function declarations
	// Maps Lambda NodeID -> parameter types (preserves float annotations through elaboration)
	paramTypeAnnots map[uint64][]types.Type
	// M-FIX-FLOAT-OP: Return type annotations from function declarations
	// Maps Lambda NodeID -> return type (ensures PI() -> float is actually float)
	returnTypeAnnots map[uint64]types.Type
	// literalLambdas: Lambda NodeIDs of function literals (`func(x: T) -> R {…}`,
	// `func(x: T) => e`) whose annotations were recorded (#2238). The checker
	// enforces a literal's parameter annotations as equalities, the way it
	// enforces a let annotation, rather than seeding the parameter's type.
	literalLambdas map[uint64]bool
	// M-TYPE-LIST-ELEMENT-SOUNDNESS: let-binding type annotations.
	// Maps the resulting core.Let NodeID -> the annotated type, so that
	// `let xs: [string] = [42]` actually constrains inference (otherwise the
	// annotation was silently dropped and the int element leaked through).
	letTypeAnnots map[uint64]types.Type
	// M-CAPABILITY-BUDGETS: Full effect annotations with budgets
	// Maps Lambda NodeID -> full effect annotations (preserves @limit=N through elaboration)
	effectAnnotsFull map[uint64][]ast.EffectAnnotation
	// M-DX19: Types that derive Eq automatically
	// Tracks ADT/record types with `deriving (Eq)` clause
	derivedEqTypes map[string]bool
	// M-EQ-DERIVE-CONTAINERS: field types of each derived-Eq type, so the
	// pipeline can require Eq of every field (lazily initialized)
	derivedEqFields map[string][]DerivedEqField
	// scope is the stack of local-binder frames open at the current
	// normalization point (scope.go, #1467).
	scope []map[string]bool
	// typeScope resolves a bare type name to its defining module
	// (M-V1-NOMINAL-TYPE-IDENTITY §4.3). The module pipeline installs one built
	// from the module's imports (SetTypeScope); otherwise ElaborateFile builds a
	// local one from the file's own declarations (type_scope.go).
	typeScope *types.TypeScope
	// typeScopeImports: typeScope was installed by the pipeline (SetTypeScope)
	// and so binds the module's imports, not only its own declarations.
	typeScopeImports bool
	// newtypeADTs: local single-constructor ADTs wrapping a record that are
	// registered as aliases for field access (M-STREAM-DX/M4); they must stay
	// nominal everywhere else.
	newtypeADTs map[string]bool
	// ambiguousCtors: auto-imported constructor names two or more modules
	// offer (ambiguous_ctor.go).
	ambiguousCtors map[string][]types.CtorCandidate
	// closureCtors: every constructor the module's import closure declares,
	// for diagnostics only (SetClosureConstructors).
	closureCtors    map[string][]types.CtorCandidate
	closureUniverse types.MatchUniverse
	// checkBodies: the test-only bodies of the last ElaborateFile (#2232,
	// check_bodies.go), type-checked by the module pipeline, never compiled.
	checkBodies []CheckBody
	// M-V1-RIGID-SIGNATURES (#2273, rigid_sig.go): the open signature scopes
	// (written type-variable name -> unique name), the rigid variables of each
	// declaration's lambda, and how often each unique base name was issued.
	sigTyvars   []sigTyvarScope
	sigOcc      []map[ast.Pos]bool // per open signature: its own type-variable positions
	rigidNested map[string]ast.Pos // rigid name -> first body annotation that names it
	rigidSigs   map[uint64]*types.RigidSig
	rigidIssued map[string]int
}

// DerivedEqField is one field a `deriving (Eq)` declaration needs Eq for.
type DerivedEqField struct {
	Where string     // e.g. "field 1 of constructor Handler", "field x"
	Type  types.Type // the field's declared type
}

// ConstructorInfo holds information about an available constructor
type ConstructorInfo struct {
	TypeName       string       // The ADT type name (e.g., "Option")
	Module         string       // The ADT's defining module (M-V1-NOMINAL-TYPE-IDENTITY)
	CtorName       string       // Constructor name (e.g., "Some")
	Arity          int          // Number of fields
	IsImported     bool         // Whether this constructor is imported
	TypeParamCount int          // M-TAPP-FIX: Number of type parameters (e.g., Option[a] = 1)
	TypeParamNames []string     // M-POLY-ADT: Type parameter names (e.g., ["a"] for Result[a])
	FieldTypes     []types.Type // M-POLY-ADT: Actual field types from AST (e.g., [string] for Err(string))
}

// NewElaborator creates a new elaborator
func NewElaborator() *Elaborator {
	return &Elaborator{
		nextID:           1,
		surfaceSpans:     make(map[uint64]ast.Pos),
		effectAnnots:     make(map[uint64][]string),
		effectAnnotsFull: make(map[uint64][]ast.EffectAnnotation), // M-CAPABILITY-BUDGETS
		freshVarNum:      0,
		globalEnv:        make(map[string]core.GlobalRef),
		constructors:     make(map[string]*ConstructorInfo),
		typeAliases:      make(map[string]types.Type),   // M-BUGFIX: Initialize type aliases
		paramTypeAnnots:  make(map[uint64][]types.Type), // M-FIX-FLOAT-OP: Initialize param annotations
		returnTypeAnnots: make(map[uint64]types.Type),   // M-FIX-FLOAT-OP: Initialize return annotations
		letTypeAnnots:    make(map[uint64]types.Type),   // M-TYPE-LIST-ELEMENT-SOUNDNESS: let annotations
		derivedEqTypes:   make(map[string]bool),         // M-DX19: Initialize derived Eq types
	}
}

// NewElaboratorWithPath creates a new elaborator with file path for imports
func NewElaboratorWithPath(filePath string) *Elaborator {
	dir := filepath.Dir(filePath)
	return &Elaborator{
		nextID:           1,
		surfaceSpans:     make(map[uint64]ast.Pos),
		effectAnnots:     make(map[uint64][]string),
		effectAnnotsFull: make(map[uint64][]ast.EffectAnnotation), // M-CAPABILITY-BUDGETS
		freshVarNum:      0,
		moduleLoader:     loader.NewModuleLoader(dir),
		filePath:         filePath,
		globalEnv:        make(map[string]core.GlobalRef),
		constructors:     make(map[string]*ConstructorInfo),
		typeAliases:      make(map[string]types.Type),   // M-BUGFIX: Initialize type aliases
		paramTypeAnnots:  make(map[uint64][]types.Type), // M-FIX-FLOAT-OP: Initialize param annotations
		returnTypeAnnots: make(map[uint64]types.Type),   // M-FIX-FLOAT-OP: Initialize return annotations
		letTypeAnnots:    make(map[uint64]types.Type),   // M-TYPE-LIST-ELEMENT-SOUNDNESS: let annotations
		derivedEqTypes:   make(map[string]bool),         // M-DX19: Initialize derived Eq types
	}
}

// SetGlobalEnv sets the global environment for import resolution
// WARNING: This REPLACES the entire globalEnv map. If you've already called
// AddBuiltinsToGlobalEnv(), use MergeGlobalEnv() instead to avoid losing builtins.
func (e *Elaborator) SetGlobalEnv(env map[string]core.GlobalRef) {
	e.globalEnv = env
}

// MergeGlobalEnv adds entries to the existing global environment
// Use this after AddBuiltinsToGlobalEnv() to preserve builtin references
// while adding import aliases and direct symbol imports.
func (e *Elaborator) MergeGlobalEnv(env map[string]core.GlobalRef) {
	for name, ref := range env {
		e.globalEnv[name] = ref
	}
}

// ShadowGlobal removes name from the global environment, so the name
// elaborates as a plain Var and resolves through the enclosing runtime
// environment. The REPL uses it for names a session has bound (a top-level
// `let`, an imported export): those live in the session environment, outside
// any scope the elaborator sees. Each top-level input is the body of the
// session's earlier lets, so a session binding shadows a builtin of the same
// name as a local `let` does inside one expression (and as the prompt did
// before it bound builtins).
func (e *Elaborator) ShadowGlobal(name string) {
	delete(e.globalEnv, name)
}

// SetModuleLoader sets the module loader for import resolution
func (e *Elaborator) SetModuleLoader(ml *loader.ModuleLoader) {
	e.moduleLoader = ml
}

// AddBuiltinsToGlobalEnv adds all builtin functions to the global environment
func (e *Elaborator) AddBuiltinsToGlobalEnv() {
	// Add all registered builtins to global environment
	// Use AllSpecs() to get the complete set of builtins, not just the limited Registry
	// This ensures builtins like _string_intToStr, _clock_now, etc. are properly elaborated
	// as VarGlobal references instead of Var (which would fail at runtime with "undefined variable")
	for name := range builtins.AllSpecs() {
		e.globalEnv[name] = core.GlobalRef{
			Module: "$builtin",
			Name:   name,
		}
	}
}

// RegisterConstructor adds a constructor to the elaborator's constructor map
// M-TAPP-FIX: Added typeParamCount to track ADT type parameters
// M-POLY-ADT: For backward compatibility, calls RegisterConstructorWithFields with nil fieldTypes
func (e *Elaborator) RegisterConstructor(typeName, ctorName string, arity int, isImported bool, typeParamCount int) {
	e.RegisterConstructorWithFields(typeName, ctorName, arity, isImported, typeParamCount, nil, nil)
}

// RegisterConstructorWithFields adds a constructor with actual field types
// M-POLY-ADT: Stores field types to correctly build constructor type schemes
// This fixes the bug where Err(string) in Result[a] was incorrectly typed as ∀a. a -> Result[a]
func (e *Elaborator) RegisterConstructorWithFields(typeName, ctorName string, arity int, isImported bool, typeParamCount int, typeParamNames []string, fieldTypes []types.Type) {
	delete(e.ambiguousCtors, ctorName) // a declared constructor is not ambiguous
	e.constructors[ctorName] = &ConstructorInfo{
		TypeName:       typeName,
		Module:         e.ModuleID(),
		CtorName:       ctorName,
		Arity:          arity,
		IsImported:     isImported,
		TypeParamCount: typeParamCount,
		TypeParamNames: typeParamNames,
		FieldTypes:     fieldTypes,
	}
}

// RegisterImportedConstructorAs registers an imported constructor under the
// name it is bound to in this module. For `import M (None as Nada)` the key is
// "Nada" while CtorName stays "None", so patterns and expressions written with
// the alias elaborate to the canonical constructor (#1478). Unaliased imports
// pass key == canonical.
//
// module is the ADT's defining module (M-V1-NOMINAL-TYPE-IDENTITY).
func (e *Elaborator) RegisterImportedConstructorAs(key, canonical, module, typeName string, arity, typeParamCount int) {
	if canonical == "" {
		canonical = key
	}
	// Only the bound key is written: the canonical name may belong to a
	// different, same-named constructor imported from another module (the
	// clash an alias exists to avoid), and must not be overwritten.
	e.constructors[key] = &ConstructorInfo{
		TypeName:       typeName,
		Module:         module,
		CtorName:       canonical,
		Arity:          arity,
		IsImported:     true,
		TypeParamCount: typeParamCount,
	}
}

// GetConstructors returns all constructors defined in this module (not imported)
func (e *Elaborator) GetConstructors() map[string]*ConstructorInfo {
	localConstructors := make(map[string]*ConstructorInfo)
	for name, info := range e.constructors {
		if !info.IsImported {
			localConstructors[name] = info
		}
	}
	return localConstructors
}

// RegisterTypeAlias registers a type alias for expansion during type checking
// M-BUGFIX: This allows `type Coord = {x: int, y: int}` to work with ADT variants
// M-TYPENAME-NESTED-PROPAGATION: Set TypeName on TRecord so unification can propagate it
func (e *Elaborator) RegisterTypeAlias(name string, target types.Type) {
	if e.typeAliases == nil {
		e.typeAliases = make(map[string]types.Type)
	}
	// M-TYPENAME-NESTED-PROPAGATION / SOUND-1: If target is a TRecord, set its
	// (TypeModule, TypeName) so nominal identity is preserved through unification.
	if rec, ok := target.(*types.TRecord); ok {
		if rec.TypeName == "" {
			rec.TypeName = name
		}
		if rec.TypeModule == "" {
			rec.TypeModule = e.ModuleID()
		}
	}
	e.typeAliases[name] = target
}

// GetTypeAliases returns all type aliases registered during elaboration
// M-BUGFIX: Used to pass aliases to the type checker for expansion during unification
func (e *Elaborator) GetTypeAliases() map[string]types.Type {
	return e.typeAliases
}

// RegisterTypeAliasParams records the ordered type-parameter names for a
// parameterized alias (M-XMOD-ALIAS-POLY). A nil/empty list is not stored
// (a missing entry naturally means "nullary alias").
func (e *Elaborator) RegisterTypeAliasParams(name string, params []string) {
	if len(params) == 0 {
		return
	}
	if e.aliasParams == nil {
		e.aliasParams = make(map[string][]string)
	}
	e.aliasParams[name] = params
}

// GetTypeAliasParams returns the parameter names for all parameterized aliases
// registered during elaboration (M-XMOD-ALIAS-POLY).
func (e *Elaborator) GetTypeAliasParams() map[string][]string {
	return e.aliasParams
}

// GetEffectAnnotation returns the effect annotation for a Core node ID
func (e *Elaborator) GetEffectAnnotation(nodeID uint64) []string {
	return e.effectAnnots[nodeID]
}

// GetEffectAnnotationsFull returns all full effect annotations (Lambda NodeID -> full annotations)
// M-CAPABILITY-BUDGETS: Used to pass budget annotations from func declarations to type checker
func (e *Elaborator) GetEffectAnnotationsFull() map[uint64][]ast.EffectAnnotation {
	return e.effectAnnotsFull
}

// GetParamTypeAnnotations returns all parameter type annotations (Lambda NodeID -> param types)
// M-FIX-FLOAT-OP: Used to pass float annotations from func declarations to type checker
func (e *Elaborator) GetParamTypeAnnotations() map[uint64][]types.Type {
	return e.paramTypeAnnots
}

// GetReturnTypeAnnotations returns all return type annotations (Lambda NodeID -> return type)
// M-FIX-FLOAT-OP: Used to ensure PI() -> float actually returns float
func (e *Elaborator) GetReturnTypeAnnotations() map[uint64]types.Type {
	return e.returnTypeAnnots
}

// GetLiteralLambdas returns the Lambda NodeIDs of annotated function literals
// (#2238); the type checker enforces their parameter annotations as equalities.
func (e *Elaborator) GetLiteralLambdas() map[uint64]bool {
	return e.literalLambdas
}

// GetLetTypeAnnotations returns all let-binding type annotations (Let NodeID -> annotated type)
// M-TYPE-LIST-ELEMENT-SOUNDNESS: Used so `let xs: [string] = [42]` is actually
// checked instead of having its annotation silently dropped during elaboration.
func (e *Elaborator) GetLetTypeAnnotations() map[uint64]types.Type {
	return e.letTypeAnnots
}

// annotateLet records the annotation of the core.Let node letID for the type
// checker. A nil annotation records nothing; an annotation that cannot be
// converted latched its error in astTypeToInternalType (#2372).
func (e *Elaborator) annotateLet(letID uint64, t ast.Type) {
	if t == nil {
		return
	}
	if annot := e.astTypeToInternalType(t); annot != nil {
		e.letTypeAnnots[letID] = annot
	}
}

// annotateRecBinding records the annotation of a letrec binding, keyed by its
// bound value (types.RecBindingAnnotKey): one letrec may bind several names.
func (e *Elaborator) annotateRecBinding(value core.CoreExpr, t ast.Type) {
	if value != nil {
		e.annotateLet(types.RecBindingAnnotKey(value.ID()), t)
	}
}

// GetDerivedEqTypes returns all types that have `deriving (Eq)` clause
// M-DX19: Used to register Eq instances for derived types in the type checker
func (e *Elaborator) GetDerivedEqTypes() []string {
	result := make([]string, 0, len(e.derivedEqTypes))
	for typeName := range e.derivedEqTypes {
		result = append(result, typeName)
	}
	return result
}

// GetDerivedEqFields returns the field types of every `deriving (Eq)` type.
// M-EQ-DERIVE-CONTAINERS: a derived type has Eq iff every field does.
func (e *Elaborator) GetDerivedEqFields() map[string][]DerivedEqField {
	return e.derivedEqFields
}

// recordDerivedEqField notes a field that a `deriving (Eq)` type needs Eq for.
func (e *Elaborator) recordDerivedEqField(typeName, where string, t types.Type) {
	if t == nil {
		return
	}
	if e.derivedEqFields == nil {
		e.derivedEqFields = make(map[string][]DerivedEqField)
	}
	e.derivedEqFields[typeName] = append(e.derivedEqFields[typeName], DerivedEqField{Where: where, Type: t})
}

// GetSurfaceSpan retrieves the original surface span for a Core node ID
func (e *Elaborator) GetSurfaceSpan(nodeID uint64) (ast.Pos, bool) {
	span, ok := e.surfaceSpans[nodeID]
	return span, ok
}

// Helper types and functions

type binding struct {
	Name  string
	Value core.CoreExpr
	node  *core.Let // existing unshared $tmp Let node to relink in wrapWithBindings
}

// makeNode creates a new CoreNode with unique ID
func (e *Elaborator) makeNode(pos ast.Pos) core.CoreNode {
	id := e.nextID
	e.nextID++
	e.surfaceSpans[id] = pos
	return core.CoreNode{
		NodeID:   id,
		CoreSpan: pos,
		OrigSpan: pos,
	}
}

// elaboratorTempPrefix starts every name freshVar makes. Source identifiers
// cannot contain `$`, so a name with this prefix is never one the program wrote.
const elaboratorTempPrefix = "$tmp"

// freshVar generates a fresh variable name
func (e *Elaborator) freshVar() string {
	e.freshVarNum++
	return fmt.Sprintf("%s%d", elaboratorTempPrefix, e.freshVarNum)
}

// isElaboratorTemp reports whether name was made by freshVar.
func isElaboratorTemp(name string) bool {
	return strings.HasPrefix(name, elaboratorTempPrefix)
}

// normalizeToAtomic ensures expression is atomic, introducing let bindings if needed
func (e *Elaborator) normalizeToAtomic(expr ast.Expr) (core.CoreExpr, []binding, error) {
	normalized, err := e.normalize(expr)
	if err != nil {
		return nil, nil, err
	}

	if core.IsAtomic(normalized) {
		return normalized, nil, nil
	}

	// ANF completion: if the normalized expression is a Let, extract the inner bindings.
	// This handles deeply nested records where normalize() returns a Let chain.
	// We need to flatten this so our new binding doesn't have a Let as its value.
	innerBindings, flattenedValue := extractLetBindings(normalized)

	// Need to bind the (now flattened) non-atomic expression
	freshName := e.freshVar()
	bind := binding{Name: freshName, Value: flattenedValue}
	varRef := &core.Var{
		CoreNode: e.makeNode(expr.Position()),
		Name:     freshName,
	}

	// Prepend inner bindings to our new binding
	allBindings := append(innerBindings, bind)

	return varRef, allBindings, nil
}

// normalizeToAtomicChain is the zero-slice counterpart to normalizeToAtomic for
// binary operators: it returns an atomic expression plus the head and tail of
// any unshared elaborator-temporary Let chain that must wrap it (#2361).
func (e *Elaborator) normalizeToAtomicChain(expr ast.Expr) (core.CoreExpr, *core.Let, *core.Let, error) {
	normalized, err := e.normalize(expr)
	if err != nil {
		return nil, nil, nil, err
	}
	if core.IsAtomic(normalized) {
		return normalized, nil, nil, nil
	}
	head, tail, flattenedValue := extractLetChain(normalized)
	freshName := e.freshVar()
	last := &core.Let{
		CoreNode: e.makeNode(flattenedValue.Span()),
		Name:     freshName,
		Value:    flattenedValue,
	}
	if head == nil {
		head, tail = last, last
	} else {
		tail.Body = last
		tail = last
	}
	varRef := &core.Var{
		CoreNode: e.makeNode(expr.Position()),
		Name:     freshName,
	}
	return varRef, head, tail, nil
}

// extractLetChain detaches the leading elaborator-temporary Let chain without
// allocating a slice (#2361). Returns (head, tail, rest); head/tail are nil
// when expr does not start with an elaborator temporary Let.
func extractLetChain(expr core.CoreExpr) (head, tail *core.Let, rest core.CoreExpr) {
	current := expr
	for {
		letExpr, ok := current.(*core.Let)
		if !ok || !isElaboratorTemp(letExpr.Name) {
			return head, tail, current
		}
		if head == nil {
			head = letExpr
		}
		tail = letExpr
		current = letExpr.Body
	}
}

func appendLetChains(h1, t1, h2, t2 *core.Let, body core.CoreExpr) core.CoreExpr {
	if h2 != nil {
		t2.Body = body
		body = h2
	}
	if h1 != nil {
		t1.Body = body
		body = h1
	}
	return body
}

// wrapWithBindings wraps expression with let bindings
func (e *Elaborator) wrapWithBindings(expr core.CoreExpr, bindings []binding) core.CoreExpr {
	result := expr
	// Apply bindings in reverse order (innermost first)
	for i := len(bindings) - 1; i >= 0; i-- {
		bind := bindings[i]
		if bind.node != nil {
			bind.node.Body = result
			result = bind.node
			continue
		}
		result = &core.Let{
			CoreNode: e.makeNode(bind.Value.Span()),
			Name:     bind.Name,
			Value:    bind.Value,
			Body:     result,
		}
	}
	return result
}

// extractLetBindings extracts the leading Let bindings of an expression that
// ANF completion may move outward, so the caller can bind them before the
// enclosing expression instead of nesting a Let in a let RHS.
//
// For input: Let $tmp1 = e1 in Let $tmp2 = e2 in body
// Returns:   ([{$tmp1,e1}, {$tmp2,e2}], body)
//
// Only elaborator temporaries move ($tmpN, unique per elaborator: no source
// name can be captured by them, nor can they capture one). Extraction stops
// at the first binder the program named: moving `let r = 2` out of
// `add({ let r = 2; r * 10 }, r)` put the sibling read of r inside its scope,
// a wrong answer on every engine (#2388). That Let stays nested and becomes
// the value of the caller's binding; the evaluator, the type checker and the
// VM lowering all accept a Let there (block statements always produced it).
//
// The returned bindings are in correct order: outermost Let first.
// This function does NOT descend into lambda bodies, LetRec, or other subexpressions.
func extractLetBindings(expr core.CoreExpr) ([]binding, core.CoreExpr) {
	var bindings []binding

	current := expr
	for {
		letExpr, ok := current.(*core.Let)
		if !ok || !isElaboratorTemp(letExpr.Name) {
			// Not a Let, or a binder the program named: the rest stays nested.
			break
		}

		// Extract this binding
		bindings = append(bindings, binding{
			Name:  letExpr.Name,
			Value: letExpr.Value,
			node:  letExpr,
		})

		// Continue with the body
		current = letExpr.Body
	}

	return bindings, current
}
