// Package bytecode defines the AILANG bytecode instruction set, image format,
// and Value type used by the register VM (internal/vm).
//
// This package is the compilation target for Statement IR (Phase 2C) and the
// input to the VM dispatch loop (Phase 2B). Per the M-BYTECODE-VM design doc
// (§11), this package must NOT import internal/vm. The import direction is
// always vm → bytecode.
//
// Instructions are 32-bit words with two layouts:
//
//	┌──────────┬──────────┬──────────┬──────────┐
//	│  OpCode  │    A     │    B     │    C     │   ABC form
//	│  8 bits  │  8 bits  │  8 bits  │  8 bits  │
//	└──────────┴──────────┴──────────┴──────────┘
//
//	┌──────────┬──────────┬─────────────────────┐
//	│  OpCode  │    A     │       Bx (16 bits)  │   ABx form
//	│  8 bits  │  8 bits  │                     │
//	└──────────┴──────────┴─────────────────────┘
//
// Bx is interpreted as unsigned (constant pool indices, prototype indices).
// SBx is the same field interpreted as a signed offset (jump targets), with
// bias 0x8000 — i.e. SBx = int(Bx) - 0x8000, range [-32768, 32767].
package bytecode

import "fmt"

// OpCode is the 8-bit instruction tag.
type OpCode uint8

