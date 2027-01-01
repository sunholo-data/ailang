package vm

import (
	"context"
	"errors"
	"runtime"
	"testing"
	"time"

	"github.com/sunholo-data/ailang/internal/bytecode"
	"github.com/sunholo-data/ailang/internal/core"
	"github.com/sunholo-data/ailang/internal/effects"
	"github.com/sunholo-data/ailang/internal/eval"
)

func TestVM_CancelInfiniteJumpLoop(t *testing.T) {
	img := bytecode.NewImage()
	p := &bytecode.FuncPrototype{
		Name:    "spinJump",
		NumRegs: 1,
		Instructions: []bytecode.Instruction{
			bytecode.EncodeASBx(bytecode.OpJump, 0, -1), // jump to IP 0 forever
		},
	}
	img.AddPrototype(p)
	_ = img.SetEntryPoint(0)
	if err := img.Validate(); err != nil {
		t.Fatalf("validate: %v", err)
	}

	m := NewVM(img)
	before := runtime.NumGoroutine()
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	m.SetContext(ctx)

	start := time.Now()
	_, err := m.Run(p, nil)
	elapsed := time.Since(start)

	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("err = %v, want context.DeadlineExceeded", err)
	}
	if elapsed > 2*time.Second {
		t.Fatalf("took %v, expected prompt cancellation near 50ms", elapsed)
	}
	if m.running.Load() || len(m.Stack) != 0 {
		t.Errorf("VM left dirty: running=%v stack=%d", m.running.Load(), len(m.Stack))
	}

	// Clearing the context lets the same VM run a normal prototype cleanly.
	okP := &bytecode.FuncPrototype{
		Name:    "ok",
		NumRegs: 1,
		Instructions: []bytecode.Instruction{
			bytecode.EncodeABC(bytecode.OpLoadNil, 0, 0, 0),
			bytecode.EncodeABC(bytecode.OpReturn, 0, 0, 0),
		},
	}
	m.SetContext(nil)
	got, err := m.Run(okP, nil)
	if err != nil || got.Tag != bytecode.TagUnit {
		t.Fatalf("after timeout: Run(ok) = (%v, %v), want (Unit, nil)", got, err)
	}

	if after := runtime.NumGoroutine(); after > before+1 {
		t.Errorf("unexpected goroutine growth: before=%d after=%d", before, after)
	}
}

func TestVM_CancelInfiniteTailCallDirect(t *testing.T) {
	img := bytecode.NewImage()
	p := &bytecode.FuncPrototype{
		Name:         "spinTail",
		NumParams:    1,
		NumRegs:      2,
		NestedProtos: []int{0},
		Instructions: []bytecode.Instruction{
			bytecode.EncodeABC(bytecode.OpMove, 1, 0, 0),           // arg0 in R1
			bytecode.EncodeABC(bytecode.OpTailCallDirect, 0, 1, 0), // tail-call proto 0 with 1 arg at R1
		},
	}
	img.AddPrototype(p)
	_ = img.SetEntryPoint(0)
	if err := img.Validate(); err != nil {
		t.Fatalf("validate: %v", err)
	}

	m := NewVM(img)
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	m.SetContext(ctx)

	_, err := m.Run(p, []bytecode.Value{bytecode.NewInt(1)})
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("err = %v, want context.DeadlineExceeded", err)
	}
}

func TestVM_CancelViaEffectsGoCtx(t *testing.T) {
	img := bytecode.NewImage()
	p := &bytecode.FuncPrototype{
		Name:    "spinEffCtx",
		NumRegs: 1,
		Instructions: []bytecode.Instruction{
			bytecode.EncodeASBx(bytecode.OpJump, 0, -1),
		},
	}
	img.AddPrototype(p)
	_ = img.SetEntryPoint(0)

	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()

	m := NewVM(img)
	eff := effects.NewEffContext(nil)
	eff.GoCtx = ctx
	m.Effects = eff

	_, err := m.Run(p, nil)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("err = %v, want context.DeadlineExceeded", err)
	}
}

func TestVM_AlreadyCancelled(t *testing.T) {
	img := bytecode.NewImage()
	p := &bytecode.FuncPrototype{
		Name:    "fast",
		NumRegs: 1,
		Instructions: []bytecode.Instruction{
			bytecode.EncodeABC(bytecode.OpLoadNil, 0, 0, 0),
			bytecode.EncodeABC(bytecode.OpReturn, 0, 0, 0),
		},
	}
	img.AddPrototype(p)
	_ = img.SetEntryPoint(0)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	m := NewVM(img)
	m.SetContext(ctx)
	_, err := m.Run(p, nil)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
}

func TestVM_CancelPropagatesToEvaluatorInterop(t *testing.T) {
	img := bytecode.NewImage()
	evalOnly := &bytecode.FuncPrototype{
		Name:      "evalSpin",
		NumParams: 1,
		EvalOnly:  true,
	}
	caller := &bytecode.FuncPrototype{
		Name:         "main",
		NumParams:    1,
		NumRegs:      2,
		NestedProtos: []int{1},
		Instructions: []bytecode.Instruction{
			bytecode.EncodeABC(bytecode.OpMove, 1, 0, 0),
			bytecode.EncodeABC(bytecode.OpCallDirect, 0, 1, 0),
			bytecode.EncodeABC(bytecode.OpReturn, 0, 0, 0),
		},
	}
	img.AddPrototype(caller)
	img.AddPrototype(evalOnly)
	_ = img.SetEntryPoint(0)

	ev := eval.NewCoreEvaluator()
	env := eval.NewEnvironment()
	spinFn := &eval.FunctionValue{
		Params: []string{"x"},
		Body:   &core.App{Func: &core.Var{Name: "spin"}, Args: []core.CoreExpr{&core.Var{Name: "x"}}},
		Env:    env,
	}
	env.Set("spin", spinFn)

	m := NewVM(img)
	m.Evaluator = ev
	m.Interop = evalFuncInterop{fn: func(name string, args []bytecode.Value) (bytecode.Value, error) {
		return m.CallEvaluator(spinFn, args)
	}}

	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	m.SetContext(ctx)

	_, err := m.Run(caller, []bytecode.Value{bytecode.NewInt(1)})
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("interop err = %v, want context.DeadlineExceeded", err)
	}
	if ev.Context() != nil {
		t.Errorf("Evaluator context was not restored after CallEvaluator: %v", ev.Context())
	}
}

type evalFuncInterop struct {
	fn func(name string, args []bytecode.Value) (bytecode.Value, error)
}

func (e evalFuncInterop) CallEvalFunc(name string, args []bytecode.Value) (bytecode.Value, error) {
	return e.fn(name, args)
}
