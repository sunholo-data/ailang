package types

import (
	"fmt"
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
	var extras *Row
	chargeArrow := func(arrow *TFunc2, includeOpenTail bool) {
		if arrow.EffectRow == nil {
			return
		}
		if !arrow.ConcreteEffectContract && !arrow.ImplicitEffectContract && (!includeOpenTail || arrow.EffectRow.Tail == nil) {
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
	}
	// Pass 1 (pre-substitution type): sees arrows that originally carried open
	// row tails (! {e}, ! {IO | ε}, annotation-less) without mistaking a closed
	// function substituted into a polymorphic type variable (e.g. length([logIt])).
	callerSuppliedArrows(typ, false, tc.effectAliasHead, work, func(arrow *TFunc2, _ bool) {
		chargeArrow(arrow, true)
	})
	// Pass 2 (post-substitution type): sees contract/implicit arrows revealed
	// when a pattern- or lambda-bound TVar2 resolves to a function value
	// (e.g. Some(ff) => ff(leak, 1)).
	if sub != nil {
		resolved := ApplySubstitution(sub, typ)
		if resolved != typ {
			callerSuppliedArrows(resolved, false, tc.effectAliasHead, work, func(arrow *TFunc2, _ bool) {
				chargeArrow(arrow, false)
			})
		}
	}
	return extras
}

// callerSuppliedArrows visits every arrow at a position whose value the
// CALLER supplies, starting from a value of type t that the caller supplies
// (a parameter; callerSupplies=false starts from a value the callee supplies,
// such as a referenced function). Polarity: data positions (list, tuple,
// record, Option, alias — dataArrowsWith) and an arrow's result keep it; an
// arrow's parameters flip it. So for a parameter
// `h: ((int -> int ! {IO}) -> int) -> int`, h is the caller's, h's parameter
// is supplied by the callee that calls h, and THAT one's parameter — the
// `int -> int ! {IO}` — is the caller's again (#2542 review, dn03).
// nested reports an arrow reached through an arrow boundary (a result or a
// parameter) rather than a data position of t itself. The effect-row erasure
// (implicitRowsAbove) and the charge (ContractExtras) both use this walk, so
// what a callee body may erase is exactly what its callers pay.
//
// Cycle-safety, for a type reached across an arrow boundary, per polarity:
//   - the same node is walked once (a shared subtree is otherwise walked once
//     per path: 1.9s against 0.25s on a doubling chain);
//   - an equal alias application is walked once (`type Stream[a] = { head: a,
//     tail: () -> Stream[a] }` repeats Stream[a] forever);
//   - an alias application that GROWS an earlier one on the same path (its
//     arguments contain the earlier arguments: `type Grow[a] = { next: () ->
//     Grow[[a]] }`) at the same polarity is not expanded again: only its
//     arguments are walked. Its body's arrows, and their tails, were visited
//     at the earlier application; what is new can only be in the arguments.
//     Limitation (#2563): callerSuppliedArrows only has expand, not each
//     alias's parameter variance, so growth arguments are walked at the
//     application's polarity rather than each parameter's body-use polarity.
//     That is exact for covariant parameters; for a contravariant parameter
//     such as `type ContraGrow[a] = { f: a -> int, next: () -> ContraGrow[a -> int] }`,
//     walking at the application polarity can over-approximate the argument
//     itself and miss a doubly-flipped sub-arrow inside it.
//
// The depth is bounded like dataArrowsWith's.
func callerSuppliedArrows(t Type, callerSupplies bool, expand func(Type) Type, work *unifyWork, visit func(fn *TFunc2, nested bool)) {
	firstArrows := dataArrowsWith(t, expand, work)
	if len(firstArrows) == 0 {
		return
	}
	type polarKey struct {
		node     Type
		supplies bool
	}
	type application struct {
		head     string
		args     []Type
		supplies bool
	}
	var walkedNodes map[polarKey]bool
	var walkedApps map[string]bool
	var canon *typeCanon
	var walk func(t Type, supplies, nested bool, path []application, depth int)
	walk = func(t Type, supplies, nested bool, path []application, depth int) {
		if t == nil {
			return
		}
		if depth > maxDataArrowDepth {
			panic(latentDataDepthExceeded{})
		}
		if nested {
			if walkedNodes == nil {
				walkedNodes = make(map[polarKey]bool)
				walkedApps = make(map[string]bool)
				canon = newTypeCanon()
			}
			if walkedNodes[polarKey{t, supplies}] {
				return
			}
			walkedNodes[polarKey{t, supplies}] = true
			if key, ok := aliasApplicationKey(t, canon); ok {
				key = fmt.Sprintf("%s|%t", key, supplies)
				if walkedApps[key] {
					return
				}
				walkedApps[key] = true
			}
			if app, ok := t.(*TApp); ok {
				if con, ok := app.Constructor.(*TCon); ok {
					_, args := decomposeApp(app)
					for _, earlier := range path {
						if earlier.supplies == supplies && earlier.head == con.KeyOf() && grows(args, earlier.args, canon) {
							// Walk growth arguments at the application's polarity
							// (see body-use polarity limitation note above, #2563).
							for _, arg := range args {
								walk(arg, supplies, true, path, depth+1)
							}
							return
						}
					}
					path = append(path[:len(path):len(path)], application{con.KeyOf(), args, supplies})
				}
			}
		}
		arrows := firstArrows
		if nested {
			arrows = dataArrowsWith(t, expand, work)
		}
		for _, fn := range arrows {
			if supplies {
				visit(fn, nested)
			}
			for _, param := range fn.Params {
				walk(param, !supplies, true, path, depth+1)
			}
			walk(fn.Return, supplies, true, path, depth+1)
		}
	}
	walk(t, callerSupplies, false, nil, 0)
}

// grows reports whether the arguments of an alias application properly
// contain an earlier application's arguments (`[[a]]` after `[a]`).
func grows(args, earlier []Type, c *typeCanon) bool {
	inside := make(map[int]bool)
	var collect func(Type, int)
	collect = func(t Type, depth int) {
		if t == nil || depth > maxDataArrowDepth {
			return
		}
		inside[c.id(t)] = true
		switch x := t.(type) {
		case *TList:
			collect(x.Element, depth+1)
		case *TArray:
			collect(x.Element, depth+1)
		case *TMap:
			collect(x.Key, depth+1)
			collect(x.Value, depth+1)
		case *TTuple:
			for _, e := range x.Elements {
				collect(e, depth+1)
			}
		case *TApp:
			collect(x.Constructor, depth+1)
			for _, a := range x.Args {
				collect(a, depth+1)
			}
		case *TFunc2:
			for _, p := range x.Params {
				collect(p, depth+1)
			}
			collect(x.Return, depth+1)
		case *TRecord:
			for _, name := range sortedTypeKeys(x.Fields) {
				collect(x.Fields[name], depth+1)
			}
		}
	}
	same := len(args) == len(earlier)
	for i, a := range args {
		if same && c.id(a) != c.id(earlier[i]) {
			same = false
		}
		collect(a, 0)
	}
	if same {
		return false
	}
	for _, e := range earlier {
		if !inside[c.id(e)] {
			return false
		}
	}
	return len(earlier) > 0
}
