package vm

import (
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/bytecode"
)

// valueImage is main() = v + v, where v is the binding init computes.
func valueImage(init *bytecode.FuncPrototype) *bytecode.BytecodeImage {
	main := &bytecode.FuncPrototype{Name: "main", NumRegs: 2, NestedProtos: []int{1}, Instructions: []bytecode.Instruction{
		bytecode.EncodeABx(bytecode.OpLoadValue, 0, 0),
		bytecode.EncodeABx(bytecode.OpLoadValue, 1, 0),
		bytecode.EncodeABC(bytecode.OpAdd, 0, 0, 1),
		bytecode.EncodeABC(bytecode.OpReturn, 0, 0, 0),
	}}
	return &bytecode.BytecodeImage{Prototypes: []*bytecode.FuncPrototype{main, init}}
}

// countingInterop answers an evaluator-only initialiser and counts the calls.
type countingInterop struct {
	EvalInterop
	calls int
	err   error
}

func (c *countingInterop) CallEvalFunc(string, []bytecode.Value) (bytecode.Value, error) {
	c.calls++
	return bytecode.NewInt(21), c.err
}

func TestLoadValue_ComputesOnce(t *testing.T) {
	img := valueImage(&bytecode.FuncPrototype{Name: "v", EvalOnly: true, EvalReason: "test"})
	host := &countingInterop{}
	m := NewVM(img)
	m.Interop = host
	for range 2 { // the second Run is another entry call on the same VM
		got, err := m.Run(img.Prototypes[0], nil)
		if err != nil || got.Int != 42 {
			t.Fatalf("main() = %v, %v; want 42", got, err)
		}
	}
	if host.calls != 1 {
		t.Errorf("the initialiser ran %d times, want 1", host.calls)
	}
}

func TestLoadValue_FailureIsNotKept(t *testing.T) {
	img := valueImage(&bytecode.FuncPrototype{Name: "v", EvalOnly: true, EvalReason: "test"})
	host := &countingInterop{err: &VMError{Msg: "boom"}}
	m := NewVM(img)
	m.Interop = host
	if _, err := m.Run(img.Prototypes[0], nil); err == nil || !strings.Contains(err.Error(), "boom") {
		t.Fatalf("err = %v, want boom", err)
	}
	host.err = nil
	m.Stack = m.Stack[:0] // a fault leaves the frames for the report
	if got, err := m.Run(img.Prototypes[0], nil); err != nil || got.Int != 42 {
		t.Fatalf("after the failure: %v, %v; want 42", got, err)
	}
}

func TestLoadValue_ImageRefusesAFunction(t *testing.T) {
	init := &bytecode.FuncPrototype{Name: "v", NumRegs: 1, NumParams: 1, Instructions: []bytecode.Instruction{bytecode.EncodeABC(bytecode.OpReturn, 0, 0, 0)}}
	if err := valueImage(init).Validate(); err == nil || !strings.Contains(err.Error(), "not a value binding") {
		t.Errorf("Validate() = %v, want a refusal", err)
	}
}
