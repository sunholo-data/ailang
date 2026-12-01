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
