package kernel

import (
	"encoding/binary"
	"fmt"
	"strings"
)

// smtBuilder accumulates SSA-style SMT-LIB2 declarations and assertions over
// 64-bit / 32-bit bitvectors and booleans. Binding every intermediate value to
// a named constant avoids exponential term blowup across reused locals and
// control-flow merges.
type smtBuilder struct {
	lines         []string
	next          int
	abstractHeavy bool // when true, abstract bvsdiv and non-negation bvmul as uninterpreted functions (QF_UFBV)
}

func (b *smtBuilder) bvMul(lhs, rhs string) string {
	if b.abstractHeavy && lhs != bv64Neg1 && rhs != bv64Neg1 {
		return b.freshBV64(fmt.Sprintf("(mul64 %s %s)", lhs, rhs))
	}
	return b.freshBV64(fmt.Sprintf("(bvmul %s %s)", lhs, rhs))
}

func (b *smtBuilder) bvSDiv(lhs, rhs string) string {
	if b.abstractHeavy {
		return b.freshBV64(fmt.Sprintf("(sdiv64 %s %s)", lhs, rhs))
	}
	return b.freshBV64(fmt.Sprintf("(bvsdiv %s %s)", lhs, rhs))
}

func (b *smtBuilder) bvShift(op, lhs, rhs string) string {
	if b.abstractHeavy {
		return b.freshBV64(fmt.Sprintf("(%s_uf %s %s)", op, lhs, rhs))
	}
	return b.freshBV64(fmt.Sprintf("(%s %s %s)", op, lhs, rhs))
}

func (b *smtBuilder) line(s string) { b.lines = append(b.lines, s) }

func (b *smtBuilder) freshBV64(expr string) string {
	name := fmt.Sprintf("v%d", b.next)
	b.next++
	b.line(fmt.Sprintf("(define-fun %s () (_ BitVec 64) %s)", name, expr))
	return name
}

func (b *smtBuilder) freshBV32(expr string) string {
	name := fmt.Sprintf("w%d", b.next)
	b.next++
	b.line(fmt.Sprintf("(define-fun %s () (_ BitVec 32) %s)", name, expr))
	return name
}

func (b *smtBuilder) freshBool(expr string) string {
	name := fmt.Sprintf("b%d", b.next)
	b.next++
	b.line(fmt.Sprintf("(define-fun %s () Bool %s)", name, expr))
	return name
}

func (b *smtBuilder) freshVal(kind byte, expr string) wasmVal {
	if kind == i64 {
		return wasmVal{kind: i64, expr: b.freshBV64(expr)}
	}
	return wasmVal{kind: i32, expr: b.freshBV32(expr)}
}

func bv64(n int64) string { return fmt.Sprintf("#x%016x", uint64(n)) }
func bv32(n int32) string { return fmt.Sprintf("#x%08x", uint32(n)) }

const (
	bv64Zero = "#x0000000000000000"
	bv64One  = "#x0000000000000001"
	bv64Neg1 = "#xffffffffffffffff"
	bv64Min  = "#x8000000000000000"
	bv64Mask = "#x000000000000003f"
	bv64_63  = "#x000000000000003f"
	bv64_64  = "#x0000000000000040"

	bv32Zero = "#x00000000"
	bv32One  = "#x00000001"
)

func (b *smtBuilder) boolToI32(cond string) string {
	return b.freshBV32(fmt.Sprintf("(ite %s %s %s)", cond, bv32One, bv32Zero))
}

func (b *smtBuilder) i32ToBool(w string) string {
	return b.freshBool(fmt.Sprintf("(not (= %s %s))", w, bv32Zero))
}

type wasmVal struct {
	kind byte // i64 or i32
	expr string
}

type wasmState struct {
	locals     []wasmVal
	gCode      string // (_ BitVec 32)
	gSite      string // (_ BitVec 32)
	gTick      string // (_ BitVec 64)
	stack      []wasmVal
	pathCond   string // Bool: conjunction of enclosing branch conditions
	faulted    string // Bool: reached fail(trapFault)
	unexpected string // Bool: reached unguarded trap (e.g. Wasm i64.div_s trap, stray unreachable)
	returned   string // Bool: reached return
	retVal     wasmVal
	dead       bool // statically unreachable remainder of current Wasm block
}

func (s *wasmState) clone() *wasmState {
	c := *s
	c.locals = append([]wasmVal(nil), s.locals...)
	c.stack = append([]wasmVal(nil), s.stack...)
	return &c
}

