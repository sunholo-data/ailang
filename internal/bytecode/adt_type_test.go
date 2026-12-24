package bytecode

import (
	"strings"
	"testing"
)

func TestMakeADTNamesItsType(t *testing.T) {
	shape := NewADTType("geo", "Shape", "Circle", "Square")
	image := func(code ...Instruction) *BytecodeImage {
		img := NewImage()
		img.AddADTType(shape)
		img.AddPrototype(&FuncPrototype{Name: "f", NumRegs: 1, Instructions: append(code, EncodeABC(OpReturn, 0, 0, 0))})
		return img
	}
	good := image(EncodeABC(OpMakeADT, 0, 1, 0), EncodeABx(OpADTType, 0, 0))
	if err := good.Validate(); err != nil {
		t.Fatal(err)
	}
	if out := Disassemble(good); !strings.Contains(out, "ADT_TYPE     #0") || !strings.Contains(out, "; geo.Shape.Square") {
		t.Errorf("the type is missing from the listing:\n%s", out)
	}
	for name, c := range map[string]struct {
		code []Instruction
		want string
	}{
		"no type":             {[]Instruction{EncodeABC(OpMakeADT, 0, 0, 0)}, "expected ADT_TYPE"},
		"unknown type":        {[]Instruction{EncodeABC(OpMakeADT, 0, 0, 0), EncodeABx(OpADTType, 0, 1)}, "out of range"},
		"unknown constructor": {[]Instruction{EncodeABC(OpMakeADT, 0, 2, 0), EncodeABx(OpADTType, 0, 0)}, "no constructor 2"},
		"type on its own":     {[]Instruction{EncodeABC(OpLoadNil, 0, 0, 0), EncodeABx(OpADTType, 0, 0)}, "not preceded by MAKE_ADT"},
	} {
		if err := image(c.code...).Validate(); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v, want %q", name, err, c.want)
		}
	}
}

func TestLookupADTType(t *testing.T) {
	img := NewImage()
	a, b := NewADTType("a", "Shape", "Circle", "Square"), NewADTType("b", "Shape", "Square")
	only := NewADTType("a", "Only", "One")
	single := NewADTType("", "Single", "S")
	for _, typ := range []*ADTType{a, b, only, single} {
		img.AddADTType(typ)
	}
	if again := img.AddADTType(NewADTType("a", "Shape", "Circle", "Square")); again != 0 || len(img.ADTTypes) != 4 {
		t.Errorf("a type was registered twice: %d, %d types", again, len(img.ADTTypes))
	}
	for _, c := range []struct {
		module, name string
		want         *ADTType
	}{
		{"a", "Shape", a}, {"b", "Shape", b}, {"c", "Shape", nil},
		{"", "Shape", nil}, // two modules declare it
		{"", "Only", only}, {"file.ail", "Single", single}, {"c", "Only", nil},
	} {
		if got := img.LookupADTType(c.module, c.name); got != c.want {
			t.Errorf("%s.%s = %+v, want %+v", c.module, c.name, got, c.want)
		}
	}
}
