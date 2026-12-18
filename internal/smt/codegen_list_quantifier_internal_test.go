package smt

import (
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/core"
)

func TestMatchHOFCall_StdlistAll(t *testing.T) {
	body := &core.App{
		Func: &core.VarGlobal{Ref: core.GlobalRef{Module: "std/list", Name: "all"}},
		Args: []core.CoreExpr{
			&core.Lambda{
				Params: []string{"g"},
				Body:   &core.Var{Name: "g"},
			},
			&core.Var{Name: "basis"},
		},
	}

	call, ok := matchHOFCall(body)
	if !ok {
		t.Fatal("expected matchHOFCall to match std/list.all with literal lambda")
	}
	if call.Kind != HOFAll {
		t.Errorf("got kind %v, want HOFAll", call.Kind)
	}
	if call.Kind.String() != "all" {
		t.Errorf("got kind string %q, want %q", call.Kind.String(), "all")
	}
	if !isDirectListQuantifier(call) {
		t.Error("expected first-order std/list.all to be a direct list quantifier")
	}
	if !AllHigherOrderIsInlinable(body) {
		t.Error("expected AllHigherOrderIsInlinable to accept std/list.all with literal lambda")
	}
	// Direct list quantifiers are left for encodeApp rather than bounded-unrolled.
	if calls := IsInlinableHOF(body); len(calls) != 0 {
		t.Errorf("expected IsInlinableHOF to skip direct list quantifier, got %d calls", len(calls))
	}
}

func TestIsDirectListQuantifier_FallbackOnNestedMap(t *testing.T) {
	// all(\ys. length(map(\y. y + 1, ys)) > 0, xss) contains a non-quantifier HOF
	// inside its lambda body, so it falls back to bounded specialization.
	innerMap := &core.App{
		Func: &core.VarGlobal{Ref: core.GlobalRef{Module: "std/list", Name: "map"}},
		Args: []core.CoreExpr{
			&core.Lambda{Params: []string{"y"}, Body: &core.Var{Name: "y"}},
			&core.Var{Name: "ys"},
		},
	}
	outerAll := &core.App{
		Func: &core.VarGlobal{Ref: core.GlobalRef{Module: "std/list", Name: "all"}},
		Args: []core.CoreExpr{
			&core.Lambda{Params: []string{"ys"}, Body: innerMap},
			&core.Var{Name: "xss"},
		},
	}

	call, ok := matchHOFCall(outerAll)
	if !ok {
		t.Fatal("expected matchHOFCall to match outer all")
	}
	if isDirectListQuantifier(call) {
		t.Error("expected all with nested map in lambda body to NOT be a direct list quantifier")
	}
	calls := IsInlinableHOF(outerAll)
	if len(calls) != 1 || calls[0].Kind != HOFAll {
		t.Fatalf("expected IsInlinableHOF to collect fallback HOFAll, got %v", calls)
	}
}

func TestSpecializeAll_Structure(t *testing.T) {
	lam := &core.Lambda{
		Params: []string{"x"},
		Body: &core.App{
			Func: &core.VarGlobal{Ref: core.GlobalRef{Module: "$builtin", Name: "gt_Int"}},
			Args: []core.CoreExpr{
				&core.Var{Name: "x"},
				&core.Lit{Kind: core.IntLit, Value: int64(0)},
			},
		},
	}
	specBody, specName := SpecializeAll("allPos", lam, "xs")
	if specName != "_all_spec_allPos" {
		t.Errorf("got specName %q, want %q", specName, "_all_spec_allPos")
	}
	ifExpr, ok := specBody.(*core.If)
	if !ok {
		t.Fatalf("expected *core.If, got %T", specBody)
	}
	baseLit, ok := ifExpr.Then.(*core.Lit)
	if !ok || baseLit.Kind != core.BoolLit || baseLit.Value != true {
		t.Errorf("expected empty-list base case to be true, got %v", ifExpr.Then)
	}
}

func TestEncodeListQuantifier_FreshBinders(t *testing.T) {
	allCall := &core.App{
		Func: &core.VarGlobal{Ref: core.GlobalRef{Module: "std/list", Name: "all"}},
		Args: []core.CoreExpr{
			&core.Lambda{Params: []string{"g"}, Body: &core.Var{Name: "g"}},
			&core.Var{Name: "basis"},
		},
	}
	got, err := EncodeExpr(allCall)
	if err != nil {
		t.Fatalf("EncodeExpr(all) error: %v", err)
	}
	if !strings.HasPrefix(got, "(forall (($lq_i_") || !strings.Contains(got, "(seq.len basis)") || !strings.Contains(got, "(seq.nth basis ") {
		t.Errorf("unexpected forall encoding: %s", got)
	}

	anyCall := &core.App{
		Func: &core.VarGlobal{Ref: core.GlobalRef{Module: "std/list", Name: "any"}},
		Args: []core.CoreExpr{
			&core.Lambda{Params: []string{"g"}, Body: &core.Var{Name: "g"}},
			&core.Var{Name: "basis"},
		},
	}
	gotAny, err := EncodeExpr(anyCall)
	if err != nil {
		t.Fatalf("EncodeExpr(any) error: %v", err)
	}
	if !strings.HasPrefix(gotAny, "(exists (($lq_i_") || !strings.Contains(gotAny, "(seq.len basis)") || !strings.Contains(gotAny, "(seq.nth basis ") {
		t.Errorf("unexpected exists encoding: %s", gotAny)
	}
}
