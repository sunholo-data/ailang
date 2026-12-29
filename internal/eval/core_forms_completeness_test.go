package eval

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/core"
)

type staticTestResolver struct {
	values map[core.GlobalRef]Value
}

func (r *staticTestResolver) ResolveValue(ref core.GlobalRef) (Value, error) {
	if v, ok := r.values[ref]; ok {
		return v, nil
	}
	return nil, fmt.Errorf("missing test global %s.%s", ref.Module, ref.Name)
}

// discoverCoreExprForms parses internal/core/*.go and returns the sorted names
// of every concrete type that defines a coreExpr() marker method.
func discoverCoreExprForms(t *testing.T) []string {
	t.Helper()
	coreDir := filepath.Join("..", "core")
	fset := token.NewFileSet()
	pkgs, err := parser.ParseDir(fset, coreDir, func(info fs.FileInfo) bool {
		return !strings.HasSuffix(info.Name(), "_test.go")
	}, 0)
	if err != nil {
		t.Fatalf("parse %s: %v", coreDir, err)
	}
	var forms []string
	seen := make(map[string]bool)
	for _, pkg := range pkgs {
		for _, file := range pkg.Files {
			for _, decl := range file.Decls {
				fn, ok := decl.(*ast.FuncDecl)
				if !ok || fn.Name.Name != "coreExpr" || fn.Recv == nil || len(fn.Recv.List) != 1 {
					continue
				}
				name := receiverTypeName(fn.Recv.List[0].Type)
				if name != "" && !seen[name] {
					seen[name] = true
					forms = append(forms, name)
				}
			}
		}
	}
	sort.Strings(forms)
	if len(forms) == 0 {
		t.Fatalf("discovered 0 coreExpr() implementations in %s", coreDir)
	}
	return forms
}

func receiverTypeName(expr ast.Expr) string {
	switch t := expr.(type) {
	case *ast.StarExpr:
		return receiverTypeName(t.X)
	case *ast.Ident:
		return t.Name
	default:
		return ""
	}
}

// discoverEvalCoreDispatchCases parses evalCoreDispatch in eval_expressions.go
// and returns the set of `*core.<Type>` cases present in its type switch.
func discoverEvalCoreDispatchCases(t *testing.T) map[string]bool {
	t.Helper()
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "eval_expressions.go", nil, 0)
	if err != nil {
		t.Fatalf("parse eval_expressions.go: %v", err)
	}
	cases := make(map[string]bool)
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Name.Name != "evalCoreDispatch" {
			continue
		}
		ast.Inspect(fn.Body, func(n ast.Node) bool {
			ts, ok := n.(*ast.TypeSwitchStmt)
			if !ok {
				return true
			}
			for _, stmt := range ts.Body.List {
				cc, ok := stmt.(*ast.CaseClause)
				if !ok {
					continue
				}
				for _, e := range cc.List {
					if star, ok := e.(*ast.StarExpr); ok {
						if sel, ok := star.X.(*ast.SelectorExpr); ok {
							cases[sel.Sel.Name] = true
						}
					}
				}
			}
			return false
		})
	}
	if len(cases) == 0 {
		t.Fatal("discovered 0 cases in evalCoreDispatch")
	}
	return cases
}

