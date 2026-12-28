package bytecode

import (
	"maps"
	"slices"
)

// An image that grows (M-VM-SINGLE-ENGINE, phase 5b).
//
// A session of the prompt compiles one input after another, and functions of the
// earlier ones stay in use. So each input makes a new image: all of the one before,
// with more at the end. An index means the same in both, and code that runs on the
// one before does not see the new one.

// Grown returns a copy of img to add more to. The caller sees to it that no two
// images of one session grow at the same time: they share the index of constants.
func (img *BytecodeImage) Grown() *BytecodeImage {
	out := *img
	out.Prototypes = slices.Clip(img.Prototypes)
	out.Constants = slices.Clip(img.Constants)
	out.ADTTypes = slices.Clip(img.ADTTypes)
	out.adtIndex = maps.Clone(img.adtIndex)
	return &out
}

// Redeclare adds a type like AddADTType. If the image has another one of that
// name, the name means t from now on, and compiled code keeps the other.
func (img *BytecodeImage) Redeclare(t *ADTType) {
	key := adtKey{t.Module, t.Name}
	if i, ok := img.adtIndex[key]; ok && slices.Equal(img.ADTTypes[i].Ctors, t.Ctors) {
		return
	}
	delete(img.adtIndex, key)
	img.AddADTType(t)
}

// Without returns img with a stub for each prototype that keep does not hold for.
func (img *BytecodeImage) Without(keep func(int) bool) *BytecodeImage {
	out := *img
	out.Prototypes = make([]*FuncPrototype, len(img.Prototypes))
	for i, p := range img.Prototypes {
		if !keep(i) {
			p = gone
		}
		out.Prototypes[i] = p
	}
	return &out
}

var gone = &FuncPrototype{Name: "(gone)", EvalOnly: true, EvalReason: "it is not in the session any more"}
