package types

import (
	"fmt"
	"strings"
	"testing"
)

// A reference whose parameter is an exponentially expanding alias overruns
// the contract scan's own budget. fixContractExtras must keep that failure
// for the validator (ContractExtras returns it) rather than charge nothing:
// a silently empty scan would under-charge. In the pipeline the IFC
// parameter-work bound usually reports such a declaration first
// (TestCheckBlowup_ExponentialArgumentsHitTheBudget), so this is pinned here.
func TestContractExtrasScanOverrunIsReported(t *testing.T) {
	tc := NewCoreTypeChecker()
	a, b := &TVar2{Name: "a", Kind: Star}, &TVar2{Name: "b", Kind: Star}
	con := func(i int, x, y Type) Type {
		return &TApp{Constructor: &TCon{Name: fmt.Sprintf("P%d", i)}, Args: []Type{x, y}}
	}
	tc.RegisterTypeAlias("P0", &TTuple{Elements: []Type{a, b}})
	tc.RegisterTypeAliasParams("P0", []string{"a", "b"})
	const levels = 24
	for i := 1; i <= levels; i++ {
		ab := &TTuple{Elements: []Type{a, b}}
		ba := &TTuple{Elements: []Type{b, a}}
		name := fmt.Sprintf("P%d", i)
		tc.RegisterTypeAlias(name, &TTuple{Elements: []Type{con(i-1, ab, b), con(i-1, a, ba)}})
		tc.RegisterTypeAliasParams(name, []string{"a", "b"})
	}
	ref := &TFunc2{Params: []Type{con(levels, TInt, TString)}, EffectRow: EmptyEffectRow(), Return: TInt}
	tc.CoreTI.Set(7, ref)
	tc.contractRefs.pending = []uint64{7}
	tc.fixContractExtras(nil)
	extras, err := tc.ContractExtras(7)
	if err == nil || !strings.Contains(err.Error(), "work") {
		t.Fatalf("an overrun scan must be reported, got extras=%v err=%v", extras, err)
	}
}

func collectVisitedArrows(t Type, callerSupplies bool, expand func(Type) Type) []*TFunc2 {
	var visited []*TFunc2
	callerSuppliedArrows(t, callerSupplies, expand, nil, func(fn *TFunc2, _ bool) {
		visited = append(visited, fn)
	})
	return visited
}

func containsArrow(arrows []*TFunc2, target *TFunc2) bool {
	for _, fn := range arrows {
		if fn == target {
			return true
		}
	}
	return false
}

func containsTail(arrows []*TFunc2, tail string) bool {
	for _, fn := range arrows {
		if fn.EffectRow != nil && fn.EffectRow.Tail != nil && fn.EffectRow.Tail.Name == tail {
			return true
		}
	}
	return false
}

// Issue #2563 (P6): stopping at any repeated alias head (instead of only
// growing repeats at the same polarity) misses body arrows on polarity flips
// and either misses covariant or wrongly visits contravariant non-growing args.
func TestCallerSuppliedArrows_P6_NonGrowingRepeatNotStopped(t *testing.T) {
	t.Run("polarity_flip_visits_body_arrow", func(t *testing.T) {
		tc := NewCoreTypeChecker()
		a := &TVar2{Name: "a", Kind: Star}
		run := latentArrow("ε_run", "IO")
		pingOf := func(arg Type) Type {
			return &TApp{Constructor: &TCon{Name: "Ping"}, Args: []Type{arg}}
		}
		tc.RegisterTypeAlias("Ping", &TRecord{Fields: map[string]Type{
			"run": run,
			"next": &TFunc2{
				EffectRow: EmptyEffectRow(),
				Return: &TFunc2{
					Params:    []Type{pingOf(a)},
					EffectRow: EmptyEffectRow(),
					Return:    TInt,
				},
			},
		}})
		tc.RegisterTypeAliasParams("Ping", []string{"a"})

		root := &TFunc2{EffectRow: EmptyEffectRow(), Return: pingOf(TString)}
		visited := collectVisitedArrows(root, false, tc.effectAliasHead)
		if !containsTail(visited, "ε_run") {
			t.Fatalf("non-growing repeated alias head flipped polarity: expected ε_run to be visited, got %v", visited)
		}
	})

	t.Run("different_arg_contravariant_not_visited", func(t *testing.T) {
		tc := NewCoreTypeChecker()
		a := &TVar2{Name: "a", Kind: Star}
		// Wrap callback in a named alias so typeCanon keys Flip[CB] stably
		// across alias expansions.
		tc.RegisterTypeAlias("CB", latentArrow("ε_cb", "IO"))
		cb := &TCon{Name: "CB"}
		flipOf := func(arg Type) Type {
			return &TApp{Constructor: &TCon{Name: "Flip"}, Args: []Type{arg}}
		}
		tc.RegisterTypeAlias("Flip", &TRecord{Fields: map[string]Type{
			"use":  &TFunc2{Params: []Type{a}, EffectRow: EmptyEffectRow(), Return: TInt},
			"next": &TFunc2{EffectRow: EmptyEffectRow(), Return: flipOf(cb)},
		}})
		tc.RegisterTypeAliasParams("Flip", []string{"a"})

		root := &TFunc2{EffectRow: EmptyEffectRow(), Return: flipOf(TString)}
		visited := collectVisitedArrows(root, true, tc.effectAliasHead)
		if containsTail(visited, "ε_cb") {
			t.Fatalf("non-growing repeat puts CB in contravariant param: must not visit ε_cb, got %v", visited)
		}
	})

	t.Run("different_arg_covariant_visited", func(t *testing.T) {
		tc := NewCoreTypeChecker()
		a := &TVar2{Name: "a", Kind: Star}
		tc.RegisterTypeAlias("CB", latentArrow("ε_cb", "IO"))
		cb := &TCon{Name: "CB"}
		swOf := func(arg Type) Type {
			return &TApp{Constructor: &TCon{Name: "Sw"}, Args: []Type{arg}}
		}
		tc.RegisterTypeAlias("Sw", &TRecord{Fields: map[string]Type{
			"get":  a,
			"next": &TFunc2{EffectRow: EmptyEffectRow(), Return: swOf(cb)},
		}})
		tc.RegisterTypeAliasParams("Sw", []string{"a"})

		root := &TFunc2{EffectRow: EmptyEffectRow(), Return: swOf(TString)}
		visited := collectVisitedArrows(root, true, tc.effectAliasHead)
		if !containsTail(visited, "ε_cb") {
			t.Fatalf("non-growing repeat puts CB in covariant field: expected ε_cb to be visited, got %v", visited)
		}
	})
}

