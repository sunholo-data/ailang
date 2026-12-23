package types

import (
	"fmt"
	"sort"
	"strings"

	"github.com/sunholo-data/ailang/internal/ast"
)

// M-EFFECT-LATENT-NESTED-CALLBACKS (#1718, #1826): ONE answer to "what does
// calling the function values inside this value cost?". The callee mask, the
// per-argument callback rows, the implicit-ownership set and the App constraint
// row all read a function value's latent row through these helpers, so a tail
// erased inside a callee body is charged at every call site.

// maxDataArrowDepth matches the defensive limit in types/traverse. Repeated
// type nodes stop cycles; an expanding alias that never repeats a node must fail
// compilation rather than return incomplete callback effects.
const maxDataArrowDepth = 1000

// dataArrowsWith returns the arrows reachable from t through DATA positions
// only: list/array elements, map key and value, tuple elements, type-application
// arguments, record fields (TRecord, TRecordOpen, TRecord2 labels). It never
// descends into an arrow's parameters or return — calling a stored function is
// what costs its row; its parameters are the callee's business.
//
// expand, when non-nil, resolves an alias head at each level (effectAliasHead).
// Cycle-safety: track active source and expanded nodes, matching types/traverse.
// Finite data nesting is fully visited up to the defensive traversal limit;
// exceeding that limit raises a typed failure returned by inference as an error.
// Record fields are visited in sorted order so the result is deterministic.
//
// work is the declaration's budget (type_work.go): every node visited is a
// step, so an alias whose expansion is exponentially larger than its source
// ends in TC_TYPE_WORK_001 (nil: a budget of its own, at the floor).
// isArrowFreeLeafAfterExpand reports whether t is a leaf non-arrow node after
// optional alias expansion.
func isArrowFreeLeafAfterExpand(t Type, expand func(Type) Type) bool {
	if t == nil {
		return true
	}
	if expand != nil {
		t = expand(t)
	}
	switch t.(type) {
	case nil, *TCon, *TVar, *TVar2, *RowVar:
		return true
	}
	return false
}

// hasNoDataArrowsFast rejects common ground/flat data types (leaves and flat
// records of leaves, including expanded record aliases) without allocating map
// state or sorting field slices (#2903). Returns true only when t provably
// contains zero *TFunc2 nodes in data positions.
func hasNoDataArrowsFast(t Type, expand func(Type) Type, work *unifyWork) bool {
	if t == nil {
		return true
	}
	cur := t
	if expand != nil {
		cur = expand(cur)
	}
	switch x := cur.(type) {
	case nil:
		if work != nil {
			work.expandStep()
		}
		return true
	case *TCon, *TVar, *TVar2, *RowVar:
		if work != nil {
			work.expandStep()
		}
		return true
	case *TRecord:
		for _, ft := range x.Fields {
			if !isArrowFreeLeafAfterExpand(ft, expand) {
				return false
			}
		}
		if work != nil {
			work.expandStep()
			for range x.Fields {
				work.expandStep()
			}
		}
		return true
	case *TRecord2:
		if x.Row != nil {
			for _, ft := range x.Row.Labels {
				if !isArrowFreeLeafAfterExpand(ft, expand) {
					return false
				}
			}
			if work != nil {
				work.expandStep()
				for range x.Row.Labels {
					work.expandStep()
				}
			}
			return true
		}
		if work != nil {
			work.expandStep()
		}
		return true
	}
	return false
}

func dataArrowsWith(t Type, expand func(Type) Type, work *unifyWork) []*TFunc2 {
	if hasNoDataArrowsFast(t, expand, work) {
		return nil
	}
	if work == nil {
		work = newUnifyWork(ast.Pos{}, nil)
	}
	var out []*TFunc2
	// seen: onPath while a node is being walked, walked once it is done. A
	// walked node (a type shared by substitution or alias expansion, `(t, t)`)
	// adds only arrows already in out, and the callers union their rows.
	// Without it a DAG was walked once per path, 2^n for n doublings
	// (#2308/#2329).
	const onPath, walked = 1, 2
	seen := make(map[Type]uint8)
	// An alias expands to fresh nodes each time, so its applications are
	// also remembered by head and arguments, compared by structure (a
	// `(a, a)` argument is a fresh tuple in every expansion): two applications
	// of one alias to equal arguments expand to the same type, which is walked
	// once. Allocated on the first alias met.
	//
	// What the scan remembers is capped like the IFC memo (65,536 entries):
	// past the cap no key is built and a finished node is forgotten (only the
	// path is kept, for cycles), so an expansion that defeats sharing costs
	// time against the budget, not memory.
	var expanded map[string]bool
	var canon *typeCanon
	retain := func() bool {
		n := len(seen) + len(expanded)
		if canon != nil {
			n += len(canon.ids) + len(canon.intern)
		}
		return n < ifcBoundMemoLimit
	}
	done := func(node Type) {
		if retain() {
			seen[node] = walked
		} else {
			delete(seen, node)
		}
	}
	var walk func(Type, int)
	walk = func(t Type, depth int) {
		if t == nil || seen[t] != 0 {
			return
		}
		if depth > maxDataArrowDepth {
			panic(latentDataDepthExceeded{})
		}
		work.expandStep()
		seen[t] = onPath
		defer done(t)
		if expand != nil {
			original := t
			var key string
			if expanded != nil && retain() {
				if k, ok := aliasApplicationKey(original, canon); ok {
					if expanded[k] {
						return
					}
					key = k
				}
			}
			t = expand(t)
			if t == nil {
				return
			}
			if t != original {
				if seen[t] != 0 {
					return
				}
				if expanded == nil {
					expanded, canon = map[string]bool{}, newTypeCanon()
					key, _ = aliasApplicationKey(original, canon)
				}
				if key != "" {
					expanded[key] = true
				}
				seen[t] = onPath
				defer done(t)
			}
		}
		switch x := t.(type) {
		case *TFunc2:
			out = append(out, x)
		case *TList:
			walk(x.Element, depth+1)
		case *TArray:
			walk(x.Element, depth+1)
		case *TMap:
			walk(x.Key, depth+1)
			walk(x.Value, depth+1)
		case *TTuple:
			for _, e := range x.Elements {
				walk(e, depth+1)
			}
		case *TApp:
			for _, a := range x.Args {
				walk(a, depth+1)
			}
		case *TRecord:
			for _, name := range sortedTypeKeys(x.Fields) {
				walk(x.Fields[name], depth+1)
			}
		case *TRecordOpen:
			for _, name := range sortedTypeKeys(x.Fields) {
				walk(x.Fields[name], depth+1)
			}
		case *TRecord2:
			if x.Row != nil {
				for _, name := range sortedTypeKeys(x.Row.Labels) {
					walk(x.Row.Labels[name], depth+1)
				}
			}
		}
	}
	walk(t, 0)
	return out
}

