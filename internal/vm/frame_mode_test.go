package vm

import (
	"bytes"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/bytecode"
	"github.com/sunholo-data/ailang/internal/bytecode/compiler"
	"github.com/sunholo-data/ailang/internal/effects"
	"github.com/sunholo-data/ailang/internal/gen/stmt"
)

// #2797: a function declaring a dynamic frame (@limit/@min, Rand mode, Net
// scope) runs on the VM, which pushes the frame on the shared effect context
// and pops it on every exit. These tests pin the push/pop discipline: the
// budget is enforced, @min is checked on return, a framed function's tail
// call keeps its frame active, and an error leaves no frame behind.

func say(s string) stmt.Stmt {
	return stmt.ExprStmt{Value: stmt.BuiltinCall{Name: "__io_println", Args: []stmt.Expr{stmt.LitString{Value: s}}}}
}

func callNamed(name string) stmt.Expr {
	return stmt.Call{Func: stmt.VarRef{Name: name}, Args: []stmt.Expr{stmt.LitUnit{}}}
}

func unitParam() []stmt.Param { return []stmt.Param{{Name: "u"}} }

func limitIO(n int) *stmt.FrameMode {
	return &stmt.FrameMode{Limits: map[string]int{"IO": n}}
}

// frameProgram is:
//
//	twice(u)     ! {IO}            = say a; say b
//	limited(u)   ! {IO @limit=1}   = say a; say b          (trips)
//	once(u)      ! {IO @limit=1}   = say a                 (fits)
//	needsTwo(u)  ! {IO @min=2}     = say a                 (underruns)
//	tailOut(u)   ! {IO @limit=1}   = twice(u)  -- tail call OUT of a frame
//	tailIn(u)    ! {IO}            = limited(u) -- tail call INTO a frame
func frameProgram() *stmt.Program {
	return &stmt.Program{FuncDecls: []stmt.FuncDecl{
		{Name: "twice", Params: unitParam(), Body: []stmt.Stmt{say("a")}, Return: stmt.BuiltinCall{Name: "__io_println", Args: []stmt.Expr{stmt.LitString{Value: "b"}}}},
		{Name: "limited", Params: unitParam(), FrameMode: limitIO(1), Body: []stmt.Stmt{say("a")}, Return: stmt.BuiltinCall{Name: "__io_println", Args: []stmt.Expr{stmt.LitString{Value: "b"}}}},
		{Name: "once", Params: unitParam(), FrameMode: limitIO(1), Return: stmt.BuiltinCall{Name: "__io_println", Args: []stmt.Expr{stmt.LitString{Value: "a"}}}},
		{Name: "needsTwo", Params: unitParam(), FrameMode: &stmt.FrameMode{Mins: map[string]int{"IO": 2}}, Return: stmt.BuiltinCall{Name: "__io_println", Args: []stmt.Expr{stmt.LitString{Value: "a"}}}},
		{Name: "tailOut", Params: unitParam(), FrameMode: limitIO(1), Return: callNamed("twice")},
		{Name: "tailIn", Params: unitParam(), Return: callNamed("limited")},
	}}
}

func frameVM(t *testing.T) (*VM, *effects.EffContext, *bytes.Buffer, map[string]*bytecode.FuncPrototype) {
	t.Helper()
	img, err := compiler.Compile(frameProgram())
	if err != nil {
		t.Fatal(err)
	}
	protos := map[string]*bytecode.FuncPrototype{}
	for _, p := range img.Prototypes {
		if p.EvalOnly {
			t.Fatalf("%s is evaluator-only (%s): a framed function must compile natively", p.Name, p.EvalReason)
		}
		protos[p.Name] = p
	}
	ctx := effects.NewEffContext(nil)
	ctx.Grant(effects.Capability{Name: "IO"})
	var out bytes.Buffer
	ctx.IOWriter = &out
	m := NewVM(img)
	m.Effects = ctx
	return m, ctx, &out, protos
}

