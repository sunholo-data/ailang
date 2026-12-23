package types

import (
	"github.com/sunholo-data/ailang/internal/typedast"
	"sort"

	"github.com/sunholo-data/ailang/internal/ast"
)

// applicationEffectRow keeps a known callee's instantiated row at the App
// constraint. Minting another row loses callback/result sharing before solving.
// Unknown callees still need a fresh row; their equality determines it later.
func (ctx *InferenceContext) applicationEffectRow(callee Type) *Row {
	if fn, ok := callee.(*TFunc2); ok {
		if fn.ImplicitEffectContract || fn.ConcreteEffectContract || fn.EffectRow == nil || fn.EffectRow.Tail == nil {
			return ctx.freshEffectRow()
		}
		if fn.EffectRow != nil {
			ctx.defaultReturnOnlyRow(fn)
			return fn.EffectRow
		}
		return EmptyEffectRow()
	}
	return ctx.freshEffectRow()
}

// ApplicationEffects is the single publication authority for a typed App.
// CallRow excludes evaluation of arguments; the mask records pre-solve openness.
type ApplicationEffects struct {
	CallbackRows      []*Row
	ImplicitCallbacks []bool
	ImplicitOwnedTail bool
	LatentParamMask   []bool
	CallRow           *Row
	CallTailOwned     bool
	owned             map[string]bool
	implicitOwned     map[string]bool
	inClause          bool // published inside InferClause (#2297): resolveOwnedTypes keeps written rows
	finalized         bool
	ownedTypes        []Type
	closingRows       Substitution
	callbackTypes     []Type
}

func (tc *CoreTypeChecker) publishApplication(id uint64, mask []bool, row *Row, owned map[string]bool) {
	tc.publishLatentMask(id, mask)
	record := tc.applicationEffects[id]
	record.CallRow = cloneApplicationRow(row)
	record.owned = owned
	tc.applicationEffects[id] = record
}

func (tc *CoreTypeChecker) ApplicationEffects(id uint64) (ApplicationEffects, bool) {
	record, ok := tc.applicationEffects[id]
	record.LatentParamMask = append([]bool(nil), record.LatentParamMask...)
	record.CallRow = cloneApplicationRow(record.CallRow)
	if record.CallRow != nil && record.CallRow.Tail != nil {
		record.CallTailOwned = record.owned[record.CallRow.Tail.Name]
	}
	record.CallbackRows = cloneCallbackRows(record.CallbackRows)
	record.ImplicitCallbacks = append([]bool(nil), record.ImplicitCallbacks...)
	return record, ok
}

// forEachPendingApplication visits unfinalized entries in tc.applicationEffects.
// On normal compilation paths every entry is registered via publishLatentMask,
// so iterating tc.pendingAppEffectIDs runs in O(decl apps) instead of O(module apps) (#2903).
// Direct map writes in unit tests fall back to scanning tc.applicationEffects.
func (tc *CoreTypeChecker) forEachPendingApplication(fn func(id uint64, record ApplicationEffects) ApplicationEffects) {
	if len(tc.applicationEffects) == 0 {
		return
	}
	if len(tc.applicationEffects) != tc.trackedAppEffects {
		for id, record := range tc.applicationEffects {
			if record.finalized {
				continue
			}
			tc.applicationEffects[id] = fn(id, record)
		}
		return
	}
	for _, id := range tc.pendingAppEffectIDs {
		record, ok := tc.applicationEffects[id]
		if !ok || record.finalized {
			continue
		}
		tc.applicationEffects[id] = fn(id, record)
	}
}

