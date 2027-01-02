package vm

import (
	"errors"
	"testing"
	"time"

	"github.com/sunholo-data/ailang/internal/bytecode"
	"github.com/sunholo-data/ailang/internal/eval"
)

// Each kind of call that can go on for ever stops at the next one. The loops
// take one argument and pass it on.
func TestInterruptStopsEveryKindOfCall(t *testing.T) {
	loop := func(code ...bytecode.Instruction) (*VM, *bytecode.FuncPrototype) {
		img := bytecode.NewImage()
		p := &bytecode.FuncPrototype{Name: "loop", NumParams: 1, NumRegs: 3, NestedProtos: []int{0}, Instructions: code}
		img.AddPrototype(p)
		if err := img.Validate(); err != nil {
			t.Fatal(err)
		}
		return NewVM(img), p
	}
	for name, code := range map[string][]bytecode.Instruction{
		"TAIL_CALL_DIRECT": {
			bytecode.EncodeABC(bytecode.OpMove, 2, 0, 0),
			bytecode.EncodeABC(bytecode.OpTailCallDirect, 1, 1, 0),
		},
		"TAIL_CALL": {
			bytecode.EncodeABx(bytecode.OpClosure, 1, 0),
			bytecode.EncodeABC(bytecode.OpMove, 2, 0, 0),
			bytecode.EncodeABC(bytecode.OpTailCall, 1, 1, 0),
		},
	} {
		t.Run(name, func(t *testing.T) {
			machine, p := loop(code...)
			machine.Interrupt = &eval.Interrupt{}
			defer time.AfterFunc(50*time.Millisecond, machine.Interrupt.Raise).Stop()
			if _, err := machine.Run(p, []bytecode.Value{i64(1)}); !errors.Is(err, eval.ErrInterrupted) {
				t.Fatalf("err = %v, want ErrInterrupted", err)
			}
		})
	}
	// Without tail calls the recursion limit would end these, so the interrupt is
	// there before they start.
	for name, code := range map[string][]bytecode.Instruction{
		"CALL_DIRECT": {
			bytecode.EncodeABC(bytecode.OpMove, 2, 0, 0),
			bytecode.EncodeABC(bytecode.OpCallDirect, 1, 1, 0),
			bytecode.EncodeABC(bytecode.OpReturn, 1, 0, 0),
		},
		"CALL": {
			bytecode.EncodeABx(bytecode.OpClosure, 1, 0),
			bytecode.EncodeABC(bytecode.OpMove, 2, 0, 0),
			bytecode.EncodeABC(bytecode.OpCall, 1, 1, 0),
			bytecode.EncodeABC(bytecode.OpReturn, 1, 0, 0),
		},
	} {
		t.Run(name, func(t *testing.T) {
			machine, p := loop(code...)
			if _, err := machine.Run(p, []bytecode.Value{i64(1)}); !isRecursionLimit(err) {
				t.Fatalf("without an interrupt: %v, want the recursion limit", err)
			}
			machine.Interrupt = &eval.Interrupt{}
			machine.Interrupt.Raise()
			if _, err := machine.Run(p, []bytecode.Value{i64(1)}); !errors.Is(err, eval.ErrInterrupted) {
				t.Errorf("err = %v, want ErrInterrupted", err)
			}
			// A built-in calls its function argument this way, once per element.
			if _, err := machine.CallClosure(bytecode.NewClosure(p, nil), []bytecode.Value{i64(1)}); !errors.Is(err, eval.ErrInterrupted) {
				t.Errorf("CallClosure: err = %v, want ErrInterrupted", err)
			}
		})
	}
}
