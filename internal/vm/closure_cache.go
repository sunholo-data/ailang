package vm

import (
	"fmt"

	"github.com/sunholo-data/ailang/internal/bytecode"
)

// Both caches here belong to a VM and not to its image: an image is shared
// across goroutines. A VM that runs a loaded Program shares its top-level values
// and only reads them (program.go).

// zeroCapClosure returns this VM's shared closure for an image prototype that
// captures nothing, creating it on first use. Every use of a known top-level
// function as a value loads its closure, and a closure with no captures is
// immutable and compared structurally (Value.Equal), so one shared value
// replaces an allocation per use (M-VM-QUICK-WINS W1).
func (vm *VM) zeroCapClosure(imageIdx int, proto *bytecode.FuncPrototype) bytecode.Value {
	if vm.zeroCapClosures == nil {
		vm.zeroCapClosures = make([]bytecode.Value, len(vm.Image.Prototypes))
	}
	if vm.zeroCapClosures[imageIdx].Tag != bytecode.TagClosure {
		vm.zeroCapClosures[imageIdx] = bytecode.NewClosure(proto, nil)
	}
	return vm.zeroCapClosures[imageIdx]
}

// topValue is a top-level value binding that has been computed.
type topValue struct {
	value bytecode.Value
	ready bool
}

// loadValue puts the value of a top-level binding (`let table = build(100)`)
// in R[A]. The first read runs the initialiser and later reads share the
// result: the initialiser has no effects and VM values never change, so a
// second run could only repeat the work. A failed run keeps nothing.
func (vm *VM) loadValue(frame *Frame, inst bytecode.Instruction) error {
	return vm.loadNested(frame, inst, int(inst.Bx()))
}

// loadNested is loadValue with the index into NestedProtos given apart.
func (vm *VM) loadNested(frame *Frame, inst bytecode.Instruction, idx int) error {
	if idx >= len(frame.Proto.NestedProtos) {
		return vm.errAt(frame, fmt.Sprintf("nested proto index %d out of range", idx), inst)
	}
	imageIdx := frame.Proto.NestedProtos[idx]
	if imageIdx < 0 || imageIdx >= len(vm.Image.Prototypes) {
		return vm.errAt(frame, fmt.Sprintf("image proto index %d out of range", imageIdx), inst)
	}
	if vm.topValues == nil {
		vm.topValues = make([]topValue, len(vm.Image.Prototypes))
	}
	if !vm.topValues[imageIdx].ready {
		if vm.load != nil {
			return vm.errWrap(frame, "", vm.load.notReady(imageIdx), inst)
		}
		vm.trace.muted++
		value, err := vm.CallClosure(vm.zeroCapClosure(imageIdx, vm.Image.Prototypes[imageIdx]), nil)
		vm.trace.muted--
		if err != nil {
			return err
		}
		vm.topValues[imageIdx] = topValue{value, true}
	}
	frame.Regs[inst.A()] = vm.topValues[imageIdx].value
	return nil
}
