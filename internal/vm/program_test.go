package vm

import (
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/bytecode"
)

// valueAndFunction is a value that is the closure of function f, made with the
// given instructions.
func valueAndFunction(makeClosure ...bytecode.Instruction) *bytecode.BytecodeImage {
	img := bytecode.NewImage()
	code := append(append(bytecode.EncodeWide(bytecode.WideFrame, 0, 0, 1), makeClosure...), bytecode.EncodeABC(bytecode.OpReturn, 1, 0, 0))
	img.AddPrototype(&bytecode.FuncPrototype{Name: "v", NumRegs: 4, NestedProtos: []int{1}, Instructions: code})
	img.AddPrototype(&bytecode.FuncPrototype{Name: "f", NumParams: 1, NumRegs: 1, Instructions: []bytecode.Instruction{bytecode.EncodeABC(bytecode.OpReturn, 0, 0, 0)}})
	return img
}

// Both instructions that make a closure see that its function is not defined
// yet. The compiler uses the wide one for a top-level function only past 65535
// functions, so no source program tests it.
func TestLoaderFunctionBeforeItsTurn(t *testing.T) {
	for name, code := range map[string][]bytecode.Instruction{
		"CLOSURE": {bytecode.EncodeABx(bytecode.OpClosure, 1, 0)},
		"wide":    bytecode.EncodeWide(bytecode.WideClosure, 1, 0, 0, 0, 0),
	} {
		img := valueAndFunction(code...)
		early, late := NewLoader(NewVM(img)), NewLoader(NewVM(img))
		v, f := Binding{Proto: 0, Value: true}, Binding{Proto: 1}
		if err := early.Define(v, f); err == nil || !strings.Contains(err.Error(), "RT_REC_002") || early.Has(0) {
			t.Errorf("%s: the value came first: %v", name, err)
		}
		if err := late.Define(f, v); err != nil || !late.Has(0) {
			t.Errorf("%s: the function came first: %v", name, err)
		}
		if early.vm.Image != img || early.vm.Interop != nil || img.Prototypes[1].EvalOnly {
			t.Errorf("%s: the loader did not put the image back", name)
		}
	}
}

// A VM never computes a value of a loaded program: other VMs read them.
func TestProgramIsNotWritten(t *testing.T) {
	img := valueAndFunction(bytecode.EncodeABx(bytecode.OpClosure, 1, 0))
	reader := img.AddPrototype(&bytecode.FuncPrototype{Name: "r", NumRegs: 2, NestedProtos: []int{0},
		Instructions: []bytecode.Instruction{bytecode.EncodeABx(bytecode.OpLoadValue, 1, 0), bytecode.EncodeABC(bytecode.OpReturn, 1, 0, 0)}})
	p := NewLoader(NewVM(img)).Program() // nothing was computed
	if _, err := p.NewVM().Run(img.Prototypes[reader], nil); err == nil || !strings.Contains(err.Error(), "was not computed when the program was loaded") {
		t.Errorf("got %v", err)
	}
	if p.values[0].ready {
		t.Error("the VM wrote to the program")
	}
}
