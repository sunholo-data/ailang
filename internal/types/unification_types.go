package types

import (
	"fmt"
)

// flattenFunc collects all parameters from a potentially curried function type.
// E.g., TFunc2{[a], Return: TFunc2{[b], Return: c}} → params=[a,b], return=c
// A non-curried TFunc2{[a,b], Return: c} → params=[a,b], return=c (unchanged).
func flattenFunc(f *TFunc2) (params []Type, ret Type) {
	params = append(params, f.Params...)
	ret = f.Return
	for {
		inner, ok := ret.(*TFunc2)
		if !ok || len(inner.Params) == 0 {
			break
		}
		params = append(params, inner.Params...)
		ret = inner.Return
	}
	return
}

// unifyFunctions unifies two function types
func (u *Unifier) unifyFunctions(t1 *TFunc2, t2 Type, sub Substitution) (Substitution, error) {
	if t2Func, ok := t2.(*TFunc2); ok {
		p1, r1 := t1.Params, t1.Return
		p2, r2 := t2Func.Params, t2Func.Return

		// M-DOCPARSE-DX M1: If arity mismatches, try flattening curried forms.
		// This allows (a -> (b -> c)) to unify with ((a, b) -> c).
		if len(p1) != len(p2) {
			fp1, fr1 := flattenFunc(t1)
			fp2, fr2 := flattenFunc(t2Func)
			if len(fp1) == len(fp2) {
				p1, r1 = fp1, fr1
				p2, r2 = fp2, fr2
			} else {
				// M-ARITY-STYLE: coded, directional, style-aware diagnostic.
				// For the user-facing App path, t1=Left=declared callee (EXPECTED
				// arity) and t2=Right=call-site func type (ACTUAL args); so
				// fp1=expected, fp2=actual. Wording is neutral-safe for raw
				// unit-test callers where the orientation is arbitrary.
				return nil, fmt.Errorf("%s", u.arityMismatchMsgForFuncs(fp1, fr1, fp2, fr2, sub))
			}
		}

		// Unify parameters
		for i := range p1 {
			var err error
			sub, err = u.Unify(p1[i], p2[i], sub)
			if err != nil {
				return nil, &paramUnifyError{index: i, err: err}
			}
		}

		// Unify effect rows
		if t1.EffectRow != nil || t2Func.EffectRow != nil {
			eff1 := t1.EffectRow
			if eff1 == nil {
				eff1 = EmptyEffectRow()
			}
			eff2 := t2Func.EffectRow
			if eff2 == nil {
				eff2 = EmptyEffectRow()
			}
			var err error
			sub, err = u.Unify(eff1, eff2, sub)
			if err != nil {
				return nil, fmt.Errorf("failed to unify effect rows: %w", err)
			}
		}

		// Unify return type
		return u.Unify(r1, r2, sub)
	}
	if t2Var, ok := t2.(*TVar2); ok {
		// Swap and retry
		return u.Unify(t2Var, t1, sub)
	}
	return nil, fmt.Errorf("cannot unify function type with %s", displayType(t2))
}

// unifyLists unifies two list types
// DX-17: Handles both TList and TApp("list", ...) representations
//
// 2026-05-24 (M-AILANG-ERROR-QUALITY): error messages now use t.String()
// instead of %T so the agent sees AILANG-level type names like [string]
// instead of Go internals like *types.TList.
func (u *Unifier) unifyLists(t1 *TList, t2 Type, sub Substitution) (Substitution, error) {
	// Check if t2 is also a list (TList or TApp("list", ...))
	if elem, ok := AsList(t2); ok {
		return u.Unify(t1.Element, elem, sub)
	}
	if t2Var, ok := t2.(*TVar2); ok {
		// Swap and retry
		return u.Unify(t2Var, t1, sub)
	}
	// Handle old type system compatibility: TCon might represent String
	if t2Con, ok := t2.(*TCon); ok {
		// If trying to unify list with string, fail with better error
		if t2Con.Name == "String" {
			return nil, fmt.Errorf("type mismatch: cannot use list where string expected")
		}
		// Other TCon cases fail as before
		return nil, fmt.Errorf("cannot unify list type %s with %s", displayType(t1), displayType(t2))
	}
	return nil, fmt.Errorf("cannot unify list type %s with %s", displayType(t1), displayType(t2))
}

