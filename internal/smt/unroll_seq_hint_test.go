package smt

import (
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/core"
	"github.com/sunholo-data/ailang/internal/types"
)

func TestUnrollRecursiveFunction_PropagatesListParamSortHint(t *testing.T) {
	strList := &types.TList{Element: types.TString}
	params := []FunctionParam{
		{Name: "xs", Type: strList},
		{Name: "acc", Type: strList},
	}

	makeBody := func(anfHoisted bool) core.CoreExpr {
		var recCall core.CoreExpr
		if anfHoisted {
			recCall = &core.Let{
				Name:  "$empty",
				Value: &core.List{},
				Body: &core.App{
					Func: &core.Var{Name: "diffHelper"},
					Args: []core.CoreExpr{&core.Var{Name: "xs"}, &core.Var{Name: "$empty"}},
				},
			}
		} else {
			recCall = &core.App{
				Func: &core.Var{Name: "diffHelper"},
				Args: []core.CoreExpr{&core.Var{Name: "xs"}, &core.List{}},
			}
		}
		return &core.If{
			Cond: &core.BinOp{Op: "==", Left: &core.Var{Name: "xs"}, Right: &core.Var{Name: "acc"}},
			Then: &core.Var{Name: "acc"},
			Else: recCall,
		}
	}

	for _, tc := range []struct {
		name string
		anf  bool
	}{
		{"direct_empty_list_arg", false},
		{"anf_hoisted_empty_list_arg", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			prevSorts := activeUserParamSorts
			prevResolved := activeResolvedCallees
			defer func() {
				activeUserParamSorts = prevSorts
				activeResolvedCallees = prevResolved
			}()
			activeUserParamSorts = nil
			activeResolvedCallees = nil

			res, err := UnrollRecursiveFunction(UnrollConfig{
				FuncName:   "diffHelper",
				Params:     params,
				Body:       makeBody(tc.anf),
				ReturnSort: "(Seq String)",
				Depth:      2,
			})
			if err != nil {
				t.Fatalf("UnrollRecursiveFunction failed: %v", err)
			}
			all := strings.Join(res.Declarations, "\n")
			if !strings.Contains(all, "(as seq.empty (Seq String))") {
				t.Fatalf("expected (as seq.empty (Seq String)) in unrolled decls, got:\n%s", all)
			}
			if strings.Contains(all, "(as seq.empty (Seq Int))") {
				t.Fatalf("unexpected (as seq.empty (Seq Int)) in unrolled decls, got:\n%s", all)
			}
			if activeUserParamSorts != nil {
				t.Fatalf("UnrollRecursiveFunction leaked activeUserParamSorts: %v", activeUserParamSorts)
			}
			if activeResolvedCallees != nil {
				t.Fatalf("UnrollRecursiveFunction leaked activeResolvedCallees: %v", activeResolvedCallees)
			}
		})
	}
}