func (tc *CoreTypeChecker) substituteApplicationRows(sub Substitution) {
	tc.forEachPendingApplication(func(_ uint64, record ApplicationEffects) ApplicationEffects {
		var originalOwned map[string]bool
		if len(record.owned) > 0 {
			originalOwned = make(map[string]bool, len(record.owned))
			for k := range record.owned {
				originalOwned[k] = true
			}
		}
		if len(record.ownedTypes) > 0 {
			record.resolveOwnedTypes(sub)
		}
		safe := sub
		if len(record.owned) > 0 || len(record.closingRows) > 0 {
			safe = publicationSubstitution(sub, record.owned, originalOwned)
			for name, closed := range record.closingRows {
				resolved := zonkApplicationRow(sub, &Row{Kind: EffectRow, Labels: map[string]Type{}, Tail: &RowVar{Name: name, Kind: EffectRow}})
				if resolved != nil && resolved.Tail != nil {
					safe[resolved.Tail.Name] = closed
				}
				safe[name] = closed
			}
		}
		record.CallRow = zonkApplicationRow(safe, record.CallRow)
		for i, row := range record.CallbackRows {
			if i < len(record.callbackTypes) {
				argType := tc.effectAliasHead(ApplySubstitution(sub, record.callbackTypes[i]))
				if fn, ok := argType.(*TFunc2); ok && row == nil {
					row = latentRow(fn)
				} else if !ok {
					// Nested rows are usually unresolved at publish time: recompute.
					zonk := func(r *Row) *Row { return zonkApplicationRow(safe, r) }
					row = nestedLatentRow(tc.dataArrows(argType), zonk, record.implicitOwned, record.owned)
				}
			}
			record.CallbackRows[i] = zonkApplicationRow(safe, row)
			if r := record.CallbackRows[i]; r != nil && r.Tail != nil && record.implicitOwned[r.Tail.Name] {
				record.ImplicitCallbacks[i] = true
			}
		}
		if record.CallRow != nil && record.CallRow.Tail != nil && record.implicitOwned[record.CallRow.Tail.Name] {
			record.ImplicitOwnedTail = true
		}
		return record
	})
}

func (tc *CoreTypeChecker) applyApplicationSubstitution(sub Substitution) {
	tc.closeGeneric(sub) // #2378: the numeric-variant snapshot of the generic body too
	// fixContractExtras runs BEFORE CoreTI.ApplySubstitution(sub) so it can see
	// which arrows originally carried open row tails (! {e}, ! {IO | ε}) versus
	// monomorphic closed functions substituted into a polymorphic type variable
	// like length([logIt]) (#2551, #2557).
	tc.fixContractExtras(sub)
	if tc.declNodes != nil {
		tc.CoreTI.ApplySubstitutionNodes(sub, tc.declNodes)
	} else {
		tc.CoreTI.ApplySubstitution(sub)
	}
	tc.substituteApplicationRows(sub)
	tc.substituteCtorPatternTypes(sub)
	tc.forEachPendingApplication(func(_ uint64, record ApplicationEffects) ApplicationEffects {
		record.finalized = true
		return record
	})
	if len(tc.applicationEffects) == tc.trackedAppEffects {
		tc.pendingAppEffectIDs = tc.pendingAppEffectIDs[:0]
	}
}

func cloneApplicationRow(row *Row) *Row {
	if row == nil {
		return nil
	}
	clone := *row
	if row.Tail != nil {
		tail := *row.Tail
		clone.Tail = &tail
	}
	clone.Provenance = make(map[string]ast.Span, len(row.Provenance))
	for effect, span := range row.Provenance {
		clone.Provenance[effect] = span
	}
	clone.Labels = make(map[string]Type, len(row.Labels))
	for k, v := range row.Labels {
		clone.Labels[k] = v
	}
	clone.Budgets = cloneApplicationBudgets(row.Budgets)
	clone.MinBudgets = cloneApplicationBudgets(row.MinBudgets)
	clone.Params = make(map[string]map[string]string, len(row.Params))
	for effect, params := range row.Params {
		clone.Params[effect] = make(map[string]string, len(params))
		for k, v := range params {
			clone.Params[effect][k] = v
		}
	}
	return &clone
}