// Opcode definitions. Numeric values are part of the bytecode format and must
// remain stable; append new opcodes at the end. Opcodes correspond directly to
// the design doc M-BYTECODE-VM §4.2.
const (
	// Loads
	OpLoadConst  OpCode = iota // R[A] = Constants[Bx]                       (ABx)
	OpLoadNil                  // R[A] = Unit                                (A)
	OpMove                     // R[A] = R[B]                                (AB)
	OpLoadGlobal               // R[A] = Globals[Bx]                         (ABx)

	// Arithmetic (int and float, dispatched by value tag at runtime)
	OpAdd // R[A] = R[B] + R[C]                                             (ABC)
	OpSub // R[A] = R[B] - R[C]                                             (ABC)
	OpMul // R[A] = R[B] * R[C]                                             (ABC)
	OpDiv // R[A] = R[B] / R[C]                                             (ABC)
	OpMod // R[A] = R[B] % R[C]                                             (ABC)
	OpNeg // R[A] = -R[B]                                                   (AB)

	// Comparison (result is Bool)
	OpEq // R[A] = R[B] == R[C]                                             (ABC)
	OpLt // R[A] = R[B] < R[C]                                              (ABC)
	OpLe // R[A] = R[B] <= R[C]                                             (ABC)

	// Logic (NOT only — AND/OR are compiled as conditional jumps)
	OpNot // R[A] = !R[B]                                                   (AB)

	// String
	OpConcat // R[A] = R[B] ++ R[C]                                         (ABC)

	// Control flow
	OpJump        // IP += SBx                                              (SBx)
	OpJumpIfFalse // if !R[A] then IP += SBx                                (A, SBx)
	OpCall        // R[A..A+C-1] = R[A](R[A+1..A+B])                        (ABC)
	OpTailCall    // return R[A](R[A+1..A+B])  -- reuses current frame      (AB)
	OpReturn      // return R[A]                                            (A)

	// Closures
	OpClosure // R[A] = new closure from Prototypes[Bx], followed by C MOVE
	// instructions specifying capture sources                    (ABx, then C MOVEs)

	// Collections
	OpMakeList   // R[A] = [R[B]..R[B+C-1]]                                 (ABC)
	OpMakeTuple  // R[A] = (R[B]..R[B+C-1])                                 (ABC)
	OpMakeRecord // R[A] = {fields from R[B]..R[B+C-1]} -- field names from
	// the immediately following pseudo-instructions encoded
	// as constant pool indices                                (ABC)
	OpUpdateRecord // R[A] = R[B] updated with values R[A+1..A+C] -- field
	// names from the immediately following pseudo-LOAD_CONSTs (ABC)
	OpCons     // R[A] = R[B] :: R[C]                                     (ABC)
	OpGetField // R[A] = R[B].Fields[C]  -- C indexes record's sorted
	// field name table inherited from constant pool           (ABC)
	OpGetIndex // R[A] = R[B][R[C]]  -- list integer indexing only        (ABC)

	// ADT
	OpMakeADT // R[A] = ADT{tag=B, fields=R[A+1..A+C]} -- its type from the
	// immediately following ADT_TYPE                         (ABC)
	OpGetTag // R[A] = R[B].tag  -- for switch dispatch                    (AB)

	// Builtins
	OpBuiltinCall // R[A] = BuiltinTable[Bx](R[A+1..A+C])                   (ABx, C)
	// Note: encoding uses ABx + a following ABC pseudo-op
	// is avoided here. C is read from a second instruction
	// word — see the assembler in vm/assemble.go (M4).
	OpBuiltinCallHOF // R[A] = HOFBuiltinTable[B](vm, R[A+1..A+C])          (ABC)
	// Like OpBuiltinCall but passes VM as ClosureCaller so the
	// builtin can invoke closure arguments via VM.CallClosure.
	OpBuiltinTrap // R[A] = evaluator.CallBuiltin(Bx, R[A+1..A+C])          (Phase 2C/2E)
	OpEffectTrap  // yield to evaluator for effect Bx, arg in R[A]          (Phase 2E)

	OpEffectCall // R[A] = host effect builtin B(R[A+1..A+C]) (ABC)

	// OpMatchFail raises RT002: no arm of a match matched R[A] (the
	// scrutinee, read for its shape only); Bx is the constant index of the
	// match's "file:line:col" ("" = unknown). Never falls through.
	OpMatchFail // RT002 no-match trap on R[A], position constant Bx      (ABx)

	// Integer bitwise operations. Append new opcodes to keep existing IDs.
	OpBand // R[A] = R[B] & R[C] (ABC)
	OpBxor // R[A] = R[B] ^ R[C] (ABC)
	OpBor  // R[A] = R[B] | R[C] (ABC)
	OpBnot // R[A] = complement of R[B] (AB)
	OpShl  // R[A] = R[B] << R[C] (ABC)
	OpShr  // R[A] = R[B] >> R[C], sign-filling (ABC)
	OpUshr // R[A] = R[B] >> R[C], zero-filling (ABC)

	// Extended builtin index space (256..511) for OpBuiltinCall. Append new
	// opcodes to keep existing IDs stable.
	OpBuiltinCallExt // R[A] = BuiltinTable[256+B](R[A+1..A+C])              (ABC)

	// Integer operations with a small constant operand (M-VM-OPERAND-FORMS).
	// imm is C read as a signed byte, -128..127.
	OpAddI  // R[A] = R[B] + imm (ABC)
	OpSubI  // R[A] = R[B] - imm (ABC)
	OpMulI  // R[A] = R[B] * imm (ABC)
	OpDivI  // R[A] = R[B] / imm (ABC)
	OpModI  // R[A] = R[B] % imm (ABC)
	OpBandI // R[A] = R[B] & imm (ABC)
	OpShlI  // R[A] = R[B] << imm (ABC)
	OpShrI  // R[A] = R[B] >> imm, sign-filling (ABC)
	OpEqI   // R[A] = R[B] == imm (ABC)
	OpLtI   // R[A] = R[B] < imm (ABC)
	OpLeI   // R[A] = R[B] <= imm (ABC)
	OpGtI   // R[A] = R[B] > imm (ABC)
	OpGeI   // R[A] = R[B] >= imm (ABC)

	// Calls to a prototype known at compile time (M-VM-OPERAND-FORMS). C
	// indexes the caller's NestedProtos; the callee captures nothing. Arguments
	// and result use the same registers as OpCall, but R[A] is not read.
	OpCallDirect     // R[A] = NestedProtos[C](R[A+1..A+B])                (ABC)
	OpTailCallDirect // return NestedProtos[C](R[A+1..A+B])                (ABC)

	// A top-level value binding, computed on its first read and kept.
	OpLoadValue // R[A] = value of NestedProtos[Bx], a function of no arguments (ABx)

	// List matching (M-VM-LIST-PATTERNS): _len, _list_get and _list_tail with
	// their position, 0..255, in C.
	OpListLen  // R[A] = length of R[B] (AB)
	OpListGet  // R[A] = element C of R[B] (ABC)
	OpListTail // R[A] = R[B] without its first C elements (ABC)

	// Operand word of MAKE_ADT: the type is ADTTypes[Bx] of the image. It is
	// never executed on its own.
	OpADTType // (ABx)

	// The wide form, for functions too large for the operands above (wide.go).
	OpWide      // operation B on R[A] and C, with operands in the words after it
	OpWideArg   // operand word of WIDE: 24 bits. Never executed on its own.
	OpSlotLoad  // R[A] = slot Bx                                          (ABx)
	OpSlotStore // slot Bx = R[A]                                          (ABx)

	// A call in a program that is being traced (trace_sites.go). The bits above
	// the opcode are its index in FuncPrototype.CallSites. No compiler emits it.
	OpTracedCall

	// Sentinel — bound the opcode space for tests and disassemblers.
	opCount
)

