package vm

import (
	"errors"
	"testing"
	"time"

	"github.com/sunholo-data/ailang/internal/bytecode"
	"github.com/sunholo-data/ailang/internal/eval"
)

// stopProto is a function of one parameter that runs code, with itself as its
// only nested prototype.
func stopProto(t *testing.T, code ...bytecode.Instruction) (*VM, *bytecode.FuncPrototype) {
	t.Helper()
	img := bytecode.NewImage()
	p := &bytecode.FuncPrototype{Name: "forever", NumRegs: 3, NumParams: 1, Instructions: code}
	p.NestedProtos = []int{img.AddPrototype(p)}
	if err := img.SetEntryPoint(0); err != nil {
		t.Fatal(err)
	}
	if err := img.Validate(); err != nil {
		t.Fatal(err)
	}
	return NewVM(img), p
}

// A Stop ends a loop through either kind of tail call, and the VM can run again.
func TestStopEndsARunningLoop(t *testing.T) {
	move := bytecode.EncodeABC(bytecode.OpMove, 2, 0, 0)
	for name, code := range map[string][]bytecode.Instruction{
		"closure": {move, bytecode.EncodeABx(bytecode.OpClosure, 1, 0), bytecode.EncodeABC(bytecode.OpTailCall, 1, 1, 0)},
		"direct":  {move, bytecode.EncodeABC(bytecode.OpTailCallDirect, 1, 1, 0)},
	} {
		t.Run(name, func(t *testing.T) {
			machine, p := stopProto(t, code...)
			machine.Stop = &eval.Stop{}
			timer := time.AfterFunc(20*time.Millisecond, machine.Stop.Ask)
			defer timer.Stop()
			done := make(chan error, 1)
			go func() {
				_, err := machine.Run(p, []bytecode.Value{bytecode.NewInt(1)})
				done <- err
			}()
			select {
			case err := <-done:
				if !errors.Is(err, eval.ErrStopped) {
					t.Fatalf("err = %v, want ErrStopped", err)
				}
			case <-time.After(30 * time.Second):
				t.Fatal("the loop is still running")
			}
			if len(machine.Stack) != 0 {
				t.Errorf("%d frames left on the stack", len(machine.Stack))
			}
		})
	}
}

// A call that is no tail call, and a built-in's call of its function argument,
// look at the Stop too: deep or wide recursion can take as long as a loop.
func TestStopEndsOrdinaryCalls(t *testing.T) {
	move, ret := bytecode.EncodeABC(bytecode.OpMove, 2, 0, 0), bytecode.EncodeABC(bytecode.OpReturn, 1, 0, 0)
	stopped := &eval.Stop{}
	stopped.Ask()
	for name, code := range map[string][]bytecode.Instruction{
		"closure": {move, bytecode.EncodeABx(bytecode.OpClosure, 1, 0), bytecode.EncodeABC(bytecode.OpCall, 1, 1, 1), ret},
		"direct":  {move, bytecode.EncodeABC(bytecode.OpCallDirect, 1, 1, 0), ret},
	} {
		t.Run(name, func(t *testing.T) {
			machine, p := stopProto(t, code...)
			machine.Stop = stopped
			if _, err := machine.Run(p, []bytecode.Value{bytecode.NewInt(1)}); !errors.Is(err, eval.ErrStopped) {
				t.Errorf("Run: err = %v, want ErrStopped", err)
			}
		})
	}
	machine, p := stopProto(t, bytecode.EncodeABC(bytecode.OpReturn, 0, 0, 0))
	machine.Stop = stopped
	if _, err := machine.CallClosure(bytecode.NewClosure(p, nil), []bytecode.Value{bytecode.NewInt(1)}); !errors.Is(err, eval.ErrStopped) {
		t.Errorf("CallClosure: err = %v, want ErrStopped", err)
	}
}
