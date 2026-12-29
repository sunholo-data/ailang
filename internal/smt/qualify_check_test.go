package smt

import (
	"reflect"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/ast"
	"github.com/sunholo-data/ailang/internal/core"
	"github.com/sunholo-data/ailang/internal/types"
)

func fn(name, param string, body core.CoreExpr) *core.LetRec {
	return &core.LetRec{Bindings: []core.RecBinding{{Name: name, Value: &core.Lambda{Params: []string{param}, Body: body}}}, Body: &core.Lit{Kind: core.UnitLit}}
}

func decl(name, param string) *ast.FuncDecl {
	return &ast.FuncDecl{Name: name, Params: []*ast.Param{{Name: param}}}
}

// qualifyFixture: m/a and m/b both define f and g; m/b.h binds f in every way
// Core can bind a name, and calls its own g and m/a's f.
func qualifyFixture() (*core.Program, *ast.File, map[string]VerifyModule) {
	v := func(n string) core.CoreExpr { return &core.Var{Name: n} }
	global := func(m, n string) core.CoreExpr { return &core.VarGlobal{Ref: core.GlobalRef{Module: m, Name: n}} }
	call := func(head core.CoreExpr, args ...core.CoreExpr) core.CoreExpr {
		return &core.App{Func: head, Args: args}
	}
	var tail core.CorePattern = &core.VarPattern{Name: "f"}

	everyBinder := &core.Let{Name: "f", Value: call(v("g"), call(global("m/a", "f"), v("x"))), Body: &core.Match{
		Scrutinee: v("f"),
		Arms: []core.MatchArm{
			{Pattern: &core.VarPattern{Name: "f"}, Guard: v("f"), Body: v("f")},
			{Pattern: &core.ConstructorPattern{Name: "Some", Args: []core.CorePattern{&core.VarPattern{Name: "f"}}}, Body: v("f")},
			{Pattern: &core.ListPattern{Elements: []core.CorePattern{&core.WildcardPattern{}}, Tail: &tail}, Body: v("f")},
			{Pattern: &core.TuplePattern{Elements: []core.CorePattern{&core.VarPattern{Name: "f"}, &core.LitPattern{Value: 1}}}, Body: v("f")},
			{Pattern: &core.RecordPattern{Fields: map[string]core.CorePattern{"f": &core.VarPattern{Name: "f"}}}, Body: v("f")},
			{Pattern: &core.WildcardPattern{}, Body: &core.LetRec{
				Bindings: []core.RecBinding{{Name: "f", Value: &core.Lambda{Params: []string{"f"}, Body: v("f")}}},
				Body: &core.Tuple{Elements: []core.CoreExpr{
					&core.Record{Fields: map[string]core.CoreExpr{"f": v("f")}},
					&core.RecordAccess{Record: v("f"), Field: "f"},
					&core.RecordUpdate{Base: v("f"), Updates: map[string]core.CoreExpr{"f": v("f")}},
					&core.List{Elements: []core.CoreExpr{v("f")}},
					&core.Array{Elements: []core.CoreExpr{v("f")}},
					&core.If{Cond: v("f"), Then: v("f"), Else: v("f")},
					&core.BinOp{Op: "+", Left: v("f"), Right: v("f")},
					&core.UnOp{Op: "-", Operand: v("f")},
					&core.Intrinsic{Op: core.OpAdd, Args: []core.CoreExpr{v("f"), v("f")}},
					&core.DictAbs{Params: []core.DictParam{{Name: "f", ClassName: "Num"}}, Body: &core.DictApp{Dict: v("f"), Method: "f", Args: []core.CoreExpr{v("f")}}},
					&core.Forall{Var: "f", Lo: v("x"), Hi: v("x"), Body: v("f")},
					&core.DictRef{ClassName: "Num", TypeName: "Int"},
				}},
			}},
		},
	}}

	module := func(funcs ...*ast.FuncDecl) *ast.File { return &ast.File{Funcs: funcs} }
	a := &core.Program{Decls: []core.CoreExpr{fn("f", "x", v("x")), fn("g", "x", v("x"))}, Meta: map[string]*core.DeclMeta{"f": {Name: "f"}}}
	b := &core.Program{
		Decls: []core.CoreExpr{fn("f", "x", v("x")), fn("g", "f", v("f")), fn("g$numF", "x", v("x")), fn("h", "x", everyBinder)},
		Meta: map[string]*core.DeclMeta{
			"f":      {Name: "f", Contracts: []*core.Contract{{Kind: core.EnsuresKind, Expr: call(v("g"), v("result"))}}},
			"g$numF": {Name: "g$numF", VariantOf: "g"},
		},
	}
	root := &core.Program{Decls: []core.CoreExpr{fn("main", "x", call(global("m/b", "h"), call(global("m/a", "f"), v("x"))))}, Meta: map[string]*core.DeclMeta{}}
	return root, &ast.File{Path: "m/root"}, map[string]VerifyModule{
		"m/a": {Core: a, File: module(decl("f", "x"), decl("g", "x"))},
		"m/b": {Core: b, File: module(decl("f", "x"), decl("g", "f"), decl("h", "x"))},
	}
}

