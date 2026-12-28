package bytecode

import "fmt"

// The wide form: code for functions that do not fit the ordinary one (M-VM-SINGLE-ENGINE,
// phase 1).
//
// A register, an argument count, a field number and a constructor number have 8
// bits in an instruction, a jump and a constant 16. A function that needs more
// keeps its parameters, captures and variables in slots instead, numbered
// without a limit: an array in register 0 that only its own frame ever sees.
// Values pass through a few registers on the way to an operation, and whatever
// takes many values (a call, a record) reads them from consecutive slots.
//
// SLOT_LOAD and SLOT_STORE move a value. Everything else is one WIDE
// instruction, whose B says what it does (WideKind), followed by its operands.
// An operand is two WIDE_ARG words of 24 bits each.

// WideKind is the operation of a WIDE instruction. R[A] is the result unless
// said otherwise; the operands are listed in order.
type WideKind uint8

const (
	// WideFrame starts a wide function: R[0] becomes an array of slots, which
	// begins with the parameters and then the captures. A=1 says that the
	// captures arrive in one tuple.
	WideFrame WideKind = iota // slots

	WideLoad  // R[A] = slot
	WideStore // slot = R[A]
	WideConst // R[A] = constant
	WideValue // R[A] = value of a nested prototype, as LOAD_VALUE
	WideJump  // IP = target, an absolute index
	WideField // R[A] = R[C].Fields[index]

	// These read count slots from base.
	WideTuple    // base, count
	WideList     // base, count
	WideADT      // base, count, constructor, type
	WideRecord   // base, count, then the constant of each field's name
	WideUpdate   // R[A] = R[C] with fields replaced; operands as WideRecord
	WideCall     // R[A] = R[A](slots); base, count
	WideTailCall // return R[A](slots), or R[A] = the result; base, count
	WideClosure  // base, count, nested prototype. C=1 packs the captures in a tuple

	WideMatchFail // as MATCH_FAIL on R[A]; position constant

	// The cell of a recursive value that is not a function literal
	// (`letrec f = twice(\n. ... f(n - 1) ...)`). No operands.
	WideCellNew // R[A] = an empty cell
	WideCellGet // R[A] = the value in cell R[C], or RT_REC_001 when it is empty
	WideCellSet // cell R[C] = R[A]

	wideKinds
)

var wideNames = [wideKinds]string{
	"FRAME", "LOAD", "STORE", "CONST", "VALUE", "JUMP", "FIELD", "TUPLE", "LIST", "ADT", "RECORD",
	"UPDATE", "CALL", "TAIL_CALL", "CLOSURE", "MATCH_FAIL", "CELL_NEW", "CELL_GET", "CELL_SET",
}

// wideOperands is the number of operands before a record's field names.
var wideOperands = [wideKinds]int{
	WideFrame: 1, WideLoad: 1, WideStore: 1, WideConst: 1, WideValue: 1, WideJump: 1, WideField: 1,
	WideTuple: 2, WideList: 2, WideADT: 4, WideRecord: 2, WideUpdate: 2,
	WideCall: 2, WideTailCall: 2, WideClosure: 3, WideMatchFail: 1,
}

const (
	wideArgBits = 24
	wideArgMask = 1<<wideArgBits - 1
)

// EncodeWide builds a WIDE instruction and its operand words.
func EncodeWide(kind WideKind, a, c uint8, operands ...int) []Instruction {
	code := make([]Instruction, 1, 1+2*len(operands))
	code[0] = EncodeABC(OpWide, a, uint8(kind), c)
	for _, n := range operands {
		code = append(code,
			Instruction(OpWideArg)|Instruction(n&wideArgMask)<<8,
			Instruction(OpWideArg)|Instruction(n>>wideArgBits&wideArgMask)<<8)
	}
	return code
}

// WideOperand returns operand i of the WIDE instruction at ip.
func WideOperand(code []Instruction, ip, i int) int {
	at := ip + 1 + 2*i
	return int(code[at]>>8) | int(code[at+1]>>8)<<wideArgBits
}

