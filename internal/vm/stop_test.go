package vm

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/sunholo-data/ailang/internal/bytecode"
	"github.com/sunholo-data/ailang/internal/effects"
)

func buildSpinImage(t *testing.T) (*bytecode.BytecodeImage, *bytecode.FuncPrototype, *bytecode.FuncPrototype) {
	t.Helper()
	img := bytecode.NewImage()

	// spin(x): tail-calls itself forever via OpTailCallDirect.
	spin := &bytecode.FuncPrototype{
		Name:         "spin",
		NumParams:    1,
		NumRegs:      3,
		NestedProtos: []int{0},
	}
	spin.Instructions = []bytecode.Instruction{
		bytecode.EncodeABC(bytecode.OpMove, 2, 0, 0),
		bytecode.EncodeABC(bytecode.OpTailCallDirect, 1, 1, 0),
	}

	// ok(x): returns x immediately.
	okFn := &bytecode.FuncPrototype{
		Name:      "ok",
		NumParams: 1,
		NumRegs:   1,
	}
	okFn.Instructions = []bytecode.Instruction{
		bytecode.EncodeABC(bytecode.OpReturn, 0, 0, 0),
	}

	img.AddPrototype(spin)
	img.AddPrototype(okFn)
	if err := img.SetEntryPoint(0); err != nil {
		t.Fatalf("SetEntryPoint: %v", err)
	}
	if err := img.Validate(); err != nil {
		t.Fatalf("Validate: %v", err)
	}
	return img, spin, okFn
}

func TestVM_CooperativeCancelTailLoopAndReuse(t *testing.T) {
	img, spin, okFn := buildSpinImage(t)
	machine := NewVM(img)
	machine.Effects = effects.NewEffContext(nil)

	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	machine.Effects.GoCtx = ctx

	start := time.Now()
	_, err := machine.Run(spin, []bytecode.Value{bytecode.NewInt(1)})
	elapsed := time.Since(start)

	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("Run(spin) err = %v, want context.DeadlineExceeded", err)
	}
	if elapsed > 2*time.Second {
		t.Fatalf("Run(spin) took %v after 50ms timeout", elapsed)
	}

	// Same VM must be cleanly reusable with a fresh context after cancellation.
	machine.Effects.GoCtx = context.Background()
	got, err := machine.Run(okFn, []bytecode.Value{bytecode.NewInt(42)})
	if err != nil {
		t.Fatalf("Run(ok) after timeout failed: %v", err)
	}
	if got.Tag != bytecode.TagInt || got.Int != 42 {
		t.Fatalf("Run(ok) = %v, want Int(42)", got)
	}
}

func TestVM_CooperativeCancelJumpLoop(t *testing.T) {
	img := bytecode.NewImage()
	loopFn := &bytecode.FuncPrototype{
		Name:    "jumpLoop",
		NumRegs: 1,
	}
	loopFn.Instructions = []bytecode.Instruction{
		bytecode.EncodeASBx(bytecode.OpJump, 0, -1), // jump back to self
	}
	img.AddPrototype(loopFn)
	_ = img.SetEntryPoint(0)
	if err := img.Validate(); err != nil {
		t.Fatalf("Validate: %v", err)
	}

	machine := NewVM(img)
	machine.Effects = effects.NewEffContext(nil)
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	machine.Effects.GoCtx = ctx

	_, err := machine.Run(loopFn, nil)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("Run(jumpLoop) err = %v, want context.DeadlineExceeded", err)
	}
}

func TestVM_AlreadyCanceledContextStopsImmediately(t *testing.T) {
	img, _, okFn := buildSpinImage(t)
	machine := NewVM(img)
	machine.Effects = effects.NewEffContext(nil)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	machine.Effects.GoCtx = ctx

	_, err := machine.Run(okFn, []bytecode.Value{bytecode.NewInt(7)})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("Run with canceled ctx err = %v, want context.Canceled", err)
	}
}

func TestVM_SetContextStopsWithoutEffContext(t *testing.T) {
	img, spin, _ := buildSpinImage(t)
	machine := NewVM(img)
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	machine.SetContext(ctx)

	_, err := machine.Run(spin, []bytecode.Value{bytecode.NewInt(1)})
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("Run with SetContext err = %v, want context.DeadlineExceeded", err)
	}
}
