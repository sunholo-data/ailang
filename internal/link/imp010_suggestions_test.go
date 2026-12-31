package link

import (
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/ast"
	"github.com/sunholo-data/ailang/internal/errors"
	"github.com/sunholo-data/ailang/internal/iface"
	"github.com/sunholo-data/ailang/internal/importhint"
	"github.com/sunholo-data/ailang/internal/types"
)

func TestLinkerIMP010_TypedRankedSuggestions(t *testing.T) {
	jsonCon := &types.TCon{Name: "Json"}
	ifc := iface.NewIface("std/json")
	ifc.Types["Json"] = &iface.TypeExport{Name: "Json", Arity: 0}
	ifc.AddConstructor("Json", "JInt", []types.Type{types.TInt}, jsonCon)
	ifc.AddExport("jint", &types.Scheme{Type: &types.TFunc2{Params: []types.Type{types.TInt}, Return: jsonCon}}, true)
	ifc.AddExport("ja", &types.Scheme{Type: &types.TFunc2{Params: []types.Type{&types.TList{Element: jsonCon}}, Return: jsonCon}}, true)
	ifc.AddExport("jn", &types.Scheme{Type: &types.TFunc2{Params: []types.Type{types.TUnit}, Return: jsonCon}}, true)

	ml := NewModuleLinker(nil)
	ml.RegisterIface(ifc)

	imports := []*ast.ImportDecl{{
		Path:    "std/json",
		Symbols: []string{"ji"},
	}}
	_, _, err := ml.BuildGlobalEnv(imports)
	if err == nil {
		t.Fatal("expected IMP010 error, got nil")
	}
	msg := err.Error()
	if !strings.Contains(msg, "did you mean 'jint'?") {
		t.Errorf("expected top suggestion 'jint', got: %s", msg)
	}
	if !strings.Contains(msg, "jint: int -> Json") {
		t.Errorf("expected typed signature for jint, got: %s", msg)
	}

	report, ok := errors.AsReport(err)
	if !ok {
		t.Fatalf("expected *errors.Report, got %T", err)
	}
	raw, ok := report.Data["suggestions"]
	if !ok {
		t.Fatalf("expected Data[\"suggestions\"] to be populated, Data=%v", report.Data)
	}
	sugs, ok := raw.([]importhint.Candidate)
	if !ok || len(sugs) == 0 || sugs[0].Name != "jint" {
		t.Fatalf("expected suggestions starting with jint, got %#v", raw)
	}
}

func TestLinkerIMP010_UserModuleTypedSuggestions(t *testing.T) {
	ifc := iface.NewIface("mylib")
	ifc.AddExport("widget", &types.Scheme{Type: &types.TFunc2{Params: []types.Type{types.TInt}, Return: types.TInt}}, true)
	ifc.AddExport("wobble", &types.Scheme{Type: &types.TFunc2{Params: []types.Type{types.TInt}, Return: types.TInt}}, true)

	ml := NewModuleLinker(nil)
	ml.RegisterIface(ifc)

	imports := []*ast.ImportDecl{{
		Path:    "mylib",
		Symbols: []string{"widg"},
	}}
	_, _, err := ml.BuildGlobalEnv(imports)
	if err == nil {
		t.Fatal("expected IMP010 error, got nil")
	}
	if !strings.Contains(err.Error(), "did you mean 'widget'?") || !strings.Contains(err.Error(), "widget: int -> int") {
		t.Errorf("expected typed suggestion for widget, got: %s", err.Error())
	}
}
