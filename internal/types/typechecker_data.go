package types

import (
	"fmt"
	"maps"
	"slices"

	"github.com/sunholo-data/ailang/internal/ast"
	"github.com/sunholo-data/ailang/internal/core"
	"github.com/sunholo-data/ailang/internal/typedast"
)

// inferRecord infers type of record construction
func (tc *CoreTypeChecker) inferRecord(ctx *InferenceContext, rec *core.Record) (*typedast.TypedRecord, *TypeEnv, error) {
	fields := make(map[string]typedast.TypedNode)
	fieldTypes := make(map[string]Type)
	var allEffects []*Row

	// Sorted, not map order: inference allocates fresh variables, and their
	// names must not depend on Go's map iteration (#2076).
	for _, name := range slices.Sorted(maps.Keys(rec.Fields)) {
		value := rec.Fields[name]
		valueNode, _, err := tc.inferCore(ctx, value)
		if err != nil {
			return nil, ctx.env, err
		}
		fields[name] = valueNode
		fieldTypes[name] = getType(valueNode)
		allEffects = append(allEffects, getEffectRow(valueNode))
	}

	// Create record type - use TRecord2 if flag is set
	var recordType Type
	if tc.useRecordsV2 {
		recordType = &TRecord2{
			Row: &Row{
				Kind:   RecordRow,
				Labels: fieldTypes,
				Tail:   nil, // Closed record literal
			},
		}
	} else {
		recordType = &TRecord{Fields: fieldTypes}
	}

	return &typedast.TypedRecord{
		TypedExpr: typedast.TypedExpr{
			NodeID:    rec.ID(),
			Span:      rec.Span(),
			Type:      recordType,
			EffectRow: ctx.unionEffectList(allEffects),
			Core:      rec,
		},
		Fields: fields,
	}, ctx.env, nil
}

// inferRecordAccess infers type of field access
func (tc *CoreTypeChecker) inferRecordAccess(ctx *InferenceContext, acc *core.RecordAccess) (*typedast.TypedRecordAccess, *TypeEnv, error) {
	// Infer record type
	recordNode, _, err := tc.inferCore(ctx, acc.Record)
	if err != nil {
		return nil, ctx.env, err
	}

	// M-TYPECHECK-NO-AUTO-UNWRAP-RESULT (v0.20.0): reject .field access on
	// concretely-known multi-constructor ADTs. Without this gate the existing
	// row-unification path silently descends into the variant payload at
	// runtime — Ok unwraps to the success record (works), Err unwraps to the
	// error record then crashes on the next field lookup. The gate fires
	// here, BEFORE the TRecordOpen constraint, so the error message points
	// at the receiver instead of a confusing row-mismatch downstream.
	//
	// Receiver types that are still polymorphic (TVar) at this point pass
	// through the gate — by definition we don't yet know what they'll
	// resolve to; the gate only catches concretely-typed receivers (which
	// is the case for the `let r = step(...); r.field` pattern that
	// surfaced the bug class via motoko_ext_compaction_ai 0.1.3).
	if !tc.allowUnsafeFieldAccess {
		recvType := getType(recordNode)
		// Early gate: if the receiver type is concretely-known to be a
		// tagged union at this exact point (direct constructor app like
		// `Yes(...).field` or explicit annotation), reject with the
		// prescriptive error.
		if isTaggedUnion(recvType, constructorsForReceiver(recvType, tc.constructorTypes, tc.ctorADTModule)) {
			return nil, ctx.env, tc.makeRecordAccessOnTaggedUnionError(acc, recvType)
		}
		// Deferred gate: most receivers are still TVars at this point
		// because of let-generalization + instantiation (e.g.,
		// `let r = step(); r.field` where step returns Result).
		// Record the site for post-FinalizeSubstitutions verification —
		// VerifyTaggedUnionFieldAccesses then looks up the resolved
		// receiver type via CoreTI and re-checks. This is what catches
		// the motoko_ext_compaction_ai 0.1.3 shape.
		if recvID := acc.Record.ID(); recvID != 0 {
			tc.deferredFieldAccesses = append(tc.deferredFieldAccesses, deferredFieldAccess{
				receiverID: recvID,
				field:      acc.Field,
				position:   acc.Span().String(),
			})
		}
	}

	// Create fresh type variable for the field, and a fresh record row for the
	// rest of the record.
	//
	// #2210/#2221: the rest used to be one literal row "r" shared by every
	// access and update in a module. While record rows were never bound that
	// was harmless; once the shim's row is bound to the record's remaining
	// fields (unification_record_rows.go), a shared row would force `p.x` and
	// `q.y` on two different records to have the same remaining fields, and it
	// collided with a user-written `| r`. It changes the rendered interface of
	// an export over two shim records — `({x: b, ...a}, {y: b, ...a})` becomes
	// `({x: b, ...a}, {y: b, ...c})` — which is the correct type: the old one
	// claimed both records share their other fields.
	fieldType := ctx.freshTypeVar()
	rowVar := ctx.freshRecordRow()

	// The receiver must have the field: `recv ~ {f: α | r}` for a record
	// (TRecordOpen, so {id:int} unifies with {id:int, email:string}), or the
	// field of the record a newtype-record ADT wraps (#2239). Deferred until
	// the receiver's type is known (field_access_deferred.go).
	ctx.addConstraint(&fieldAccess{
		recv:      getType(recordNode),
		field:     acc.Field,
		fieldType: fieldType,
		row:       rowVar,
		path:      []string{"field access at " + acc.Span().String()},
	})

	return &typedast.TypedRecordAccess{
		TypedExpr: typedast.TypedExpr{
			NodeID:    acc.ID(),
			Span:      acc.Span(),
			Type:      fieldType,
			EffectRow: getEffectRow(recordNode),
			Core:      acc,
		},
		Record: recordNode,
		Field:  acc.Field,
	}, ctx.env, nil
}