func cloneApplicationBudgets(src map[string]*int) map[string]*int {
	if src == nil {
		return nil
	}
	dst := make(map[string]*int, len(src))
	for k, v := range src {
		if v != nil {
			value := *v
			dst[k] = &value
		}
	}
	return dst
}

// A quantified row used only in the result has a minimal empty instantiation.
// Rows owned by an enclosing binder or shared with a parameter are never defaulted.
func (ctx *InferenceContext) defaultReturnOnlyRow(fn *TFunc2) {
	row := fn.EffectRow
	if row == nil || row.Tail == nil {
		return
	}
	name := row.Tail.Name
	if ctx.env != nil && ctx.env.effectRowsAbove(ctx.baseEnv)[name] {
		return
	}
	if freeEffectRowVarsInType(fn.Return)[name] {
		return
	}
	for _, param := range fn.Params {
		if freeEffectRowVarsInType(param)[name] {
			return
		}
	}
	closed := cloneApplicationRow(row)
	closed.Tail = nil
	ctx.addConstraint(TypeEq{Left: row, Right: closed, Path: []string{"minimal return-only application effect row"}})
}

func (env *TypeEnv) effectRowsAbove(base *TypeEnv) map[string]bool {
	if base == nil {
		return env.FreeEffectRowVars()
	}
	if len(env.chainSets().effectRows) == 0 {
		// Must return a non-nil empty map, not nil: nestedLatentRow uses
		// owned == nil to distinguish publish time from post-solve (#2314).
		return make(map[string]bool)
	}
	free := make(map[string]bool)
	env.forEachNonEmptyAbove(base, func(f *TypeEnv) {
		for v := range f.ownSets().effectRows {
			free[v] = true
		}
	})
	return free
}

func (tc *CoreTypeChecker) publishApplicationWithCallee(id uint64, mask []bool, row *Row, ctx *InferenceContext, args []typedast.TypedNode) {
	owned := ctx.env.effectRowsAbove(ctx.baseEnv)
	implicitOwned := ctx.env.implicitRowsAbove(ctx.baseEnv, tc.effectAliasHead, tc.declWork)
	// Alias annotations remain named in the environment. Their implicit data
	// arrows still belong to the enclosing binder, including during solver
	// renaming: publication must re-anchor every tail we can erase.
	for name := range implicitOwned {
		if owned == nil {
			owned = make(map[string]bool, len(implicitOwned))
		}
		owned[name] = true
	}
	tc.publishApplication(id, mask, row, owned)
	record := tc.applicationEffects[id]
	record.implicitOwned = implicitOwned
	record.inClause = tc.inClause()
	for e := ctx.env; e != nil && e != ctx.baseEnv; e = e.parent {
		for _, binding := range e.bindings {
			if typ, ok := binding.(Type); ok && canResolveToOwnedRow(typ, 0) {
				record.ownedTypes = append(record.ownedTypes, typ)
			}
		}
	}
	record.CallbackRows = make([]*Row, len(args))
	record.callbackTypes = make([]Type, len(args))
	record.ImplicitCallbacks = make([]bool, len(args))
	for i, arg := range args {
		record.callbackTypes[i] = getType(arg)
		argType := tc.effectAliasHead(getType(arg))
		if fn, ok := argType.(*TFunc2); ok {
			record.CallbackRows[i] = latentRow(fn)
			record.ImplicitCallbacks[i] = fn.EffectRow != nil && fn.EffectRow.Tail != nil && record.implicitOwned[fn.EffectRow.Tail.Name]
		} else {
			record.CallbackRows[i] = nestedLatentRow(tc.dataArrows(argType), nil, record.implicitOwned, nil)
		}
	}
	tc.applicationEffects[id] = record

	if row != nil && row.Tail != nil && implicitOwned[row.Tail.Name] {
		record := tc.applicationEffects[id]
		record.ImplicitOwnedTail = true
		tc.applicationEffects[id] = record
	}
}

