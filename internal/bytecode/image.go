package bytecode

import (
	"fmt"
	"math"

	"github.com/sunholo-data/ailang/internal/types"
)

// FuncPrototype is a compiled function: instructions, register layout,
// constant references, nested prototype indices (for closures), and source
// line information for diagnostics.
//
// FuncPrototype satisfies the FuncPrototypeRef interface so it can be used
// directly as a closure target without an adapter.
type FuncPrototype struct {
	// Name is a human-readable identifier for stack traces and disassembly.
	Name string

	// NumRegs is the size of the register frame allocated when this function
	// is called. The compiler (Phase 2C) computes this from VarDecl count
	// plus a few scratch slots.
	NumRegs uint8

	// NumParams is the number of parameters. They occupy registers
	// [0, NumParams). The remaining registers are locals.
	NumParams uint8

	// WideParams is the number of parameters when there are too many for a call
	// instruction, else 0. See Arity (wide.go).
	WideParams int

	// IsVariadic indicates the last parameter consumes a list of remaining
	// arguments. Phase 2B does not require this; included so the type doesn't
	// need a breaking change in 2C.
	IsVariadic bool

	// NumCaptures is the number of values this function captures from its
	// enclosing scope when it is instantiated as a closure. Used by the VM
	// to know how many pseudo-MOVE instructions to consume after CLOSURE.
	// Top-level functions have NumCaptures=0.
	NumCaptures uint8

	// Instructions is the bytecode body.
	Instructions []Instruction

	// Constants holds indices into the parent BytecodeImage's constant pool.
	// Storing indices (not values) keeps the prototype small and the
	// deduplication centralized.
	//
	// LOAD_CONST's Bx field is an index into THIS slice (the prototype's
	// local constant table), not directly into the image pool. The
	// indirection lets a prototype use only the constants it actually
	// references.
	Constants []int

	// NestedProtos holds indices into the parent BytecodeImage's prototype
	// table. CLOSURE's Bx field indexes into this slice.
	NestedProtos []int

	// LineInfo maps instruction index → source line number. Used to attach
	// source locations to runtime errors. Length should equal len(Instructions);
	// a zero entry means "no source line available".
	LineInfo []int

	// DivPos gives the "file:line:col" of each / and %, by instruction index,
	// for RT001. Division is the one operator whose failure names a column.
	DivPos map[int]string

	// CallSites lists the calls that a trace may have to show or hide, by
	// instruction (trace_sites.go).
	CallSites []CallSite

	// Ctor marks the function a constructor becomes when it is used as a value.
	Ctor bool

	// File is the source file the function was compiled from. Used together
	// with LineInfo to format runtime errors as `<file>:<line>`. Empty when
	// the file is unknown (e.g. hand-built test prototypes).
	File string

	// Line is the source line of the function's declaration (0 = unknown).
	// Unlike LineInfo it survives the EvalOnly rollback, so the strict-VM
	// coverage report (EvalOnlyReachable) can position a BC001 diagnostic
	// for a function the compiler never emitted a body for.
	Line int

	// EvalOnly marks this prototype as a stub: the function exists in the
	// program but the bytecode compiler couldn't compile it (or chose not to)
	// and the VM must trap to the evaluator via VM.Interop on every call.
	//
	// When true, Instructions and LineInfo are nil and NumRegs is zero. The
	// VM checks this flag inside OpCall/OpTailCall before pushing a frame.
	// Other prototypes may still hold OpClosure references to this prototype
	// via NestedProtos — that is the whole point of M-BYTECODE-2D M3.
	EvalOnly bool

	// EvalReason is a human-readable explanation of why the function was
	// marked EvalOnly (typically the compile error). Used in error messages
	// and in `ailang disasm` output. Only meaningful when EvalOnly is true.
	EvalReason string

	// Value marks a top-level value: calling the prototype computes it.
	Value bool

	// Type is the function's type, nil if it is not known. Only a call from Go
	// code uses it, to check the arguments (vm.VM.CheckArgs).
	Type *types.TFunc2

	// Frame is the dynamic frame the function declares (@limit/@min budgets,
	// Rand mode, Net scope), pushed by the VM on entry and popped on every
	// exit (frame_mode.go, #2797). nil for the common case of no frame.
	Frame *FrameMode
}

