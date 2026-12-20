package types

import (
	"fmt"
	"maps"
	"slices"

	"github.com/sunholo-data/ailang/internal/core"
	"github.com/sunholo-data/ailang/internal/typedast"
)

// inferMatch infers type of pattern matching
func (tc *CoreTypeChecker) inferMatch(ctx *InferenceContext, match *core.Match) (*typedast.TypedMatch, *TypeEnv, error) {
	// Infer scrutinee type
	scrutineeNode, _, err := tc.inferCore(ctx, match.Scrutinee)
	if err != nil {
		return nil, ctx.env, err
	}

	// Exhaustiveness is decided after inference, on the finalised types
	// (VerifyMatchExhaustiveness, match_exhaustiveness.go), which also sets
	// match.Exhaustive.
	exhaustive := match.Exhaustive

	// Infer types of all arms
	var arms []typedast.TypedMatchArm
	var resultType Type
	var allEffects []*Row

	for i, arm := range match.Arms {
		// Type check pattern and get bindings
		patternBindings, typedPattern, err := tc.checkPattern(arm.Pattern, getType(scrutineeNode), ctx)
		if err != nil {
			return nil, ctx.env, err
		}

		// Extend environment with pattern bindings
		armEnv := ctx.env
		for name, typ := range patternBindings {
			armEnv = armEnv.Extend(name, typ)
		}

		// Save and update environment
		oldEnv := ctx.env
		ctx.env = armEnv

		// Check guard if present
		var guardNode typedast.TypedNode
		if arm.Guard != nil {
			guardNode, _, err = tc.inferCore(ctx, arm.Guard)
			if err != nil {
				return nil, oldEnv, err
			}
			// Guard must be boolean
			ctx.addConstraint(TypeEq{
				Left:  getType(guardNode),
				Right: TBool,
				Path:  []string{fmt.Sprintf("match guard %d at %s", i, match.Span())},
			})
			allEffects = append(allEffects, getEffectRow(guardNode))
		}

		// Type check body with expected type (if available)
		bodyCtx := ctx
		if ctx.expectedType != nil {
			// Thread expected type to arm body (tail position)
			bodyCtx = ctx.withExpectedType(*ctx.expectedType)
		}
		bodyNode, _, err := tc.inferCore(bodyCtx, arm.Body)
		if err != nil {
			return nil, oldEnv, err
		}
		allEffects = append(allEffects, getEffectRow(bodyNode))

		// Restore environment
		ctx.env = oldEnv

		// All arms must have same result type
		if i == 0 {
			resultType = getType(bodyNode)
		} else {
			ctx.addConstraint(TypeEq{
				Left:  getType(bodyNode),
				Right: resultType,
				Path:  []string{fmt.Sprintf("match arm %d at %s", i, match.Span())},
			})
		}

		arms = append(arms, typedast.TypedMatchArm{
			Pattern: typedPattern,
			Guard:   guardNode,
			Body:    bodyNode,
		})
	}

	// Add scrutinee effects
	allEffects = append(allEffects, getEffectRow(scrutineeNode))

	return &typedast.TypedMatch{
		TypedExpr: typedast.TypedExpr{
			NodeID:    match.ID(),
			Span:      match.Span(),
			Type:      resultType,
			EffectRow: ctx.unionEffectList(allEffects),
			Core:      match,
		},
		Scrutinee:  scrutineeNode,
		Arms:       arms,
		Exhaustive: exhaustive,
	}, ctx.env, nil
}