func (env *TypeEnv) implicitRowsAbove(base *TypeEnv, expand func(Type) Type, work *unifyWork) map[string]bool {
	rows := make(map[string]bool)
	var written map[string]bool
	for e := env; e != nil && e != base; e = e.parent {
		for _, binding := range e.bindings {
			envScanBindings.Add(1)
			typ, ok := binding.(Type)
			if !ok {
				continue
			}
			// #1718: a binder that only CONTAINS the callback (Option, tuple, record)
			// owns its tail too. Soundness: the mask charges the same data arrows
			// at every call site (nestedLatentMask), so erase ⊆ charge.
			// #2295: a concrete contract's compatibility tail (`g: A -> B ! {IO}`
			// elaborates to `{IO | ε_annot}`) is the caller's too, at every
			// caller-supplied position (callerSuppliedArrows, by polarity: data
			// positions and results keep it, parameters flip it).
			// ContractExtras charges exactly that set at every
			// reference to this function, so handing g on to an
			// effect-polymorphic callee costs this binder only the labels.
			callerSuppliedArrows(typ, true, expand, work, func(fn *TFunc2, nested bool) {
				if fn.EffectRow == nil || fn.EffectRow.Tail == nil {
					return
				}
				if fn.ConcreteEffectContract || fn.ImplicitEffectContract && !nested {
					rows[fn.EffectRow.Tail.Name] = true
				} else if !fn.ImplicitEffectContract && !fn.ConcreteEffectContract {
					// #2521/#2404: an explicitly written `! {e}` tail stays
					// explicit even when an inferred alias (`let k = if ...`)
					// shares `e` with ImplicitEffectContract: true.
					if written == nil {
						written = make(map[string]bool)
					}
					written[fn.EffectRow.Tail.Name] = true
				}
			})
		}
	}
	for name := range written {
		delete(rows, name)
	}
	return rows
}

func cloneCallbackRows(rows []*Row) []*Row {
	result := make([]*Row, len(rows))
	for i, row := range rows {
		result[i] = cloneApplicationRow(row)
	}
	return result
}

// Row unification can orient an owned row alias toward a fresh solver variable.
// Re-anchor that alias to its binder; never publish the local solver's temporary
// identity or let a later unrelated instantiation bind the generic declaration.
func publicationSubstitution(sub Substitution, owned, originalOwned map[string]bool) Substitution {
	safe := make(Substitution, len(sub))
	for name, value := range sub {
		if !owned[name] {
			safe[name] = value
		}
	}
	names := make([]string, 0, len(owned))
	for name := range owned {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		row := &Row{Kind: EffectRow, Labels: map[string]Type{}, Tail: &RowVar{Name: name, Kind: EffectRow}}
		resolved := zonkApplicationRow(sub, row)
		if resolved != nil && resolved.Tail != nil && resolved.Tail.Name != name {
			if len(resolved.Labels) == 0 {
				if owned[resolved.Tail.Name] && resolved.Tail.Name < name {
					safe[name] = &Row{Kind: EffectRow, Labels: map[string]Type{}, Tail: resolved.Tail}
				} else {
					safe[resolved.Tail.Name] = row
				}
			} else if originalOwned[name] && !originalOwned[resolved.Tail.Name] {
				// Re-anchor a solver-fresh residual tail (e.g. ρu4 from
				// e ↦ {IO, ...ρu4}) back to the original owned row variable so
				// sibling calls in the same body keep a single shared tail.
				safe[resolved.Tail.Name] = row
			}
		}
	}
	return safe
}

// The structural substitution API performs one row-tail replacement. Publication
// needs a zonked snapshot, including chains introduced by row equality replay.
func zonkApplicationRow(sub Substitution, row *Row) *Row {
	result := cloneApplicationRow(row)
	seen := make(map[string]bool)
	for result != nil && result.Tail != nil && !seen[result.Tail.Name] {
		name := result.Tail.Name
		replacement, ok := sub[name]
		if !ok {
			break
		}
		seen[name] = true
		previous := result
		result = result.Substitute(map[string]Type{name: replacement}).(*Row)
		result.MinBudgets = cloneApplicationBudgets(previous.MinBudgets)
		result.Provenance = previous.Provenance
	}
	return cloneApplicationRow(result)
}