func (s *wasmState) alive(b *smtBuilder) string {
	return b.freshBool(fmt.Sprintf("(and %s (not %s) (not %s) (not %s))", s.pathCond, s.faulted, s.unexpected, s.returned))
}

func (s *wasmState) push(v wasmVal) { s.stack = append(s.stack, v) }

func (s *wasmState) pop(want byte) (wasmVal, error) {
	if len(s.stack) == 0 {
		return wasmVal{}, fmt.Errorf("wasm symbolic stack underflow")
	}
	v := s.stack[len(s.stack)-1]
	s.stack = s.stack[:len(s.stack)-1]
	if want != 0 && v.kind != want {
		return wasmVal{}, fmt.Errorf("wasm stack type mismatch: got 0x%x, want 0x%x", v.kind, want)
	}
	return v, nil
}

func (s *wasmState) pop2(want byte) (lhs, rhs wasmVal, err error) {
	if rhs, err = s.pop(want); err != nil {
		return wasmVal{}, wasmVal{}, err
	}
	if lhs, err = s.pop(want); err != nil {
		return wasmVal{}, wasmVal{}, err
	}
	return lhs, rhs, nil
}

type wasmReader struct {
	code []byte
	pos  int
}

func (r *wasmReader) byte() (byte, error) {
	if r.pos >= len(r.code) {
		return 0, fmt.Errorf("unexpected EOF in wasm bytecode at %d", r.pos)
	}
	c := r.code[r.pos]
	r.pos++
	return c, nil
}

func (r *wasmReader) uvarint() (uint64, error) {
	v, n := binary.Uvarint(r.code[r.pos:])
	if n <= 0 {
		return 0, fmt.Errorf("invalid uvarint at %d", r.pos)
	}
	r.pos += n
	return v, nil
}

// sleb64 decodes a signed LEB128 integer (up to 64 bits).
func (r *wasmReader) sleb64() (int64, error) {
	var result uint64
	var shift uint
	for {
		b, err := r.byte()
		if err != nil {
			return 0, err
		}
		result |= uint64(b&0x7f) << shift
		shift += 7
		if b&0x80 == 0 {
			if shift < 64 && (b&0x40) != 0 {
				result |= ^uint64(0) << shift
			}
			return int64(result), nil
		}
		if shift >= 70 {
			return 0, fmt.Errorf("sleb128 overflow at %d", r.pos)
		}
	}
}

type wasmSymResult struct {
	faulted    string
	unexpected string
	returned   string
	retVal     wasmVal
}

// symExecWasm independently decodes raw WebAssembly function body bytes (the
// encoding produced by gen.finish()) and symbolically executes them into
// SMT-LIB2 bitvector terms. Any loop back-edge or unsupported opcode returns
// an error rather than silently approximating.
func symExecWasm(b *smtBuilder, code []byte, paramVals []wasmVal, resKind byte) (wasmSymResult, error) {
	r := &wasmReader{code: code}
	groups, err := r.uvarint()
	if err != nil {
		return wasmSymResult{}, fmt.Errorf("decode local groups: %w", err)
	}
	locals := append([]wasmVal(nil), paramVals...)
	for range groups {
		count, err := r.uvarint()
		if err != nil {
			return wasmSymResult{}, fmt.Errorf("decode local count: %w", err)
		}
		typ, err := r.byte()
		if err != nil {
			return wasmSymResult{}, fmt.Errorf("decode local type: %w", err)
		}
		zero := bv32Zero
		if typ == i64 {
			zero = bv64Zero
		} else if typ != i32 {
			return wasmSymResult{}, fmt.Errorf("unsupported local type 0x%x", typ)
		}
		for range count {
			locals = append(locals, wasmVal{kind: typ, expr: zero})
		}
	}

	initTick := fmt.Sprintf("init_tick_%d", b.next)
	b.next++
	b.line(fmt.Sprintf("(declare-const %s (_ BitVec 64))", initTick))

	initRet := wasmVal{kind: resKind, expr: bv32Zero}
	if resKind == i64 {
		initRet.expr = bv64Zero
	}

	st := &wasmState{
		locals:     locals,
		gCode:      bv32Zero,
		gSite:      bv32Zero,
		gTick:      initTick,
		pathCond:   "true",
		faulted:    "false",
		unexpected: "false",
		returned:   "false",
		retVal:     initRet,
	}

	term, err := execWasmBlock(b, r, st, resKind, false)
	if err != nil {
		return wasmSymResult{}, err
	}
	if term != opEnd {
		return wasmSymResult{}, fmt.Errorf("function body terminated by 0x%x, want opEnd", term)
	}
	if r.pos != len(r.code) {
		return wasmSymResult{}, fmt.Errorf("trailing %d bytes after function body", len(r.code)-r.pos)
	}
	// If execution reached the implicit function end without opReturn, pop result.
	if !st.dead {
		rv, err := st.pop(resKind)
		if err != nil {
			return wasmSymResult{}, fmt.Errorf("implicit return pop: %w", err)
		}
		wasAlive := st.alive(b)
		st.retVal = b.freshVal(resKind, fmt.Sprintf("(ite %s %s %s)", wasAlive, rv.expr, st.retVal.expr))
		st.returned = b.freshBool(fmt.Sprintf("(or %s %s)", st.returned, wasAlive))
	}
	return wasmSymResult{
		faulted:    st.faulted,
		unexpected: st.unexpected,
		returned:   st.returned,
		retVal:     st.retVal,
	}, nil
}