// aliasApplicationKey identifies an application by its head and the canonical
// numbers of its arguments (typeCanon), so equal applications reached by two
// paths, or rebuilt by two expansions, share a key.
func aliasApplicationKey(t Type, c *typeCanon) (string, bool) {
	switch x := t.(type) {
	case *TCon:
		return x.KeyOf(), true
	case *TApp:
		head, args := decomposeApp(x)
		con, ok := head.(*TCon)
		if !ok {
			return "", false
		}
		var b strings.Builder
		b.WriteString(con.KeyOf())
		for _, a := range args {
			fmt.Fprintf(&b, "|%d", c.id(a))
		}
		return b.String(), true
	}
	return "", false
}

func sortedTypeKeys(m map[string]Type) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// dataArrows is dataArrowsWith expanding alias heads at every level.
func (tc *CoreTypeChecker) dataArrows(t Type) []*TFunc2 {
	return dataArrowsWith(t, tc.effectAliasHead, tc.declWork)
}

// isLatentCallback reports an arrow whose effects are the CALLER's to pay at a
// hand-off: an open row that is not a concrete (callee-owned) contract.
func isLatentCallback(fn *TFunc2) bool {
	return fn.EffectRow != nil && fn.EffectRow.Tail != nil && !fn.ConcreteEffectContract
}

// latentRow is the cost of invoking fn: its row, with a ConcreteEffectContract's
// L1-open compatibility tail closed — the rule applicationCallRow already applies
// to a direct callee. A row-less arrow costs nothing.
func latentRow(fn *TFunc2) *Row {
	if fn.EffectRow == nil {
		return EmptyEffectRow()
	}
	row := cloneApplicationRow(fn.EffectRow)
	if fn.ConcreteEffectContract {
		row.Tail = nil
	}
	return row
}

// nestedLatentRow unions latentRow over the data-position arrows of t. Each
// arrow's row is first passed through zonk (nil = identity); a tail the caller
// owns implicitly (`implicitOwned`) is the caller's caller's to pay and is
// dropped per arrow, as the validator does for a top-level ImplicitCallbacks
// row. Two remaining distinct tails are an irreducible #616 conflict: the result
// is nil (never first-wins), so a masked argument trips the validator's
// fail-loud missing-callback-row invariant. No arrows also yields nil.
func nestedLatentRow(arrows []*TFunc2, zonk func(*Row) *Row, implicitOwned, owned map[string]bool) *Row {
	var acc *Row
	for _, fn := range arrows {
		row := latentRow(fn)
		if zonk != nil {
			row = zonk(row)
		}
		if row.Tail != nil {
			if implicitOwned[row.Tail.Name] {
				row.Tail = nil
			} else if owned != nil && fn.ImplicitEffectContract && !fn.ConcreteEffectContract && !owned[row.Tail.Name] {
				// M-EFFECT-CALLBACK-TAIL-OWNERSHIP / #2314: after the
				// declaration's solve, an implicit-contract arrow tail that
				// nothing constrained and no enclosing scope owns resolves to {}.
				// Any labels already unified into row.Labels are preserved.
				row.Tail = nil
			}
		}
		union, err := CheckedUnionEffectRows(acc, row)
		if err != nil {
			return nil
		}
		if union == nil { // UnionEffectRows spells "pure" as nil
			union = EmptyEffectRow()
		}
		acc = union
	}
	return acc
}

// nestedLatentMask reports whether a non-arrow parameter type nests, in a data
// position, an arrow whose effects the caller must pay at the hand-off.
func (tc *CoreTypeChecker) nestedLatentMask(param Type) bool {
	if _, top := param.(*TFunc2); top {
		return false
	}
	for _, fn := range tc.dataArrows(param) {
		if isLatentCallback(fn) {
			return true
		}
	}
	return false
}
