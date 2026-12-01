package types

import (
	"fmt"
	"testing"
)

// M-EFFECT-LATENT-NESTED-CALLBACKS Phase 3 (AC7): erase ⊆ charge.
//
// The #1326 contract says an implicit callback's effects are the CALLER's to
// pay: the callee body erases the implicit tail (site c, implicitRowsAbove) and
// every call site charges it (site a, resolvedCallbackMask). #2525: a concrete
// contract's compatibility tail is erased too, and charged through
// ApplicationEffects.ContractRows (contractTailsOf). #1718 was the two
// disagreeing. For soundness, any tail a callee body can erase — through the
// parameter binder itself or any binder destructured out of it (tuple, list,
// Option/ADT payload, record field) — must belong to an arrow that the call
// site charges for that parameter.
//
// The check is exhaustive over a generated family of parameter shapes (every
// data container, nested to depth 2, alias-wrapped, with implicit, concrete and
// row-polymorphic arrows), so a new container shape added to one site and not
// the other turns it red.

func invariantArrows() map[string]func(tail string) *TFunc2 {
	return map[string]func(string) *TFunc2{
		"implicit": func(tail string) *TFunc2 { return latentArrow(tail) },
		"concrete": func(tail string) *TFunc2 {
			fn := latentArrow(tail, "IO")
			fn.ImplicitEffectContract, fn.ConcreteEffectContract = false, true
			fn.ContractLabels = []string{"IO"}
			return fn
		},
		"rowpoly": func(tail string) *TFunc2 {
			fn := latentArrow(tail)
			fn.ImplicitEffectContract = false
			return fn
		},
	}
}

func invariantWrappers() map[string]func(Type) Type {
	return map[string]func(Type) Type{
		"list":   func(t Type) Type { return &TList{Element: t} },
		"array":  func(t Type) Type { return &TArray{Element: t} },
		"map":    func(t Type) Type { return &TMap{Key: TString, Value: t} },
		"tuple":  func(t Type) Type { return &TTuple{Elements: []Type{t, TInt}} },
		"option": func(t Type) Type { return &TApp{Constructor: &TCon{Name: "Option"}, Args: []Type{t}} },
		"record": func(t Type) Type { return &TRecord{Fields: map[string]Type{"f": t, "x": TInt}} },
		"open":   func(t Type) Type { return &TRecordOpen{Fields: map[string]Type{"f": t}} },
		"row2":   func(t Type) Type { return &TRecord2{Row: &Row{Kind: RecordRow, Labels: map[string]Type{"f": t}}} },
	}
}

// dataSubterms lists t and every type reachable from it through data
// positions: the binder types a pattern match over t can introduce.
func dataSubterms(t Type, expand func(Type) Type) []Type {
	out := []Type{t}
	var children []Type
	switch x := expand(t).(type) {
	case *TList:
		children = []Type{x.Element}
	case *TArray:
		children = []Type{x.Element}
	case *TMap:
		children = []Type{x.Key, x.Value}
	case *TTuple:
		children = x.Elements
	case *TApp:
		children = x.Args
	case *TRecord:
		for _, name := range sortedTypeKeys(x.Fields) {
			children = append(children, x.Fields[name])
		}
	case *TRecordOpen:
		for _, name := range sortedTypeKeys(x.Fields) {
			children = append(children, x.Fields[name])
		}
	case *TRecord2:
		for _, name := range sortedTypeKeys(x.Row.Labels) {
			children = append(children, x.Row.Labels[name])
		}
	}
	for _, c := range children {
		out = append(out, dataSubterms(c, expand)...)
	}
	return out
}

func assertEraseWithinCharge(t *testing.T, tc *CoreTypeChecker, name string, param Type) {
	t.Helper()
	charged := map[string]bool{}
	mask := tc.resolvedCallbackMask(&TFunc2{Params: []Type{param}, EffectRow: EmptyEffectRow(), Return: TInt})
	if len(mask) == 1 && mask[0] {
		for _, fn := range tc.dataArrows(param) {
			if isLatentCallback(fn) {
				charged[fn.EffectRow.Tail.Name] = true
			}
		}
	}
	// #2525: a concrete contract's tail is charged at every reference to the
	// callee, mask or not: bind it to {Env} and ContractExtras must see Env.
	// Every concrete arrow anywhere in the parameter is tried (allArrows does
	// not share callerSuppliedArrows' walk), so a position the charge side
	// misses shows up below as an erased, uncharged tail.
	for _, fn := range allArrows(param, tc.effectAliasHead) {
		if !fn.ConcreteEffectContract || fn.EffectRow == nil || fn.EffectRow.Tail == nil {
			continue
		}
		tail := fn.EffectRow.Tail.Name
		bound := map[string]Type{tail: &Row{Kind: EffectRow, Labels: map[string]Type{"Env": TUnit}}}
		callee := &TFunc2{Params: []Type{param}, EffectRow: EmptyEffectRow(), Return: TInt}
		// The declaration's substitution reaches an alias body only through
		// fixContractExtras (contractExtrasOf with sub).
		if extras := tc.contractExtrasOf(callee.Substitute(bound), Substitution(bound), nil); extras != nil && extras.Labels["Env"] != nil {
			charged[tail] = true
		}
	}
	base := NewTypeEnv()
	for _, b := range bodyBinders(param, tc.effectAliasHead) {
		for tail := range base.Extend("b", b.typ).implicitRowsAbove(base, tc.effectAliasHead, nil) {
			// An implicit row reached through a callback's RESULT (an ANF
			// temporary of `mk()`) is erased but not charged: the pre-existing
			// unannotated-callback gap tracked separately (review of #2542,
			// i03). Concrete contracts are held to erase within charge everywhere.
			if b.result && !concreteTail(b.typ, tail, tc.effectAliasHead) {
				continue
			}
			if !charged[tail] {
				t.Errorf("%s: callee body erases tail %s (binder %s) that no call site charges (mask=%v)", name, tail, b.typ, mask)
			}
		}
	}
}

