package bytecode

import (
	"strings"
	"testing"
)

// #2797: the VM relies on two image invariants for framed prototypes.

func TestValidate_FramedProtoRejectsTailCall(t *testing.T) {
	img := NewImage()
	idx := img.AddPrototype(&FuncPrototype{
		Name:         "f",
		NumRegs:      2,
		Frame:        &FrameMode{Limits: map[string]int{"IO": 1}},
		Instructions: []Instruction{EncodeABC(OpTailCall, 0, 0, 0)},
	})
	err := img.ValidatePrototype(idx)
	if err == nil || !strings.Contains(err.Error(), "TAIL_CALL in a function holding a IO @limit=1 frame") {
		t.Fatalf("a framed proto with TAIL_CALL must fail validation, got %v", err)
	}
	img.Prototypes[idx].Frame = nil
	if err := img.ValidatePrototype(idx); err != nil {
		t.Fatalf("the same proto without a frame is valid: %v", err)
	}
}

func TestValidate_EvalOnlyStubRejectsFrame(t *testing.T) {
	img := NewImage()
	idx := img.AddPrototype(&FuncPrototype{Name: "g", EvalOnly: true, Frame: &FrameMode{RandMode: "seeded"}})
	err := img.ValidatePrototype(idx)
	if err == nil || !strings.Contains(err.Error(), "must not carry a frame (Rand[mode=seeded])") {
		t.Fatalf("an EvalOnly stub carrying a frame must fail validation, got %v", err)
	}
}