// checkPattern type checks a pattern and returns bindings
func (tc *CoreTypeChecker) checkPattern(pat core.CorePattern, scrutType Type, ctx *InferenceContext) (map[string]Type, typedast.TypedPattern, error) {
	switch p := pat.(type) {
	case *core.VarPattern:
		// Variable pattern binds to scrutinee type
		return map[string]Type{p.Name: scrutType},
			typedast.TypedVarPattern{Name: p.Name, Type: scrutType}, nil

	case *core.LitPattern:
		// Literal pattern - scrutinee must match literal type
		var litType Type
		switch p.Value.(type) {
		case int, int64:
			litType = TInt
		case float32, float64:
			litType = TFloat
		case string:
			litType = TString
		case bool:
			litType = TBool
		default:
			return nil, nil, fmt.Errorf("unknown literal type in pattern: %T", p.Value)
		}

		ctx.addConstraint(TypeEq{
			Left:  scrutType,
			Right: litType,
			Path:  []string{"literal pattern"},
		})

		return nil, typedast.TypedLitPattern{Value: p.Value}, nil

	case *core.WildcardPattern:
		// Wildcard matches anything, binds nothing
		return nil, typedast.TypedWildcardPattern{}, nil

	case *core.ConstructorPattern:
		// M-V1-NOMINAL-TYPE-IDENTITY: a constructor two imported modules offer
		// is resolved by the scrutinee's type, never by import order.
		// The choice is deferred until the equalities fix the scrutinee's type
		// (ambiguous_ctor.go), so it never depends on visit order.
		if cands, amb := tc.ambiguousCtors[p.Name]; amb && p.TypeName == "" {
			return tc.checkAmbiguousCtorPattern(p, cands, scrutType, ctx)
		}
		// M-V1-MATCH-EXHAUSTIVENESS: a pattern the elaborator could not
		// stamp with its ADT (matched by name, #323) takes its type's
		// identity from the value it is checked against.
		tc.recordCtorPatternType(p, scrutType)
		// #1478: a name outside direct scope is accepted only if a loaded
		// module defines it (and it isn't provably a foreign ADT's).
		if err := tc.checkCtorPatternScope(p, scrutType); err != nil {
			return nil, nil, err
		}
		// #2353: matched by name, its type is decided by the value matched,
		// and its arguments are typed from that type's constructor.
		if _, inScope := tc.patternADT(p); !inScope && p.TypeName == "" {
			if bindings, typed, ok, err := tc.checkByNameCtorPattern(p, scrutType, ctx); ok || err != nil {
				return bindings, typed, err
			}
		}
		// M-DX25.4: Look up constructor's ADT type and add constraint
		// This ensures pattern matching on ADTs infers the correct ADT type for the scrutinee
		if tc.constructorTypes != nil {
			if adtRef, ok := tc.patternADT(p); ok {
				adtTypeName := adtRef.Name
				// M-MATCH-ADT-XCHECK (v0.18.10): if the scrutinee's type
				// is already concretely resolved to a different ADT,
				// fail FAST with a structured error naming both ADTs
				// and their constructor lists. Previously this case
				// reached unification with a generic "type constructor
				// mismatch" error that didn't tell users WHICH arm's
				// constructor was wrong. The new error message names
				// the offending constructor + suggests the right one
				// from the scrutinee's ADT.
				//
				// Polymorphic scrutinees (fresh TVars) fall through to
				// the constraint-based path as before — extractADTName
				// returns "" for unresolved types, so the check is
				// conservative and doesn't fire on legitimately
				// polymorphic code.
				//
				// #2244: the scrutinee's ADT is read after alias expansion
				// (nominal_head.go) — `type Hue = Color` is Color.
				scrutHead, err := tc.scrutineeADTHead(scrutType)
				if err != nil {
					return nil, nil, err
				}
				if scrutHead != nil {
					scrutADT := extractADTName(scrutHead)
					if scrutADT != "" && scrutADT != adtTypeName {
						ctorList := tc.lookupADTConstructors(adtRef.Module, adtTypeName)
						scrutList := tc.lookupADTConstructors(scrutHead.Module, scrutADT)
						err := NewMatchForeignConstructorError(
							p.Name, adtTypeName, scrutADT, writtenAlias(scrutType, scrutADT),
							ctorList, scrutList,
							[]string{fmt.Sprintf("constructor pattern %s", p.Name)},
						)
						// #2371: the scrutinee's own type declares the name too
						// (a library's unimported Maybe.None vs the prelude's).
						if hint := tc.foreignCtorHint(p.Name, adtTypeName, scrutADT); hint != "" {
							err.Suggestion = hint
						}
						return nil, nil, err
					}
				}
				// M-TAPP-FIX: Check if ADT has type parameters
				// If so, create TApp with fresh type vars, not just TCon
				var adtType Type
				if paramCount, hasParams := tc.adtTypeParams[NominalKey(adtRef.Module, adtRef.Name)]; hasParams && paramCount > 0 {
					// ADT has type parameters - create TApp with fresh type vars
					typeArgs := make([]Type, paramCount)
					for i := 0; i < paramCount; i++ {
						typeArgs[i] = ctx.freshTypeVar()
					}
					adtType = &TApp{
						Constructor: &TCon{Name: adtTypeName, Module: adtRef.Module},
						Args:        typeArgs,
					}
				} else {
					// No type parameters - use simple TCon
					adtType = &TCon{Name: adtTypeName, Module: adtRef.Module}
				}

				// Add constraint: scrutinee type = ADT type
				ctx.addConstraint(TypeEq{
					Left:  scrutType,
					Right: adtType,
					Path:  []string{fmt.Sprintf("constructor pattern %s (ADT type %s)", p.Name, adtTypeName)},
				})
			}
		}

		// M-TYPE-LIST-SOUND round 2: link each constructor-pattern argument to the
		// constructor's ACTUAL field type (and the scrutinee to the constructor's
		// result type) by instantiating the registered factory scheme. Previously
		// each arg bound to an orphaned fresh var with no tie to the constructor or
		// scrutinee, so a destructured value — e.g. `Some(b)` from `Option[Box]` —
		// lost its concrete type and `[b]` unified freely with `[string]` (a
		// soundness hole; crashed at runtime in _str_join). The factory scheme
		// `$adt.make_<T>_<C>` shares its field and result type-parameter vars, so a
		// single Instantiate ties them together: unifying `scrutType ~ result`
		// resolves the shared vars and propagates the real field types into the
		// pattern bindings. Polymorphic scrutinees keep their param vars (no
		// over-tightening); if no factory scheme is registered we fall through to
		// the old fresh-var behaviour (no worse than before).
		var ctorFieldTypes []Type
		if adtRef, ok := tc.patternADT(p); ok {
			factoryKey := core.ADTFactoryKey(adtRef.Module, adtRef.Name, p.Name)
			if scheme, ok := tc.globalTypes[factoryKey]; ok {
				if fn, ok := scheme.Instantiate(ctx.freshType).(*TFunc2); ok {
					ctorFieldTypes = fn.Params
					ctx.addConstraint(TypeEq{
						Left:  scrutType,
						Right: fn.Return,
						Path:  []string{fmt.Sprintf("constructor pattern %s result", p.Name)},
					})
				}
			}
		}

		bindings := make(map[string]Type)
		typedArgs := make([]typedast.TypedPattern, len(p.Args))

		for i, argPat := range p.Args {
			// Field type from the constructor's factory scheme (above); falls back
			// to a fresh var only when the scheme is unavailable.
			argType := ctx.freshTypeVar()
			if i < len(ctorFieldTypes) {
				argType = ctorFieldTypes[i]
			}
			argBindings, typedArg, err := tc.checkPattern(argPat, argType, ctx)
			if err != nil {
				return nil, nil, err
			}
			// Merge bindings
			for name, typ := range argBindings {
				if existing, ok := bindings[name]; ok {
					// Variable bound multiple times - must unify
					ctx.addConstraint(TypeEq{
						Left:  existing,
						Right: typ,
						Path:  []string{fmt.Sprintf("pattern variable %s", name)},
					})
				} else {
					bindings[name] = typ
				}
			}
			typedArgs[i] = typedArg
		}

		return bindings, typedast.TypedConstructorPattern{
			Name: p.Name,
			Args: typedArgs,
		}, nil

	case *core.TuplePattern:
		// Tuple pattern - scrutinee must be tuple type
		// Extract element types from scrutinee
		var elemTypes []Type

		// Try to extract tuple type from scrutinee
		if tupleTy, ok := scrutType.(*TTuple); ok {
			elemTypes = tupleTy.Elements
		} else {
			// Create fresh type variables and add constraint
			elemTypes = make([]Type, len(p.Elements))
			for i := range p.Elements {
				elemTypes[i] = ctx.freshTypeVar()
			}
			ctx.addConstraint(TypeEq{
				Left:  scrutType,
				Right: &TTuple{Elements: elemTypes},
				Path:  []string{"tuple pattern"},
			})
		}

		// Check that arity matches
		if len(p.Elements) != len(elemTypes) {
			return nil, nil, fmt.Errorf("tuple pattern has %d elements but scrutinee has %d",
				len(p.Elements), len(elemTypes))
		}

		// Recursively check each element pattern
		bindings := make(map[string]Type)
		typedElems := make([]typedast.TypedPattern, len(p.Elements))

		for i, elemPat := range p.Elements {
			elemBindings, typedElem, err := tc.checkPattern(elemPat, elemTypes[i], ctx)
			if err != nil {
				return nil, nil, err
			}
			// Merge bindings
			for name, typ := range elemBindings {
				if existing, ok := bindings[name]; ok {
					// Variable bound multiple times - must unify
					ctx.addConstraint(TypeEq{
						Left:  existing,
						Right: typ,
						Path:  []string{fmt.Sprintf("pattern variable %s", name)},
					})
				} else {
					bindings[name] = typ
				}
			}
			typedElems[i] = typedElem
		}

		return bindings, typedast.TypedTuplePattern{
			Elements: typedElems,
		}, nil

	case *core.ListPattern:
		// List pattern - scrutinee must be list type
		// Extract element type from scrutinee list
		var elemType Type

		// DX-17: Try to extract list type from scrutinee (handles both TList and TApp("list",...))
		if elem, ok := AsList(scrutType); ok {
			elemType = elem
		} else {
			// Create fresh type variable for elements
			elemType = ctx.freshTypeVar()
			// Constraint uses TList - the unifier handles TList ↔ TApp("list",...) equivalence
			ctx.addConstraint(TypeEq{
				Left:  scrutType,
				Right: &TList{Element: elemType},
				Path:  []string{"list pattern"},
			})
		}

		// Recursively check each element pattern
		bindings := make(map[string]Type)
		typedElems := make([]typedast.TypedPattern, len(p.Elements))

		for i, elemPat := range p.Elements {
			elemBindings, typedElem, err := tc.checkPattern(elemPat, elemType, ctx)
			if err != nil {
				return nil, nil, err
			}
			// Merge bindings
			for name, typ := range elemBindings {
				if existing, ok := bindings[name]; ok {
					// Variable bound multiple times - must unify
					ctx.addConstraint(TypeEq{
						Left:  existing,
						Right: typ,
						Path:  []string{fmt.Sprintf("pattern variable %s", name)},
					})
				} else {
					bindings[name] = typ
				}
			}
			typedElems[i] = typedElem
		}

		// Type check tail pattern if present
		var typedTail *typedast.TypedPattern
		if p.Tail != nil {
			// Tail must have list type (same as scrutinee)
			tailBindings, tail, err := tc.checkPattern(*p.Tail, scrutType, ctx)
			if err != nil {
				return nil, nil, err
			}
			// Merge tail bindings
			for name, typ := range tailBindings {
				if existing, ok := bindings[name]; ok {
					// Variable bound multiple times - must unify
					ctx.addConstraint(TypeEq{
						Left:  existing,
						Right: typ,
						Path:  []string{fmt.Sprintf("pattern variable %s", name)},
					})
				} else {
					bindings[name] = typ
				}
			}
			typedTail = &tail
		}

		return bindings, typedast.TypedListPattern{
			Elements: typedElems,
			Tail:     typedTail,
		}, nil

	case *core.RecordPattern:
		// Record pattern - scrutinee must be record type
		// Extract field types from scrutinee record
		var fieldTypes map[string]Type

		// Try to extract record type from scrutinee.
		//
		// M-LAMBDA-OPEN-RECORD-PATTERN: the open/closed intent the user wrote
		// (`{name, ...}` vs `{name}`) is carried on p.Rest. This is the flag that
		// decides whether the scrutinee (frequently a lambda parameter — a fresh
		// TVar at this point) becomes an OPEN record `{listed | ρ}` (extra caller
		// fields allowed) or a CLOSED record `{listed}` (extra caller fields
		// rejected). Erasing this flag at the AST->Core boundary was the bug.
		if recTy, ok := scrutType.(*TRecord); ok {
			// Resolved record scrutinee: read the listed fields verbatim. Its
			// shape is already known, so a match arm just reads the fields it
			// names; extra scrutinee fields are simply not required by this arm.
			// A closed arm `{name, age}` legitimately matches a wider concrete
			// record `{name, age, active}` (subset matching, unchanged by this
			// fix). p.Rest only matters for an UNRESOLVED scrutinee (below).
			fieldTypes = recTy.Fields
		} else {
			// Build a constraint `scrutinee ~ {matched fields | ρ?}`.
			//
			//   - OPEN pattern (`...`, p.Rest==true): ρ is a fresh row variable,
			//     so the scrutinee stays extensible and extra caller fields unify
			//     into ρ. This is the fix for the lambda-parameter case.
			//   - CLOSED pattern (p.Rest==false): NO row variable (Row: nil), so
			//     the scrutinee is pinned to EXACTLY the listed fields and a caller
			//     passing extra fields is (correctly) rejected. This preserves the
			//     M-SCHEME-IMPORT-PRESERVE-ADT-HEAD strictness — it must NOT reverse.
			fieldTypes = make(map[string]Type)
			for _, fieldName := range slices.Sorted(maps.Keys(p.Fields)) { // #2076: no map order
				// This branch only runs when scrutType is NOT a *TRecord (the
				// outer type-switch handled the resolved-record case above), so
				// each matched field starts as a fresh type variable.
				fieldTypes[fieldName] = ctx.freshTypeVar()
			}
			var rowVar Type // nil => closed record constraint
			if p.Rest {
				rowVar = ctx.freshRecordRow()
			}
			ctx.addConstraint(TypeEq{
				Left:  scrutType,
				Right: &TRecord{Fields: fieldTypes, Row: rowVar},
				Path:  []string{"record pattern"},
			})
		}

		// Recursively check each field pattern
		bindings := make(map[string]Type)
		typedFields := make(map[string]typedast.TypedPattern)

		for _, fieldName := range slices.Sorted(maps.Keys(p.Fields)) { // #2076: no map order
			fieldPat := p.Fields[fieldName]
			fieldType, ok := fieldTypes[fieldName]
			if !ok {
				// Field not in scrutinee type - create fresh type variable
				fieldType = ctx.freshTypeVar()
			}
			fieldBindings, typedField, err := tc.checkPattern(fieldPat, fieldType, ctx)
			if err != nil {
				return nil, nil, err
			}
			// Merge bindings
			for name, typ := range fieldBindings {
				if existing, ok := bindings[name]; ok {
					// Variable bound multiple times - must unify
					ctx.addConstraint(TypeEq{
						Left:  existing,
						Right: typ,
						Path:  []string{fmt.Sprintf("pattern variable %s", name)},
					})
				} else {
					bindings[name] = typ
				}
			}
			typedFields[fieldName] = typedField
		}

		return bindings, typedast.TypedRecordPattern{
			Fields: typedFields,
		}, nil

	default:
		return nil, nil, fmt.Errorf("pattern type checking not implemented for %T", pat)
	}
}