func runFramed(t *testing.T, m *VM, ctx *effects.EffContext, p *bytecode.FuncPrototype) error {
	t.Helper()
	_, err := m.Run(p, []bytecode.Value{bytecode.Unit()})
	if d := ctx.BudgetFrames.Depth(); d != 0 {
		t.Fatalf("%s left %d budget frame(s) pushed (err=%v)", p.Name, d, err)
	}
	return err
}

func TestFrameMode_LimitEnforcedOnVM(t *testing.T) {
	m, ctx, out, protos := frameVM(t)
	err := runFramed(t, m, ctx, protos["limited"])
	if err == nil || !strings.Contains(err.Error(), "limit=1") {
		t.Fatalf("@limit=1 not enforced on the VM: err=%v", err)
	}
	if out.String() != "a\n" {
		t.Fatalf("the op that tripped the budget must not run, output %q", out.String())
	}
	// The error popped the frame: the next framed call starts fresh.
	out.Reset()
	if err := runFramed(t, m, ctx, protos["once"]); err != nil {
		t.Fatalf("a fresh @limit=1 frame with 1 op must succeed: %v", err)
	}
}

func TestFrameMode_MinCheckedOnReturn(t *testing.T) {
	m, ctx, _, protos := frameVM(t)
	err := runFramed(t, m, ctx, protos["needsTwo"])
	if err == nil || !strings.Contains(err.Error(), "underrun") {
		t.Fatalf("@min=2 with one op must fail on return: err=%v", err)
	}
}

// The evaluator never replaces a moded frame, so the frame stays active for
// the tail callee's whole extent: twice's two ops trip tailOut's @limit=1.
func TestFrameMode_TailCallOutKeepsFrame(t *testing.T) {
	m, ctx, out, protos := frameVM(t)
	for _, inst := range protos["tailOut"].Instructions {
		if inst.Op() == bytecode.OpTailCall {
			t.Fatal("a framed function must not emit TAIL_CALL: it would drop its frame")
		}
	}
	err := runFramed(t, m, ctx, protos["tailOut"])
	if err == nil || !strings.Contains(err.Error(), "limit=1") {
		t.Fatalf("tail callee ran outside tailOut's @limit=1 frame: err=%v output=%q", err, out.String())
	}
}

func TestFrameMode_TailCallIntoFramedFunction(t *testing.T) {
	m, ctx, _, protos := frameVM(t)
	err := runFramed(t, m, ctx, protos["tailIn"])
	if err == nil || !strings.Contains(err.Error(), "limit=1") {
		t.Fatalf("a tail call into limited dropped its @limit=1 frame: err=%v", err)
	}
}

// HOF builtins re-enter the VM through CallClosure; an error there must pop
// the frames it abandons too.
func TestFrameMode_CallClosureUnwinds(t *testing.T) {
	m, ctx, _, protos := frameVM(t)
	_, err := m.CallClosure(bytecode.NewClosure(protos["limited"], nil), []bytecode.Value{bytecode.Unit()})
	if err == nil || !strings.Contains(err.Error(), "limit=1") {
		t.Fatalf("@limit=1 not enforced through CallClosure: err=%v", err)
	}
	if d := ctx.BudgetFrames.Depth(); d != 0 {
		t.Fatalf("CallClosure left %d budget frame(s) pushed", d)
	}
}

// No effect context means nowhere to push the frame: fail loudly rather than
// run the function with its budget dropped.
func TestFrameMode_NoEffectContextFailsLoudly(t *testing.T) {
	m, _, _, protos := frameVM(t)
	m.Effects = nil
	_, err := m.Run(protos["once"], []bytecode.Value{bytecode.Unit()})
	if err == nil || !strings.Contains(err.Error(), "no effect context") {
		t.Fatalf("a framed function ran with no effect context: err=%v", err)
	}
}