// ProtoName implements FuncPrototypeRef.
func (p *FuncPrototype) ProtoName() string { return p.Name }

// NumRegisters implements FuncPrototypeRef.
func (p *FuncPrototype) NumRegisters() uint8 { return p.NumRegs }

// NumParameters implements FuncPrototypeRef.
func (p *FuncPrototype) NumParameters() uint8 { return p.NumParams }

// LookupConstant resolves a local constant index (the Bx of a LOAD_CONST) to
// the actual Value via the supplied image's pool. Out-of-range indices return
// the second value as false; the VM should treat that as a corrupt image.
func (p *FuncPrototype) LookupConstant(localIdx int, img *BytecodeImage) (Value, bool) {
	if localIdx < 0 || localIdx >= len(p.Constants) {
		return Value{}, false
	}
	poolIdx := p.Constants[localIdx]
	if poolIdx < 0 || poolIdx >= len(img.Constants) {
		return Value{}, false
	}
	return img.Constants[poolIdx], true
}

// BytecodeImage is the in-memory bytecode unit. It bundles a constant pool,
// a prototype table, and an entry point. Phase 2B is in-memory only — there
// is no on-disk format yet (Phase 2D will add serialization if needed).
type BytecodeImage struct {
	// Constants is the deduplicated constant pool. Constants are added via
	// AddConstant which dedupes by structural equality.
	Constants []Value

	// Prototypes is the table of compiled functions. The order is the
	// canonical numeric prototype identity used by CLOSURE indices.
	Prototypes []*FuncPrototype

	// EvalOnlyRefs retains prototype references for diagnostics when bridge
	// safety discards a compiled body. The VM never dispatches through it.
	EvalOnlyRefs map[int][]int

	// EntryPoint is the index in Prototypes of the function the VM should
	// invoke when running the image. -1 means "no entry point" (e.g. a
	// library image with only callable functions).
	EntryPoint int

	// Globals is a flat array of mutable global slots. LOAD_GLOBAL Bx indexes
	// into this slice. Phase 2B uses this only for hand-assembled tests; the
	// compiler in Phase 2C will populate it from top-level let bindings.
	Globals []Value

	// ADTTypes describes every algebraic data type the program declares.
	// MAKE_ADT names one by index; the interop bridge finds one by name
	// (LookupADTType).
	ADTTypes []*ADTType

	adtIndex map[adtKey]int

	// constIndex finds a scalar or string in Constants (constKeyOf).
	constIndex map[constKey]int
}

// AddADTType registers a type and returns its index. A type registered twice
// under one module and name keeps its first description.
func (img *BytecodeImage) AddADTType(t *ADTType) int {
	key := adtKey{t.Module, t.Name}
	if i, ok := img.adtIndex[key]; ok {
		return i
	}
	if img.adtIndex == nil {
		img.adtIndex = map[adtKey]int{}
	}
	img.adtIndex[key] = len(img.ADTTypes)
	img.ADTTypes = append(img.ADTTypes, t)
	return len(img.ADTTypes) - 1
}

// ADTType returns the type at an index, or nil when there is none.
func (img *BytecodeImage) ADTType(i int) *ADTType {
	if i < 0 || i >= len(img.ADTTypes) {
		return nil
	}
	return img.ADTTypes[i]
}

// LookupADTType returns the type that module declares under name, or nil.
//
// A single file compiled without module names has its types under "". The other
// way round, a value the evaluator made without a module (module "") names a
// type only when a single one in the program has that name.
func (img *BytecodeImage) LookupADTType(module, name string) *ADTType {
	if i, ok := img.adtIndex[adtKey{module, name}]; ok {
		return img.ADTTypes[i]
	}
	if i, ok := img.adtIndex[adtKey{"", name}]; ok {
		return img.ADTTypes[i]
	}
	if module != "" {
		return nil
	}
	var found *ADTType
	for _, t := range img.ADTTypes {
		if t.Name != name {
			continue
		}
		if found != nil {
			return nil
		}
		found = t
	}
	return found
}