// Issue #2563 (P7): node dedup must track polarity so a shared arrow pointer
// seen first in a callee-supplied parameter is still visited in a
// caller-supplied return.
func TestCallerSuppliedArrows_P7_NodeDedupTracksPolarity(t *testing.T) {
	cb := latentArrow("ε_cb", "IO")
	outer := &TFunc2{Params: []Type{cb}, EffectRow: EmptyEffectRow(), Return: cb}
	visited := collectVisitedArrows(outer, true, nil)
	if !containsArrow(visited, cb) {
		t.Fatalf("shared node seen at supplies=false must still be visited at supplies=true, got %v", visited)
	}
}

// Issue #2563 (P8): alias-application dedup keys must track polarity. Using
// two distinct *TApp pointers isolates walkedApps from walkedNodes.
func TestCallerSuppliedArrows_P8_AliasAppDedupTracksPolarity(t *testing.T) {
	tc := NewCoreTypeChecker()
	cb := latentArrow("ε_cb", "IO")
	tc.RegisterTypeAlias("Box", &TRecord{Fields: map[string]Type{"cb": cb}})
	tc.RegisterTypeAliasParams("Box", []string{"a"})

	b1 := &TApp{Constructor: &TCon{Name: "Box"}, Args: []Type{TInt}}
	b2 := &TApp{Constructor: &TCon{Name: "Box"}, Args: []Type{TInt}}
	outer := &TFunc2{Params: []Type{b1}, EffectRow: EmptyEffectRow(), Return: b2}

	visited := collectVisitedArrows(outer, true, tc.effectAliasHead)
	if !containsTail(visited, "ε_cb") {
		t.Fatalf("distinct alias apps with same key across polarities must visit ε_cb at supplies=true, got %v", visited)
	}
}

// Issue #2563 (P9): when alias growth stops, growth arguments must still be
// walked so arrows introduced by the growing argument are not dropped.
func TestCallerSuppliedArrows_P9_GrowthArgumentsWalked(t *testing.T) {
	tc := NewCoreTypeChecker()
	a := &TVar2{Name: "a", Kind: Star}
	cb := latentArrow("ε_cb", "IO")
	growOf := func(arg Type) Type {
		return &TApp{Constructor: &TCon{Name: "Grow"}, Args: []Type{arg}}
	}
	tc.RegisterTypeAlias("Grow", &TRecord{Fields: map[string]Type{
		"val":  a,
		"next": &TFunc2{EffectRow: EmptyEffectRow(), Return: growOf(&TTuple{Elements: []Type{a, cb}})},
	}})
	tc.RegisterTypeAliasParams("Grow", []string{"a"})

	root := &TFunc2{EffectRow: EmptyEffectRow(), Return: growOf(TInt)}
	visited := collectVisitedArrows(root, true, tc.effectAliasHead)
	if !containsTail(visited, "ε_cb") {
		t.Fatalf("growth argument arrow ε_cb must be visited when growth stops, got %v", visited)
	}
}

// Issue #2563: a growing alias reached at the opposite polarity must still
// expand its body once at the new polarity before growth stops at that polarity.
func TestCallerSuppliedArrows_GrowthStopsAtMatchingPolarityOnly(t *testing.T) {
	tc := NewCoreTypeChecker()
	a := &TVar2{Name: "a", Kind: Star}
	run := latentArrow("ε_run", "IO")
	cpOf := func(arg Type) Type {
		return &TApp{Constructor: &TCon{Name: "ContraPing"}, Args: []Type{arg}}
	}
	tc.RegisterTypeAlias("ContraPing", &TRecord{Fields: map[string]Type{
		"run": run,
		"next": &TFunc2{
			EffectRow: EmptyEffectRow(),
			Return: &TFunc2{
				Params:    []Type{cpOf(&TList{Element: a})},
				EffectRow: EmptyEffectRow(),
				Return:    TInt,
			},
		},
	}})
	tc.RegisterTypeAliasParams("ContraPing", []string{"a"})

	root := &TFunc2{EffectRow: EmptyEffectRow(), Return: cpOf(TInt)}
	visited := collectVisitedArrows(root, false, tc.effectAliasHead)
	if !containsTail(visited, "ε_run") {
		t.Fatalf("growing alias flipped polarity: expected ε_run to be visited at supplies=true, got %v", visited)
	}
}