// WideSize returns the number of words of the WIDE instruction at ip.
func WideSize(code []Instruction, ip int) int {
	kind := WideKind(code[ip].B())
	n := wideOperands[kind]
	if kind == WideRecord || kind == WideUpdate {
		n += WideOperand(code, ip, 1)
	}
	return 1 + 2*n
}

// Arity is the number of arguments a call of p passes.
//
// More than a call instruction can count (WideParams) arrive in one tuple, in the
// register after the captures. NumParams is then 0, so that no ordinary call
// matches such a function by accident.
func (p *FuncPrototype) Arity() int {
	if p.WideParams > 0 {
		return p.WideParams
	}
	return int(p.NumParams)
}

// validateWide checks the wide-form instruction at ip.
func (img *BytecodeImage) validateWide(p *FuncPrototype, ip int, inst Instruction) error {
	bad := func(format string, args ...any) error {
		return fmt.Errorf("bytecode: proto %q ip %d (%s): %s", p.Name, ip, inst.Op(), fmt.Sprintf(format, args...))
	}
	if inst.Op() == OpWideArg {
		return nil // checked with its WIDE instruction
	}
	if inst.A() >= p.NumRegs {
		return bad("register r%d exceeds NumRegs=%d", inst.A(), p.NumRegs)
	}
	if inst.Op() != OpWide {
		return nil // SLOT_LOAD or SLOT_STORE
	}
	kind := WideKind(inst.B())
	if kind >= wideKinds {
		return bad("unknown kind %d", kind)
	}
	if inst.C() >= p.NumRegs {
		return bad("register r%d exceeds NumRegs=%d", inst.C(), p.NumRegs)
	}
	if ip+2*wideOperands[kind] >= len(p.Instructions) {
		return bad("truncated")
	}
	size := WideSize(p.Instructions, ip)
	if ip+size > len(p.Instructions) {
		return bad("truncated")
	}
	for _, word := range p.Instructions[ip+1 : ip+size] {
		if word.Op() != OpWideArg {
			return bad("expected %s to follow", OpWideArg)
		}
	}
	arg := func(i int) int { return WideOperand(p.Instructions, ip, i) }
	constant := func(i int, tag ValueTag) error {
		if v, ok := p.LookupConstant(i, img); !ok || tag != TagUnit && v.Tag != tag {
			return bad("bad constant %d", i)
		}
		return nil
	}
	nested := func(i int) error {
		if i >= len(p.NestedProtos) || p.NestedProtos[i] >= len(img.Prototypes) {
			return bad("nested prototype %d out of range", i)
		}
		return nil
	}
	switch kind {
	case WideConst:
		return constant(arg(0), TagUnit)
	case WideMatchFail:
		return constant(arg(0), TagString)
	case WideJump:
		if arg(0) >= len(p.Instructions) {
			return bad("jump target %d out of range", arg(0))
		}
	case WideRecord, WideUpdate:
		for i := range arg(1) {
			if err := constant(arg(2+i), TagString); err != nil {
				return err
			}
		}
	case WideADT:
		if t := img.ADTType(arg(3)); t == nil || arg(2) >= len(t.Ctors) {
			return bad("no constructor %d of type %d", arg(2), arg(3))
		}
	case WideValue:
		return nested(arg(0))
	case WideClosure:
		return nested(arg(2))
	case WideTailCall:
		if !p.Frame.Replaceable() {
			return bad("tail call in a function holding a %s frame", p.Frame)
		}
	}
	return nil
}

// formatWide renders a wide-form instruction for the disassembler.
func formatWide(inst Instruction, ip int, p *FuncPrototype) string {
	switch inst.Op() {
	case OpWideArg:
		return fmt.Sprintf("%-12s %d", inst.Op(), inst>>8)
	case OpSlotLoad, OpSlotStore:
		return fmt.Sprintf("%-12s r%d, s%d", inst.Op(), inst.A(), inst.Bx())
	}
	kind := WideKind(inst.B())
	if kind >= wideKinds {
		return inst.String()
	}
	out := fmt.Sprintf("WIDE_%-7s r%d, %d", wideNames[kind], inst.A(), inst.C())
	for i := range wideOperands[kind] {
		out += fmt.Sprintf(", #%d", WideOperand(p.Instructions, ip, i))
	}
	return out
}