// unifyArrays unifies two array types
func (u *Unifier) unifyArrays(t1 *TArray, t2 Type, sub Substitution) (Substitution, error) {
	if t2Array, ok := t2.(*TArray); ok {
		return u.Unify(t1.Element, t2Array.Element, sub)
	}
	// Special case: TArray{Element: a} can unify with TApp("Array", a)
	if t2App, ok := t2.(*TApp); ok {
		h2, a2 := decomposeApp(t2App)
		if headCon, ok := h2.(*TCon); ok && headCon.Name == "Array" && len(a2) == 1 {
			return u.Unify(t1.Element, a2[0], sub)
		}
	}
	if t2Var, ok := t2.(*TVar2); ok {
		// Swap and retry
		return u.Unify(t2Var, t1, sub)
	}
	return nil, fmt.Errorf("cannot unify array type %s with %s", displayType(t1), displayType(t2))
}

// unifyMaps unifies two map types
func (u *Unifier) unifyMaps(t1 *TMap, t2 Type, sub Substitution) (Substitution, error) {
	if t2Map, ok := t2.(*TMap); ok {
		sub, err := u.Unify(t1.Key, t2Map.Key, sub)
		if err != nil {
			return nil, fmt.Errorf("failed to unify map key types: %w", err)
		}
		return u.Unify(t1.Value, t2Map.Value, sub)
	}
	// Special case: TMap can unify with TApp("Map", [k, v])
	if t2App, ok := t2.(*TApp); ok {
		h2, a2 := decomposeApp(t2App)
		if headCon, ok := h2.(*TCon); ok && headCon.Name == "Map" && len(a2) == 2 {
			sub, err := u.Unify(t1.Key, a2[0], sub)
			if err != nil {
				return nil, fmt.Errorf("failed to unify map key types: %w", err)
			}
			return u.Unify(t1.Value, a2[1], sub)
		}
	}
	if t2Var, ok := t2.(*TVar2); ok {
		return u.Unify(t2Var, t1, sub)
	}
	return nil, fmt.Errorf("cannot unify map type %s with %s", displayType(t1), displayType(t2))
}

// unifyTuples unifies two tuple types
func (u *Unifier) unifyTuples(t1 *TTuple, t2 Type, sub Substitution) (Substitution, error) {
	if t2Tuple, ok := t2.(*TTuple); ok {
		if len(t1.Elements) != len(t2Tuple.Elements) {
			return nil, fmt.Errorf("tuple size mismatch: %d vs %d", len(t1.Elements), len(t2Tuple.Elements))
		}
		for i := range t1.Elements {
			var err error
			sub, err = u.Unify(t1.Elements[i], t2Tuple.Elements[i], sub)
			if err != nil {
				return nil, fmt.Errorf("failed to unify tuple element %d: %w", i, err)
			}
		}
		return sub, nil
	}
	if t2Var, ok := t2.(*TVar2); ok {
		// Swap and retry
		return u.Unify(t2Var, t1, sub)
	}
	return nil, fmt.Errorf("cannot unify tuple type %s with %s", displayType(t1), displayType(t2))
}

