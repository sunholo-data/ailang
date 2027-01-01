package vm

import (
	"fmt"

	"github.com/sunholo-data/ailang/internal/bytecode"
)

// Instructions that build closures, records and variants, split from the dispatch loop.
// Each one advances frame.IP itself.

// makeClosure runs CLOSURE and steps past its capture sources.
func (vm *VM) makeClosure(frame *Frame, inst bytecode.Instruction) error {
	protoTblIdx := int(inst.Bx())
	if protoTblIdx >= len(frame.Proto.NestedProtos) {
		return vm.errAt(frame, fmt.Sprintf("nested proto index %d out of range", protoTblIdx), inst)
	}
	imageIdx := frame.Proto.NestedProtos[protoTblIdx]
	if imageIdx < 0 || imageIdx >= len(vm.Image.Prototypes) {
		return vm.errAt(frame, fmt.Sprintf("image proto index %d out of range", imageIdx), inst)
	}
	innerProto := vm.Image.Prototypes[imageIdx]
	// Read NumCaptures pseudo-MOVE instructions for capture sources.
	caps := make([]bytecode.Value, innerProto.NumCaptures)
	for i := uint8(0); i < innerProto.NumCaptures; i++ {
		captureInst := frame.Proto.Instructions[frame.IP+1+int(i)]
		if captureInst.Op() != bytecode.OpMove {
			return vm.errAt(frame, "CLOSURE: expected MOVE pseudo-instruction for capture", captureInst)
		}
		caps[i] = frame.Regs[captureInst.B()]
	}
	if vm.load.waits(imageIdx) {
		return vm.errWrap(frame, "", errUndefined(false), inst)
	}
	if innerProto.NumCaptures == 0 {
		frame.Regs[inst.A()] = vm.zeroCapClosure(imageIdx, innerProto)
	} else {
		frame.Regs[inst.A()] = bytecode.NewClosure(innerProto, caps)
	}
	frame.IP += 1 + int(innerProto.NumCaptures)
	return nil
}

// makeRecord runs MAKE_RECORD and steps past its field names.
func (vm *VM) makeRecord(frame *Frame, inst bytecode.Instruction) error {
	// Layout: A=dst register, B=value register base, C=field count.
	// Field names are read from the C immediately following pseudo
	// LOAD_CONST instructions, whose Bx field is the local constant
	// index of the (string) field name. This mirrors the CLOSURE +
	// pseudo-MOVE pattern used for captures.
	valueBase, count := int(inst.B()), int(inst.C())
	fields := make([]bytecode.RecordField, count)
	for i := 0; i < count; i++ {
		nameInst := frame.Proto.Instructions[frame.IP+1+i]
		if nameInst.Op() != bytecode.OpLoadConst {
			return vm.errAt(frame, "MAKE_RECORD: expected pseudo-LOAD_CONST for field name", nameInst)
		}
		nameVal, ok := frame.Proto.LookupConstant(int(nameInst.Bx()), vm.Image)
		if !ok || nameVal.Tag != bytecode.TagString {
			return vm.errAt(frame, fmt.Sprintf("MAKE_RECORD: bad field-name constant at local index %d", nameInst.Bx()), nameInst)
		}
		fields[i] = bytecode.RecordField{
			Name:  nameVal.AsString(),
			Value: frame.Regs[valueBase+i],
		}
	}
	frame.Regs[inst.A()] = bytecode.NewRecord(fields)
	frame.IP += 1 + count
	return nil
}

// updateRecord runs UPDATE_RECORD and steps past its field names.
func (vm *VM) updateRecord(frame *Frame, inst bytecode.Instruction) error {
	base := frame.Regs[inst.B()]
	if base.Tag != bytecode.TagRecord {
		return vm.errAt(frame, fmt.Sprintf("UPDATE_RECORD: base is %s, not Record", base.Tag), inst)
	}
	count := int(inst.C())
	fields := append([]bytecode.RecordField(nil), base.AsRecord()...)
	for i := 0; i < count; i++ {
		nameInst := frame.Proto.Instructions[frame.IP+1+i]
		if nameInst.Op() != bytecode.OpLoadConst {
			return vm.errAt(frame, "UPDATE_RECORD: expected pseudo-LOAD_CONST for field name", nameInst)
		}
		nameVal, ok := frame.Proto.LookupConstant(int(nameInst.Bx()), vm.Image)
		if !ok || nameVal.Tag != bytecode.TagString {
			return vm.errAt(frame, "UPDATE_RECORD: bad field-name constant", nameInst)
		}
		name := nameVal.AsString()
		value := frame.Regs[int(inst.A())+1+i]
		replaced := false
		for j := range fields {
			if fields[j].Name == name {
				fields[j].Value = value
				replaced = true
				break
			}
		}
		if !replaced {
			fields = append(fields, bytecode.RecordField{Name: name, Value: value})
		}
	}
	frame.Regs[inst.A()] = bytecode.NewRecord(fields)
	frame.IP += 1 + count
	return nil
}

// makeADT runs MAKE_ADT and steps past its ADT_TYPE word.
func (vm *VM) makeADT(frame *Frame, inst bytecode.Instruction) error {
	count := int(inst.C())
	fields := make([]bytecode.Value, count)
	for i := 0; i < count; i++ {
		fields[i] = frame.Regs[int(inst.A())+1+i]
	}
	word := frame.Proto.Instructions[frame.IP+1]
	if word.Op() != bytecode.OpADTType || int(word.Bx()) >= len(vm.Image.ADTTypes) {
		return vm.errAt(frame, "MAKE_ADT: expected ADT_TYPE to follow", word)
	}
	frame.Regs[inst.A()] = bytecode.NewADT(vm.Image.ADTTypes[word.Bx()], int(inst.B()), fields...)
	frame.IP += 2
	return nil
}

// makeList runs MAKE_LIST.
func (vm *VM) makeList(frame *Frame, inst bytecode.Instruction) {
	start, count := int(inst.B()), int(inst.C())
	elems := make([]bytecode.Value, count)
	copy(elems, frame.Regs[start:start+count])
	frame.Regs[inst.A()] = bytecode.NewList(elems)
	frame.IP++
}

// makeTuple runs MAKE_TUPLE.
func (vm *VM) makeTuple(frame *Frame, inst bytecode.Instruction) {
	start, count := int(inst.B()), int(inst.C())
	elems := make([]bytecode.Value, count)
	copy(elems, frame.Regs[start:start+count])
	frame.Regs[inst.A()] = bytecode.NewTuple(elems)
	frame.IP++
}

// getIndex runs GET_INDEX, integer indexing into a list.
func (vm *VM) getIndex(frame *Frame, inst bytecode.Instruction) error {
	lst := frame.Regs[inst.B()]
	idxV := frame.Regs[inst.C()]
	if lst.Tag != bytecode.TagList {
		return vm.errAt(frame, fmt.Sprintf("GET_INDEX on %s", lst.Tag), inst)
	}
	if idxV.Tag != bytecode.TagInt {
		return vm.errAt(frame, fmt.Sprintf("GET_INDEX with %s index", idxV.Tag), inst)
	}
	elems := lst.AsList()
	i := int(idxV.Int)
	if i < 0 || i >= len(elems) {
		return vm.errAt(frame, fmt.Sprintf("GET_INDEX: %d out of range [0,%d)", i, len(elems)), inst)
	}
	frame.Regs[inst.A()] = elems[i]
	frame.IP++
	return nil
}
