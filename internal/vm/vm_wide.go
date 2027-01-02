package vm

import (
	"errors"
	"fmt"

	"github.com/sunholo-data/ailang/internal/bytecode"
	"github.com/sunholo-data/ailang/internal/eval"
)

// The wide form of the instruction set (internal/bytecode/wide.go), for
// functions that need more registers, arguments or fields than the ordinary
// form can count. It lives outside the dispatch loop, which stays as fast as it
// was; a function in this form runs slower, but far faster than on the
// evaluator, where such functions ran before.

// slotsOf returns the slots of a wide function's frame. R[0] is written by
// WideFrame alone and never copied, so only this frame sees the array change.
func slotsOf(frame *Frame) []bytecode.Value { return frame.Regs[0].AsTuple() }

// runWide runs one wide-form instruction and returns the frame to go on with, or
// nil after the entry function returned (a traced tail call only).
// It also answers for every opcode the dispatch loop does not know.
func (vm *VM) runWide(frame *Frame, inst bytecode.Instruction) (*Frame, error) {
	regs := frame.Regs
	switch op := inst.Op(); op {
	case bytecode.OpSlotLoad:
		regs[inst.A()] = slotsOf(frame)[inst.Bx()]
		frame.IP++
		return frame, nil
	case bytecode.OpSlotStore:
		slotsOf(frame)[inst.Bx()] = regs[inst.A()]
		frame.IP++
		return frame, nil
	case bytecode.OpWide:
	case bytecode.OpTracedCall:
		return vm.runTraced(frame, inst)
	default:
		return nil, vm.errAt(frame, fmt.Sprintf("opcode %s cannot run", op), inst)
	}

	code, ip := frame.Proto.Instructions, frame.IP
	arg := func(i int) int { return bytecode.WideOperand(code, ip, i) }
	// slots copies the count slots from base that the first two operands name.
	slots := func() []bytecode.Value {
		return append([]bytecode.Value(nil), slotsOf(frame)[arg(0):arg(0)+arg(1)]...)
	}
	dst := &regs[inst.A()]
	kind := bytecode.WideKind(inst.B())
	switch kind {
	case bytecode.WideFrame:
		if err := vm.enterWide(frame, arg(0), inst); err != nil {
			return nil, err
		}
	case bytecode.WideLoad:
		*dst = slotsOf(frame)[arg(0)]
	case bytecode.WideStore:
		slotsOf(frame)[arg(0)] = *dst
	case bytecode.WideConst:
		*dst, _ = frame.Proto.LookupConstant(arg(0), vm.Image)
	case bytecode.WideValue:
		if err := vm.loadNested(frame, inst, arg(0)); err != nil {
			return nil, err
		}
	case bytecode.WideJump:
		frame.IP = arg(0)
		return frame, nil
	case bytecode.WideField:
		v, err := fieldAt(regs[inst.C()], arg(0))
		if err != nil {
			return nil, vm.errWrap(frame, "", err, inst)
		}
		*dst = v
	case bytecode.WideTuple:
		*dst = bytecode.NewTuple(slots())
	case bytecode.WideList:
		*dst = bytecode.NewList(slots())
	case bytecode.WideADT:
		*dst = bytecode.NewADT(vm.Image.ADTTypes[arg(3)], arg(2), slots()...)
	case bytecode.WideRecord, bytecode.WideUpdate:
		v, err := vm.wideRecord(frame, kind, regs[inst.C()])
		if err != nil {
			return nil, vm.errWrap(frame, "", err, inst)
		}
		*dst = v
	case bytecode.WideCall, bytecode.WideTailCall:
		return vm.callWide(frame, inst, slots())
	case bytecode.WideClosure:
		imageIdx := frame.Proto.NestedProtos[arg(2)]
		proto := vm.Image.Prototypes[imageIdx]
		if vm.load.waits(imageIdx) {
			return nil, vm.errWrap(frame, "", errUndefined(false), inst)
		}
		switch {
		case proto.NumCaptures == 0:
			*dst = vm.zeroCapClosure(imageIdx, proto)
		case inst.C() == 1:
			*dst = bytecode.NewClosure(proto, []bytecode.Value{bytecode.NewTuple(slots())})
		default:
			*dst = bytecode.NewClosure(proto, slots())
		}
	case bytecode.WideMatchFail:
		return nil, vm.matchFailAt(frame, inst, arg(0))
	case bytecode.WideCellNew:
		*dst = bytecode.NewTuple(make([]bytecode.Value, 0, 1))
	case bytecode.WideCellGet:
		cell := regs[inst.C()].AsTuple()
		if len(cell) == 0 {
			return nil, vm.errWrap(frame, "", errUndefined(true), inst)
		}
		*dst = cell[0]
	case bytecode.WideCellSet:
		// The one place that changes a tuple object. No program can see it: the
		// cell is a compiler temporary, read only by WideCellGet.
		regs[inst.C()].Obj.(*bytecode.TupleObj).Elems = []bytecode.Value{*dst}
	default:
		return nil, vm.errAt(frame, fmt.Sprintf("unknown wide operation %d", kind), inst)
	}
	frame.IP += bytecode.WideSize(code, ip)
	return frame, nil
}

