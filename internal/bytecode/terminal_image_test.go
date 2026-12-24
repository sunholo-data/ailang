package bytecode

import (
	"strings"
	"testing"
)

// A malformed effect instruction must fail image admission before the VM can
// slice registers or dispatch a different host operation.
func TestImageAdmitsBoundedEffectCalls(t *testing.T) {
	for _, tc := range []struct {
		name string
		inst Instruction
		want string
	}{
		{"valid", EncodeABC(OpEffectCall, 0, 0, 1), ""},
		{"missing destination", EncodeABC(OpEffectCall, 2, 0, 0), "dest"},
		{"unknown operation", EncodeABC(OpEffectCall, 0, uint8(len(EffectBuiltinNames)), 1), "invalid effect index"},
		{"argument overflow", EncodeABC(OpEffectCall, 0, 0, 2), "effect args overflow"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			img := NewImage()
			img.AddPrototype(&FuncPrototype{Name: "effect", NumRegs: 2, Instructions: []Instruction{tc.inst, EncodeABC(OpReturn, 0, 0, 0)}})
			err := img.Validate()
			if tc.want == "" {
				if err != nil {
					t.Fatal(err)
				}
			} else if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("got %v, want %s", err, tc.want)
			}
		})
	}
}

func TestDisassembleNativeEffectOperands(t *testing.T) {
	img := NewImage()
	img.AddPrototype(&FuncPrototype{Name: "native", NumRegs: 4, Instructions: []Instruction{EncodeABC(OpEffectCall, 1, 7, 2), EncodeABC(OpReturn, 1, 0, 0)}})
	out := Disassemble(img)
	if !strings.Contains(out, "EFFECT_CALL  r1, builtin#7, argc=2") {
		t.Fatalf("effect operands missing: %s", out)
	}
}
