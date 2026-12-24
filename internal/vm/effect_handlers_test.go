package vm

import (
	"slices"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/bytecode"
	"github.com/sunholo-data/ailang/internal/effects"
	"github.com/sunholo-data/ailang/internal/eval"
	"github.com/sunholo-data/ailang/internal/types"
)

// callByName runs an effect built-in as the dispatch loop does.
func callByName(vm *VM, name string, args ...bytecode.Value) (bytecode.Value, error) {
	return vm.callEffectBuiltin(slices.Index(bytecode.EffectBuiltinNames, "_"+name), args)
}

// effectHandler is a handler (arg) -> () whose body is one effect built-in with
// a constant argument.
func effectHandler(img *bytecode.BytecodeImage, name string, arg bytecode.Value) bytecode.Value {
	p := &bytecode.FuncPrototype{Name: name, NumRegs: 3, NumParams: 1}
	addConstants(img, p, arg)
	p.Instructions = []bytecode.Instruction{
		bytecode.EncodeABx(bytecode.OpLoadConst, 2, 0),
		bytecode.EncodeABC(bytecode.OpEffectCall, 1, uint8(slices.Index(bytecode.EffectBuiltinNames, "_"+name)), 1),
		bytecode.EncodeABC(bytecode.OpReturn, 1, 0, 0),
	}
	img.AddPrototype(p)
	return bytecode.NewClosure(p, nil)
}

// _msg_subscribe keeps the handler; only _cog_drain calls it. The type checker
// keeps exit() out of a handler, but nothing below it does, so a panic must
// unwind through drain and leave the VM as it was.
func TestAKeptHandlerRunsInDrainAndMayPanic(t *testing.T) {
	img := bytecode.NewImage()
	send := effectHandler(img, "_cog_drain", bytecode.NewInt(0))
	exit := effectHandler(img, "_io_exit", bytecode.NewInt(3))
	for _, tc := range []struct {
		handler bytecode.Value
		code    int
	}{{send, -1}, {exit, 3}} {
		ctx := gateContext("Msg", "Cog", "IO")
		ctx.Msg, ctx.Cog = effects.NewMsgContext(effects.NewStubMsgHandler("self"), "self"), effects.NewCogContext()
		vm := NewVM(img)
		vm.Effects, vm.Evaluator = ctx, eval.NewCoreEvaluator()
		ctx.FnCaller = vm.Evaluator.CallValue
		vm.running.Store(true) // as in the dispatch loop
		if _, err := callByName(vm, "_msg_subscribe", bytecode.NewString("m"), tc.handler); err != nil {
			t.Fatal(err)
		}
		if _, err := callByName(vm, "_msg_send", bytecode.NewString("m"), bytecode.NewString("x")); err != nil {
			t.Fatal(err)
		}
		if n := vm.EffectCalls; n != 2 {
			t.Errorf("%d effects before drain: the handler ran early", n)
		}
		code := -1
		func() {
			defer func() {
				if e, ok := recover().(*eval.EvalExitCode); ok {
					code = e.Code
				}
			}()
			if n, err := callByName(vm, "_cog_drain", bytecode.NewInt(0)); err != nil || n.Int != 1 {
				t.Errorf("drain gave %v (%v)", n, err)
			}
		}()
		if code != tc.code || vm.EffectCalls != 4 {
			t.Errorf("exit code %d, want %d, after %d effects", code, tc.code, vm.EffectCalls)
		}
		if !vm.running.Load() || len(vm.Stack) != 0 || vm.callbacks != 0 {
			t.Errorf("left with running=%v, %d frames, %d callbacks", vm.running.Load(), len(vm.Stack), vm.callbacks)
		}
	}
}

// A host that kept a function must not run it once the program has ended.
func TestAFunctionIsRefusedAfterItsProgram(t *testing.T) {
	vm := shapesVM()
	fn, err := vm.ToEval(square())
	if err != nil {
		t.Fatal(err)
	}
	call := func() error {
		_, err := fn.(*eval.BuiltinFunction).Fn([]eval.Value{&eval.IntValue{Value: 3}})
		return err
	}
	if err := call(); err != nil {
		t.Errorf("before the program: %v", err)
	}
	p := square().AsClosure().Proto.(*bytecode.FuncPrototype)
	for range 2 {
		if v, err := vm.Run(p, []bytecode.Value{i64(4)}); err != nil || v.Int != 16 {
			t.Fatalf("Run gave %v (%v)", v, err)
		}
		for range 2 {
			if err := call(); err == nil || !strings.Contains(err.Error(), "after its program ended") {
				t.Errorf("after the program: %v", err)
			}
		}
	}
}

// A step fold reads only Continue or Stop: the state in it is not converted.
func TestFoldStepStateIsOpaqueToTheHost(t *testing.T) {
	foldStep := stdADTType("std/iter", "FoldStep")
	a := &types.TVar2{Name: "a"}
	step := &types.TFunc2{Params: []types.Type{a}, Return: &types.TApp{Constructor: &types.TCon{Name: "FoldStep"}, Args: []types.Type{a}}}
	shape := shapeOf(&types.TFunc2{Params: []types.Type{a, step}, Return: a})
	vm := shapesVM()
	state := bytecode.NewList([]bytecode.Value{i64(1)})
	for tag, ctor := range foldStep.Ctors {
		out, err := shape.toHost(vm, step.Return, bytecode.NewADT(foldStep, tag, state))
		if err != nil {
			t.Fatal(err)
		}
		tagged := out.(*eval.TaggedValue)
		if o, ok := tagged.Fields[0].(*opaqueValue); !ok || o.value.Obj != state.Obj || tagged.CtorName != ctor || tagged.TypeName != "FoldStep" || tagged.ModulePath != "std/iter" {
			t.Errorf("%s(state) became %#v", ctor, tagged)
		}
		if back, err := vm.FromEval(out); err != nil || back.AsADT().Tag != tag || back.AsADT().Fields[0].Obj != state.Obj {
			t.Errorf("%s(state) came back as %v (%v)", ctor, back, err)
		}
	}
	if out, err := shape.toHost(vm, step.Return, i64(1)); err != nil || eval.Show(out) != "1" {
		t.Errorf("a result that is no FoldStep became %v (%v): the built-in should refuse it", out, err)
	}
}