func applicationCallRow(callee Type, inferred *Row) *Row {
	if fn, ok := callee.(*TFunc2); ok {
		if fn.ConcreteEffectContract {
			row := cloneApplicationRow(fn.EffectRow)
			if row != nil {
				row.Tail = nil
			}
			return row
		}
		if fn.EffectRow == nil {
			return EmptyEffectRow()
		}
		if fn.ImplicitEffectContract || fn.EffectRow.Tail == nil {
			return fn.EffectRow
		}
	}
	return inferred
}

// canResolveToOwnedRow conservatively reports whether typ could contain an
// arrow or free type/row variable that resolveOwnedTypes inspects after
// substitution (note: resolveOwnedTypes calls dataArrowsWith(..., nil, nil),
// so closed arrow-free ground data types never contribute owned rows, #2903).
func canResolveToOwnedRow(t Type, depth int) bool {
	if t == nil {
		return false
	}
	if depth > 16 {
		return true
	}
	switch x := t.(type) {
	case *TCon:
		return false
	case *TVar, *TVar2, *RowVar, *TFunc2:
		return true
	case *TList:
		return canResolveToOwnedRow(x.Element, depth+1)
	case *TArray:
		return canResolveToOwnedRow(x.Element, depth+1)
	case *TMap:
		return canResolveToOwnedRow(x.Key, depth+1) || canResolveToOwnedRow(x.Value, depth+1)
	case *TTuple:
		for _, e := range x.Elements {
			if canResolveToOwnedRow(e, depth+1) {
				return true
			}
		}
		return false
	case *TApp:
		if canResolveToOwnedRow(x.Constructor, depth+1) {
			return true
		}
		for _, a := range x.Args {
			if canResolveToOwnedRow(a, depth+1) {
				return true
			}
		}
		return false
	case *TRecord:
		if canResolveToOwnedRow(x.Row, depth+1) {
			return true
		}
		for _, ft := range x.Fields {
			if canResolveToOwnedRow(ft, depth+1) {
				return true
			}
		}
		return false
	case *TRecordOpen:
		if canResolveToOwnedRow(x.Row, depth+1) {
			return true
		}
		for _, ft := range x.Fields {
			if canResolveToOwnedRow(ft, depth+1) {
				return true
			}
		}
		return false
	case *TRecord2:
		if x.Row == nil {
			return false
		}
		if x.Row.Tail != nil {
			return true
		}
		for _, ft := range x.Row.Labels {
			if canResolveToOwnedRow(ft, depth+1) {
				return true
			}
		}
		return false
	case *Row:
		if x.Tail != nil {
			return true
		}
		for _, ft := range x.Labels {
			if canResolveToOwnedRow(ft, depth+1) {
				return true
			}
		}
		return false
	case *TLabelled:
		return canResolveToOwnedRow(x.Inner, depth+1)
	default:
		return true
	}
}

