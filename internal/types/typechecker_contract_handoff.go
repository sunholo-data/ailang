package types

import (
	"sort"

	"github.com/sunholo-data/ailang/internal/typedast"
)

// One rule for an explicit concrete callback contract (#2295, #2525):
//
//	g: A -> B ! {IO}   elaborates to   g: A -> B ! {IO | ε_annot}
//
// The labels are the contract: whoever uses g inside the binder — a direct
// call (applicationCallRow, #1826) or a hand-off to an effect-polymorphic
// callee (implicitRowsAbove) — pays exactly {IO}. The open tail is
// compatibility: it is what an argument performs BEYOND the contract, and the
// supplier of that argument pays it, at the application that hands the value
// over. A lambda argument was always charged its body where it is written; a
// named function (`apply(leak, 1)` with `leak ! {IO, Env}`) or any other
// function value was charged nothing, so the tail bound `{Env}` and no
// function declared it (#2525).
//
// contractTails records, at publication, the tail of every concrete-contract
// arrow in a data position of the instantiated callee's parameters (the fresh
// instance of ε_annot); ContractRows is what each resolved to once the
// declaration's substitution is known.

// publishApplicationWithContracts is publishApplicationWithCallee plus the
// callee's concrete-contract tails (callee: its instantiated type).
func (tc *CoreTypeChecker) publishApplicationWithContracts(id uint64, mask []bool, row *Row, ctx *InferenceContext, args []typedast.TypedNode, callee Type) {
	tc.publishApplicationWithCallee(id, mask, row, ctx, args)
	tc.publishContractTails(id, callee)
}

// publishContractTails records the callee's concrete-contract tails for the
// application id. callee is the instantiated callee type before unification.
func (tc *CoreTypeChecker) publishContractTails(id uint64, callee Type) {
	fn, ok := tc.effectAliasHead(callee).(*TFunc2)
	if !ok {
		return
	}
	tails := tc.contractTailsOf(fn.Params)
	if len(tails) == 0 {
		return
	}
	record := tc.applicationEffects[id]
	record.contractTails = tails
	tc.applicationEffects[id] = record
}

// contractTailsOf is the tail of every concrete-contract arrow in a data
// position of params — exactly the arrows implicitRowsAbove lets a callee
// body erase, so erase ⊆ charge holds for them too.
func (tc *CoreTypeChecker) contractTailsOf(params []Type) []string {
	var tails []string
	for _, param := range params {
		for _, arrow := range tc.dataArrows(param) {
			if arrow.ConcreteEffectContract && arrow.EffectRow != nil && arrow.EffectRow.Tail != nil {
				tails = append(tails, arrow.EffectRow.Tail.Name)
			}
		}
	}
	sort.Strings(tails)
	return tails
}

// resolveContractRows resolves each recorded tail under the publication
// substitution. What it bound to is charged at this application, except a
// tail the enclosing binder does not own as a written row: an implicit or
// concrete-contract tail of the binder's own parameter is ITS caller's to pay
// (the same rule one level up), and a tail nothing owns was bound to nothing
// beyond the contract.
//
// A written row handed to a contract (`h: A -> B ! {e}` passed for
// `g: A -> B ! {IO}`) makes the row unifier split e into `{IO | ρu}` and bind
// the contract tail to ρu: "e beyond IO". That fresh name is no binder's to
// declare, so the charge is e itself (e ⊇ ρu) — what calling h costs.
func (record *ApplicationEffects) resolveContractRows(sub, safe Substitution) {
	record.ContractRows = nil
	for _, name := range record.contractTails {
		row := zonkApplicationRow(safe, rowVarRow(name))
		if row == nil {
			continue
		}
		if row.Tail != nil && (!record.owned[row.Tail.Name] || record.implicitOwned[row.Tail.Name]) {
			row.Tail = nil
		}
		if row.Tail != nil {
			// publicationSubstitution keeps an owned variable's binding out of
			// safe (its identity is the binder's); a binding to a CLOSED row is
			// a fact, not an identity — `let h = {mk: box}` owns box's
			// instantiated tail, which the solve closes.
			if closed := zonkApplicationRow(sub, rowVarRow(row.Tail.Name)); closed != nil && closed.Tail == nil {
				labels := cloneApplicationRow(row)
				labels.Tail = nil
				if union, err := CheckedUnionEffectRows(labels, closed); err == nil {
					row = union // nil: pure
				}
			}
		}
		if row != nil && row.Tail != nil {
			if written := record.writtenRowSplitTo(sub, row.Tail.Name); written != "" {
				row.Tail = &RowVar{Name: written, Kind: EffectRow}
			}
		}
		if row == nil || len(row.Labels) == 0 && row.Tail == nil {
			continue
		}
		record.ContractRows = append(record.ContractRows, row)
	}
}

// writtenRowSplitTo names the owned written row whose resolution ends in the
// tail rest (and is not rest itself), or "" when there is none.
func (record *ApplicationEffects) writtenRowSplitTo(sub Substitution, rest string) string {
	names := make([]string, 0, len(record.owned))
	for name := range record.owned {
		if name != rest && !record.implicitOwned[name] {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	for _, name := range names {
		if resolved := zonkApplicationRow(sub, rowVarRow(name)); resolved != nil && resolved.Tail != nil && resolved.Tail.Name == rest {
			return name
		}
	}
	return ""
}

func rowVarRow(name string) *Row {
	return &Row{Kind: EffectRow, Labels: map[string]Type{}, Tail: &RowVar{Name: name, Kind: EffectRow}}
}