// enterWide moves the parameters and captures of a function that starts into n
// slots, and the slots into R[0].
func (vm *VM) enterWide(frame *Frame, n int, inst bytecode.Instruction) error {
	p, regs := frame.Proto, frame.Regs
	params, captures := int(p.NumParams), int(p.NumCaptures)
	slots := make([]bytecode.Value, n)
	at := copy(slots, regs[:params])
	if p.WideParams > 0 {
		args := regs[params+captures]
		if args.Tag != bytecode.TagTuple || len(args.AsTuple()) != p.WideParams {
			return vm.errAt(frame, fmt.Sprintf("a function of %d parameters was entered without its arguments", p.WideParams), inst)
		}
		at = copy(slots, args.AsTuple())
	}
	if inst.A() == 1 {
		copy(slots[at:], regs[params].AsTuple())
	} else {
		copy(slots[at:], regs[params:params+captures])
	}
	clear(regs)
	regs[0] = bytecode.NewTuple(slots)
	return nil
}

// fieldAt returns field i of a record, variant or tuple.
func fieldAt(v bytecode.Value, i int) (bytecode.Value, error) {
	switch v.Tag {
	case bytecode.TagRecord:
		if f := v.AsRecord(); i < len(f) {
			return f[i].Value, nil
		}
	case bytecode.TagADT:
		if f := v.AsADT().Fields; i < len(f) {
			return f[i], nil
		}
	case bytecode.TagTuple:
		if f := v.AsTuple(); i < len(f) {
			return f[i], nil
		}
	}
	return bytecode.Value{}, fmt.Errorf("no field %d in %s", i, v.Tag)
}

// wideRecord builds a record, or base with some fields replaced.
func (vm *VM) wideRecord(frame *Frame, kind bytecode.WideKind, base bytecode.Value) (bytecode.Value, error) {
	code, ip := frame.Proto.Instructions, frame.IP
	from, count := bytecode.WideOperand(code, ip, 0), bytecode.WideOperand(code, ip, 1)
	values := slotsOf(frame)[from : from+count]
	var fields []bytecode.RecordField
	position := map[string]int{}
	if kind == bytecode.WideUpdate {
		if base.Tag != bytecode.TagRecord {
			return bytecode.Value{}, fmt.Errorf("UPDATE_RECORD: base is %s, not Record", base.Tag)
		}
		fields = append(fields, base.AsRecord()...)
		for i, f := range fields {
			position[f.Name] = i
		}
	}
	for i, value := range values {
		name, ok := frame.Proto.LookupConstant(bytecode.WideOperand(code, ip, 2+i), vm.Image)
		if !ok || name.Tag != bytecode.TagString {
			return bytecode.Value{}, errors.New("bad field-name constant")
		}
		if at, known := position[name.AsString()]; known {
			fields[at].Value = value
			continue
		}
		position[name.AsString()] = len(fields)
		fields = append(fields, bytecode.RecordField{Name: name.AsString(), Value: value})
	}
	return bytecode.NewRecord(fields), nil
}

// callWide runs WideCall or WideTailCall: a call with more arguments than a call
// instruction can count. A function of exactly that many parameters gets a frame
// here, so that calls and tail calls count and recur as ordinary ones do. Any
// other callee goes through CallClosure, and its result is in R[A].
func (vm *VM) callWide(frame *Frame, inst bytecode.Instruction, args []bytecode.Value) (*Frame, error) {
	if vm.stopped() {
		return nil, eval.ErrStopped
	}
	callee := frame.Regs[inst.A()]
	if callee.Tag != bytecode.TagClosure {
		return nil, vm.errAt(frame, fmt.Sprintf("CALL on non-closure (%s)", callee.Tag), inst)
	}
	next := frame.IP + bytecode.WideSize(frame.Proto.Instructions, frame.IP)
	proto, ok := callee.AsClosure().Proto.(*bytecode.FuncPrototype)
	if !ok || proto.EvalOnly || proto.WideParams != len(args) {
		vm.callbacks-- // a call of the program itself, as in overApplyCall
		result, err := vm.CallClosure(callee, args)
		vm.callbacks++
		if err != nil {
			return nil, vm.errWrap(frame, "", err, inst)
		}
		frame.Regs[inst.A()] = result
		frame.IP = next
		return frame, nil
	}
	captures := bindWide(callee.AsClosure(), args)
	if bytecode.WideKind(inst.B()) == bytecode.WideTailCall {
		if frame.modes != nil {
			return nil, vm.errAt(frame, "TAIL_CALL from a frame holding a pushed "+frame.modes.String()+" frame (compiler bug)", inst)
		}
		frame.resetWith(proto, nil, captures)
	} else {
		if vm.stackFull() {
			return nil, vm.recursionLimit()
		}
		frame.IP = next
		frame = vm.acquireFrame(proto, inst.A(), frame)
		copy(frame.Regs, captures)
		vm.Stack = append(vm.Stack, frame)
	}
	if err := vm.enterFrameModes(frame); err != nil {
		return nil, vm.errWrap(frame, "", err, inst)
	}
	return frame, nil
}

// bindWide returns what the first registers of a function with WideParams hold
// when it starts: the captures, then all the arguments in one tuple.
func bindWide(closure *bytecode.ClosureObj, args []bytecode.Value) []bytecode.Value {
	return append(append([]bytecode.Value(nil), closure.Captures...), bytecode.NewTuple(args))
}