func (record *ApplicationEffects) resolveOwnedTypes(sub Substitution) {
	// #2297: a row an annotated binder WRITES (`g: (int) -> int ! {e}`) stays
	// explicit when an inferred binder resolves to it too — `letrec h = g`
	// binds h at an inference variable that becomes g's type. Marking e
	// implicit there dropped it from h's calls as if h were an unannotated
	// callback parameter whose caller pays. Clause applications only: bodies
	// keep the 1.0 rule exactly (#2521 is the body change, for 1.1).
	written := make(map[string]bool)
	for _, typ := range record.ownedTypes {
		if _, inferred := typ.(*TVar2); inferred {
			continue
		}
		for _, fn := range dataArrowsWith(ApplySubstitution(sub, typ), nil, nil) {
			if !fn.ImplicitEffectContract && !fn.ConcreteEffectContract && fn.EffectRow != nil && fn.EffectRow.Tail != nil {
				if row := zonkApplicationRow(sub, &Row{Kind: EffectRow, Labels: map[string]Type{}, Tail: fn.EffectRow.Tail}); row != nil && row.Tail != nil {
					written[row.Tail.Name] = true
				}
			}
		}
	}
	for _, typ := range record.ownedTypes {
		resolved := ApplySubstitution(sub, typ)
		_, inferred := typ.(*TVar2)
		if fn, ok := resolved.(*TFunc2); ok && fn.ImplicitEffectContract {
			inferred = true
		}
		// #2314: a record/list/tuple/Option binder whose data-position arrows
		// carry ImplicitEffectContract tails owns those tails implicitly too,
		// matching implicitRowsAbove after substitution resolves aliases/TVars.
		for _, fn := range dataArrowsWith(resolved, nil, nil) {
			if fn.ImplicitEffectContract && !fn.ConcreteEffectContract && fn.EffectRow != nil && fn.EffectRow.Tail != nil {
				if row := zonkApplicationRow(sub, &Row{Kind: EffectRow, Labels: map[string]Type{}, Tail: fn.EffectRow.Tail}); row != nil && row.Tail != nil {
					if record.owned == nil {
						record.owned = make(map[string]bool)
					}
					record.owned[row.Tail.Name] = true
					if !written[row.Tail.Name] {
						if record.implicitOwned == nil {
							record.implicitOwned = make(map[string]bool)
						}
						record.implicitOwned[row.Tail.Name] = true
					}
				}
			}
		}
		// Curried callback binders own the latent rows in their return functions too.
		for name := range freeEffectRowVarsInType(resolved) {
			row := zonkApplicationRow(sub, &Row{Kind: EffectRow, Labels: map[string]Type{}, Tail: &RowVar{Name: name, Kind: EffectRow}})
			if row != nil && row.Tail != nil {
				if record.owned == nil {
					record.owned = make(map[string]bool)
				}
				record.owned[row.Tail.Name] = true
				if inferred && !written[row.Tail.Name] {
					if record.implicitOwned == nil {
						record.implicitOwned = make(map[string]bool)
					}
					record.implicitOwned[row.Tail.Name] = true
				}
			}
		}
	}
}

func (tc *CoreTypeChecker) registerApplicationClosure(nodeID uint64, solved Substitution) {
	raw, ok := tc.CoreTI.Get(nodeID)
	if !ok {
		return
	}
	rawSub := closeDeclaredEffectRow(raw, tc.effectAnnotsFull[nodeID])
	tc.forEachPendingApplication(func(_ uint64, record ApplicationEffects) ApplicationEffects {
		if record.closingRows == nil {
			record.closingRows = make(Substitution)
		}
		for name, closed := range rawSub {
			// Keep concrete effects from the solved closure, including ghost effects.
			for _, value := range solved {
				closed = value
				break
			}
			record.closingRows[name] = closed
		}
		return record
	})
}

// Return annotations and explicit effect rows bind generic rows just as callback
// parameter annotations do. Put those binders in the lambda's type-only scope.
func (tc *CoreTypeChecker) lambdaRowOwnerEnv(env *TypeEnv, id uint64) (*TypeEnv, error) {
	owners := freeEffectRowVarsInType(tc.returnTypeAnnots[id])
	row, err := ElaborateEffectRowWithBudgets(tc.effectAnnotsFull[id])
	if err != nil {
		return nil, err
	}
	if row != nil && row.Tail != nil {
		owners[row.Tail.Name] = true
	}
	if len(owners) == 0 {
		return env, nil
	}
	labels := make([]string, 0, len(owners))
	for name := range owners {
		labels = append(labels, name)
	}
	sort.Strings(labels)
	for _, name := range labels {
		env = env.Extend("$effect-owner-"+name, &Row{Kind: EffectRow, Labels: map[string]Type{}, Tail: &RowVar{Name: name, Kind: EffectRow}})
	}
	return env, nil
}