// All of m/b's f and g are renamed, and nothing else.
func TestQualifyRenamesEveryBinderKind(t *testing.T) {
	root, file, modules := qualifyFixture()
	before := modules["m/b"].Core.Decls[3].String()
	newRoot, out, problem := qualifyModules(root, file, modules)
	if problem != "" {
		t.Fatal(problem)
	}
	if modules["m/b"].Core.Decls[3].String() != before {
		t.Error("the original program was modified")
	}
	h := out["m/b"].Core.Decls[3].(*core.LetRec).Bindings[0].Value.(*core.Lambda).Body
	names := map[string]int{}
	collectNames(h, names)
	for name := range names {
		switch name {
		case "x", "m/b.f", "m/b.g", "m/a.m/a.f":
		default:
			t.Errorf("identifier %q left in m/b.h", name)
		}
	}
	if names["m/a.m/a.f"] != 1 || names["m/b.g"] != 1 || names["m/b.f"] < 20 {
		t.Errorf("identifiers of m/b.h: %v", names)
	}
	if got := newRoot.Decls[0].String(); !strings.Contains(got, "m/a.m/a.f") || !strings.Contains(got, "m/b.h") {
		t.Errorf("root: %s", got)
	}
	meta := out["m/b"].Core.Meta
	if meta["m/b.f"] == nil || meta["g$numF"] == nil || meta["g$numF"].VariantOf != "m/b.g" {
		t.Errorf("metadata: %v", meta)
	}
}

// collectNames counts variables, binders and references (as module.name).
func collectNames(node any, into map[string]int) {
	var visit func(v reflect.Value)
	visit = func(v reflect.Value) {
		switch v.Kind() {
		case reflect.Pointer, reflect.Interface:
			if !v.IsNil() {
				visit(v.Elem())
			}
		case reflect.Slice:
			for i := 0; i < v.Len(); i++ {
				visit(v.Index(i))
			}
		case reflect.Map:
			for _, k := range v.MapKeys() {
				visit(v.MapIndex(k))
			}
		case reflect.Struct:
			switch x := v.Interface().(type) {
			case core.GlobalRef:
				into[x.Module+"."+x.Name]++
			case core.Var:
				into[x.Name]++
			case core.VarPattern:
				into[x.Name]++
			case core.DictParam:
				into[x.Name]++
			case core.Lambda:
				for _, p := range x.Params {
					into[p]++
				}
			case core.Let:
				into[x.Name]++
			case core.RecBinding:
				into[x.Name]++
			case core.Forall:
				into[x.Var]++
			}
			for i := 0; i < v.NumField(); i++ {
				visit(v.Field(i))
			}
		}
	}
	visit(reflect.ValueOf(node))
}