// NewImage returns an empty bytecode image with no entry point.
func NewImage() *BytecodeImage {
	return &BytecodeImage{
		EntryPoint: -1,
	}
}

// AddConstant adds a value to the constant pool, deduplicating by structural
// equality (Value.Equal). Returns the pool index. A large program has thousands
// of constants, so the kinds the compiler emits are found through an index; a
// compound value (only tests add one) is searched for.
func (img *BytecodeImage) AddConstant(v Value) int {
	key, indexed := constKeyOf(v)
	if indexed {
		if i, ok := img.constIndex[key]; ok && i < len(img.Constants) {
			if own, _ := constKeyOf(img.Constants[i]); own == key {
				return i
			} // else the index is of an image that grew from the same one (Grown)
		}
		if img.constIndex == nil {
			img.constIndex = map[constKey]int{}
		}
		img.constIndex[key] = len(img.Constants)
	} else {
		for i, existing := range img.Constants {
			if existing.Equal(v) {
				return i
			}
		}
	}
	img.Constants = append(img.Constants, v)
	return len(img.Constants) - 1
}

// constKey identifies a scalar or string constant.
type constKey struct {
	tag ValueTag
	n   int64
	s   string
}

// constKeyOf returns the key of v: two values have the same key exactly when
// Value.Equal holds. ok is false for a compound value, which has no key.
func constKeyOf(v Value) (key constKey, ok bool) {
	key.tag = v.Tag
	switch v.Tag {
	case TagUnit:
	case TagInt:
		key.n = v.Int
	case TagBool:
		if v.Bool {
			key.n = 1
		}
	case TagString:
		key.s = v.AsString()
	case TagFloat:
		// Equal does not tell 0.0 from -0.0, nor one NaN from another.
		switch x := v.Float(); {
		case math.IsNaN(x):
			key.s = "NaN"
		case x != 0:
			key.n = v.Int
		}
	default:
		return constKey{}, false
	}
	return key, true
}

// AddPrototype appends a prototype and returns its index. The returned index
// is what CLOSURE instructions reference (via the parent prototype's
// NestedProtos table) and what EntryPoint is set to.
func (img *BytecodeImage) AddPrototype(p *FuncPrototype) int {
	img.Prototypes = append(img.Prototypes, p)
	return len(img.Prototypes) - 1
}

// SetEntryPoint marks a prototype index as the image's entry point. Returns
// an error if the index is out of range.
func (img *BytecodeImage) SetEntryPoint(idx int) error {
	if idx < 0 || idx >= len(img.Prototypes) {
		return fmt.Errorf("bytecode: entry point index %d out of range [0,%d)", idx, len(img.Prototypes))
	}
	img.EntryPoint = idx
	return nil
}

// Validate performs structural sanity checks on an image:
//   - every instruction's prototype/constant references are in range
//   - jump targets land within the same prototype
//   - LineInfo (if non-nil) has the right length
//
// This is intended to be called by tests and by the VM before execution as
// a defensive check. It does not verify type correctness or semantic well-
// formedness — that's the compiler's job.
func (img *BytecodeImage) Validate() error {
	for protoIdx := range img.Prototypes {
		if err := img.ValidatePrototype(protoIdx); err != nil {
			return err
		}
	}
	if img.EntryPoint >= 0 && img.EntryPoint >= len(img.Prototypes) {
		return fmt.Errorf("bytecode: entry point %d out of range", img.EntryPoint)
	}
	return nil
}

