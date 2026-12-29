package smt

import (
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/core"
	"github.com/sunholo-data/ailang/internal/types"
)

func TestDeclareRecordDatatype_QuotesReservedSMTSymbols(t *testing.T) {
	decl := DeclareRecordDatatype("Net", map[string]string{
		"lambda": "(Seq Int)",
		"n":      "Int",
		"let":    "Bool",
	})
	want := "(declare-datatype Net ((mk_Net ($fld_lambda (Seq Int)) ($fld_let Bool) ($fld_n Int))))"
	if decl != want {
		t.Fatalf("got:\n  %s\nwant:\n  %s", decl, want)
	}
}

func TestEncodeRecordAccessAndUpdate_QuotesReservedFieldName(t *testing.T) {
	netType := &types.TRecord{
		TypeName: "Net",
		Fields: map[string]types.Type{
			"lambda": &types.TCon{Name: "int"},
			"n":      &types.TCon{Name: "int"},
		},
	}
	params := []FunctionParam{
		{Name: "net", Type: netType},
	}
	body := &core.RecordAccess{
		Record: &core.Var{Name: "net"},
		Field:  "lambda",
	}
	meta := &core.DeclMeta{
		Name:   "bump",
		IsPure: true,
		Contracts: []*core.Contract{
			{
				Kind: core.RequiresKind,
				Expr: &core.BinOp{
					Op: ">=",
					Left: &core.RecordAccess{
						Record: &core.Var{Name: "net"},
						Field:  "lambda",
					},
					Right: &core.Lit{Kind: core.IntLit, Value: int64(0)},
				},
			},
			{
				Kind: core.EnsuresKind,
				Expr: &core.BinOp{
					Op:    ">=",
					Left:  &core.Var{Name: "result"},
					Right: &core.Lit{Kind: core.IntLit, Value: int64(0)},
				},
			},
		},
	}

	res, err := EncodeFunction("bump", params, body, "Int", meta, nil)
	if err != nil {
		t.Fatalf("EncodeFunction failed: %v", err)
	}
	if !strings.Contains(res.SMTLib, "($fld_lambda Int)") {
		t.Errorf("expected mangled accessor in datatype declaration, got:\n%s", res.SMTLib)
	}
	if !strings.Contains(res.SMTLib, "($fld_lambda $p_net)") {
		t.Errorf("expected mangled accessor in expression, got:\n%s", res.SMTLib)
	}

	if Z3Available() {
		vr, err := Solve(res.SMTLib, DefaultSolverConfig())
		if err != nil {
			t.Fatalf("Z3 Solve error: %v\nSMT-LIB:\n%s", err, res.SMTLib)
		}
		if vr.Status != StatusVerified {
			t.Fatalf("expected StatusVerified, got %s (err=%s)\nSMT-LIB:\n%s", vr.Status, vr.Error, res.SMTLib)
		}
	}
}
