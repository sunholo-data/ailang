package types

import (
	"fmt"
	"time"

	"github.com/sunholo-data/ailang/internal/ast"
	"github.com/sunholo-data/ailang/internal/core"
)

// InferenceContext maintains state during type inference
type InferenceContext struct {
	env                  *TypeEnv
	unifier              *Unifier
	constraints          []TypeConstraint
	freshCounter         int
	path                 []string          // For error reporting
	qualifiedConstraints []ClassConstraint // Non-ground constraints for qualified types
	TypeInfo             TypeInfo          // Maps Surface AST expressions to their inferred types (principal types)
	expectedType         *Type             // Expected type from context (e.g., function return type in tail position)
	debugSink            TypeDebugSink     // M-DX11: Debug sink for provenance tracking
	// M-WASM-TYPECHECK-LIMITS (v0.22.x): wall-clock deadline for inferCore.
	// On CLI this is unused (helpers in typechecker_wasm_depth_native.go are
	// no-ops). On WASM the helpers in typechecker_wasm_depth_wasm.go set this
	// on the first inferCore entry and check it on every subsequent entry —
	// when exceeded we emit a structured WasmTypeCheckerBudgetExceededError
	// instead of letting the browser hang silently for 80+ seconds before
	// the JS engine throws stack overflow. Catches both true stack overflow
	// and pathologically slow analysis (e.g. quadratic isTaggedUnion).
	wasmDeadline  time.Time //nolint:unused // WASM type-checker wall-clock budget (M-WASM-TYPECHECK-LIMITS); guard not yet wired in all paths
	currentModule string    //nolint:unused // populated by callers for inclusion in the budget-exceeded error
	// baseEnvFreeVars is a snapshot of the free type variables of the
	// environment at the START of this declaration's inference (the module /
	// REPL / contract env). Used by generalizeWithConstraints to apply the HM
	// generalization side-condition PRECISELY: only type vars introduced by
	// binders *inside* this declaration (e.g. an enclosing lambda's parameter)
	// must be withheld from generalization, NOT the spurious "free" rigid
	// type-parameter names (a, b, k, v, …) that other module bindings leak into
	// the shared env. The set of vars to withhold is therefore
	// freeVars(currentEnv) \ baseEnvFreeVars. nil => restriction disabled
	// (legacy generalize-everything behavior). See M-TYPE-LIST-SOUND round 3.
	baseEnvFreeVars map[string]bool
	// baseEnv is the declaration's base env itself. The name subtraction above
	// cannot withhold a declaration's own type parameter when it shares a name
	// with a leaked one (the user's `a` vs a leaked `a`), so generalization
	// also withholds every var free in the bindings pushed ABOVE baseEnv
	// (M-EQ-DERIVE-CONTAINERS: `func pick[a](x: a, y: a) { [x] == [y] }`).
	baseEnv *TypeEnv
	// declRoot is the expression this inference was started on. In module
	// declaration mode (CoreTypeChecker.SetModuleDeclarationMode) it is a
	// module-level binding (`func` → LetRec, top-level `let` → Let), which
	// keeps full generalization; see literalWithhold.
	declRoot core.CoreExpr
	// unionFrames, selfTypes, and selfLambdas resolve effect-union operands
	// inside a lambda (#1958 F-A1/F-A2); see typechecker_effect_union.go.
	unionFrames []*unionFrame
	selfTypes   []Type
	selfLambdas map[uint64]int
	// singleValues: let-bound bindings kept at one numeric type for all their
	// uses (numeric_diagnostics.go, #2378).
	singleValues []singleValueNote
	// rigidGroup: the binding names of the let-rec group being inferred, for
	// the TC_RIGID_001 culprit search (rigid_sig.go).
	rigidGroup map[string]bool
	// openedLambdaTails are fresh tails given to unannotated closed lambda rows
	// (#1958 F-B); see typechecker_lambda_open.go.
	openedLambdaTails map[string]bool
	// openedSchemeRows maps a local scheme to its quantified RowVars that came
	// from openedLambdaTails so each instantiation tracks its fresh tail (#2404).
	openedSchemeRows map[*Scheme]map[string]bool
	// writtenRowOwners tracks effect-row variables written in lambda parameter
	// annotations so closeOpenedLambdaTails never silently closes them (#2404, #2521).
	writtenRowOwners map[string]bool
	// literalEffectTails are unowned, non-parameter effect-row tails declared on
	// inline function literals (#2324, #2544, M-EFFECT-CALLBACK-TAIL-OWNERSHIP).
	literalEffectTails map[string]bool
	// pendingCtorVars: variables an open constructor choice depends on, as of
	// the last SolveConstraints; withheld from let-generalisation (ambiguous_ctor.go).
	pendingCtorVars map[string]bool
	// pendingAccesses: the field accesses still undecided after the last
	// SolveConstraints; a let that generalises over one carries it in its
	// scheme (field_access_deferred.go). settleFieldAccesses makes a solve
	// settle the undecided accesses as record accesses (the declaration).
	pendingAccesses     []*fieldAccess
	settleFieldAccesses bool
	// ctorNotes record where an ambiguous constructor shaped inference (a let
	// kept monomorphic, a pattern read by its arity), so a later unification
	// failure can name it as the cause (ambiguous_ctor_cause.go).
	ctorNotes []*ctorNote
	// derivedEqs are the indices in constraints of equalities a resolved
	// choice added (a diagnostic dry run re-derives them).
	derivedEqs []int
	// M-TYPECHECK-ANNOTATED-SCC-BUDGET: incremental SolveConstraints cache.
	// constraints is append-only, so equalities and decided deferred constraints
	// in constraints[:solvedIdx] are folded into solvedSub once and extended
	// incrementally on subsequent SolveConstraints calls.
	solvedSub        Substitution
	solvedIdx        int
	solvedPending    []*fieldAccess
	classIndices     []int             // indices into constraints that are ClassConstraint
	classScanIdx     int               // next constraints index to scan for classIndices
	solvedClassAll   []ClassConstraint // incrementally substituted ClassConstraints in appearance order (#2903)
	solvedActivePos  []int             // positions in solvedClassAll that still contain a type/row variable (#2903)
	varChainKeys     []string          // keys in solvedSub whose RHS is still a TVar/TVar2 (#2903)
	varChainSeen     map[string]bool   // membership set for varChainKeys (#2903)
	lastTVarWrites   uint64            // unifier.tvarWrites snapshot after last path compression (#2903)
	unsolvedClassBuf []ClassConstraint // scratch buffer reused across SolveConstraints calls (#2361)
	// Incremental indexes for O(1) deferred ctor resolution, numeric operator
	// class lookup, and per-declaration type-size checking (#2903).
	ctorChoices        []TypeConstraint
	ctorScanIdx        int
	numericScanIdx     int
	qualNumericScanIdx int
	floatEqTVar        map[string]bool
	floatEqTVar2       map[string]bool
	fractionalTVar     map[string]bool
	fractionalTVar2    map[string]bool
	fractionalOther    []Type
	declTypeSizer      *typeSizer
	// extraSub holds disjoint substitutions produced by isolated child contexts
	// (e.g., split fully-annotated LetRec bindings) so the enclosing declaration
	// applies them to CoreTI and applicationEffects once at finalization.
	extraSub Substitution
}