// execWasmBlock executes instructions until opEnd (or opElse when allowElse is true).
func execWasmBlock(b *smtBuilder, r *wasmReader, st *wasmState, resKind byte, allowElse bool) (byte, error) {
	for {
		op, err := r.byte()
		if err != nil {
			return 0, err
		}
		switch op {
		case opEnd:
			return opEnd, nil
		case opElse:
			if !allowElse {
				return 0, fmt.Errorf("unexpected opElse at %d", r.pos-1)
			}
			return opElse, nil
		case opNop:
			continue

		case opBlock, opLoop:
			bt, err := r.byte()
			if err != nil {
				return 0, err
			}
			if bt != blockVoid && bt != i32 && bt != i64 {
				return 0, fmt.Errorf("unsupported block type 0x%x", bt)
			}
			// Straight-line verification: opLoop is emitted as the function wrapper
			// by writeFunc even without self-tail calls; any actual opBr/opBrIf fails below.
			term, err := execWasmBlock(b, r, st, resKind, false)
			if err != nil {
				return 0, err
			}
			if term != opEnd {
				return 0, fmt.Errorf("block terminated by 0x%x", term)
			}

		case opIf:
			bt, err := r.byte()
			if err != nil {
				return 0, err
			}
			if bt != blockVoid && bt != i32 && bt != i64 {
				return 0, fmt.Errorf("unsupported if block type 0x%x", bt)
			}
			if st.dead {
				// Skip dead nested if/else structurally.
				term, err := execWasmBlock(b, r, st.clone(), resKind, true)
				if err != nil {
					return 0, err
				}
				if term == opElse {
					if term, err = execWasmBlock(b, r, st.clone(), resKind, false); err != nil {
						return 0, err
					}
					if term != opEnd {
						return 0, fmt.Errorf("dead else terminated by 0x%x", term)
					}
				}
				continue
			}
			condVal, err := st.pop(i32)
			if err != nil {
				return 0, err
			}
			cond := b.i32ToBool(condVal.expr)
			thenSt := st.clone()
			thenSt.pathCond = b.freshBool(fmt.Sprintf("(and %s %s)", st.pathCond, cond))
			elseSt := st.clone()
			elseSt.pathCond = b.freshBool(fmt.Sprintf("(and %s (not %s))", st.pathCond, cond))

			term, err := execWasmBlock(b, r, thenSt, resKind, true)
			if err != nil {
				return 0, err
			}
			if term == opElse {
				term, err = execWasmBlock(b, r, elseSt, resKind, false)
				if err != nil {
					return 0, err
				}
				if term != opEnd {
					return 0, fmt.Errorf("else terminated by 0x%x", term)
				}
			}
			if err := mergeWasmStates(b, st, cond, thenSt, elseSt); err != nil {
				return 0, err
			}

		case opUnreachable:
			if st.dead {
				continue
			}
			wasAlive := st.alive(b)
			isFault := b.freshBool(fmt.Sprintf("(= %s %s)", st.gCode, bv32(trapFault)))
			isStop := b.freshBool(fmt.Sprintf("(= %s %s)", st.gCode, bv32(trapStop)))
			st.faulted = b.freshBool(fmt.Sprintf("(or %s (and %s %s))", st.faulted, wasAlive, isFault))
			st.unexpected = b.freshBool(fmt.Sprintf("(or %s (and %s (not (or %s %s))))", st.unexpected, wasAlive, isFault, isStop))
			st.dead = true

		case opReturn:
			if st.dead {
				continue
			}
			rv, err := st.pop(resKind)
			if err != nil {
				return 0, fmt.Errorf("return pop: %w", err)
			}
			wasAlive := st.alive(b)
			st.retVal = b.freshVal(resKind, fmt.Sprintf("(ite %s %s %s)", wasAlive, rv.expr, st.retVal.expr))
			st.returned = b.freshBool(fmt.Sprintf("(or %s %s)", st.returned, wasAlive))
			st.dead = true

		case opCall:
			idx, err := r.uvarint()
			if err != nil {
				return 0, err
			}
			if st.dead {
				continue
			}
			// Host function 0 is poll() -> i32; under normal non-cancelled execution it returns 0.
			if idx == 0 && len(hostFuncs) > 0 && hostFuncs[0].name == "poll" {
				st.push(wasmVal{kind: i32, expr: bv32Zero})
				continue
			}
			return 0, fmt.Errorf("unsupported wasm call target %d in straight-line verifier", idx)

		case opSelect:
			if st.dead {
				continue
			}
			cVal, err := st.pop(i32)
			if err != nil {
				return 0, err
			}
			v2, err := st.pop(0)
			if err != nil {
				return 0, err
			}
			v1, err := st.pop(v2.kind)
			if err != nil {
				return 0, err
			}
			cond := b.i32ToBool(cVal.expr)
			st.push(b.freshVal(v1.kind, fmt.Sprintf("(ite %s %s %s)", cond, v1.expr, v2.expr)))

		case 0x20: // local.get
			idx, err := r.uvarint()
			if err != nil {
				return 0, err
			}
			if st.dead {
				continue
			}
			if int(idx) >= len(st.locals) {
				return 0, fmt.Errorf("local.get %d out of range (%d)", idx, len(st.locals))
			}
			st.push(st.locals[idx])

		case 0x21: // local.set
			idx, err := r.uvarint()
			if err != nil {
				return 0, err
			}
			if st.dead {
				continue
			}
			if int(idx) >= len(st.locals) {
				return 0, fmt.Errorf("local.set %d out of range (%d)", idx, len(st.locals))
			}
			v, err := st.pop(st.locals[idx].kind)
			if err != nil {
				return 0, err
			}
			st.locals[idx] = v

		case 0x22: // local.tee
			idx, err := r.uvarint()
			if err != nil {
				return 0, err
			}
			if st.dead {
				continue
			}
			if int(idx) >= len(st.locals) {
				return 0, fmt.Errorf("local.tee %d out of range (%d)", idx, len(st.locals))
			}
			v, err := st.pop(st.locals[idx].kind)
			if err != nil {
				return 0, err
			}
			st.locals[idx] = v
			st.push(v)

		case 0x23: // global.get
			idx, err := r.uvarint()
			if err != nil {
				return 0, err
			}
			if st.dead {
				continue
			}
			switch int(idx) {
			case gCode:
				st.push(wasmVal{kind: i32, expr: st.gCode})
			case gSite:
				st.push(wasmVal{kind: i32, expr: st.gSite})
			case gTick:
				st.push(wasmVal{kind: i64, expr: st.gTick})
			default:
				return 0, fmt.Errorf("unsupported global.get %d", idx)
			}

		case 0x24: // global.set
			idx, err := r.uvarint()
			if err != nil {
				return 0, err
			}
			if st.dead {
				continue
			}
			switch int(idx) {
			case gCode:
				v, err := st.pop(i32)
				if err != nil {
					return 0, err
				}
				st.gCode = v.expr
			case gSite:
				v, err := st.pop(i32)
				if err != nil {
					return 0, err
				}
				st.gSite = v.expr
			case gTick:
				v, err := st.pop(i64)
				if err != nil {
					return 0, err
				}
				st.gTick = v.expr
			default:
				return 0, fmt.Errorf("unsupported global.set %d", idx)
			}

		case 0x41: // i32.const
			n, err := r.sleb64()
			if err != nil {
				return 0, err
			}
			if !st.dead {
				st.push(wasmVal{kind: i32, expr: bv32(int32(n))})
			}

		case 0x42: // i64.const
			n, err := r.sleb64()
			if err != nil {
				return 0, err
			}
			if !st.dead {
				st.push(wasmVal{kind: i64, expr: bv64(n)})
			}

		default:
			if err := execWasmNumericOp(b, st, op); err != nil {
				return 0, fmt.Errorf("at offset %d: %w", r.pos-1, err)
			}
		}
	}
}