// ValidatePrototype runs the structural checks from Validate against a single
// prototype. The compiler uses this to validate per-function after lowering,
// so a single buggy proto can be rolled back and tagged EvalOnly rather than
// aborting the whole image (see compiler.go Phase 2).
func (img *BytecodeImage) ValidatePrototype(protoIdx int) error {
	if protoIdx < 0 || protoIdx >= len(img.Prototypes) {
		return fmt.Errorf("bytecode: prototype index %d out of range [0,%d)", protoIdx, len(img.Prototypes))
	}
	p := img.Prototypes[protoIdx]
	if p == nil {
		return fmt.Errorf("bytecode: prototype %d is nil", protoIdx)
	}
	// EvalOnly stubs have no body — only the metadata callers need to push
	// args correctly (Name, NumParams, File). Skip the body checks.
	if p.EvalOnly {
		if len(p.Instructions) != 0 || len(p.LineInfo) != 0 {
			return fmt.Errorf("bytecode: proto %q (idx %d): EvalOnly stub must have empty Instructions and LineInfo", p.Name, protoIdx)
		}
		// The evaluator pushes a stub's frame from its own FunctionValue; a
		// frame left on a stub is a compiler bug (frame_mode.go, #2797).
		if p.Frame != nil {
			return fmt.Errorf("bytecode: proto %q (idx %d): EvalOnly stub must not carry a frame (%s)", p.Name, protoIdx, p.Frame)
		}
		return nil
	}
	if p.NumParams > p.NumRegs {
		return fmt.Errorf("bytecode: proto %q (idx %d): NumParams=%d exceeds NumRegs=%d", p.Name, protoIdx, p.NumParams, p.NumRegs)
	}
	if p.LineInfo != nil && len(p.LineInfo) != len(p.Instructions) {
		return fmt.Errorf("bytecode: proto %q (idx %d): LineInfo length %d != Instructions length %d", p.Name, protoIdx, len(p.LineInfo), len(p.Instructions))
	}
	for ip, inst := range p.Instructions {
		if err := img.validateInstruction(p, protoIdx, ip, inst); err != nil {
			return err
		}
		// A TAIL_CALL would replace the frame and drop the pushed modes
		// before the callee runs; the VM refuses it at run time too.
		if !p.Frame.Replaceable() && (inst.Op() == OpTailCall || inst.Op() == OpTailCallDirect) {
			return fmt.Errorf("bytecode: proto %q (idx %d): ip %d: TAIL_CALL in a function holding a %s frame", p.Name, protoIdx, ip, p.Frame)
		}
	}
	return nil
}