// TypeConstraint represents a constraint to be solved (TypeEq, RowEq,
// ClassConstraint, or a deferred constructor choice, ambiguous_ctor.go)
type TypeConstraint interface {
	constraint()
	String() string
}

// TypeEq represents a type equality constraint
type TypeEq struct {
	Left  Type
	Right Type
	Path  []string // Source location path
	// callee names the applied function of an application constraint, so a
	// failure can be explained in terms of it (effect_argument_hint.go).
	callee *appCallee
}

func (c TypeEq) constraint()    {}
func (c TypeEq) String() string { return fmt.Sprintf("%s ~ %s", c.Left, c.Right) }

// RowEq represents a row equality constraint
type RowEq struct {
	Left  *Row
	Right *Row
	Path  []string
}

func (c RowEq) constraint()    {}
func (c RowEq) String() string { return fmt.Sprintf("%s ~ %s", c.Left, c.Right) }

// ClassConstraint represents a type class constraint
type ClassConstraint struct {
	Class  string
	Type   Type
	Path   []string
	NodeID uint64 // NodeID of the Core expression that generated this constraint
	// IntLiteral marks the Num constraint an integer literal emits. A type
	// variable carrying one is never let-generalized (see
	// literalConstrainedVars): the runtime has no fromInt dispatch, so a
	// polymorphic literal would evaluate to an Int at every instantiation.
	IntLiteral bool
	// PolyNumeric marks the Num constraint re-emitted at a use of a binding
	// with numeric variants (numeric_variants.go) at a variable whose int body
	// is wrong at float (a literal there). A let-bound lambda carrying one is
	// copied per use; any other let is kept monomorphic, as for a literal.
	PolyNumeric bool
}