// inferRecordUpdate infers type of record update: {base | field: value, ...}
// Uses constraint-based approach to handle type variables in base expression.
// Fix for M-BUG-RECORD-UPDATE-INFERENCE: Defers type checking to constraint solver.
func (tc *CoreTypeChecker) inferRecordUpdate(ctx *InferenceContext, upd *core.RecordUpdate) (typedast.TypedNode, *TypeEnv, error) {
	// 1. Infer base record type
	baseNode, _, err := tc.inferCore(ctx, upd.Base)
	if err != nil {
		return nil, ctx.env, err
	}

	baseType := getType(baseNode)

	// 2. Create fresh type variables for each field being updated
	// Sorted, not map order, so fresh names are deterministic (#2076).
	updateFields := slices.Sorted(maps.Keys(upd.Updates))
	fieldTypes := make(map[string]Type)
	for _, fieldName := range updateFields {
		fieldTypes[fieldName] = ctx.freshTypeVar()
	}

	// 3. Create row variable for other fields (row polymorphism): a fresh row,
	// as in inferRecordAccess. Unification binds it to the base record's other
	// fields, so the result (the base type) keeps them (#2221).
	rowVar := ctx.freshRecordRow()

	// 4. Create constraint: base must be a record with at least these fields
	// Using TRecordOpen allows the base to have additional fields
	expectedRecord := &TRecordOpen{
		Fields: fieldTypes,
		Row:    rowVar, // Open for additional fields
	}
	ctx.addConstraint(TypeEq{
		Left:  baseType,
		Right: expectedRecord,
		Path:  []string{"record update base at " + upd.Span().String()},
	})

	// 5. Type check updated field values
	updatedFields := make(map[string]typedast.TypedNode)
	for _, fieldName := range updateFields {
		fieldValue := upd.Updates[fieldName]
		valueNode, _, err := tc.inferCore(ctx, fieldValue)
		if err != nil {
			return nil, ctx.env, err
		}

		// Unify value type with expected field type
		ctx.addConstraint(TypeEq{
			Left:  getType(valueNode),
			Right: fieldTypes[fieldName],
			Path:  []string{"record update field '" + fieldName + "' at " + upd.Span().String()},
		})

		updatedFields[fieldName] = valueNode
	}

	// 6. Result type is same as base (record update preserves structure)
	// The constraint solver will resolve baseType to the concrete record type
	return &typedast.TypedRecord{
		TypedExpr: typedast.TypedExpr{
			NodeID:    upd.ID(),
			Span:      upd.Span(),
			Type:      baseType, // Will be resolved by constraint solver
			EffectRow: getEffectRow(baseNode),
			Core:      upd,
		},
		Fields: updatedFields,
	}, ctx.env, nil
}