// TestCoreFormsCompleteness_TST_ONEENG_12 verifies M-VM-SINGLE-ENGINE
// TST-ONEENG-12: every CoreExpr form defined in internal/core is both handled
// in CoreEvaluator.evalCoreDispatch and executes cleanly through evalCore
// without hitting the "not implemented" default branch.
func TestCoreFormsCompleteness_TST_ONEENG_12(t *testing.T) {
	forms := discoverCoreExprForms(t)
	dispatchCases := discoverEvalCoreDispatchCases(t)

	for _, form := range forms {
		if !dispatchCases[form] {
			t.Errorf("Core form *core.%s is missing from CoreEvaluator.evalCoreDispatch", form)
		}
	}

	ev := newTestEvaluator()
	ev.env.Set("x", &IntValue{Value: 7})
	ev.SetGlobalResolver(&staticTestResolver{
		values: map[core.GlobalRef]Value{
			{Module: "testmod", Name: "g"}: &IntValue{Value: 99},
		},
	})

	samples := map[string]struct {
		expr core.CoreExpr
		want string
	}{
		"Var": {
			expr: &core.Var{Name: "x"},
			want: "7",
		},
		"VarGlobal": {
			expr: &core.VarGlobal{Ref: core.GlobalRef{Module: "testmod", Name: "g"}},
			want: "99",
		},
		"Lit": {
			expr: &core.Lit{Kind: core.IntLit, Value: int64(42)},
			want: "42",
		},
		"Lambda": {
			expr: &core.Lambda{Params: []string{"a"}, Body: &core.Var{Name: "a"}},
			want: "<function>",
		},
		"Let": {
			expr: &core.Let{
				Name:  "y",
				Value: &core.Lit{Kind: core.IntLit, Value: int64(10)},
				Body:  &core.Var{Name: "y"},
			},
			want: "10",
		},
		"LetRec": {
			expr: &core.LetRec{
				Bindings: []core.RecBinding{{
					Name:  "id",
					Value: &core.Lambda{Params: []string{"z"}, Body: &core.Var{Name: "z"}},
				}},
				Body: &core.App{
					Func: &core.Var{Name: "id"},
					Args: []core.CoreExpr{&core.Lit{Kind: core.IntLit, Value: int64(5)}},
				},
			},
			want: "5",
		},
		"App": {
			expr: &core.App{
				Func: &core.Lambda{Params: []string{"a"}, Body: &core.Var{Name: "a"}},
				Args: []core.CoreExpr{&core.Lit{Kind: core.IntLit, Value: int64(11)}},
			},
			want: "11",
		},
		"If": {
			expr: &core.If{
				Cond: &core.Lit{Kind: core.BoolLit, Value: true},
				Then: &core.Lit{Kind: core.IntLit, Value: int64(1)},
				Else: &core.Lit{Kind: core.IntLit, Value: int64(2)},
			},
			want: "1",
		},
		"Match": {
			expr: &core.Match{
				Scrutinee: &core.Lit{Kind: core.IntLit, Value: int64(3)},
				Arms: []core.MatchArm{{
					Pattern: &core.VarPattern{Name: "n"},
					Body:    &core.Var{Name: "n"},
				}},
				Exhaustive: true,
			},
			want: "3",
		},
		"BinOp": {
			expr: &core.BinOp{
				Op:    "+",
				Left:  &core.Lit{Kind: core.IntLit, Value: int64(2)},
				Right: &core.Lit{Kind: core.IntLit, Value: int64(3)},
			},
			want: "5",
		},
		"UnOp": {
			expr: &core.UnOp{
				Op:      "-",
				Operand: &core.Lit{Kind: core.IntLit, Value: int64(4)},
			},
			want: "-4",
		},
		"Record": {
			expr: &core.Record{
				Fields: map[string]core.CoreExpr{
					"a": &core.Lit{Kind: core.IntLit, Value: int64(1)},
				},
			},
			want: "{a: 1}",
		},
		"RecordAccess": {
			expr: &core.RecordAccess{
				Record: &core.Record{
					Fields: map[string]core.CoreExpr{
						"a": &core.Lit{Kind: core.IntLit, Value: int64(8)},
					},
				},
				Field: "a",
			},
			want: "8",
		},
		"RecordUpdate": {
			expr: &core.RecordUpdate{
				Base: &core.Record{
					Fields: map[string]core.CoreExpr{
						"a": &core.Lit{Kind: core.IntLit, Value: int64(1)},
						"b": &core.Lit{Kind: core.IntLit, Value: int64(2)},
					},
				},
				Updates: map[string]core.CoreExpr{
					"a": &core.Lit{Kind: core.IntLit, Value: int64(9)},
				},
			},
			want: "{a: 9, b: 2}",
		},
		"List": {
			expr: &core.List{
				Elements: []core.CoreExpr{
					&core.Lit{Kind: core.IntLit, Value: int64(1)},
					&core.Lit{Kind: core.IntLit, Value: int64(2)},
				},
			},
			want: "[1, 2]",
		},
		"Array": {
			expr: &core.Array{
				Elements: []core.CoreExpr{
					&core.Lit{Kind: core.IntLit, Value: int64(3)},
					&core.Lit{Kind: core.IntLit, Value: int64(4)},
				},
			},
			want: "#[3, 4]",
		},
		"Tuple": {
			expr: &core.Tuple{
				Elements: []core.CoreExpr{
					&core.Lit{Kind: core.IntLit, Value: int64(1)},
					&core.Lit{Kind: core.BoolLit, Value: true},
				},
			},
			want: "(1, true)",
		},
		"Intrinsic": {
			expr: &core.Intrinsic{
				Op: core.OpAdd,
				Args: []core.CoreExpr{
					&core.Lit{Kind: core.IntLit, Value: int64(6)},
					&core.Lit{Kind: core.IntLit, Value: int64(7)},
				},
			},
			want: "13",
		},
		"DictRef": {
			expr: &core.DictRef{ClassName: "Num", TypeName: "Int"},
			want: "record",
		},
		"DictAbs": {
			expr: &core.DictAbs{
				Params: []core.DictParam{{Name: "d", ClassName: "Num", Type: "Int"}},
				Body:   &core.Lit{Kind: core.IntLit, Value: int64(12)},
			},
			want: "12",
		},
		"DictApp": {
			expr: &core.DictApp{
				Dict:   &core.DictRef{ClassName: "Num", TypeName: "Int"},
				Method: "add",
				Args: []core.CoreExpr{
					&core.Lit{Kind: core.IntLit, Value: int64(10)},
					&core.Lit{Kind: core.IntLit, Value: int64(15)},
				},
			},
			want: "25",
		},
		"Forall": {
			expr: &core.Forall{
				Var:  "i",
				Lo:   &core.Lit{Kind: core.IntLit, Value: int64(0)},
				Hi:   &core.Lit{Kind: core.IntLit, Value: int64(3)},
				Body: &core.BinOp{Op: ">=", Left: &core.Var{Name: "i"}, Right: &core.Lit{Kind: core.IntLit, Value: int64(0)}},
			},
			want: "true",
		},
	}

	// Ensure every discovered Core form has an executable sample in this test.
	for _, form := range forms {
		if _, ok := samples[form]; !ok {
			t.Errorf("discovered Core form *core.%s has no sample in TestCoreFormsCompleteness_TST_ONEENG_12", form)
		}
	}
	// Ensure no stale sample remains for a deleted Core form.
	discovered := make(map[string]bool, len(forms))
	for _, form := range forms {
		discovered[form] = true
	}
	for form := range samples {
		if !discovered[form] {
			t.Errorf("sample %q does not correspond to any CoreExpr form in internal/core", form)
		}
	}

	for _, form := range forms {
		tc, ok := samples[form]
		if !ok {
			continue
		}
		t.Run(form, func(t *testing.T) {
			got, err := ev.evalCore(tc.expr)
			if err != nil {
				t.Fatalf("evalCore(*core.%s) failed: %v", form, err)
			}
			if tc.want == "record" {
				if got.Type() != "record" {
					t.Fatalf("evalCore(*core.%s) type = %q, want \"record\"", form, got.Type())
				}
				return
			}
			if got.String() != tc.want {
				t.Fatalf("evalCore(*core.%s) = %q, want %q", form, got.String(), tc.want)
			}
		})
	}
}

// TestCoreFormsCompleteness_NegativeControl proves the AST completeness check
// fires if any CoreExpr form is dropped from the dispatch table.
func TestCoreFormsCompleteness_NegativeControl(t *testing.T) {
	forms := discoverCoreExprForms(t)
	dispatchCases := discoverEvalCoreDispatchCases(t)
	delete(dispatchCases, forms[0])
	var missing []string
	for _, form := range forms {
		if !dispatchCases[form] {
			missing = append(missing, form)
		}
	}
	if len(missing) != 1 || missing[0] != forms[0] {
		t.Fatalf("negative control failed: got missing=%v, want [%s]", missing, forms[0])
	}
}