// String returns the human-readable opcode name. Used by the disassembler and
// error messages.
func (op OpCode) String() string {
	switch op {
	case OpLoadConst:
		return "LOAD_CONST"
	case OpLoadNil:
		return "LOAD_NIL"
	case OpMove:
		return "MOVE"
	case OpLoadGlobal:
		return "LOAD_GLOBAL"
	case OpAdd:
		return "ADD"
	case OpSub:
		return "SUB"
	case OpMul:
		return "MUL"
	case OpDiv:
		return "DIV"
	case OpMod:
		return "MOD"
	case OpNeg:
		return "NEG"
	case OpBand:
		return "BAND"
	case OpBxor:
		return "BXOR"
	case OpBor:
		return "BOR"
	case OpBnot:
		return "BNOT"
	case OpShl:
		return "SHL"
	case OpShr:
		return "SHR"
	case OpUshr:
		return "USHR"
	case OpEq:
		return "EQ"
	case OpLt:
		return "LT"
	case OpLe:
		return "LE"
	case OpNot:
		return "NOT"
	case OpConcat:
		return "CONCAT"
	case OpJump:
		return "JUMP"
	case OpJumpIfFalse:
		return "JUMP_IF_FALSE"
	case OpCall:
		return "CALL"
	case OpCallDirect:
		return "CALL_DIRECT"
	case OpLoadValue:
		return "LOAD_VALUE"
	case OpTailCallDirect:
		return "TAIL_CALL_DIRECT"
	case OpAddI:
		return "ADD_I"
	case OpSubI:
		return "SUB_I"
	case OpMulI:
		return "MUL_I"
	case OpDivI:
		return "DIV_I"
	case OpModI:
		return "MOD_I"
	case OpBandI:
		return "BAND_I"
	case OpShlI:
		return "SHL_I"
	case OpShrI:
		return "SHR_I"
	case OpEqI:
		return "EQ_I"
	case OpLtI:
		return "LT_I"
	case OpLeI:
		return "LE_I"
	case OpGtI:
		return "GT_I"
	case OpGeI:
		return "GE_I"
	case OpTailCall:
		return "TAIL_CALL"
	case OpReturn:
		return "RETURN"
	case OpClosure:
		return "CLOSURE"
	case OpMakeList:
		return "MAKE_LIST"
	case OpMakeTuple:
		return "MAKE_TUPLE"
	case OpMakeRecord:
		return "MAKE_RECORD"
	case OpUpdateRecord:
		return "UPDATE_RECORD"
	case OpCons:
		return "CONS"
	case OpGetField:
		return "GET_FIELD"
	case OpGetIndex:
		return "GET_INDEX"
	case OpMakeADT:
		return "MAKE_ADT"
	case OpGetTag:
		return "GET_TAG"
	case OpADTType:
		return "ADT_TYPE"
	case OpBuiltinCall:
		return "BUILTIN_CALL"
	case OpBuiltinCallExt:
		return "BUILTIN_CALL_EXT"
	case OpBuiltinCallHOF:
		return "BUILTIN_CALL_HOF"
	case OpBuiltinTrap:
		return "BUILTIN_TRAP"
	case OpEffectTrap:
		return "EFFECT_TRAP"
	case OpEffectCall:
		return "EFFECT_CALL"
	case OpMatchFail:
		return "MATCH_FAIL"
	case OpListLen:
		return "LIST_LEN"
	case OpListGet:
		return "LIST_GET"
	case OpListTail:
		return "LIST_TAIL"
	case OpWide:
		return "WIDE"
	case OpWideArg:
		return "WIDE_ARG"
	case OpSlotLoad:
		return "SLOT_LOAD"
	case OpSlotStore:
		return "SLOT_STORE"
	case OpTracedCall:
		return "TRACED_CALL"
	}
	return fmt.Sprintf("UNKNOWN(%d)", uint8(op))
}

// OpCount returns the number of defined opcodes (excluding the sentinel).
// Used by tests and disassemblers.
func OpCount() int { return int(opCount) }

// sBxBias is the bias added to a signed jump offset to encode it as an unsigned
// 16-bit field. SBx range is [-0x8000, 0x7FFF].
const sBxBias = 0x8000

// Instruction is a single 32-bit bytecode word.
type Instruction uint32