type bodyBinder struct {
	typ    Type
	result bool // reached through an arrow (a result temporary or a lambda's parameter)
}

// bodyBinders lists the binder types a callee body can introduce holding a
// value its CALLER supplied, by polarity, independently of
// callerSuppliedArrows: a parameter's data subterms (patterns); the data
// subterms of a caller-supplied callback's result (an ANF temporary of `mk()`
// and patterns over it); and the parameters of a lambda the callee itself
// writes and hands to a caller-supplied callback (`h(func(k) …)` gives k the
// callee's polarity, and k's own parameters the caller's again).
func bodyBinders(param Type, expand func(Type) Type) []bodyBinder {
	var out []bodyBinder
	var walk func(t Type, callerSupplies, nested bool, depth int)
	walk = func(t Type, callerSupplies, nested bool, depth int) {
		if depth > 5 {
			return
		}
		for _, sub := range dataSubterms(t, expand) {
			if callerSupplies {
				out = append(out, bodyBinder{sub, nested})
			}
			if fn, ok := expand(sub).(*TFunc2); ok {
				for _, p := range fn.Params {
					walk(p, !callerSupplies, true, depth+1)
				}
				walk(fn.Return, callerSupplies, true, depth+1)
			}
		}
	}
	walk(param, true, false, 0)
	return out
}

// allArrows is every arrow in t: data positions, parameters and results.
func allArrows(t Type, expand func(Type) Type) []*TFunc2 {
	var out []*TFunc2
	var walk func(Type, int)
	walk = func(t Type, depth int) {
		if t == nil || depth > 8 {
			return
		}
		for _, sub := range dataSubterms(t, expand) {
			if fn, ok := expand(sub).(*TFunc2); ok {
				out = append(out, fn)
				for _, p := range fn.Params {
					walk(p, depth+1)
				}
				walk(fn.Return, depth+1)
			}
		}
	}
	walk(t, 0)
	return out
}

func concreteTail(t Type, tail string, expand func(Type) Type) bool {
	for _, fn := range allArrows(t, expand) {
		if fn.ConcreteEffectContract && fn.EffectRow != nil && fn.EffectRow.Tail != nil && fn.EffectRow.Tail.Name == tail {
			return true
		}
	}
	return false
}

// taking is an unannotated callback `(t) -> int`.
func taking(t Type) Type {
	fn := latentArrow("ε_take")
	fn.Params = []Type{t}
	return fn
}

// returning is an unannotated callback `() -> t`.
func returning(t Type) Type {
	fn := latentArrow("ε_ret")
	fn.Params, fn.Return = nil, t
	return fn
}

func TestLatentEraseWithinCharge(t *testing.T) {
	tc := NewCoreTypeChecker()
	n := 0
	for an, mk := range invariantArrows() {
		tail := "ε_" + an
		tc.RegisterTypeAlias("A_"+an, &TRecord{Fields: map[string]Type{"f": mk(tail)}})
		assertEraseWithinCharge(t, tc, an+"/alias_record", &TCon{Name: "A_" + an})
		for wn, wrap := range invariantWrappers() {
			assertEraseWithinCharge(t, tc, fmt.Sprintf("%s/%s", an, wn), wrap(mk(tail)))
			// #2542 review: the contract in a callback's RESULT (`mk: () ->
			// Option[int -> int ! {IO}]`), the result inside data, and twice.
			assertEraseWithinCharge(t, tc, fmt.Sprintf("%s/returns/%s", an, wn), returning(wrap(mk(tail))))
			assertEraseWithinCharge(t, tc, fmt.Sprintf("%s/%s/returns", an, wn), wrap(returning(mk(tail))))
			assertEraseWithinCharge(t, tc, fmt.Sprintf("%s/returns/returns/%s", an, wn), returning(returning(wrap(mk(tail)))))
			// #2542 review, dn03: a parameter of a parameter of a parameter
			// is the caller's again; one level down is the callee's.
			assertEraseWithinCharge(t, tc, fmt.Sprintf("%s/takes/takes/%s", an, wn), taking(taking(wrap(mk(tail)))))
			assertEraseWithinCharge(t, tc, fmt.Sprintf("%s/takes/%s", an, wn), taking(wrap(mk(tail))))
			assertEraseWithinCharge(t, tc, fmt.Sprintf("%s/returns/takes/takes/%s", an, wn), returning(taking(taking(wrap(mk(tail))))))
			n += 7
			for wn2, wrap2 := range invariantWrappers() {
				assertEraseWithinCharge(t, tc, fmt.Sprintf("%s/%s/%s", an, wn2, wn), wrap2(wrap(mk(tail))))
				assertEraseWithinCharge(t, tc, fmt.Sprintf("%s/%s/alias", an, wn2), wrap2(&TCon{Name: "A_" + an}))
				n += 2
			}
		}
	}
	if n < 100 {
		t.Fatalf("generated only %d shapes", n)
	}
}