// validateInstruction checks a single instruction. Kept separate to keep
// Validate readable.
func (img *BytecodeImage) validateInstruction(p *FuncPrototype, protoIdx, ip int, inst Instruction) error {
	op := inst.Op()
	loc := func() string {
		return fmt.Sprintf("proto %q (idx %d) ip %d (%s)", p.Name, protoIdx, ip, op)
	}

	checkReg := func(r uint8, label string) error {
		if uint8(r) >= p.NumRegs {
			return fmt.Errorf("bytecode: %s: %s register r%d exceeds NumRegs=%d", loc(), label, r, p.NumRegs)
		}
		return nil
	}

	checkLocalConst := func(idx uint16) error {
		if int(idx) >= len(p.Constants) {
			return fmt.Errorf("bytecode: %s: constant index %d out of range [0,%d)", loc(), idx, len(p.Constants))
		}
		poolIdx := p.Constants[idx]
		if poolIdx < 0 || poolIdx >= len(img.Constants) {
			return fmt.Errorf("bytecode: %s: constant pool index %d out of range [0,%d)", loc(), poolIdx, len(img.Constants))
		}
		return nil
	}

	checkProto := func(idx uint16) error {
		if int(idx) >= len(p.NestedProtos) {
			return fmt.Errorf("bytecode: %s: nested proto index %d out of range [0,%d)", loc(), idx, len(p.NestedProtos))
		}
		protoTblIdx := p.NestedProtos[idx]
		if protoTblIdx < 0 || protoTblIdx >= len(img.Prototypes) {
			return fmt.Errorf("bytecode: %s: prototype table index %d out of range [0,%d)", loc(), protoTblIdx, len(img.Prototypes))
		}
		return nil
	}

	checkJump := func(sbx int) error {
		target := ip + 1 + sbx
		if target < 0 || target >= len(p.Instructions) {
			return fmt.Errorf("bytecode: %s: jump target %d out of range [0,%d)", loc(), target, len(p.Instructions))
		}
		return nil
	}

	switch op {
	case OpLoadConst:
		if err := checkReg(inst.A(), "dest"); err != nil {
			return err
		}
		return checkLocalConst(inst.Bx())
	case OpLoadNil, OpReturn:
		return checkReg(inst.A(), "dest")
	case OpADTType:
		if ip == 0 || p.Instructions[ip-1].Op() != OpMakeADT {
			return fmt.Errorf("bytecode: %s: not preceded by MAKE_ADT", loc())
		}
		return nil // MAKE_ADT checked the index
	case OpLoadGlobal:
		if err := checkReg(inst.A(), "dest"); err != nil {
			return err
		}
		if int(inst.Bx()) >= len(img.Globals) {
			return fmt.Errorf("bytecode: %s: global index %d out of range [0,%d)", loc(), inst.Bx(), len(img.Globals))
		}
		return nil
	case OpMove, OpNeg, OpNot, OpBnot, OpGetTag, OpListLen, OpListGet, OpListTail: // C is a position
		if err := checkReg(inst.A(), "dest"); err != nil {
			return err
		}
		return checkReg(inst.B(), "src")
	case OpAdd, OpSub, OpMul, OpDiv, OpMod, OpBand, OpBxor, OpBor, OpShl, OpShr, OpUshr,
		OpEq, OpLt, OpLe, OpConcat, OpCons, OpGetIndex:
		if err := checkReg(inst.A(), "dest"); err != nil {
			return err
		}
		if err := checkReg(inst.B(), "lhs"); err != nil {
			return err
		}
		return checkReg(inst.C(), "rhs")
	case OpAddI, OpSubI, OpMulI, OpDivI, OpModI, OpBandI, OpShlI, OpShrI,
		OpEqI, OpLtI, OpLeI, OpGtI, OpGeI:
		if err := checkReg(inst.A(), "dest"); err != nil {
			return err
		}
		return checkReg(inst.B(), "lhs") // C is a constant, not a register
	case OpLoadValue:
		if err := checkReg(inst.A(), "dest"); err != nil {
			return err
		}
		if err := checkProto(inst.Bx()); err != nil {
			return err
		}
		if value := img.Prototypes[p.NestedProtos[inst.Bx()]]; value.NumParams != 0 || value.NumCaptures != 0 {
			return fmt.Errorf("bytecode: %s: %s is not a value binding (%d params, %d captures)", loc(), value.Name, value.NumParams, value.NumCaptures)
		}
		return nil
	case OpCallDirect, OpTailCallDirect:
		if high := uint16(inst.A()) + uint16(inst.B()); high >= uint16(p.NumRegs) {
			return fmt.Errorf("bytecode: %s: call args overflow registers (high=%d, NumRegs=%d)", loc(), high, p.NumRegs)
		}
		if err := checkProto(uint16(inst.C())); err != nil {
			return err
		}
		callee := img.Prototypes[p.NestedProtos[inst.C()]]
		if callee.NumParams != inst.B() || callee.NumCaptures != 0 {
			return fmt.Errorf("bytecode: %s: %s takes %d args and %d captures, got %d args", loc(), callee.Name, callee.NumParams, callee.NumCaptures, inst.B())
		}
		return nil
	case OpGetField:
		// A=dest register, B=record register, C=sorted field index (NOT a register).
		if err := checkReg(inst.A(), "dest"); err != nil {
			return err
		}
		return checkReg(inst.B(), "record")
	case OpJump:
		return checkJump(inst.SBx())
	case OpJumpIfFalse:
		if err := checkReg(inst.A(), "cond"); err != nil {
			return err
		}
		return checkJump(inst.SBx())
	case OpCall:
		// A = function reg & dest, B = arg count, C = result count (1 for now)
		if err := checkReg(inst.A(), "callee"); err != nil {
			return err
		}
		// Args occupy A+1..A+B; check the highest one.
		highArg := uint16(inst.A()) + uint16(inst.B())
		if highArg >= uint16(p.NumRegs) {
			return fmt.Errorf("bytecode: %s: call args overflow registers (high=%d, NumRegs=%d)", loc(), highArg, p.NumRegs)
		}
		return nil
	case OpTailCall:
		if err := checkReg(inst.A(), "callee"); err != nil {
			return err
		}
		highArg := uint16(inst.A()) + uint16(inst.B())
		if highArg >= uint16(p.NumRegs) {
			return fmt.Errorf("bytecode: %s: tail call args overflow registers (high=%d, NumRegs=%d)", loc(), highArg, p.NumRegs)
		}
		return nil
	case OpClosure:
		if err := checkReg(inst.A(), "dest"); err != nil {
			return err
		}
		return checkProto(inst.Bx())
	case OpMakeList, OpMakeTuple, OpMakeRecord, OpMakeADT, OpUpdateRecord:
		if err := checkReg(inst.A(), "dest"); err != nil {
			return err
		}
		// Validate element register range; for MakeADT, A+1..A+C are field regs.
		if op == OpMakeADT || op == OpUpdateRecord {
			highReg := uint16(inst.A()) + uint16(inst.C())
			if highReg >= uint16(p.NumRegs) {
				return fmt.Errorf("bytecode: %s: field regs overflow (high=%d, NumRegs=%d)", loc(), highReg, p.NumRegs)
			}
		} else {
			highReg := uint16(inst.B()) + uint16(inst.C())
			if highReg > uint16(p.NumRegs) {
				return fmt.Errorf("bytecode: %s: element regs overflow (high=%d, NumRegs=%d)", loc(), highReg, p.NumRegs)
			}
		}
		if op == OpMakeADT {
			if ip+1 >= len(p.Instructions) || p.Instructions[ip+1].Op() != OpADTType {
				return fmt.Errorf("bytecode: %s: expected ADT_TYPE to follow", loc())
			}
			typ := img.ADTType(int(p.Instructions[ip+1].Bx()))
			if typ == nil {
				return fmt.Errorf("bytecode: %s: type index %d out of range [0,%d)", loc(), p.Instructions[ip+1].Bx(), len(img.ADTTypes))
			}
			if int(inst.B()) >= len(typ.Ctors) {
				return fmt.Errorf("bytecode: %s: %s has no constructor %d", loc(), typ.Name, inst.B())
			}
		}
		if op == OpUpdateRecord {
			if err := checkReg(inst.B(), "base record"); err != nil {
				return err
			}
			for offset := 1; offset <= int(inst.C()); offset++ {
				nameIP := ip + offset
				if nameIP >= len(p.Instructions) {
					return fmt.Errorf("bytecode: %s: truncated field-name encoding", loc())
				}
				nameInst := p.Instructions[nameIP]
				if nameInst.Op() != OpLoadConst {
					return fmt.Errorf("bytecode: %s: expected pseudo-LOAD_CONST for field name", loc())
				}
				if err := checkLocalConst(nameInst.Bx()); err != nil {
					return err
				}
				name, _ := p.LookupConstant(int(nameInst.Bx()), img)
				if name.Tag != TagString {
					return fmt.Errorf("bytecode: %s: field-name constant is %s, not String", loc(), name.Tag)
				}
			}
		}
		return nil
	case OpEffectCall:
		if err := checkReg(inst.A(), "dest"); err != nil {
			return err
		}
		if int(inst.B()) >= len(EffectBuiltinNames) {
			return fmt.Errorf("bytecode: %s: invalid effect index %d", loc(), inst.B())
		}
		if uint16(inst.A())+uint16(inst.C()) >= uint16(p.NumRegs) {
			return fmt.Errorf("bytecode: %s: effect args overflow registers", loc())
		}
		return nil
	case OpMatchFail:
		if err := checkReg(inst.A(), "scrutinee"); err != nil {
			return err
		}
		if err := checkLocalConst(inst.Bx()); err != nil {
			return err
		}
		if pos, _ := p.LookupConstant(int(inst.Bx()), img); pos.Tag != TagString {
			return fmt.Errorf("bytecode: %s: match position constant is %s, not String", loc(), pos.Tag)
		}
		return nil
	case OpWide, OpWideArg, OpSlotLoad, OpSlotStore:
		return img.validateWide(p, ip, inst)
	case OpBuiltinCall, OpBuiltinCallExt, OpBuiltinTrap, OpEffectTrap:
		// Builtin/effect indices live in a runtime-side table; we can't
		// validate them statically beyond bounds-checking the dest register.
		return checkReg(inst.A(), "dest")
	}
	return nil
}
