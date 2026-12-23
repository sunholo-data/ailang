package vm

import (
	"errors"
	"fmt"

	"github.com/sunholo-data/ailang/internal/bytecode"
	"github.com/sunholo-data/ailang/internal/effects"
	ailerrors "github.com/sunholo-data/ailang/internal/errors"
)

// DefaultMaxStack is the default live-frame limit, matching the evaluator's
// default recursion ceiling. The backends count depth differently.
const DefaultMaxStack = 10000

// ErrStackOverflow is returned when the call stack exceeds MaxStack frames.
var ErrStackOverflow = errors.New("vm: stack overflow")

// VM is the bytecode virtual machine state.
type VM struct {
	Image    *bytecode.BytecodeImage
	MaxStack int

	// Effects is the configured host context. Native VM dispatch never uses evaluator fallback.
	Effects *effects.EffContext

	// EffectCalls counts attempted native host dispatches. A runner must not
	// replay an execution once this is nonzero, including capability denial.
	EffectCalls uint64

	// Stack tracks the active frames for overflow detection. The currently
	// executing frame is the top; entries below it are paused callers.
	Stack []*Frame

	// Interop is the optional bridge to the tree-walking evaluator. Set by
	// the CLI when running a mixed-mode program: when OpCall/OpTailCall hits
	// a callee whose prototype is marked EvalOnly, the VM hands the call to
	// Interop instead of pushing a new frame. If Interop is nil, the VM
	// returns an explicit error instead of silently mis-running the function.
	Interop EvalInterop

	// framePool is the free list of frames popped by RETURN, reused by every
	// frame push (acquireFrame/releaseFrame in frame.go, #1501).
	framePool []*Frame

	// zeroCapClosures caches one closure per image prototype that captures
	// nothing, indexed by image prototype index. Every call to a known
	// top-level function loads its closure, and a closure with no captures
	// is immutable and compared structurally (Value.Equal), so one shared
	// value per VM replaces an allocation per call (M-VM-QUICK-WINS W1).
	// Per VM, not per image: an image is shared across goroutines.
	zeroCapClosures []bytecode.Value
}

// NewVM constructs a VM bound to an image. The image is not validated here;
// the caller should call img.Validate() upfront for hand-assembled images.
func NewVM(img *bytecode.BytecodeImage) *VM {
	return &VM{
		Image:    img,
		MaxStack: DefaultMaxStack,
	}
}

// Run executes proto with the given args and returns the result. Used as the
// VM's primary entry point. The entry frame's ReturnReg is unused.
func (vm *VM) Run(proto *bytecode.FuncPrototype, args []bytecode.Value) (bytecode.Value, error) {
	if proto == nil {
		return bytecode.Value{}, &VMError{Msg: "nil entry prototype", Func: "<entry>"}
	}
	if len(args) != int(proto.NumParams) {
		return bytecode.Value{}, &VMError{
			Msg:  fmt.Sprintf("entry expected %d args, got %d", proto.NumParams, len(args)),
			Func: proto.Name,
		}
	}
	frame := vm.acquireFrame(proto, 0, nil)
	copy(frame.Regs, args)
	base := len(vm.Stack)
	vm.Stack = append(vm.Stack, frame)
	defer func() { clear(vm.Stack); vm.Stack = vm.Stack[:0] }()
	if err := vm.enterFrameModes(frame); err != nil {
		return bytecode.Value{}, &VMError{Msg: err.Error(), Func: proto.Name}
	}
	result, err := vm.run(frame)
	if err != nil {
		vm.unwindFrameModes(base, err)
	}
	return result, err
}

// setInt and setBool store a scalar result in a register without writing its
// pointer word when that is already nil, which most scalar registers' is. The
// stored value is identical to NewInt / NewBool: every other field is zeroed.
func setInt(dst *bytecode.Value, n int64) {
	dst.Tag, dst.Bool, dst.Int, dst.Flt = bytecode.TagInt, false, n, 0
	if dst.Obj != nil {
		dst.Obj = nil
	}
}

func setBool(dst *bytecode.Value, b bool) {
	dst.Tag, dst.Bool, dst.Int, dst.Flt = bytecode.TagBool, b, 0, 0
	if dst.Obj != nil {
		dst.Obj = nil
	}
}

