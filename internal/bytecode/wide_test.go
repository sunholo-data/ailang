package bytecode

import (
	"strings"
	"testing"
)

func TestWideOperandsRoundTrip(t *testing.T) {
	operands := []int{0, 255, 256, 65536, 1<<24 - 1, 1 << 24, 1<<48 - 1}
	code := EncodeWide(WideUpdate, 1, 2, append([]int{7, len(operands)}, operands...)...)
	if got := WideSize(code, 0); got != len(code) {
		t.Errorf("size %d, encoded %d words", got, len(code))
	}
	for i, want := range operands {
		if got := WideOperand(code, 0, 2+i); got != want {
			t.Errorf("operand %d = %d, want %d", i, got, want)
		}
	}
}

// An image the compiler could not have made is refused before it runs.
func TestValidateWide(t *testing.T) {
	img := NewImage()
	img.AddADTType(NewADTType("m", "T", "A"))
	number, name := img.AddConstant(NewInt(1)), img.AddConstant(NewString("f"))
	frame := EncodeWide(WideFrame, 0, 0, 3)
	for _, tc := range []struct {
		what string
		code []Instruction
		want string // "" = valid
	}{
		{"constant", EncodeWide(WideConst, 1, 0, 0), ""},
		{"record", EncodeWide(WideRecord, 1, 0, 0, 1, 1), ""},
		{"variant", EncodeWide(WideADT, 1, 0, 0, 0, 0, 0), ""},
		{"jump", EncodeWide(WideJump, 0, 0, 3), ""},
		{"slot", []Instruction{EncodeABx(OpSlotLoad, 1, 2)}, ""},
		{"no such constant", EncodeWide(WideConst, 1, 0, 2), "bad constant 2"},
		{"field name that is a number", EncodeWide(WideRecord, 1, 0, 0, 1, 0), "bad constant 0"},
		{"no such constructor", EncodeWide(WideADT, 1, 0, 0, 0, 1, 0), "no constructor 1"},
		{"no such type", EncodeWide(WideADT, 1, 0, 0, 0, 0, 1), "no constructor 0 of type 1"},
		{"jump out of the function", EncodeWide(WideJump, 0, 0, 99), "jump target 99"},
		{"no such function", EncodeWide(WideClosure, 1, 0, 0, 0, 0), "nested prototype 0"},
		{"register", EncodeWide(WideCellNew, 9, 0), "register r9"},
		{"register of a slot", []Instruction{EncodeABx(OpSlotStore, 9, 0)}, "register r9"},
		{"operation", EncodeWide(wideKinds, 1, 0), "unknown kind"},
		{"operand words", []Instruction{EncodeABC(OpWide, 1, uint8(WideConst), 0), EncodeABC(OpMove, 1, 1, 0), EncodeABC(OpMove, 1, 1, 0)}, "WIDE_ARG to follow"},
	} {
		code := append(append(append([]Instruction{}, frame...), tc.code...), EncodeABC(OpReturn, 1, 0, 0))
		p := &FuncPrototype{Name: "f", NumRegs: 4, Instructions: code, LineInfo: make([]int, len(code)), Constants: []int{number, name}}
		idx := img.AddPrototype(p)
		err := img.ValidatePrototype(idx)
		if tc.want == "" && err != nil || tc.want != "" && (err == nil || !strings.Contains(err.Error(), tc.want)) {
			t.Errorf("%s: %v, want %q", tc.what, err, tc.want)
		}
	}
	short := &FuncPrototype{Name: "f", NumRegs: 4, Instructions: EncodeWide(WideRecord, 1, 0, 0, 9), LineInfo: make([]int, 5)}
	if err := img.ValidatePrototype(img.AddPrototype(short)); err == nil || !strings.Contains(err.Error(), "truncated") {
		t.Errorf("a record without its field names: %v", err)
	}
}

func TestDisassembleWide(t *testing.T) {
	code := append(EncodeWide(WideFrame, 0, 0, 300), EncodeABx(OpSlotStore, 1, 299), EncodeABx(OpSlotLoad, 1, 299))
	out := DisassembleFunc(&FuncPrototype{Name: "f", WideParams: 300, NumRegs: 4, Instructions: code, LineInfo: make([]int, len(code))}, NewImage())
	for _, want := range []string{"params=300", "WIDE_FRAME   r0, 0, #300", "SLOT_STORE   r1, s299", "SLOT_LOAD    r1, s299"} {
		if !strings.Contains(out, want) {
			t.Errorf("no %q in\n%s", want, out)
		}
	}
}