// Every corruption is one the lookup check (firstMisresolvedCallee) may miss.
func TestCheckQualifiedRefusesAWrongRename(t *testing.T) {
	body := func(p *core.Program, i int) *core.Lambda {
		return p.Decls[i].(*core.LetRec).Bindings[0].Value.(*core.Lambda)
	}
	innerRef := func(out map[string]VerifyModule) *core.VarGlobal {
		return body(out["m/b"].Core, 3).Body.(*core.Let).Value.(*core.App).Args[0].(*core.App).Func.(*core.VarGlobal)
	}
	cases := map[string]func(root *core.Program, out map[string]VerifyModule){
		"reference to another module": func(_ *core.Program, out map[string]VerifyModule) {
			innerRef(out).Ref = core.GlobalRef{Module: "m/b", Name: "m/b.f"}
		},
		"another function of the same module": func(_ *core.Program, out map[string]VerifyModule) { innerRef(out).Ref.Name = "m/a.g" },
		"reference left bare":                 func(_ *core.Program, out map[string]VerifyModule) { innerRef(out).Ref.Name = "f" },
		"reference in the checked module": func(root *core.Program, _ map[string]VerifyModule) {
			body(root, 0).Body.(*core.App).Func.(*core.VarGlobal).Ref.Name = "f"
		},
		"local call to another function": func(_ *core.Program, out map[string]VerifyModule) {
			body(out["m/b"].Core, 3).Body.(*core.Let).Value.(*core.App).Func.(*core.Var).Name = "m/b.f"
		},
		"binder left bare": func(_ *core.Program, out map[string]VerifyModule) {
			body(out["m/b"].Core, 3).Body.(*core.Let).Name = "f"
		},
		"parameter left bare": func(_ *core.Program, out map[string]VerifyModule) { body(out["m/b"].Core, 1).Params[0] = "f" },
		"definition swapped": func(_ *core.Program, out map[string]VerifyModule) {
			d := out["m/b"].Core.Decls
			d[0], d[1] = d[1], d[0]
		},
		"pattern left bare": func(_ *core.Program, out map[string]VerifyModule) {
			body(out["m/b"].Core, 3).Body.(*core.Let).Body.(*core.Match).Arms[0].Pattern.(*core.VarPattern).Name = "f"
		},
		"contract calls another function": func(_ *core.Program, out map[string]VerifyModule) {
			out["m/b"].Core.Meta["m/b.f"].Contracts[0].Expr.(*core.App).Func.(*core.Var).Name = "m/b.f"
		},
		"contract dropped": func(_ *core.Program, out map[string]VerifyModule) { out["m/b"].Core.Meta["m/b.f"].Contracts = nil },
		"metadata under the wrong key": func(_ *core.Program, out map[string]VerifyModule) {
			m := out["m/b"].Core.Meta
			m["f"] = m["m/b.f"]
			delete(m, "m/b.f")
		},
		"variant of another function":             func(_ *core.Program, out map[string]VerifyModule) { out["m/b"].Core.Meta["g$numF"].VariantOf = "m/b.f" },
		"surface declaration of another function": func(_ *core.Program, out map[string]VerifyModule) { out["m/b"].File.Funcs[0].Name = "m/b.g" },
		"surface parameter type changed": func(_ *core.Program, out map[string]VerifyModule) {
			out["m/b"].File.Funcs[0].Params[0].Type = &ast.SimpleType{Name: "int"}
		},
		"node number changed": func(_ *core.Program, out map[string]VerifyModule) { body(out["m/b"].Core, 0).NodeID = 7 },
	}
	for name, corrupt := range cases {
		t.Run(name, func(t *testing.T) {
			root, file, modules := qualifyFixture()
			newRoot, out, problem := qualifyModules(root, file, modules)
			if problem != "" {
				t.Fatal(problem)
			}
			if err := checkQualified(file.Path, root, newRoot, modules, out); err != nil {
				t.Fatalf("the correct renaming is refused: %v", err)
			}
			corrupt(newRoot, out)
			if err := checkQualified(file.Path, root, newRoot, modules, out); err == nil {
				t.Error("accepted")
			} else {
				t.Log(err)
			}
		})
	}
}

// strangeNode stands for a node kind added to Core after this pass was written.
type strangeNode struct{ core.CoreExpr }

func TestQualifyRefusesAnUnknownNodeAndVerifySkipsEverything(t *testing.T) {
	root, file, modules := qualifyFixture()
	modules["m/b"].Core.Decls = append(modules["m/b"].Core.Decls, strangeNode{&core.Lit{Kind: core.UnitLit}})
	root.Meta["main"] = &core.DeclMeta{Name: "main", Contracts: []*core.Contract{{Kind: core.EnsuresKind, Expr: &core.Var{Name: "result"}}}}
	report := Verify(root, file, modules, VerifyOptions{CoreTI: types.CoreTypeInfo{}})
	if len(report.Results) != 1 || report.Results[0].Status != "skipped" || !strings.Contains(report.Results[0].Reason, "unknown Core node") {
		t.Errorf("results: %+v", report.Results)
	}
	if _, reason := SatisfyingInputs(root, &ast.File{Path: "m/root"}, modules, VerifyOptions{}, "main", 1); !strings.Contains(reason, "body not found") && !strings.Contains(reason, "unknown Core node") {
		t.Errorf("SatisfyingInputs: %q", reason)
	}
}

// A module whose path is not an SMT symbol keeps its names; the lookup check
// still refuses a collision with it.
func TestQualifyLeavesAnUnusualModulePathAlone(t *testing.T) {
	root, file, modules := qualifyFixture()
	modules["2 b"] = modules["m/b"]
	delete(modules, "m/b")
	_, out, problem := qualifyModules(root, file, modules)
	if problem != "" {
		t.Fatal(problem)
	}
	if name := out["2 b"].Core.Decls[0].(*core.LetRec).Bindings[0].Name; name != "f" {
		t.Errorf("renamed to %q", name)
	}
}