// run is the dispatch loop. It executes from the given frame until a
// top-level RETURN unwinds the stack to nothing, then returns the result.
func (vm *VM) run(frame *Frame) (bytecode.Value, error) {
	var cond bool     // result of a comparison, for the compared label
	var condReg uint8 // and its register
loop:
	for {
		if frame.IP < 0 || frame.IP >= len(frame.Proto.Instructions) {
			return bytecode.Value{}, vm.errAt(frame, "instruction pointer out of range", bytecode.Instruction(0))
		}
		inst := frame.Proto.Instructions[frame.IP]
		op := inst.Op()

		switch op {

		// --- Loads -------------------------------------------------------

		case bytecode.OpLoadConst:
			v, ok := frame.Proto.LookupConstant(int(inst.Bx()), vm.Image)
			if !ok {
				return bytecode.Value{}, vm.errAt(frame, "constant lookup failed", inst)
			}
			frame.Regs[inst.A()] = v
			frame.IP++

		case bytecode.OpLoadNil:
			frame.Regs[inst.A()] = bytecode.Unit()
			frame.IP++

		case bytecode.OpMove:
			frame.Regs[inst.A()] = frame.Regs[inst.B()]
			frame.IP++

		case bytecode.OpLoadGlobal:
			idx := int(inst.Bx())
			if idx < 0 || idx >= len(vm.Image.Globals) {
				return bytecode.Value{}, vm.errAt(frame, fmt.Sprintf("global %d out of range", idx), inst)
			}
			frame.Regs[inst.A()] = vm.Image.Globals[idx]
			frame.IP++

		// --- Arithmetic --------------------------------------------------

		case bytecode.OpAdd, bytecode.OpSub, bytecode.OpMul, bytecode.OpDiv, bytecode.OpMod:
			lhs, rhs := &frame.Regs[inst.B()], &frame.Regs[inst.C()]
			// Int fast path (M-VM-QUICK-WINS W3), written inline because a
			// helper is over Go's inlining budget. DIV and MOD go to arith,
			// the one home of the zero-divisor check.
			if lhs.Tag == bytecode.TagInt && rhs.Tag == bytecode.TagInt && op != bytecode.OpDiv && op != bytecode.OpMod {
				n := lhs.Int * rhs.Int
				if op == bytecode.OpAdd {
					n = lhs.Int + rhs.Int
				} else if op == bytecode.OpSub {
					n = lhs.Int - rhs.Int
				}
				setInt(&frame.Regs[inst.A()], n)
				frame.IP++
				continue
			}
			res, err := arith(op, *lhs, *rhs)
			if err != nil {
				return bytecode.Value{}, vm.errWrap(frame, "", err, inst)
			}
			frame.Regs[inst.A()] = res
			frame.IP++

		case bytecode.OpNeg:
			v := frame.Regs[inst.B()]
			switch v.Tag {
			case bytecode.TagInt:
				frame.Regs[inst.A()] = bytecode.NewInt(-v.Int)
			case bytecode.TagFloat:
				frame.Regs[inst.A()] = bytecode.NewFloat(-v.Flt)
			default:
				return bytecode.Value{}, vm.errAt(frame, fmt.Sprintf("NEG on %s", v.Tag), inst)
			}
			frame.IP++

		// --- Bitwise -----------------------------------------------------

		case bytecode.OpBand, bytecode.OpBxor, bytecode.OpBor:
			lhs, rhs := &frame.Regs[inst.B()], &frame.Regs[inst.C()]
			if lhs.Tag != bytecode.TagInt || rhs.Tag != bytecode.TagInt {
				return bytecode.Value{}, vm.bitwiseOperandError(frame, inst, lhs.Tag, rhs.Tag)
			}
			n := lhs.Int & rhs.Int
			if op == bytecode.OpBxor {
				n = lhs.Int ^ rhs.Int
			} else if op == bytecode.OpBor {
				n = lhs.Int | rhs.Int
			}
			setInt(&frame.Regs[inst.A()], n)
			frame.IP++

		case bytecode.OpBnot:
			src := &frame.Regs[inst.B()]
			if src.Tag != bytecode.TagInt {
				return bytecode.Value{}, vm.errAt(frame, fmt.Sprintf("BNOT on %s", src.Tag), inst)
			}
			frame.Regs[inst.A()] = bytecode.NewInt(^src.Int)
			frame.IP++

		case bytecode.OpShl, bytecode.OpShr, bytecode.OpUshr:
			value, count := &frame.Regs[inst.B()], &frame.Regs[inst.C()]
			if value.Tag != bytecode.TagInt || count.Tag != bytecode.TagInt {
				return bytecode.Value{}, vm.bitwiseOperandError(frame, inst, value.Tag, count.Tag)
			}
			if err := ailerrors.CheckShiftAmount(count.Int); err != nil {
				return bytecode.Value{}, vm.errWrap(frame, "", err, inst)
			}
			setInt(&frame.Regs[inst.A()], shiftBits(op, value.Int, uint64(count.Int)))
			frame.IP++

		// --- Comparison --------------------------------------------------

		case bytecode.OpEq:
			// EQ uses runtime IEEE semantics for floats (NaN != NaN), unlike
			// Value.Equal which is for dedup.
			lhs, rhs := &frame.Regs[inst.B()], &frame.Regs[inst.C()]
			if lhs.Tag == bytecode.TagInt && rhs.Tag == bytecode.TagInt {
				cond, condReg = lhs.Int == rhs.Int, inst.A()
				goto compared
			}
			eq, err := runtimeEqChecked(*lhs, *rhs)
			if err != nil {
				return bytecode.Value{}, vm.errWrap(frame, "", err, inst)
			}
			frame.Regs[inst.A()] = bytecode.NewBool(eq)
			frame.IP++

		case bytecode.OpLt, bytecode.OpLe:
			lhs, rhs := &frame.Regs[inst.B()], &frame.Regs[inst.C()]
			if lhs.Tag == bytecode.TagInt && rhs.Tag == bytecode.TagInt {
				cond, condReg = lhs.Int < rhs.Int, inst.A()
				if op == bytecode.OpLe {
					cond = lhs.Int <= rhs.Int
				}
				goto compared
			}
			res, err := compare(op, *lhs, *rhs)
			if err != nil {
				return bytecode.Value{}, vm.errWrap(frame, "", err, inst)
			}
			frame.Regs[inst.A()] = bytecode.NewBool(res)
			frame.IP++

		// --- Constant operand --------------------------------------------

		case bytecode.OpAddI:
			if src := &frame.Regs[inst.B()]; src.Tag == bytecode.TagInt {
				setInt(&frame.Regs[inst.A()], src.Int+inst.Imm())
				frame.IP++
				continue
			}
			if err := vm.immediateSlow(frame, inst); err != nil {
				return bytecode.Value{}, err
			}
			frame.IP++

		case bytecode.OpSubI:
			if src := &frame.Regs[inst.B()]; src.Tag == bytecode.TagInt {
				setInt(&frame.Regs[inst.A()], src.Int-inst.Imm())
				frame.IP++
				continue
			}
			if err := vm.immediateSlow(frame, inst); err != nil {
				return bytecode.Value{}, err
			}
			frame.IP++

		case bytecode.OpMulI:
			if src := &frame.Regs[inst.B()]; src.Tag == bytecode.TagInt {
				setInt(&frame.Regs[inst.A()], src.Int*inst.Imm())
				frame.IP++
				continue
			}
			if err := vm.immediateSlow(frame, inst); err != nil {
				return bytecode.Value{}, err
			}
			frame.IP++

		case bytecode.OpDivI:
			if src := &frame.Regs[inst.B()]; src.Tag == bytecode.TagInt && inst.C() != 0 {
				setInt(&frame.Regs[inst.A()], src.Int/inst.Imm())
				frame.IP++
				continue
			}
			if err := vm.immediateSlow(frame, inst); err != nil {
				return bytecode.Value{}, err
			}
			frame.IP++

		case bytecode.OpModI:
			if src := &frame.Regs[inst.B()]; src.Tag == bytecode.TagInt && inst.C() != 0 {
				setInt(&frame.Regs[inst.A()], src.Int%inst.Imm())
				frame.IP++
				continue
			}
			if err := vm.immediateSlow(frame, inst); err != nil {
				return bytecode.Value{}, err
			}
			frame.IP++

		case bytecode.OpBandI:
			if src := &frame.Regs[inst.B()]; src.Tag == bytecode.TagInt {
				setInt(&frame.Regs[inst.A()], src.Int&inst.Imm())
				frame.IP++
				continue
			}
			if err := vm.immediateSlow(frame, inst); err != nil {
				return bytecode.Value{}, err
			}
			frame.IP++

		case bytecode.OpShlI, bytecode.OpShrI:
			if src := &frame.Regs[inst.B()]; src.Tag == bytecode.TagInt && inst.C() < 64 {
				n := src.Int >> inst.C()
				if op == bytecode.OpShlI {
					n = src.Int << inst.C()
				}
				setInt(&frame.Regs[inst.A()], n)
				frame.IP++
				continue
			}
			if err := vm.immediateSlow(frame, inst); err != nil {
				return bytecode.Value{}, err
			}
			frame.IP++

		case bytecode.OpEqI:
			if src := &frame.Regs[inst.B()]; src.Tag == bytecode.TagInt {
				cond, condReg = src.Int == inst.Imm(), inst.A()
				goto compared
			}
			if err := vm.immediateSlow(frame, inst); err != nil {
				return bytecode.Value{}, err
			}
			frame.IP++

		case bytecode.OpLtI:
			if src := &frame.Regs[inst.B()]; src.Tag == bytecode.TagInt {
				cond, condReg = src.Int < inst.Imm(), inst.A()
				goto compared
			}
			if err := vm.immediateSlow(frame, inst); err != nil {
				return bytecode.Value{}, err
			}
			frame.IP++

		case bytecode.OpLeI:
			if src := &frame.Regs[inst.B()]; src.Tag == bytecode.TagInt {
				cond, condReg = src.Int <= inst.Imm(), inst.A()
				goto compared
			}
			if err := vm.immediateSlow(frame, inst); err != nil {
				return bytecode.Value{}, err
			}
			frame.IP++

		case bytecode.OpGtI:
			if src := &frame.Regs[inst.B()]; src.Tag == bytecode.TagInt {
				cond, condReg = src.Int > inst.Imm(), inst.A()
				goto compared
			}
			if err := vm.immediateSlow(frame, inst); err != nil {
				return bytecode.Value{}, err
			}
			frame.IP++

		case bytecode.OpGeI:
			if src := &frame.Regs[inst.B()]; src.Tag == bytecode.TagInt {
				cond, condReg = src.Int >= inst.Imm(), inst.A()
				goto compared
			}
			if err := vm.immediateSlow(frame, inst); err != nil {
				return bytecode.Value{}, err
			}
			frame.IP++

		// --- Logic -------------------------------------------------------

		case bytecode.OpNot:
			v := frame.Regs[inst.B()]
			if v.Tag != bytecode.TagBool {
				return bytecode.Value{}, vm.errAt(frame, fmt.Sprintf("NOT on %s", v.Tag), inst)
			}
			frame.Regs[inst.A()] = bytecode.NewBool(!v.Bool)
			frame.IP++

		// --- String ------------------------------------------------------

		case bytecode.OpConcat:
			lhs := frame.Regs[inst.B()]
			rhs := frame.Regs[inst.C()]
			if lhs.Tag != bytecode.TagString || rhs.Tag != bytecode.TagString {
				return bytecode.Value{}, vm.errAt(frame, fmt.Sprintf("CONCAT on %s and %s", lhs.Tag, rhs.Tag), inst)
			}
			frame.Regs[inst.A()] = bytecode.NewString(lhs.AsString() + rhs.AsString())
			frame.IP++

		// --- Control flow ------------------------------------------------

		case bytecode.OpJump:
			frame.IP = frame.IP + 1 + inst.SBx()

		case bytecode.OpJumpIfFalse:
			cond := frame.Regs[inst.A()]
			if cond.Tag != bytecode.TagBool {
				return bytecode.Value{}, vm.errAt(frame, fmt.Sprintf("JUMP_IF_FALSE on %s", cond.Tag), inst)
			}
			if !cond.Bool {
				frame.IP = frame.IP + 1 + inst.SBx()
			} else {
				frame.IP++
			}

		case bytecode.OpCall:
			callee := frame.Regs[inst.A()]
			if callee.Tag != bytecode.TagClosure {
				return bytecode.Value{}, vm.errAt(frame, fmt.Sprintf("CALL on non-closure (%s)", callee.Tag), inst)
			}
			closure := callee.AsClosure()
			calleeProto, ok := closure.Proto.(*bytecode.FuncPrototype)
			if !ok {
				return bytecode.Value{}, vm.errAt(frame, "CALL on closure with non-FuncPrototype", inst)
			}
			argCount := int(inst.B())
			if argCount > int(calleeProto.NumParams) {
				result, err := vm.overApply(callee, frameArgs(frame, inst.A(), argCount))
				if err != nil {
					return bytecode.Value{}, vm.errWrap(frame, "CALL: ", err, inst)
				}
				frame.Regs[inst.A()] = result
				frame.IP++
				continue
			}
			if int(calleeProto.NumParams) != argCount {
				return bytecode.Value{}, vm.errAt(frame, fmt.Sprintf("CALL: %s expects %d args, got %d", calleeProto.Name, calleeProto.NumParams, argCount), inst)
			}
			// EvalOnly stub: dispatch through the evaluator interop bridge.
			// No new frame is pushed; the result is written into the callee's
			// register slot (matching the convention OpReturn uses) and the
			// caller's IP advances past the CALL.
			if calleeProto.EvalOnly {
				result, err := vm.callEvalOnly(frame, calleeProto, inst)
				if err != nil {
					return bytecode.Value{}, err
				}
				frame.Regs[inst.A()] = result
				frame.IP++
				continue
			}
			if len(vm.Stack) >= vm.MaxStack {
				return bytecode.Value{}, ErrStackOverflow
			}
			// Advance the caller's IP past the CALL before pushing the new
			// frame so that on RETURN we resume at the next instruction.
			frame.IP++
			newF := vm.acquireFrame(calleeProto, inst.A(), frame)
			for i := 0; i < argCount; i++ {
				newF.Regs[i] = frame.Regs[int(inst.A())+1+i]
			}
			// Captures live in the slot above the parameters.
			for i, cap := range closure.Captures {
				newF.Regs[int(calleeProto.NumParams)+i] = cap
			}
			vm.Stack = append(vm.Stack, newF)
			frame = newF
			if calleeProto.Frame != nil {
				if err := vm.enterFrameModes(frame); err != nil {
					return bytecode.Value{}, vm.errWrap(frame, "CALL: ", err, inst)
				}
			}

		case bytecode.OpTailCall:
			callee := frame.Regs[inst.A()]
			if callee.Tag != bytecode.TagClosure {
				return bytecode.Value{}, vm.errAt(frame, fmt.Sprintf("TAIL_CALL on non-closure (%s)", callee.Tag), inst)
			}
			closure := callee.AsClosure()
			calleeProto, ok := closure.Proto.(*bytecode.FuncPrototype)
			if !ok {
				return bytecode.Value{}, vm.errAt(frame, "TAIL_CALL on closure with non-FuncPrototype", inst)
			}
			argCount := int(inst.B())
			if argCount > int(calleeProto.NumParams) {
				// Not a frame-reusing tail call: run it nested, then return
				// its result from this frame exactly as OpReturn does.
				result, err := vm.overApply(callee, frameArgs(frame, inst.A(), argCount))
				if err != nil {
					return bytecode.Value{}, vm.errWrap(frame, "TAIL_CALL: ", err, inst)
				}
				if frame = vm.returnValue(frame, result); frame == nil {
					return result, nil
				}
				continue
			}
			if int(calleeProto.NumParams) != argCount {
				return bytecode.Value{}, vm.errAt(frame, fmt.Sprintf("TAIL_CALL: %s expects %d args, got %d", calleeProto.Name, calleeProto.NumParams, argCount), inst)
			}
			// EvalOnly stub in tail position: bridge to the evaluator and
			// then return the result through the current frame, just as if
			// the function had run inline.
			if calleeProto.EvalOnly {
				result, err := vm.callEvalOnly(frame, calleeProto, inst)
				if err != nil {
					return bytecode.Value{}, err
				}
				if frame = vm.returnValue(frame, result); frame == nil {
					return result, nil
				}
				continue
			}
			// A framed function compiles its tail calls as CALL + RETURN, so
			// a frame holding modes never reaches here (frame_mode.go).
			if frame.modes != nil {
				return bytecode.Value{}, vm.errAt(frame, "TAIL_CALL from a frame holding a pushed "+frame.modes.String()+" frame (compiler bug)", inst)
			}
			// The arguments live in this frame's registers; resetForTailCall
			// moves them to the front and zeroes the rest (frame.go).
			frame.resetForTailCall(calleeProto, int(inst.A())+1, argCount, closure.Captures)
			// Frame stack depth does NOT grow — that's the whole point.
			if calleeProto.Frame != nil {
				if err := vm.enterFrameModes(frame); err != nil {
					return bytecode.Value{}, vm.errWrap(frame, "TAIL_CALL: ", err, inst)
				}
			}

		case bytecode.OpCallDirect:
			calleeProto, err := vm.directCallee(frame, inst)
			if err != nil {
				return bytecode.Value{}, err
			}
			if calleeProto.EvalOnly {
				result, err := vm.callEvalOnly(frame, calleeProto, inst)
				if err != nil {
					return bytecode.Value{}, err
				}
				frame.Regs[inst.A()] = result
				frame.IP++
				continue
			}
			if len(vm.Stack) >= vm.MaxStack {
				return bytecode.Value{}, ErrStackOverflow
			}
			frame.IP++ // resume after the call
			newF := vm.acquireFrame(calleeProto, inst.A(), frame)
			for i, base := 0, int(inst.A())+1; i < int(inst.B()); i++ {
				newF.Regs[i] = frame.Regs[base+i]
			}
			vm.Stack = append(vm.Stack, newF)
			frame = newF
			if calleeProto.Frame != nil {
				if err := vm.enterFrameModes(frame); err != nil {
					return bytecode.Value{}, vm.errWrap(frame, "CALL: ", err, inst)
				}
			}

		case bytecode.OpTailCallDirect:
			calleeProto, err := vm.directCallee(frame, inst)
			if err != nil {
				return bytecode.Value{}, err
			}
			if calleeProto.EvalOnly {
				result, err := vm.callEvalOnly(frame, calleeProto, inst)
				if err != nil {
					return bytecode.Value{}, err
				}
				if frame = vm.returnValue(frame, result); frame == nil {
					return result, nil
				}
				continue
			}
			if frame.modes != nil {
				return bytecode.Value{}, vm.errAt(frame, "TAIL_CALL from a frame holding a pushed "+frame.modes.String()+" frame (compiler bug)", inst)
			}
			frame.resetForTailCall(calleeProto, int(inst.A())+1, int(inst.B()), nil)
			if calleeProto.Frame != nil {
				if err := vm.enterFrameModes(frame); err != nil {
					return bytecode.Value{}, vm.errWrap(frame, "TAIL_CALL: ", err, inst)
				}
			}

		case bytecode.OpReturn:
			retVal := frame.Regs[inst.A()]
			if frame.modes != nil {
				if err := vm.returnFrameModes(frame, inst); err != nil {
					return bytecode.Value{}, err
				}
			}
			// Pop the current frame and recycle it: nothing references a
			// returned frame (closures capture values, not registers).
			vm.Stack = vm.Stack[:len(vm.Stack)-1]
			caller := frame.Caller
			if caller != nil {
				caller.Regs[frame.ReturnReg] = retVal
			}
			vm.releaseFrame(frame)
			if caller == nil {
				return retVal, nil
			}
			frame = caller

		// --- Closures ----------------------------------------------------

		case bytecode.OpClosure:
			protoTblIdx := int(inst.Bx())
			if protoTblIdx >= len(frame.Proto.NestedProtos) {
				return bytecode.Value{}, vm.errAt(frame, fmt.Sprintf("nested proto index %d out of range", protoTblIdx), inst)
			}
			imageIdx := frame.Proto.NestedProtos[protoTblIdx]
			if imageIdx < 0 || imageIdx >= len(vm.Image.Prototypes) {
				return bytecode.Value{}, vm.errAt(frame, fmt.Sprintf("image proto index %d out of range", imageIdx), inst)
			}
			innerProto := vm.Image.Prototypes[imageIdx]
			// Read NumCaptures pseudo-MOVE instructions for capture sources.
			caps := make([]bytecode.Value, innerProto.NumCaptures)
			for i := uint8(0); i < innerProto.NumCaptures; i++ {
				captureInst := frame.Proto.Instructions[frame.IP+1+int(i)]
				if captureInst.Op() != bytecode.OpMove {
					return bytecode.Value{}, vm.errAt(frame, "CLOSURE: expected MOVE pseudo-instruction for capture", captureInst)
				}
				caps[i] = frame.Regs[captureInst.B()]
			}
			if innerProto.NumCaptures == 0 {
				frame.Regs[inst.A()] = vm.zeroCapClosure(imageIdx, innerProto)
			} else {
				frame.Regs[inst.A()] = bytecode.NewClosure(innerProto, caps)
			}
			frame.IP += 1 + int(innerProto.NumCaptures)

		// --- Collections -------------------------------------------------

		case bytecode.OpMakeList:
			start, count := int(inst.B()), int(inst.C())
			elems := make([]bytecode.Value, count)
			for i := 0; i < count; i++ {
				elems[i] = frame.Regs[start+i]
			}
			frame.Regs[inst.A()] = bytecode.NewList(elems)
			frame.IP++

		case bytecode.OpMakeTuple:
			start, count := int(inst.B()), int(inst.C())
			elems := make([]bytecode.Value, count)
			for i := 0; i < count; i++ {
				elems[i] = frame.Regs[start+i]
			}
			frame.Regs[inst.A()] = bytecode.NewTuple(elems)
			frame.IP++

		case bytecode.OpMakeRecord:
			if err := vm.makeRecord(frame, inst); err != nil {
				return bytecode.Value{}, err
			}

		case bytecode.OpUpdateRecord:
			if err := vm.updateRecord(frame, inst); err != nil {
				return bytecode.Value{}, err
			}

		case bytecode.OpCons:
			head := frame.Regs[inst.B()]
			tail := frame.Regs[inst.C()]
			if tail.Tag != bytecode.TagList {
				return bytecode.Value{}, vm.errAt(frame, fmt.Sprintf("CONS: tail is %s, not List", tail.Tag), inst)
			}
			frame.Regs[inst.A()] = tail.Obj.(*bytecode.ListObj).Cons(head)
			frame.IP++

		case bytecode.OpGetField:
			rec := frame.Regs[inst.B()]
			idx := int(inst.C())
			switch rec.Tag {
			case bytecode.TagRecord:
				fields := rec.AsRecord()
				if idx >= len(fields) {
					return bytecode.Value{}, vm.errAt(frame, fmt.Sprintf("GET_FIELD: index %d exceeds field count %d", idx, len(fields)), inst)
				}
				frame.Regs[inst.A()] = fields[idx].Value
			case bytecode.TagADT:
				fields := rec.AsADT().Fields
				if idx >= len(fields) {
					return bytecode.Value{}, vm.errAt(frame, fmt.Sprintf("GET_FIELD: index %d exceeds ADT field count %d", idx, len(fields)), inst)
				}
				frame.Regs[inst.A()] = fields[idx]
			case bytecode.TagTuple:
				elems := rec.AsTuple()
				if idx >= len(elems) {
					return bytecode.Value{}, vm.errAt(frame, fmt.Sprintf("GET_FIELD: index %d exceeds tuple arity %d", idx, len(elems)), inst)
				}
				frame.Regs[inst.A()] = elems[idx]
			default:
				return bytecode.Value{}, vm.errAt(frame, fmt.Sprintf("GET_FIELD on %s", rec.Tag), inst)
			}
			frame.IP++

		case bytecode.OpGetIndex:
			if err := vm.getIndex(frame, inst); err != nil {
				return bytecode.Value{}, err
			}

		// --- ADT ---------------------------------------------------------

		case bytecode.OpMakeADT:
			if err := vm.makeADT(frame, inst); err != nil {
				return bytecode.Value{}, err
			}

		case bytecode.OpGetTag:
			v := frame.Regs[inst.B()]
			if v.Tag != bytecode.TagADT {
				return bytecode.Value{}, vm.errAt(frame, fmt.Sprintf("GET_TAG on %s", v.Tag), inst)
			}
			frame.Regs[inst.A()] = bytecode.NewInt(int64(v.AsADT().Tag))
			frame.IP++

		// --- Builtins / Effects (Phase 2C/2E stubs) ----------------------

		case bytecode.OpBuiltinCall, bytecode.OpBuiltinCallExt:
			builtinIdx := int(inst.B())
			if inst.Op() == bytecode.OpBuiltinCallExt {
				builtinIdx += 256
			}
			argc := int(inst.C())
			if builtinIdx >= len(BuiltinTable) {
				return bytecode.Value{}, vm.errAt(frame, fmt.Sprintf("BUILTIN_CALL: unknown builtin index %d", builtinIdx), inst)
			}
			argBase := int(inst.A()) + 1
			args := frame.Regs[argBase : argBase+argc]
			result, err := BuiltinTable[builtinIdx](args)
			if err != nil {
				return bytecode.Value{}, vm.errWrap(frame, "BUILTIN_CALL: ", err, inst)
			}
			frame.Regs[inst.A()] = result
			frame.IP++
		case bytecode.OpBuiltinCallHOF:
			hofIdx := int(inst.B())
			argc := int(inst.C())
			if hofIdx >= len(HOFBuiltinTable) {
				return bytecode.Value{}, vm.errAt(frame, fmt.Sprintf("BUILTIN_CALL_HOF: unknown HOF builtin index %d", hofIdx), inst)
			}
			argBase := int(inst.A()) + 1
			args := frame.Regs[argBase : argBase+argc]
			result, err := HOFBuiltinTable[hofIdx](vm, args)
			if err != nil {
				return bytecode.Value{}, vm.errWrap(frame, "BUILTIN_CALL_HOF: ", err, inst)
			}
			frame.Regs[inst.A()] = result
			frame.IP++

		case bytecode.OpEffectCall:
			argBase := int(inst.A()) + 1
			result, err := vm.callEffectBuiltin(int(inst.B()), frame.Regs[argBase:argBase+int(inst.C())])
			if err != nil {
				return bytecode.Value{}, vm.errWrap(frame, "EFFECT_CALL: ", err, inst)
			}
			frame.Regs[inst.A()] = result
			frame.IP++

		case bytecode.OpBuiltinTrap:
			name := "<unknown>"
			if v, ok := frame.Proto.LookupConstant(int(inst.Bx()), vm.Image); ok && v.Tag == bytecode.TagString {
				name = v.AsString()
			}
			return bytecode.Value{}, vm.errAt(frame, fmt.Sprintf("BUILTIN_TRAP: %s not yet wired (Phase 2E)", name), inst)
		case bytecode.OpEffectTrap:
			return bytecode.Value{}, vm.errAt(frame, "EFFECT_TRAP not implemented in Phase 2B", inst)
		case bytecode.OpMatchFail:
			return bytecode.Value{}, vm.matchFail(frame, inst)

		default:
			return bytecode.Value{}, vm.errAt(frame, fmt.Sprintf("unknown opcode %d", op), inst)
		}
	}

compared:
	// An integer comparison. Nearly every one feeds a JUMP_IF_FALSE, so take
	// that branch now and save a dispatch. The Bool is stored either way.
	setBool(&frame.Regs[condReg], cond)
	frame.IP++
	if code := frame.Proto.Instructions; frame.IP < len(code) {
		if next := code[frame.IP]; next.Op() == bytecode.OpJumpIfFalse && next.A() == condReg {
			frame.IP++
			if !cond {
				frame.IP += next.SBx()
			}
		}
	}
	goto loop
}