// inferList infers type of list construction
func (tc *CoreTypeChecker) inferList(ctx *InferenceContext, list *core.List) (*typedast.TypedList, *TypeEnv, error) {
	if len(list.Elements) == 0 {
		// Empty list - polymorphic
		elemType := ctx.freshTypeVar()
		return &typedast.TypedList{
			TypedExpr: typedast.TypedExpr{
				NodeID:    list.ID(),
				Span:      list.Span(),
				Type:      &TList{Element: elemType},
				EffectRow: EmptyEffectRow(),
				Core:      list,
			},
			Elements: nil,
		}, ctx.env, nil
	}

	// Non-empty list - all elements must have same type
	var elements []typedast.TypedNode
	var allEffects []*Row

	firstElem, _, err := tc.inferCore(ctx, list.Elements[0])
	if err != nil {
		return nil, ctx.env, err
	}
	elements = append(elements, firstElem)
	allEffects = append(allEffects, getEffectRow(firstElem))
	elemType := getType(firstElem)

	for i := 1; i < len(list.Elements); i++ {
		elemNode, _, err := tc.inferCore(ctx, list.Elements[i])
		if err != nil {
			return nil, ctx.env, err
		}
		elements = append(elements, elemNode)
		allEffects = append(allEffects, getEffectRow(elemNode))

		// All elements must have same type
		ctx.addConstraint(TypeEq{
			Left:  getType(elemNode),
			Right: elemType,
			Path:  []string{fmt.Sprintf("list element %d at %s", i, list.Span())},
		})
	}

	return &typedast.TypedList{
		TypedExpr: typedast.TypedExpr{
			NodeID:    list.ID(),
			Span:      list.Span(),
			Type:      &TList{Element: elemType},
			EffectRow: ctx.unionEffectList(allEffects),
			Core:      list,
		},
		Elements: elements,
	}, ctx.env, nil
}

// inferArray infers type of array construction
func (tc *CoreTypeChecker) inferArray(ctx *InferenceContext, arr *core.Array) (*typedast.TypedArray, *TypeEnv, error) {
	if len(arr.Elements) == 0 {
		// Empty array - polymorphic
		elemType := ctx.freshTypeVar()
		return &typedast.TypedArray{
			TypedExpr: typedast.TypedExpr{
				NodeID:    arr.ID(),
				Span:      arr.Span(),
				Type:      &TArray{Element: elemType},
				EffectRow: EmptyEffectRow(),
				Core:      arr,
			},
			Elements: nil,
		}, ctx.env, nil
	}

	// Non-empty array - all elements must have same type
	var elements []typedast.TypedNode
	var allEffects []*Row

	firstElem, _, err := tc.inferCore(ctx, arr.Elements[0])
	if err != nil {
		return nil, ctx.env, err
	}
	elements = append(elements, firstElem)
	allEffects = append(allEffects, getEffectRow(firstElem))
	elemType := getType(firstElem)

	for i := 1; i < len(arr.Elements); i++ {
		elemNode, _, err := tc.inferCore(ctx, arr.Elements[i])
		if err != nil {
			return nil, ctx.env, err
		}
		elements = append(elements, elemNode)
		allEffects = append(allEffects, getEffectRow(elemNode))

		// All elements must have same type
		ctx.addConstraint(TypeEq{
			Left:  getType(elemNode),
			Right: elemType,
			Path:  []string{fmt.Sprintf("array element %d at %s", i, arr.Span())},
		})
	}

	return &typedast.TypedArray{
		TypedExpr: typedast.TypedExpr{
			NodeID:    arr.ID(),
			Span:      arr.Span(),
			Type:      &TArray{Element: elemType},
			EffectRow: ctx.unionEffectList(allEffects),
			Core:      arr,
		},
		Elements: elements,
	}, ctx.env, nil
}