// unifyTypeApps unifies two type applications
func (u *Unifier) unifyTypeApps(t1 *TApp, t2 Type, sub Substitution) (Substitution, error) {
	if _, ok := t2.(*TApp); ok {
		// Both are type applications - decompose and unify
		h1, a1 := decomposeApp(t1)
		h2, a2 := decomposeApp(t2)

		// Require same head constructor
		if !equalHead(h1, h2) {
			c1, ok1 := h1.(*TCon)
			c2, ok2 := h2.(*TCon)
			if ok1 && ok2 && c1.Name == c2.Name {
				if err := checkNominalPair(c1, c2); err != nil {
					return nil, err
				}
				return nil, fmt.Errorf("%s", nominalMismatchMsg(c2, c1))
			}
			return nil, fmt.Errorf("type constructor mismatch: %s vs %s", displayType(h1), displayType(h2))
		}

		// Arity check
		if len(a1) != len(a2) {
			if hCon, ok := h1.(*TCon); ok && u.adtTypeParams != nil {
				if want, ok := u.adtTypeParams[NominalKey(hCon.Module, hCon.Name)]; ok {
					switch {
					case len(a1) != want && len(a2) == want:
						return nil, fmt.Errorf("arity mismatch: %s expects %d args, got %d", displayType(h1), want, len(a1))
					case len(a2) != want && len(a1) == want:
						return nil, fmt.Errorf("arity mismatch: %s expects %d args, got %d", displayType(h1), want, len(a2))
					default:
						return nil, fmt.Errorf("arity mismatch: %s expects %d args, got %d and %d", displayType(h1), want, len(a1), len(a2))
					}
				}
			}
			return nil, fmt.Errorf("arity mismatch: %s expects %d args, got %d", displayType(h1), len(a1), len(a2))
		}

		// Unify each pair of args in order
		for i := range a1 {
			var err error
			sub, err = u.Unify(a1[i], a2[i], sub)
			if err != nil {
				return nil, fmt.Errorf("failed to unify type argument %d: %w", i, err)
			}
		}
		return sub, nil
	}
	// DX-17: TApp("list", a) can unify with TList{Element: a}
	// Use AsList helper to recognize both list representations
	if t2List, ok := t2.(*TList); ok {
		if elem, ok := AsList(t1); ok {
			// TApp("list", a) ~ TList{Element: a}
			return u.Unify(elem, t2List.Element, sub)
		}
	}
	// Special case: TApp("Array", a) can unify with TArray{Element: a}
	if t2Array, ok := t2.(*TArray); ok {
		h1, a1 := decomposeApp(t1)
		if headCon, ok := h1.(*TCon); ok && headCon.Name == "Array" && len(a1) == 1 {
			// TApp("Array", a) ~ TArray{Element: a}
			return u.Unify(a1[0], t2Array.Element, sub)
		}
	}
	// Special case: TApp("Map", [k, v]) can unify with TMap{Key: k, Value: v}
	if t2Map, ok := t2.(*TMap); ok {
		h1, a1 := decomposeApp(t1)
		if headCon, ok := h1.(*TCon); ok && headCon.Name == "Map" && len(a1) == 2 {
			sub, err := u.Unify(a1[0], t2Map.Key, sub)
			if err != nil {
				return nil, fmt.Errorf("failed to unify map key types: %w", err)
			}
			return u.Unify(a1[1], t2Map.Value, sub)
		}
	}
	if t2Var, ok := t2.(*TVar2); ok {
		// Swap and retry
		return u.Unify(t2Var, t1, sub)
	}
	// M-TAPP-FIX: Handle TApp vs TCon
	// TApp(Option, [int]) should not unify with TCon("Option") - different arities
	// But we provide a better error message
	if t2Con, ok := t2.(*TCon); ok {
		h1, a1 := decomposeApp(t1)
		if h1Con, ok := h1.(*TCon); ok && NominalSame(h1Con, t2Con) {
			// Same constructor name but different application
			return nil, fmt.Errorf("type %s expects %d type argument(s), but got 0 (did you mean %s?)",
				t2Con.Name, len(a1), displayType(t1))
		}
		return nil, fmt.Errorf("cannot unify %s with %s", displayType(t1), t2Con.Name)
	}
	// M-TYPECHECK-NO-AUTO-UNWRAP-RESULT (v0.20.0): if t1 is a parameterized
	// tagged-union ADT (Result[T, E], Option[T], ...) and t2 is TRecordOpen,
	// the user wrote `expr.field` where `expr` is a Result/Option value.
	// Surface the prescriptive match template — same as the TCon case above.
	if recOpen, ok := t2.(*TRecordOpen); ok && isTaggedUnion(t1, u.constructorTypes, u.ctorADTModule) {
		return nil, makeUnificationTaggedUnionError(t1, recOpen, u.constructorTypes, u.ctorADTModule)
	}
	return nil, fmt.Errorf("cannot unify type application %s with %s", displayType(t1), displayType(t2))
}

// decomposeApp decomposes a type application into (head constructor, args)
// Handles nested TApp chains: TApp(TApp(Result, A), B) → (Result, [A, B])
func decomposeApp(t Type) (head Type, args []Type) {
	// Recursively collect args from nested TApp
	switch app := t.(type) {
	case *TApp:
		// Get args from this node
		currentArgs := app.Args

		// Check if constructor is another TApp (nested application)
		innerHead, innerArgs := decomposeApp(app.Constructor)

		// Combine args: inner args first, then current args
		allArgs := make([]Type, 0, len(innerArgs)+len(currentArgs))
		allArgs = append(allArgs, innerArgs...)
		allArgs = append(allArgs, currentArgs...)

		return innerHead, allArgs
	default:
		// Base case: not a TApp, this is the head
		return t, nil
	}
}

// equalHead checks if two type heads are equal
// For now, we check if they're the same TCon by name
func equalHead(h1, h2 Type) bool {
	// Both should be TCon for well-formed type applications
	con1, ok1 := h1.(*TCon)
	con2, ok2 := h2.(*TCon)

	if ok1 && ok2 {
		return NominalSame(con1, con2)
	}

	// Fallback: use Equals for other cases (e.g., type variables)
	return h1.Equals(h2)
}
