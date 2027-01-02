package compiler

import (
	"testing"

	"github.com/sunholo-data/ailang/internal/bytecode"
	"github.com/sunholo-data/ailang/internal/gen/stmt"
)

// M-VM-COVERAGE G4 safety net and G3: see bridge_safety.go and
// compileTopLevelRef.

var dirADT = stmt.TypeDecl{Name: "Dir", Kind: stmt.ADTDecl{Variants: []stmt.ADTVariant{{Tag: "U"}, {Tag: "D"}}}}

// evalOnlyFunc is a typed function the lowering could not compile (it runs
// on the evaluator through the bridge).
func evalOnlyFunc(name string, params []stmt.Param, ret stmt.ResolvedType) stmt.FuncDecl {
	return stmt.FuncDecl{Name: name, Params: params, ReturnType: ret, LowerError: "test: evaluator-only"}
}

func callerOf(name, callee string, params []stmt.Param, args ...stmt.Expr) stmt.FuncDecl {
	return stmt.FuncDecl{Name: name, Params: params, ReturnType: stmt.PrimitiveType{Kind: stmt.PrimInt}, Return: call(callee, args...)}
}

func dirParam(name string) stmt.Param {
	return stmt.Param{Name: name, Type: stmt.NamedType{Name: "Dir", Pointer: true}}
}

func compileProg(t *testing.T, prog *stmt.Program) *bytecode.BytecodeImage {
	t.Helper()
	img, err := Compile(prog)
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	return img
}

var opaque = stmt.NamedType{Name: "Mystery", Pointer: true}

// Every value with a declared type crosses, whatever its static type says.
func TestBridgeSafety_ConvertibleSignaturesStayNative(t *testing.T) {
	fn := stmt.FuncType{Params: []stmt.ResolvedType{stmt.InterfaceType{}}, Return: stmt.NamedType{Name: "Dir", Pointer: true}}
	for name, typ := range map[string]stmt.ResolvedType{
		"ADT": dirParam("d").Type, "function": fn, "map": stmt.MapType{}, "erased": stmt.InterfaceType{},
		"list of ADT":     stmt.SliceType{Elem: dirParam("d").Type},
		"Option":          stmt.NamedType{Name: "Option", Pointer: true, Args: []stmt.ResolvedType{dirParam("d").Type}},
		"unnamed record":  stmt.StructType{Fields: []stmt.ResolvedType{fn}},
		"declared record": stmt.NamedType{Name: "Dir"},
	} {
		prog := &stmt.Program{TypeDecls: []stmt.TypeDecl{dirADT}, FuncDecls: []stmt.FuncDecl{
			evalOnlyFunc("step", []stmt.Param{{Name: "d", Type: typ}}, typ),
			callerOf("main", "step", []stmt.Param{{Name: "d", Type: typ}}, v("d")),
		}}
		if p := entryProto(t, compileProg(t, prog), "main"); p.EvalOnly {
			t.Errorf("%s: main went evaluator-only: %s", name, p.EvalReason)
		}
	}
}

func TestBridgeSafety_PlainSignatureStaysNative(t *testing.T) {
	prog := &stmt.Program{FuncDecls: []stmt.FuncDecl{
		evalOnlyFunc("plain", []stmt.Param{intParam("n"), {Name: "s", Type: stmt.PrimitiveType{Kind: stmt.PrimString}}},
			stmt.NamedType{Name: "Result", Pointer: true}),
		callerOf("main", "plain", nil, lit(1), stmt.LitString{Value: "x"}),
	}}
	if p := entryProto(t, compileProg(t, prog), "main"); p.EvalOnly {
		t.Fatalf("an int/string -> Result edge is bridgeable; main went evaluator-only: %s", p.EvalReason)
	}
}

// A type name without a declaration keeps its callers on the evaluator, and
// theirs in turn. However long the chain, the reason names its cause once.
func TestBridgeSafety_UndeclaredType(t *testing.T) {
	param := []stmt.Param{{Name: "m", Type: stmt.SliceType{Elem: opaque}}}
	prog := &stmt.Program{FuncDecls: []stmt.FuncDecl{
		evalOnlyFunc("leaf", param, stmt.PrimitiveType{Kind: stmt.PrimInt}),
		callerOf("mid", "leaf", param, v("m")),
		callerOf("top", "mid", param, v("m")),
		callerOf("main", "top", param, v("m")),
		callerOf("other", "main", nil, lit(1)),
		evalOnlyFunc("source", nil, stmt.FuncType{Return: opaque}),
		callerOf("user", "source", nil),
	}}
	img := compileProg(t, prog)
	for name, want := range map[string]string{
		"mid":  "calls leaf, whose parameter 1 has the undeclared type Mystery; evaluator-only because of leaf: test: evaluator-only",
		"main": "calls top; evaluator-only because of leaf: test: evaluator-only",
		"user": "calls source, whose result has the undeclared type Mystery; evaluator-only because of source: test: evaluator-only",
	} {
		if p := entryProto(t, img, name); !p.EvalOnly || p.EvalReason != want {
			t.Errorf("%s: EvalOnly=%v reason %q, want %q", name, p.EvalOnly, p.EvalReason, want)
		}
	}
}

// G3: a reference to a top-level value binding yields its value, not the
// nullary function that computes it; calling a value binding that holds a
// function calls that function.
func TestCompile_ValueDeclReference(t *testing.T) {
	prog := &stmt.Program{FuncDecls: []stmt.FuncDecl{
		{Name: "base", Value: true, Return: bin(stmt.OpAdd, lit(40), lit(1))},
		{Name: "double", Value: true, Return: stmt.Lambda{Params: []stmt.Param{intParam("x")}, Return: bin(stmt.OpMul, v("x"), lit(2))}},
		{Name: "main", Exported: true, Return: bin(stmt.OpAdd, v("base"), call("double", v("base")))},
	}}
	got := runProgram(t, prog, "main", nil)
	if got.Tag != bytecode.TagInt || got.Int != 41+82 {
		t.Fatalf("main() = %v, want 123 (a Closure here is G3)", got)
	}
}

// #2931: moving main to the evaluator must not hide a second blocker
// behind a native helper, or include unrelated functions from the image.
func TestBridgeSafety_ReportsAllReachableBlockers(t *testing.T) {
	param := []stmt.Param{{Name: "m", Type: opaque}}
	result := stmt.PrimitiveType{Kind: stmt.PrimInt}
	img := compileProg(t, &stmt.Program{FuncDecls: []stmt.FuncDecl{
		{Name: "main", Params: param, Return: bin(stmt.OpAdd, call("first", v("m")), call("helper", v("m")))},
		evalOnlyFunc("first", param, result),
		callerOf("helper", "second", param, lit(1)),
		evalOnlyFunc("second", []stmt.Param{intParam("x")}, result),
		evalOnlyFunc("unused", param, result),
	}})
	main := entryProto(t, img, "main")
	if !main.EvalOnly || len(main.NestedProtos) != 0 {
		t.Fatalf("expected a cleared evaluator-only entry, got %+v", main)
	}
	got := img.EvalOnlyReachable([]int{img.ProtoIndex(main)})
	if len(got) != 3 || got[0].Name != "first" || got[1].Name != "main" || got[2].Name != "second" {
		t.Fatalf("want first, main and second, got %+v", got)
	}
}