// inferTuple infers type of tuple construction
func (tc *CoreTypeChecker) inferTuple(ctx *InferenceContext, tuple *core.Tuple) (*typedast.TypedTuple, *TypeEnv, error) {
	// Infer types for all elements
	var elements []typedast.TypedNode
	var elemTypes []Type
	var allEffects []*Row

	for _, elem := range tuple.Elements {
		elemNode, _, err := tc.inferCore(ctx, elem)
		if err != nil {
			return nil, ctx.env, err
		}
		elements = append(elements, elemNode)
		elemTypes = append(elemTypes, getType(elemNode))
		allEffects = append(allEffects, getEffectRow(elemNode))
	}

	return &typedast.TypedTuple{
		TypedExpr: typedast.TypedExpr{
			NodeID:    tuple.ID(),
			Span:      tuple.Span(),
			Type:      &TTuple{Elements: elemTypes},
			EffectRow: ctx.unionEffectList(allEffects),
			Core:      tuple,
		},
		Elements: elements,
	}, ctx.env, nil
}

// Helper functions

// isCoreValue checks if expression is a syntactic value (for value restriction)
func isCoreValue(expr core.CoreExpr) bool {
	switch e := expr.(type) {
	case *core.Lit, *core.Lambda:
		return true
	case *core.Var, *core.VarGlobal:
		// Variables are values if bound to values; a reference to another
		// module's binding is one too (#2393: `let f = inc` aliases it)
		return true
	case *core.Record:
		// Record is value if all fields are values
		for _, field := range e.Fields {
			if !isCoreValue(field) {
				return false
			}
		}
		return true
	case *core.List:
		// List is value if all elements are values
		for _, elem := range e.Elements {
			if !isCoreValue(elem) {
				return false
			}
		}
		return true
	case *core.Let:
		// ML's non-expansive rule: `let x = v1 in v2` is a value when both
		// parts are. A let the program wrote inside a binding's value stays
		// nested there (#2388), so `let f = (let k = 1 in \x. x)` and
		// `let f = { let k = 1; \x. x }` generalise like `let f = \x. x`,
		// while `let f = (let c = g(0) in \x. ...)` (a call) does not.
		return isCoreValue(e.Value) && isCoreValue(e.Body)
	case *core.LetRec:
		for _, b := range e.Bindings {
			if !isCoreValue(b.Value) {
				return false
			}
		}
		return isCoreValue(e.Body)
	default:
		return false
	}
}

// combineEffects combines two effect rows.
//
// M-EFFECT-ROW-SHOW-INTERP (#386): this function previously dropped every tail
// variable to Tail:nil whenever both inputs were non-empty, which unsoundly
// CLOSED an open row before its pending equality constraint was solved. For
// `println(show(x))` that materialized closed {} even though the pending
// `println` constraint separately resolved to {IO}, erasing IO.
//
// Inference callers go through InferenceContext.unionEffects, which resolves
// distinct-tail operands before calling this (#1958, typechecker_effect_union.go).
// This function itself:
//   - unions labels of both rows;
//   - preserves ONE shared tail when the operands agree on a tail (or only one
//     carries a tail) — an open row stays open;
//   - closes the row when two DISTINCT tails remain (see combineTails). It does
//     not fail: only operands that are still unresolved after unionEffects get
//     here, such as two genuinely distinct callback rows.
func combineEffects(e1, e2 *Row) *Row {
	if e1 == nil || (len(e1.Labels) == 0 && e1.Tail == nil) {
		return e2
	}
	if e2 == nil || (len(e2.Labels) == 0 && e2.Tail == nil) {
		return e1
	}

	// Combine labels
	combined := make(map[string]Type)
	for k, v := range e1.Labels {
		combined[k] = v
	}
	for k, v := range e2.Labels {
		combined[k] = v
	}

	// Merge provenance from both rows (e1 wins on conflict — first call site wins)
	var prov map[string]ast.Span
	if e1.Provenance != nil || e2.Provenance != nil {
		prov = make(map[string]ast.Span)
		for k, v := range e2.Provenance {
			prov[k] = v
		}
		for k, v := range e1.Provenance {
			prov[k] = v
		}
	}

	// Merge effect budgets and parameters so refinements survive the union.
	budgets := mergeBudgets(e1.Budgets, e2.Budgets)
	minBudgets := mergeBudgets(e1.MinBudgets, e2.MinBudgets)
	params := mergeEffectParams(e1.Params, e2.Params)

	// Tail handling: preserve a single shared/only tail instead of dropping it
	// to nil (the #386 bug). For the general structural-union callers (lets,
	// blocks, records, lists, tuples, branches, binops) two independent
	// subexpressions may each carry their own fresh open tail; unioning their
	// labels and keeping ONE open representative tail is a sound
	// over-approximation (the row stays open, absorbing further effects) and,
	// crucially, does NOT close an unresolved row to {}. The application path
	// (inferApp) enforces the stricter ≤1-tail invariant on its OWN published
	// node via assertSingleTailAfterAppSolve, after its operands have been
	// resolved by the application-local solver.
	tail := combineTails(e1.Tail, e2.Tail)

	return &Row{
		Kind:       EffectRow,
		Labels:     combined,
		Budgets:    budgets,
		MinBudgets: minBudgets,
		Params:     params,
		Provenance: prov,
		Tail:       tail,
	}
}