func (c ClassConstraint) constraint()    {}
func (c ClassConstraint) String() string { return fmt.Sprintf("%s[%s]", c.Class, c.Type) }

// NewInferenceContext creates a new inference context
func NewInferenceContext() *InferenceContext {
	return &InferenceContext{
		env:          NewTypeEnv(),
		unifier:      NewUnifier(),
		constraints:  []TypeConstraint{},
		freshCounter: 0,
		path:         []string{},
		TypeInfo:     NewTypeInfo(),
		debugSink:    NoOpDebugSink{}, // M-DX11: Default to no-op (zero overhead)
	}
}

// SetDebugSink sets the debug sink for provenance tracking.
// This should be called before type inference begins.
// M-DX11-PHASE2: Also wires the sink to the Unifier for OnSubstitute events.
func (ctx *InferenceContext) SetDebugSink(sink TypeDebugSink) {
	if sink == nil {
		ctx.debugSink = NoOpDebugSink{}
	} else {
		ctx.debugSink = sink
	}
	// M-DX11-PHASE2: Wire to Unifier for OnSubstitute events
	ctx.unifier.SetDebugSink(ctx.debugSink)
}

// SetEnv sets the type environment for the inference context
func (ctx *InferenceContext) SetEnv(env *TypeEnv) {
	ctx.env = env
}

// withExpectedType creates a shallow copy of the context with an expected type set.
// This is used to thread expected types through tail-position expressions in functions.
func (ctx *InferenceContext) withExpectedType(t Type) *InferenceContext {
	newCtx := *ctx // Shallow copy
	newCtx.expectedType = &t
	return &newCtx
}