func execWasmNumericOp(b *smtBuilder, st *wasmState, op byte) error {
	if st.dead {
		// Validate that the opcode is a known 0-immediate numeric instruction.
		switch op {
		case opI32Eqz, opI32Eq, opI32Ne, opI64Eqz,
			opI64Eq, 0x52, opI64LtS, opI64GtS, 0x57, opI64GeS,
			opI64Add, opI64Sub, opI64Mul, opI64DivS,
			opI64And, 0x84, opI64Xor, opI64Shl, opI64ShrS, opI64ShrU:
			return nil
		default:
			return fmt.Errorf("unsupported wasm opcode 0x%02x", op)
		}
	}
	switch op {
	case opI32Eqz:
		v, err := st.pop(i32)
		if err != nil {
			return err
		}
		st.push(wasmVal{kind: i32, expr: b.boolToI32(fmt.Sprintf("(= %s %s)", v.expr, bv32Zero))})
	case opI32Eq:
		lhs, rhs, err := st.pop2(i32)
		if err != nil {
			return err
		}
		st.push(wasmVal{kind: i32, expr: b.boolToI32(fmt.Sprintf("(= %s %s)", lhs.expr, rhs.expr))})
	case opI32Ne:
		lhs, rhs, err := st.pop2(i32)
		if err != nil {
			return err
		}
		st.push(wasmVal{kind: i32, expr: b.boolToI32(fmt.Sprintf("(not (= %s %s))", lhs.expr, rhs.expr))})
	case opI64Eqz:
		v, err := st.pop(i64)
		if err != nil {
			return err
		}
		st.push(wasmVal{kind: i32, expr: b.boolToI32(fmt.Sprintf("(= %s %s)", v.expr, bv64Zero))})
	case opI64Eq, 0x52, opI64LtS, opI64GtS, 0x57, opI64GeS:
		lhs, rhs, err := st.pop2(i64)
		if err != nil {
			return err
		}
		var cmp string
		switch op {
		case opI64Eq:
			cmp = fmt.Sprintf("(= %s %s)", lhs.expr, rhs.expr)
		case 0x52: // i64.ne
			cmp = fmt.Sprintf("(not (= %s %s))", lhs.expr, rhs.expr)
		case opI64LtS:
			cmp = fmt.Sprintf("(bvslt %s %s)", lhs.expr, rhs.expr)
		case opI64GtS:
			cmp = fmt.Sprintf("(bvsgt %s %s)", lhs.expr, rhs.expr)
		case 0x57: // i64.le_s
			cmp = fmt.Sprintf("(bvsle %s %s)", lhs.expr, rhs.expr)
		case opI64GeS:
			cmp = fmt.Sprintf("(bvsge %s %s)", lhs.expr, rhs.expr)
		}
		st.push(wasmVal{kind: i32, expr: b.boolToI32(cmp)})
	case opI64Mul:
		lhs, rhs, err := st.pop2(i64)
		if err != nil {
			return err
		}
		st.push(wasmVal{kind: i64, expr: b.bvMul(lhs.expr, rhs.expr)})
	case opI64Add, opI64Sub, opI64And, 0x84, opI64Xor:
		lhs, rhs, err := st.pop2(i64)
		if err != nil {
			return err
		}
		var smtOp string
		switch op {
		case opI64Add:
			smtOp = "bvadd"
		case opI64Sub:
			smtOp = "bvsub"
		case opI64And:
			smtOp = "bvand"
		case 0x84: // i64.or
			smtOp = "bvor"
		case opI64Xor:
			smtOp = "bvxor"
		}
		st.push(wasmVal{kind: i64, expr: b.freshBV64(fmt.Sprintf("(%s %s %s)", smtOp, lhs.expr, rhs.expr))})
	case opI64DivS:
		lhs, rhs, err := st.pop2(i64)
		if err != nil {
			return err
		}
		// WebAssembly i64.div_s traps on division by zero or MinInt64 / -1.
		traps := b.freshBool(fmt.Sprintf("(or (= %s %s) (and (= %s %s) (= %s %s)))",
			rhs.expr, bv64Zero, lhs.expr, bv64Min, rhs.expr, bv64Neg1))
		wasAlive := st.alive(b)
		st.unexpected = b.freshBool(fmt.Sprintf("(or %s (and %s %s))", st.unexpected, wasAlive, traps))
		st.push(wasmVal{kind: i64, expr: b.bvSDiv(lhs.expr, rhs.expr)})
	case opI64Shl, opI64ShrS, opI64ShrU:
		lhs, rhs, err := st.pop2(i64)
		if err != nil {
			return err
		}
		// WebAssembly shift instructions mask the shift count with 0x3f (mod 64).
		masked := b.freshBV64(fmt.Sprintf("(bvand %s %s)", rhs.expr, bv64Mask))
		var smtOp string
		switch op {
		case opI64Shl:
			smtOp = "bvshl"
		case opI64ShrS:
			smtOp = "bvashr"
		case opI64ShrU:
			smtOp = "bvlshr"
		}
		st.push(wasmVal{kind: i64, expr: b.bvShift(smtOp, lhs.expr, masked)})
	default:
		return fmt.Errorf("unsupported wasm opcode 0x%02x", op)
	}
	return nil
}