// EncodeABC builds an ABC-form instruction. Each operand must fit in 8 bits.
func EncodeABC(op OpCode, a, b, c uint8) Instruction {
	return Instruction(uint32(op)) |
		Instruction(uint32(a))<<8 |
		Instruction(uint32(b))<<16 |
		Instruction(uint32(c))<<24
}

// EncodeABx builds an ABx-form instruction. Bx is unsigned 16 bits.
func EncodeABx(op OpCode, a uint8, bx uint16) Instruction {
	return Instruction(uint32(op)) |
		Instruction(uint32(a))<<8 |
		Instruction(uint32(bx))<<16
}

// EncodeASBx builds an ABx-form instruction with a signed 16-bit operand.
// sbx must be in the range [-0x8000, 0x7FFF].
func EncodeASBx(op OpCode, a uint8, sbx int) Instruction {
	if sbx < -sBxBias || sbx > sBxBias-1 {
		panic(fmt.Sprintf("bytecode: SBx out of range: %d", sbx))
	}
	return EncodeABx(op, a, uint16(sbx+sBxBias))
}

// Op extracts the opcode.
func (i Instruction) Op() OpCode { return OpCode(i & 0xFF) }

// A extracts the A operand (8 bits).
func (i Instruction) A() uint8 { return uint8((i >> 8) & 0xFF) }

// B extracts the B operand (8 bits, ABC form).
func (i Instruction) B() uint8 { return uint8((i >> 16) & 0xFF) }

// C extracts the C operand (8 bits, ABC form).
func (i Instruction) C() uint8 { return uint8((i >> 24) & 0xFF) }

// Bx extracts the wide unsigned operand (16 bits, ABx form).
func (i Instruction) Bx() uint16 { return uint16((i >> 16) & 0xFFFF) }

// SBx extracts the wide signed operand (16 bits, ABx form, biased).
func (i Instruction) SBx() int { return int(i.Bx()) - sBxBias }

// String returns a human-readable disassembly of a single instruction. The
// output is intentionally minimal; full disassembly with constant resolution
// happens in Phase 2D's disassembler.
func (i Instruction) String() string {
	op := i.Op()
	switch op {
	case OpLoadConst, OpLoadGlobal, OpClosure, OpBuiltinCall, OpBuiltinTrap, OpEffectTrap, OpMatchFail, OpADTType:
		return fmt.Sprintf("%s r%d, #%d", op, i.A(), i.Bx())
	case OpJump:
		return fmt.Sprintf("%s %+d", op, i.SBx())
	case OpJumpIfFalse:
		return fmt.Sprintf("%s r%d, %+d", op, i.A(), i.SBx())
	case OpLoadNil, OpReturn:
		return fmt.Sprintf("%s r%d", op, i.A())
	case OpMove, OpNeg, OpNot, OpBnot, OpGetTag, OpTailCall, OpListLen:
		return fmt.Sprintf("%s r%d, r%d", op, i.A(), i.B())
	case OpListGet, OpListTail:
		return fmt.Sprintf("%s r%d, r%d, %d", op, i.A(), i.B(), i.C())
	default:
		if _, _, ok := op.ImmBase(); ok {
			return fmt.Sprintf("%s r%d, r%d, %d", op, i.A(), i.B(), i.Imm())
		}
		return fmt.Sprintf("%s r%d, r%d, r%d", op, i.A(), i.B(), i.C())
	}
}

// Imm returns C as a signed byte, the constant operand of the *I opcodes.
func (i Instruction) Imm() int64 { return int64(int8(i.C())) }

// ImmBase maps an opcode with a constant operand to the register form it
// abbreviates, with swap set when the constant is the left operand there
// (GT_I and GE_I are LT and LE with the operands exchanged).
func (op OpCode) ImmBase() (base OpCode, swap, ok bool) {
	switch op {
	case OpAddI:
		return OpAdd, false, true
	case OpSubI:
		return OpSub, false, true
	case OpMulI:
		return OpMul, false, true
	case OpDivI:
		return OpDiv, false, true
	case OpModI:
		return OpMod, false, true
	case OpBandI:
		return OpBand, false, true
	case OpShlI:
		return OpShl, false, true
	case OpShrI:
		return OpShr, false, true
	case OpEqI:
		return OpEq, false, true
	case OpLtI:
		return OpLt, false, true
	case OpLeI:
		return OpLe, false, true
	case OpGtI:
		return OpLt, true, true
	case OpGeI:
		return OpLe, true, true
	}
	return 0, false, false
}