// combineTails returns the single tail that survives a union of two effect rows.
//   - both nil       -> nil   closed ∪ closed stays closed
//   - one nil        -> other closed ∪ open preserves the open tail
//   - equal names    -> t1    same SHARED tail survives (an open row stays open)
//   - distinct names -> nil   two independent open tails cannot be merged under
//     one name without unsoundly aliasing them ("same row variable with
//     different extensions" downstream), and this free function cannot mint a
//     fresh var; close conservatively. The critical #386 improvement over the
//     old code is that a SHARED or SINGLE tail is now PRESERVED (it was always
//     dropped to nil before), which is what let a nested pure call's open row be
//     prematurely closed. Distinct-tail unions remain closed, exactly as before.
//
// M-EFFECT-ROW-SHOW-INTERP (#386): a tail whose kind is NOT EffectRow (e.g. a
// stray record-row variable ρ that leaked into an effect position through an
// ANF/block let) is spurious and must never appear in an effect row — it would
// silently keep the row "open" and mask the real effect labels. Such tails are
// treated as closed (dropped) here so effect rows only ever carry effect tails.
func combineTails(t1, t2 *RowVar) *RowVar {
	t1 = effectTailOnly(t1)
	t2 = effectTailOnly(t2)
	switch {
	case t1 == nil:
		return t2
	case t2 == nil:
		return t1
	case t1.Name == t2.Name:
		return t1
	default:
		return nil
	}
}

// effectTailOnly returns tv only if it is an EffectRow-kinded row variable;
// otherwise nil (a non-effect tail must not survive in an effect row).
func effectTailOnly(tv *RowVar) *RowVar {
	if tv == nil {
		return nil
	}
	if tv.Kind.Equals(EffectRow) {
		return tv
	}
	return nil
}

// mergeBudgets unions two per-effect budget maps (b1 wins on key conflict).
func mergeBudgets(b1, b2 map[string]*int) map[string]*int {
	if b1 == nil && b2 == nil {
		return nil
	}
	out := make(map[string]*int)
	for k, v := range b2 {
		out[k] = v
	}
	for k, v := range b1 {
		out[k] = v
	}
	return out
}

// mergeEffectParams unions two per-effect parameter maps (p1 wins on conflict).
func mergeEffectParams(p1, p2 map[string]map[string]string) map[string]map[string]string {
	if p1 == nil && p2 == nil {
		return nil
	}
	out := make(map[string]map[string]string)
	for eff, kv := range p2 {
		inner := make(map[string]string, len(kv))
		for k, v := range kv {
			inner[k] = v
		}
		out[eff] = inner
	}
	for eff, kv := range p1 {
		inner, ok := out[eff]
		if !ok {
			inner = make(map[string]string, len(kv))
			out[eff] = inner
		}
		for k, v := range kv {
			inner[k] = v
		}
	}
	return out
}

// toInterfaceSlice converts []Type to []interface{}
func toInterfaceSlice(types []Type) []interface{} {
	result := make([]interface{}, len(types))
	for i, t := range types {
		result[i] = t
	}
	return result
}

// getType safely extracts Type from interface{}
func getType(node typedast.TypedNode) Type {
	if t := node.GetType(); t != nil {
		return t.(Type)
	}
	return nil
}

// getEffectRow safely extracts Row from interface{}
func getEffectRow(node typedast.TypedNode) *Row {
	if r := node.GetEffectRow(); r != nil {
		return r.(*Row)
	}
	return EmptyEffectRow()
}