// Infer performs type inference on an expression
func (ctx *InferenceContext) Infer(expr ast.Expr) (Type, *Row, error) {
	switch e := expr.(type) {
	case *ast.Literal:
		switch e.Kind {
		case ast.IntLit:
			return TInt, EmptyEffectRow(), nil
		case ast.FloatLit:
			return TFloat, EmptyEffectRow(), nil
		case ast.StringLit:
			return TString, EmptyEffectRow(), nil
		case ast.BoolLit:
			return TBool, EmptyEffectRow(), nil
		case ast.UnitLit:
			return TUnit, EmptyEffectRow(), nil
		default:
			return nil, nil, fmt.Errorf("unknown literal kind: %v", e.Kind)
		}

	case *ast.Identifier:
		typ, err := ctx.env.Lookup(e.Name)
		if err != nil {
			return nil, nil, fmt.Errorf("undefined variable: %s%s%s", e.Name, importHint(e.Name), builtinHint(e.Name))
		}
		// Instantiate if it's a scheme
		if scheme, ok := typ.(*Scheme); ok {
			instType := scheme.Instantiate(ctx.freshType)
			return instType, EmptyEffectRow(), nil
		}
		if t, ok := typ.(Type); ok {
			return t, EmptyEffectRow(), nil
		}
		return nil, nil, fmt.Errorf("invalid type in environment: %T", typ)

	case *ast.Lambda:
		// Fresh type variables for parameters
		paramTypes := make([]Type, len(e.Params))
		for i, param := range e.Params {
			paramType := ctx.freshTypeVar()
			paramTypes[i] = paramType

			// Bind parameter in environment
			ctx.env = ctx.env.Extend(param.Name, paramType)
		}

		// Infer body type and effects
		bodyType, bodyEffects, err := ctx.Infer(e.Body)
		if err != nil {
			return nil, nil, err
		}

		// Check for linear capture violations
		if err := ctx.checkLinearCapture(e, paramTypes); err != nil {
			return nil, nil, err
		}

		// Lambda itself is pure, but carries latent effects
		return &TFunc2{
			Params:    paramTypes,
			EffectRow: bodyEffects,
			Return:    bodyType,
		}, EmptyEffectRow(), nil

	case *ast.FuncCall:
		// Infer function type and effects
		fnType, fnEffects, err := ctx.Infer(e.Func)
		if err != nil {
			return nil, nil, err
		}

		// Infer argument types and collect effects
		argTypes := make([]Type, len(e.Args))
		allEffects := []*Row{fnEffects}

		for i, arg := range e.Args {
			argType, argEffects, err := ctx.Infer(arg)
			if err != nil {
				return nil, nil, err
			}
			argTypes[i] = argType
			allEffects = append(allEffects, argEffects)
		}

		// Create fresh result type and effect row
		resultType := ctx.freshTypeVar()
		resultEffects := ctx.applicationEffectRow(fnType)

		// Generate function type constraint
		expectedFnType := &TFunc2{
			ImplicitEffectContract: true,
			Params:                 argTypes,
			EffectRow:              resultEffects,
			Return:                 resultType,
		}

		ctx.addConstraint(TypeEq{
			Left:  fnType,
			Right: expectedFnType,
			Path:  ctx.path,
		})

		// Union all effects (function eval + args + function's latent effects)
		totalEffects := UnionEffects(allEffects...)
		totalEffects = UnionEffects(totalEffects, resultEffects)

		return resultType, totalEffects, nil

	case *ast.Let:
		// Infer binding type and effects
		bindType, bindEffects, err := ctx.Infer(e.Value)
		if err != nil {
			return nil, nil, err
		}

		// Value restriction: only generalize if RHS is a syntactic value
		if isValue(e.Value) {
			// Generalize free variables
			scheme := ctx.generalize(bindType, bindEffects)
			ctx.env = ctx.env.ExtendScheme(e.Name, scheme)
		} else {
			// Monomorphic binding (don't generalize)
			ctx.env = ctx.env.Extend(e.Name, bindType)
		}

		// Infer body type
		return ctx.Infer(e.Body)

	case *ast.If:
		// Infer condition
		condType, condEffects, err := ctx.Infer(e.Condition)
		if err != nil {
			return nil, nil, err
		}

		// Condition must be boolean
		ctx.addConstraint(TypeEq{
			Left:  condType,
			Right: TBool,
			Path:  append(ctx.path, "condition"),
		})

		// Infer both branches
		thenType, thenEffects, err := ctx.Infer(e.Then)
		if err != nil {
			return nil, nil, err
		}

		elseType, elseEffects, err := ctx.Infer(e.Else)
		if err != nil {
			return nil, nil, err
		}

		// Branches must have same type
		ctx.addConstraint(TypeEq{
			Left:  thenType,
			Right: elseType,
			Path:  ctx.path,
		})

		// Union all effects
		totalEffects := UnionEffects(condEffects, thenEffects, elseEffects)

		return thenType, totalEffects, nil

	case *ast.BinaryOp:
		// Infer operand types
		leftType, leftEffects, err := ctx.Infer(e.Left)
		if err != nil {
			return nil, nil, err
		}

		rightType, rightEffects, err := ctx.Infer(e.Right)
		if err != nil {
			return nil, nil, err
		}

		// Determine result type based on operator
		var resultType Type
		switch e.Op {
		case "+", "-", "*", "/", "%":
			// Numeric operators - need Num constraint
			ctx.addConstraint(ClassConstraint{
				Class: "Num",
				Type:  leftType,
				Path:  ctx.path,
			})
			ctx.addConstraint(TypeEq{
				Left:  leftType,
				Right: rightType,
				Path:  ctx.path,
			})
			resultType = leftType

		case "<", ">", "<=", ">=":
			// Comparison operators - need Ord constraint
			ctx.addConstraint(ClassConstraint{
				Class: "Ord",
				Type:  leftType,
				Path:  ctx.path,
			})
			ctx.addConstraint(TypeEq{
				Left:  leftType,
				Right: rightType,
				Path:  ctx.path,
			})
			resultType = TBool

		case "==", "!=":
			// Equality operators - need Eq constraint
			ctx.addConstraint(ClassConstraint{
				Class: "Eq",
				Type:  leftType,
				Path:  ctx.path,
			})
			ctx.addConstraint(TypeEq{
				Left:  leftType,
				Right: rightType,
				Path:  ctx.path,
			})
			resultType = TBool

		case "&&", "||":
			// Boolean operators
			ctx.addConstraint(TypeEq{
				Left:  leftType,
				Right: TBool,
				Path:  append(ctx.path, "left"),
			})
			ctx.addConstraint(TypeEq{
				Left:  rightType,
				Right: TBool,
				Path:  append(ctx.path, "right"),
			})
			resultType = TBool

		default:
			return nil, nil, fmt.Errorf("unknown operator: %s", e.Op)
		}

		// Union effects
		totalEffects := UnionEffects(leftEffects, rightEffects)
		return resultType, totalEffects, nil

	case *ast.List:
		if len(e.Elements) == 0 {
			// Empty list - fresh type variable for element
			elemType := ctx.freshTypeVar()
			return &TList{Element: elemType}, EmptyEffectRow(), nil
		}

		// Infer first element type
		elemType, effects, err := ctx.Infer(e.Elements[0])
		if err != nil {
			return nil, nil, err
		}

		allEffects := []*Row{effects}

		// All elements must have same type
		for i := 1; i < len(e.Elements); i++ {
			otherType, otherEffects, err := ctx.Infer(e.Elements[i])
			if err != nil {
				return nil, nil, err
			}
			ctx.addConstraint(TypeEq{
				Left:  elemType,
				Right: otherType,
				Path:  append(ctx.path, fmt.Sprintf("element[%d]", i)),
			})
			allEffects = append(allEffects, otherEffects)
		}

		totalEffects := UnionEffects(allEffects...)
		return &TList{Element: elemType}, totalEffects, nil

	case *ast.Array:
		if len(e.Elements) == 0 {
			// Empty array - fresh type variable for element
			elemType := ctx.freshTypeVar()
			return &TArray{Element: elemType}, EmptyEffectRow(), nil
		}

		// Infer first element type
		elemType, effects, err := ctx.Infer(e.Elements[0])
		if err != nil {
			return nil, nil, err
		}

		allEffects := []*Row{effects}

		// All elements must have same type
		for i := 1; i < len(e.Elements); i++ {
			otherType, otherEffects, err := ctx.Infer(e.Elements[i])
			if err != nil {
				return nil, nil, err
			}
			ctx.addConstraint(TypeEq{
				Left:  elemType,
				Right: otherType,
				Path:  append(ctx.path, fmt.Sprintf("element[%d]", i)),
			})
			allEffects = append(allEffects, otherEffects)
		}

		totalEffects := UnionEffects(allEffects...)
		return &TArray{Element: elemType}, totalEffects, nil

	case *ast.Tuple:
		elemTypes := make([]Type, len(e.Elements))
		allEffects := []*Row{}

		for i, elem := range e.Elements {
			elemType, elemEffects, err := ctx.Infer(elem)
			if err != nil {
				return nil, nil, err
			}
			elemTypes[i] = elemType
			allEffects = append(allEffects, elemEffects)
		}

		totalEffects := UnionEffects(allEffects...)
		return &TTuple{Elements: elemTypes}, totalEffects, nil

	case *ast.Record:
		labels := make(map[string]Type)
		allEffects := []*Row{}

		for _, field := range e.Fields {
			valType, valEffects, err := ctx.Infer(field.Value)
			if err != nil {
				return nil, nil, err
			}
			labels[field.Name] = valType
			allEffects = append(allEffects, valEffects)
		}

		// Create record with open row
		recordRow := &Row{
			Kind:   RecordRow,
			Labels: labels,
			Tail:   ctx.freshRecordRow(),
		}

		totalEffects := UnionEffects(allEffects...)
		return &TRecord2{Row: recordRow}, totalEffects, nil

	case *ast.RecordAccess:
		// Infer record type
		recordType, recordEffects, err := ctx.Infer(e.Record)
		if err != nil {
			return nil, nil, err
		}

		// Fresh type for the field
		fieldType := ctx.freshTypeVar()

		// Generate constraint that record has this field
		expectedRow := &Row{
			Kind:   RecordRow,
			Labels: map[string]Type{e.Field: fieldType},
			Tail:   ctx.freshRecordRow(),
		}

		ctx.addConstraint(TypeEq{
			Left:  recordType,
			Right: &TRecord2{Row: expectedRow},
			Path:  ctx.path,
		})

		return fieldType, recordEffects, nil

	default:
		return nil, nil, fmt.Errorf("type inference not implemented for %T", expr)
	}
}

