package vm

import (
	"errors"
	"testing"

	"github.com/sunholo-data/ailang/internal/bytecode"
	"github.com/sunholo-data/ailang/internal/eval"
	ailtrace "github.com/sunholo-data/ailang/internal/trace"
)

// A VM whose Stop is set makes no further call, whichever instruction makes it
// and with or without a trace. The wide calls are covered by
// TestContractExerciser_TimeLimit.
func TestStopEndsEveryCall(t *testing.T) {
	closure := bytecode.EncodeABx(bytecode.OpClosure, 0, 0)
	ret := bytecode.EncodeABC(bytecode.OpReturn, 0, 0, 0)
	for _, tc := range []struct {
		name string
		call int // index of the call in code
		code []bytecode.Instruction
	}{
		{"call", 1, []bytecode.Instruction{closure, bytecode.EncodeABC(bytecode.OpCall, 0, 0, 1), ret}},
		{"tail call", 1, []bytecode.Instruction{closure, bytecode.EncodeABC(bytecode.OpTailCall, 0, 0, 0)}},
		{"direct call", 0, []bytecode.Instruction{bytecode.EncodeABC(bytecode.OpCallDirect, 0, 0, 0), ret}},
		{"direct tail call", 0, []bytecode.Instruction{bytecode.EncodeABC(bytecode.OpTailCallDirect, 0, 0, 0)}},
	} {
		for _, traced := range []bool{false, true} {
			name := tc.name
			if traced {
				name += ", traced"
			}
			t.Run(name, func(t *testing.T) {
				img := bytecode.NewImage()
				// f() = f()
				f := &bytecode.FuncPrototype{Name: "f", NumRegs: 2, Instructions: tc.code, CallSites: []bytecode.CallSite{{IP: tc.call, Name: "f"}}}
				f.NestedProtos = []int{img.AddPrototype(f)}
				m := NewVM(img)
				if traced {
					m.Effects = gateContext()
					m.Effects.Trace = ailtrace.NewCollectorWithTier(ailtrace.TierDeep)
				}
				m.Stop = &eval.StopSignal{}
				m.Stop.Stop()
				if _, err := m.Run(f, nil); !errors.Is(err, eval.ErrStopped) {
					t.Errorf("got error %v, want %v", err, eval.ErrStopped)
				}
			})
		}
	}
}
