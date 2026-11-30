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

// resolveContractRows resolves each recorded tail under the declaration's
// substitution (sub, plus the rows #1091 closed). What it bound to is charged
// at this application:
//
//   - labels and a closed binding are charged as they are;
//   - a remaining tail that a caller-owned row resolves to — an implicit or
//     concrete-contract tail of the enclosing binder's own parameter — is ITS
//     caller's to pay (the same rule one level up), and is dropped;
//   - a remaining tail a written row resolves to is charged as that row. A
//     written row handed to a contract (`h: A -> B ! {e}` passed for
//     `g: A -> B ! {IO}`) is split by the unifier into `{IO | ρu}` with the
//     contract tail bound to ρu, "e beyond IO"; ρu is no binder's to declare,
//     so the charge is e itself (e ⊇ ρu) — what calling h costs;
//   - a tail nothing owns was bound to nothing beyond the contract.
//
// Rows are compared after resolution because the solve merges names: a
// literal's `on_chunk: … ! {IO}` handed to a record field's `… ! {IO}`
// parameter leaves both tails as one fresh variable.
func (record *ApplicationEffects) resolveContractRows(sub Substitution) {
	record.ContractRows = nil
	if len(record.contractTails) == 0 {
		return
	}
	full := make(Substitution, len(sub)+len(record.closingRows))
	for name, value := range sub {
		full[name] = value
	}
	for name, closed := range record.closingRows {
		if resolved := zonkApplicationRow(sub, rowVarRow(name)); resolved != nil && resolved.Tail != nil {
			full[resolved.Tail.Name] = closed
		}
		full[name] = closed
	}
	resolvedTail := func(name string) string {
		if r := zonkApplicationRow(full, rowVarRow(name)); r != nil && r.Tail != nil {
			return r.Tail.Name
		}
		return ""
	}
	callerOwned := map[string]bool{}
	written := map[string]string{}
	names := make([]string, 0, len(record.owned))
	for name := range record.owned {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		tail := resolvedTail(name)
		if tail == "" {
			continue
		}
		if record.implicitOwned[name] {
			callerOwned[tail] = true
		} else if prev, seen := written[tail]; !seen || prev == tail && name != tail {
			written[tail] = name // prefer the binder's own name over the unifier's
		}
	}
	for _, name := range record.contractTails {
		row := zonkApplicationRow(full, rowVarRow(name))
		if row == nil {
			continue
		}
		if row.Tail != nil {
			if w, ok := written[row.Tail.Name]; ok && !callerOwned[row.Tail.Name] {
				row.Tail = &RowVar{Name: w, Kind: EffectRow}
			} else {
				row.Tail = nil
			}
		}
		if len(row.Labels) == 0 && row.Tail == nil {
			continue
		}
		record.ContractRows = append(record.ContractRows, row)
	}
}

func rowVarRow(name string) *Row {
	return &Row{Kind: EffectRow, Labels: map[string]Type{}, Tail: &RowVar{Name: name, Kind: EffectRow}}
}