// Helper functions for fresh variables

func (ctx *InferenceContext) freshTypeVar() Type {
	return ctx.freshTypeVarWithOrigin(OriginInferred, 0)
}

// freshTypeVarWithOrigin creates a fresh type variable and records its origin.
// This is used for provenance tracking to answer "why does this have type X?".
func (ctx *InferenceContext) freshTypeVarWithOrigin(origin OriginKind, nodeID uint64) Type {
	ctx.freshCounter++
	tv := &TVar2{
		Name: fmt.Sprintf("α%d", ctx.freshCounter),
		Kind: Star,
	}

	// Emit debug event for provenance tracking
	ctx.debugSink.OnFreshTypeVar(tv, nodeID, origin)

	return tv
}

func (ctx *InferenceContext) freshEffectRow() *Row {
	ctx.freshCounter++
	return &Row{
		Kind:   EffectRow,
		Labels: make(map[string]Type),
		Tail: &RowVar{
			Name: fmt.Sprintf("ε%d", ctx.freshCounter),
			Kind: EffectRow,
		},
	}
}

func (ctx *InferenceContext) freshRecordRow() *RowVar {
	ctx.freshCounter++
	return &RowVar{
		Name: fmt.Sprintf("ρ%d", ctx.freshCounter),
		Kind: RecordRow,
	}
}

func (ctx *InferenceContext) freshType(kind Kind) Type {
	ctx.freshCounter++
	switch kind {
	case Star:
		return &TVar2{
			Name: fmt.Sprintf("α%d", ctx.freshCounter),
			Kind: Star,
		}
	case EffectRow:
		return &RowVar{
			Name: fmt.Sprintf("ε%d", ctx.freshCounter),
			Kind: EffectRow,
		}
	case RecordRow:
		return &RowVar{
			Name: fmt.Sprintf("ρ%d", ctx.freshCounter),
			Kind: RecordRow,
		}
	default:
		// Fallback
		return &TVar2{
			Name: fmt.Sprintf("τ%d", ctx.freshCounter),
			Kind: kind,
		}
	}
}

func (ctx *InferenceContext) addConstraint(c TypeConstraint) {
	ctx.constraints = append(ctx.constraints, c)

	// Also track class constraints separately for qualified types
	if cc, ok := c.(ClassConstraint); ok {
		ctx.qualifiedConstraints = append(ctx.qualifiedConstraints, cc)
		// M-DX11-PHASE2: Emit OnConstraintAdd event for debugging
		ctx.debugSink.OnConstraintAdd(cc.Class, cc.Type, cc.NodeID)
	}
}
