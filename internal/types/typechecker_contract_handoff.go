package types

import (
	"sort"

	"github.com/sunholo-data/ailang/internal/ast"
)

// One rule for an explicit concrete callback contract (#2295, #2525):
//
//	g: A -> B ! {IO}   elaborates to   g: A -> B ! {IO | ε_annot}
//
// The labels are the contract: whoever uses g inside the binder — a direct
// call (applicationCallRow, #1826) or a hand-off to an effect-polymorphic
// callee (implicitRowsAbove) — pays exactly {IO}. The open tail is
// compatibility: what an argument performs BEYOND the contract.
//
// That tail is bound wherever a function whose parameter carries the
// contract is instantiated: applied (`apply(leak, 1)`), passed as a value at
// a wider type (`callWith(apply, 1)` with `f: (int -> int ! {IO, Env}, int)
// -> …`), stored (`{ run: apply }`), or bound by a pattern (`Some(ff) =>
// ff(leak, 1)`). Every such use is a reference to the function, so the
// effect validator charges, at every reference, the labels its parameters'
// contracts were instantiated with beyond the contract (ContractExtras). A
// lambda argument was always charged its body where it is written; a named
// function or any other function value was charged nothing (#2525).
//
// Only labels are charged. A tail that is still a variable after the
// declaration is solved is one a binder above owns — an implicit or contract
// tail of the enclosing function's own parameter, or a written `! {e}` — and
// the enclosing function's own caller is charged for it at ITS references.

// ContractLabelsOf is the sorted label set of a written concrete contract.
func ContractLabelsOf(row *Row) []string {
	if row == nil || len(row.Labels) == 0 {
		return nil
	}
	labels := make([]string, 0, len(row.Labels))
	for label := range row.Labels {
		labels = append(labels, label)
	}
	sort.Strings(labels)
	return labels
}

// contractRefState tracks the references (Var, VarGlobal) inferred since the
// last declaration was solved, and the extras fixed for each.
type contractRefState struct {
	pending []uint64
	extras  map[uint64]*Row
	errs    map[uint64]error // a scan that ran out of work: reported by the validator
}

// ContractExtras is what the reference at node id costs: for each
// concrete-contract arrow in a data position of its type's parameters (#1718's
// positions: the parameter itself, list, tuple, record, Option, alias), the
// labels its row carries beyond the contract it was written with. nil when
// there are none. It is fixed when the reference's declaration is solved
// (fixContractExtras), so the extras are concrete labels; a reference inferred
// on a path that never solves a declaration is computed here, on its type.
func (tc *CoreTypeChecker) ContractExtras(id uint64) (extras *Row, err error) {
	if err := tc.contractRefs.errs[id]; err != nil {
		return nil, err
	}
	if fixed, done := tc.contractRefs.extras[id]; done {
		return cloneApplicationRow(fixed), nil
	}
	typ, ok := tc.CoreTI.Get(id)
	if !ok {
		return nil, nil
	}
	return tc.scanContractExtras(typ, nil, newUnifyWork(ast.Pos{}, nil))
}

// scanContractExtras runs contractExtrasOf on its own work budget: a
// reference to a function whose parameter is an exponentially expanding alias
// is a failure of THIS scan, reported where the reference is validated, and
// never pre-empts the diagnostic the declaration itself would get.
func (tc *CoreTypeChecker) scanContractExtras(typ Type, sub Substitution, work *unifyWork) (extras *Row, err error) {
	defer recoverLatentDataDepth(&err)
	return tc.contractExtrasOf(typ, sub, work), nil
}

// fixContractExtras computes ContractExtras for the references of the
// declaration just solved, under its substitution and its work budget. An
// alias body is expanded afresh from its definition, so the tail of a
// contract inside one (`type Ports = { run: (int -> int ! {IO}, int) -> … }`)
// is only resolved by the declaration's own substitution, sub.
func (tc *CoreTypeChecker) fixContractExtras(sub Substitution) {
	if tc.contractRefs.extras == nil {
		tc.contractRefs.extras = make(map[uint64]*Row)
		tc.contractRefs.errs = make(map[uint64]error)
	}
	work := newUnifyWork(ast.Pos{}, func() int { return len(tc.declNodes) })
	for _, id := range tc.contractRefs.pending {
		if typ, ok := tc.CoreTI.Get(id); ok {
			extras, err := tc.scanContractExtras(typ, sub, work)
			tc.contractRefs.extras[id] = extras
			if err != nil {
				tc.contractRefs.errs[id] = err
			}
		}
	}
	tc.contractRefs.pending = tc.contractRefs.pending[:0]
}

func (tc *CoreTypeChecker) contractExtrasOf(typ Type, sub Substitution, work *unifyWork) *Row {
	fn, ok := tc.effectAliasHead(typ).(*TFunc2)
	if !ok {
		return nil
	}
	var extras *Row
	for _, param := range fn.Params {
		callerSuppliedArrows(param, tc.effectAliasHead, work, func(arrow *TFunc2, _ bool) {
			if !arrow.ConcreteEffectContract || arrow.EffectRow == nil {
				return
			}
			contract := make(map[string]bool, len(arrow.ContractLabels))
			for _, label := range arrow.ContractLabels {
				contract[label] = true
			}
			row := arrow.EffectRow
			if sub != nil {
				row = zonkApplicationRow(sub, row)
			}
			for label, value := range row.Labels {
				if contract[label] {
					continue
				}
				if extras == nil {
					extras = EmptyEffectRow()
				}
				extras.Labels[label] = value
			}
		})
	}
	return extras
}

// callerSuppliedArrows visits every arrow in a caller-supplied (negative)
// position of a parameter type t: its data positions (dataArrowsWith: the
// parameter itself, list, tuple, record, Option, alias) and, recursively, the
// result of every arrow found there and that result's data positions — a
// callback's result is the caller's value too (`mk: int -> Option[int -> int
// ! {IO}]`). An arrow's own parameters are supplied by the callee, so they are
// not visited. returned reports an arrow reached through a result. The
// effect-row erasure (implicitRowsAbove) and the charge (ContractExtras) both
// use this walk, so what a callee body may erase is what its callers pay.
//
// Cycle-safety: a result already walked — the same node, or an equal alias
// application (aliasApplicationKey, as dataArrowsWith keys them; never
// String(), which is unbounded through a doubling alias) — is not walked
// again, and the depth is bounded like dataArrowsWith's.
func callerSuppliedArrows(t Type, expand func(Type) Type, work *unifyWork, visit func(fn *TFunc2, returned bool)) {
	walkedNodes := make(map[Type]bool)
	walkedApps := make(map[string]bool)
	canon := newTypeCanon()
	var walk func(Type, bool, int)
	walk = func(t Type, returned bool, depth int) {
		if t == nil {
			return
		}
		if depth > maxDataArrowDepth {
			panic(latentDataDepthExceeded{})
		}
		if returned {
			if walkedNodes[t] {
				return
			}
			walkedNodes[t] = true
			if key, ok := aliasApplicationKey(t, canon); ok {
				if walkedApps[key] {
					return
				}
				walkedApps[key] = true
			}
		}
		for _, fn := range dataArrowsWith(t, expand, work) {
			visit(fn, returned)
			walk(fn.Return, true, depth+1)
		}
	}
	walk(t, false, 0)
}