func mergeWasmStates(b *smtBuilder, dst *wasmState, cond string, thenSt, elseSt *wasmState) error {
	mergeBool := func(tExpr, eExpr string) string {
		if tExpr == eExpr {
			return tExpr
		}
		return b.freshBool(fmt.Sprintf("(ite %s %s %s)", cond, tExpr, eExpr))
	}
	mergeVal := func(tVal, eVal wasmVal) (wasmVal, error) {
		if tVal.kind != eVal.kind {
			return wasmVal{}, fmt.Errorf("branch merge type mismatch: 0x%x vs 0x%x", tVal.kind, eVal.kind)
		}
		if tVal.expr == eVal.expr {
			return tVal, nil
		}
		return b.freshVal(tVal.kind, fmt.Sprintf("(ite %s %s %s)", cond, tVal.expr, eVal.expr)), nil
	}

	dst.faulted = mergeBool(thenSt.faulted, elseSt.faulted)
	dst.unexpected = mergeBool(thenSt.unexpected, elseSt.unexpected)
	dst.returned = mergeBool(thenSt.returned, elseSt.returned)
	var err error
	if dst.retVal, err = mergeVal(thenSt.retVal, elseSt.retVal); err != nil {
		return err
	}

	switch {
	case thenSt.dead && elseSt.dead:
		dst.dead = true
	case thenSt.dead:
		dst.dead = false
		dst.pathCond = elseSt.pathCond
		dst.locals = elseSt.locals
		dst.gCode, dst.gSite, dst.gTick = elseSt.gCode, elseSt.gSite, elseSt.gTick
		dst.stack = elseSt.stack
	case elseSt.dead:
		dst.dead = false
		dst.pathCond = thenSt.pathCond
		dst.locals = thenSt.locals
		dst.gCode, dst.gSite, dst.gTick = thenSt.gCode, thenSt.gSite, thenSt.gTick
		dst.stack = thenSt.stack
	default:
		dst.dead = false
		for i := range dst.locals {
			if dst.locals[i], err = mergeVal(thenSt.locals[i], elseSt.locals[i]); err != nil {
				return err
			}
		}
		if thenSt.gCode != elseSt.gCode {
			dst.gCode = b.freshBV32(fmt.Sprintf("(ite %s %s %s)", cond, thenSt.gCode, elseSt.gCode))
		} else {
			dst.gCode = thenSt.gCode
		}
		if thenSt.gSite != elseSt.gSite {
			dst.gSite = b.freshBV32(fmt.Sprintf("(ite %s %s %s)", cond, thenSt.gSite, elseSt.gSite))
		} else {
			dst.gSite = thenSt.gSite
		}
		if thenSt.gTick != elseSt.gTick {
			dst.gTick = b.freshBV64(fmt.Sprintf("(ite %s %s %s)", cond, thenSt.gTick, elseSt.gTick))
		} else {
			dst.gTick = thenSt.gTick
		}
		if len(thenSt.stack) != len(elseSt.stack) {
			return fmt.Errorf("branch stack depth mismatch: %d vs %d", len(thenSt.stack), len(elseSt.stack))
		}
		dst.stack = make([]wasmVal, len(thenSt.stack))
		for i := range thenSt.stack {
			if dst.stack[i], err = mergeVal(thenSt.stack[i], elseSt.stack[i]); err != nil {
				return err
			}
		}
	}
	return nil
}

func (b *smtBuilder) string() string {
	return strings.Join(b.lines, "\n") + "\n"
}
