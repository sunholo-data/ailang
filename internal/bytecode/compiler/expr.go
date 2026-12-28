package compiler

import (
	"fmt"
	"math"

	"github.com/sunholo-data/ailang/internal/bytecode"
	"github.com/sunholo-data/ailang/internal/gen/stmt"
)

// compileExpr lowers an expression and returns the register holding its value.
//
// The contract is: the returned register holds the result, and the caller is
// responsible for freeing it (via regs.freeTemp) when done — UNLESS the result
// is a pinned local (a VarRef to a parameter or named binding), in which case
// the register must NOT be freed. Callers detect this by checking whether the
// expression is a VarRef; the helper compileExprToFresh always returns a
// freshly-allocated, freeable register by emitting an OpMove if needed.
func (fc *funcCompiler) compileExpr(e stmt.Expr) (uint8, error) {
	switch e := e.(type) {
	case stmt.LitInt:
		return fc.compileLitInt(e)
	case stmt.LitFloat:
		return fc.compileLitFloat(e)
	case stmt.LitBool:
		return fc.compileLitBool(e)
	case stmt.LitString:
		return fc.compileLitString(e)
	case stmt.LitUnit:
		return fc.compileLitUnit()
	case stmt.VarRef:
		return fc.compileVarRef(e)
	case stmt.BinOp:
		return fc.compileBinOp(e)
	case stmt.UnOp:
		return fc.compileUnOp(e)
	case stmt.IfExpr:
		return fc.compileIfExpr(e)
	case stmt.Call:
		return fc.compileCall(e)
	case stmt.Lambda:
		return fc.compileLambda(e)
	case stmt.ListLit:
		return fc.compileListLit(e)
	case stmt.ArrayLit:
		// #[a, b] is fromList([a, b]): the list path already splits long
		// literals, and fromList packs all-float arrays as the evaluator does.
		return fc.compileBuiltinCall(stmt.BuiltinCall{
			Name: "__array_from_list",
			Args: []stmt.Expr{stmt.ListLit(e)},
		})
	case stmt.TupleLit:
		return fc.compileTupleLit(e)
	case stmt.Cons:
		return fc.compileCons(e)
	case stmt.RecordLit:
		return fc.compileRecordLit(e)
	case stmt.RecordUpdate:
		return fc.compileRecordUpdate(e)
	case stmt.FieldAccess:
		return fc.compileFieldAccess(e)
	case stmt.ADTConstructor:
		return fc.compileADTConstructor(e)
	case stmt.BuiltinCall:
		return fc.compileBuiltinCall(e)
	case stmt.ADTTagEq:
		return fc.compileADTTagEq(e)
	case stmt.GlobalRef:
		// A bare GlobalRef is a first-class function reference. Materialize
		// it as a closure value in a fresh register.
		key, err := fc.globalKey(e)
		if err != nil {
			return 0, err
		}
		return fc.compileTopLevelRef(key)
	}
	return 0, fmt.Errorf("compiler: unsupported expression %T", e)
}

// globalKey returns the funcIdx key of the binding a GlobalRef names.
func (fc *funcCompiler) globalKey(e stmt.GlobalRef) (string, error) {
	if e.Module == "$builtin" {
		return fc.builtinFunc(e.Name)
	}
	key := canonicalFuncName(e.Module, e.Name)
	if fc.hasFunc(key) {
		return key, nil
	}
	// Fall back to bare name for compatibility with programs that
	// registered prototypes without module prefixes.
	if fc.hasFunc(e.Name) {
		return e.Name, nil
	}
	return "", fmt.Errorf("compiler: unknown global %q", key)
}

// compileExprToFresh lowers an expression and guarantees the returned register
// is freshly allocated (and therefore safe to free). If the expression yields
// a pinned local, an OpMove is emitted to copy it into a temp.
func (fc *funcCompiler) compileExprToFresh(e stmt.Expr) (uint8, error) {
	if vr, ok := e.(stmt.VarRef); ok {
		src, ok := fc.locals.lookup(vr.Name)
		if !ok {
			// Not a local: a letrec member, a top-level function or a
			// prelude function. compileVarRef materialises each of those
			// into a fresh temp already, and errors on an unbound name.
			return fc.compileVarRef(vr)
		}
		dst, err := fc.regs.allocTemp()
		if err != nil {
			return 0, err
		}
		fc.emit(bytecode.EncodeABC(bytecode.OpMove, dst, src, 0))
		return dst, nil
	}
	return fc.compileExpr(e)
}

// isPinned reports whether r is a parameter or named local. Pinned registers
// must not be passed to regs.freeTemp.
func (fc *funcCompiler) isPinned(r uint8) bool {
	for _, frame := range fc.locals.frames {
		for _, reg := range frame.names {
			if reg == r {
				return true
			}
		}
	}
	return false
}

// --- Literal lowering -------------------------------------------------------

func (fc *funcCompiler) compileLitInt(e stmt.LitInt) (uint8, error) {
	idx, err := fc.addLocalConst(bytecode.NewInt(e.Value))
	if err != nil {
		return 0, err
	}
	dst, err := fc.regs.allocTemp()
	if err != nil {
		return 0, err
	}
	fc.emit(bytecode.EncodeABx(bytecode.OpLoadConst, dst, idx))
	return dst, nil
}

func (fc *funcCompiler) compileLitFloat(e stmt.LitFloat) (uint8, error) {
	idx, err := fc.addLocalConst(bytecode.NewFloat(e.Value))
	if err != nil {
		return 0, err
	}
	dst, err := fc.regs.allocTemp()
	if err != nil {
		return 0, err
	}
	fc.emit(bytecode.EncodeABx(bytecode.OpLoadConst, dst, idx))
	return dst, nil
}

func (fc *funcCompiler) compileLitBool(e stmt.LitBool) (uint8, error) {
	idx, err := fc.addLocalConst(bytecode.NewBool(e.Value))
	if err != nil {
		return 0, err
	}
	dst, err := fc.regs.allocTemp()
	if err != nil {
		return 0, err
	}
	fc.emit(bytecode.EncodeABx(bytecode.OpLoadConst, dst, idx))
	return dst, nil
}

func (fc *funcCompiler) compileLitString(e stmt.LitString) (uint8, error) {
	idx, err := fc.addLocalConst(bytecode.NewString(e.Value))
	if err != nil {
		return 0, err
	}
	dst, err := fc.regs.allocTemp()
	if err != nil {
		return 0, err
	}
	fc.emit(bytecode.EncodeABx(bytecode.OpLoadConst, dst, idx))
	return dst, nil
}

func (fc *funcCompiler) compileLitUnit() (uint8, error) {
	dst, err := fc.regs.allocTemp()
	if err != nil {
		return 0, err
	}
	fc.emit(bytecode.EncodeABC(bytecode.OpLoadNil, dst, 0, 0))
	return dst, nil
}

// --- VarRef -----------------------------------------------------------------

func (fc *funcCompiler) compileVarRef(e stmt.VarRef) (uint8, error) {
	if r, ok := fc.locals.lookup(e.Name); ok {
		return r, nil
	}
	// A letrec group member used as a value (letrec.go); it shadows any
	// top-level function of the same name.
	if idx, ok := fc.recMember(e.Name); ok {
		dst, err := fc.regs.allocTemp()
		if err != nil {
			return 0, err
		}
		return dst, fc.emitRecClosure(dst, idx)
	}
	// Fall back to a top-level function reference: materialize the closure.
	key, err := fc.outerKey(e.Name)
	if err != nil {
		return 0, err
	}
	return fc.compileTopLevelRef(key)
}

// outerKey returns the funcIdx key of the top-level binding that name, which
// is not a local, refers to.
func (fc *funcCompiler) outerKey(name string) (string, error) {
	// Try the current module first (multi-module image), then the bare
	// name (single-module or cross-module helper registered bare).
	if key := canonicalFuncName(fc.currentModule, name); fc.hasFunc(key) {
		return key, nil
	}
	if fc.hasFunc(name) {
		return name, nil
	}
	// The implicit prelude (prelude.go), shadowed by everything above.
	key, found, err := fc.preludeFunc(name)
	if err == nil && !found {
		err = fmt.Errorf("compiler: unbound variable %q", name)
	}
	return key, err
}

func (fc *funcCompiler) hasFunc(key string) bool {
	_, ok := fc.funcIdx[key]
	return ok
}

// isValueDecl reports whether funcIdx key names a top-level value binding
// (stmt.FuncDecl.Value), lowered as a nullary function.
func (fc *funcCompiler) isValueDecl(key string) bool {
	idx, ok := fc.funcIdx[key]
	return ok && fc.img.Prototypes[idx].Value
}

// compileTopLevelRef materialises a reference to a top-level binding, used
// as a value, into a fresh register. A function becomes a closure. A value
// binding (`let base = 40 + 1`) is LOADED, so the reference yields its value
// and not the nullary function that computes it: reading it as a closure was
// G3 (`arith ADD: type mismatch Closure vs Int`). Module-level bindings carry
// no effects, so the VM computes the initialiser once and keeps the value, as
// the evaluator does.
func (fc *funcCompiler) compileTopLevelRef(key string) (uint8, error) {
	dst, err := fc.regs.allocTemp()
	if err != nil {
		return 0, err
	}
	nestedIdx, err := fc.lookupNestedProto(fc.funcIdx[key])
	if err != nil {
		return 0, err
	}
	op := bytecode.OpClosure
	if fc.isValueDecl(key) {
		op = bytecode.OpLoadValue
	}
	fc.emit(bytecode.EncodeABx(op, dst, nestedIdx))
	return dst, nil
}

// --- BinOp / UnOp (M1: arithmetic only) -------------------------------------

func (fc *funcCompiler) compileBinOp(e stmt.BinOp) (uint8, error) {
	return fc.compileBinOpInto(e, nil)
}

// resultReg returns *dst, or a new temp when dst is nil.
func (fc *funcCompiler) resultReg(dst *uint8) (uint8, error) {
	if dst != nil {
		return *dst, nil
	}
	return fc.regs.allocTemp()
}

// compileBinOpInto writes an arithmetic, bitwise or comparison result to *dst,
// or to a new temp when dst is nil. Short-circuit and string operators choose
// their own register, so callers with a target must check the returned one.
func (fc *funcCompiler) compileBinOpInto(e stmt.BinOp, dst *uint8) (uint8, error) {
	// Short-circuit operators are control flow, not BinOp opcodes.
	if e.Op == stmt.OpAnd || e.Op == stmt.OpOr {
		return fc.compileShortCircuit(e)
	}
	// Flatten string concatenation chains into a single accumulator register
	// so nested OpConcat / _concat_String trees use O(1) temps (#2315).
	if e.Op == stmt.OpConcat {
		return fc.compileStringConcatChain(e)
	}
	// Comparisons may need operand swapping (Gt/Gte) or NOT wrapping (Neq).
	if isCmpOp(e.Op) {
		return fc.compileCmp(e, dst)
	}

	op, ok := simpleBinOpcode(e.Op)
	if !ok {
		return 0, fmt.Errorf("compiler: unsupported BinOp %v", e.Op)
	}
	if immOp, imm, ok := immediateForm(e); ok {
		return fc.emitImmediate(immOp, e.Left, imm, dst, e.Pos)
	}

	lhs, err := fc.compileExpr(e.Left)
	if err != nil {
		return 0, err
	}
	rhs, err := fc.compileExpr(e.Right)
	if err != nil {
		return 0, err
	}

	// Free operand temps before allocating the result so the dest can reuse
	// one of their slots — keeps register pressure tight on long expressions.
	lhsTemp := !fc.isPinned(lhs)
	rhsTemp := !fc.isPinned(rhs)
	if rhsTemp {
		fc.regs.freeTemp(rhs)
	}
	if lhsTemp {
		fc.regs.freeTemp(lhs)
	}

	out, err := fc.resultReg(dst)
	if err != nil {
		return 0, err
	}
	fc.markDiv(e.Pos)
	fc.emit(bytecode.EncodeABC(op, out, lhs, rhs))
	return out, nil
}

// compileCmp lowers comparison operators using only OpEq, OpLt, OpLe.
//
//	Eq  → OpEq(a, b)
//	Neq → NOT(OpEq(a, b))
//	Lt  → OpLt(a, b)
//	Lte → OpLe(a, b)
//	Gt  → OpLt(b, a)        (operand swap)
//	Gte → OpLe(b, a)        (operand swap)
func (fc *funcCompiler) compileCmp(e stmt.BinOp, dst *uint8) (uint8, error) {
	if immOp, imm, ok := immediateForm(e); ok {
		out, err := fc.emitImmediate(immOp, e.Left, imm, dst, "")
		if err == nil && e.Op == stmt.OpNeq {
			fc.emit(bytecode.EncodeABC(bytecode.OpNot, out, out, 0))
		}
		return out, err
	}
	left, right := e.Left, e.Right
	op, swap := cmpOpcode(e.Op)
	if swap {
		left, right = right, left
	}

	lhs, err := fc.compileExpr(left)
	if err != nil {
		return 0, err
	}
	rhs, err := fc.compileExpr(right)
	if err != nil {
		return 0, err
	}
	if !fc.isPinned(rhs) {
		fc.regs.freeTemp(rhs)
	}
	if !fc.isPinned(lhs) {
		fc.regs.freeTemp(lhs)
	}
	out, err := fc.resultReg(dst)
	if err != nil {
		return 0, err
	}
	fc.emit(bytecode.EncodeABC(op, out, lhs, rhs))
	if e.Op == stmt.OpNeq {
		fc.emit(bytecode.EncodeABC(bytecode.OpNot, out, out, 0))
	}
	return out, nil
}

// cmpOpcode returns the instruction for comparison k, and whether its operands
// are swapped. OpNeq is the negation of what it returns.
func cmpOpcode(k stmt.BinOpKind) (op bytecode.OpCode, swap bool) {
	switch k {
	case stmt.OpLt, stmt.OpGt:
		return bytecode.OpLt, k == stmt.OpGt
	case stmt.OpLte, stmt.OpGte:
		return bytecode.OpLe, k == stmt.OpGte
	}
	return bytecode.OpEq, false
}

// immediateForm returns the constant-operand opcode for e when its right side
// is an integer literal that fits in a signed byte (M-VM-OPERAND-FORMS).
func immediateForm(e stmt.BinOp) (bytecode.OpCode, uint8, bool) {
	lit, ok := e.Right.(stmt.LitInt)
	if !ok || lit.Value < math.MinInt8 || lit.Value > math.MaxInt8 {
		return 0, 0, false
	}
	op, ok := immediateOpcodes[e.Op]
	return op, uint8(int8(lit.Value)), ok
}

var immediateOpcodes = map[stmt.BinOpKind]bytecode.OpCode{
	stmt.OpAdd: bytecode.OpAddI, stmt.OpSub: bytecode.OpSubI, stmt.OpMul: bytecode.OpMulI,
	stmt.OpDiv: bytecode.OpDivI, stmt.OpMod: bytecode.OpModI,
	stmt.OpBitAnd: bytecode.OpBandI, stmt.OpShl: bytecode.OpShlI, stmt.OpShr: bytecode.OpShrI,
	stmt.OpEq: bytecode.OpEqI, stmt.OpNeq: bytecode.OpEqI, // NEQ adds a NOT
	stmt.OpLt: bytecode.OpLtI, stmt.OpLte: bytecode.OpLeI, stmt.OpGt: bytecode.OpGtI, stmt.OpGte: bytecode.OpGeI,
}

// emitImmediate compiles left and emits op with constant operand imm.
func (fc *funcCompiler) emitImmediate(op bytecode.OpCode, left stmt.Expr, imm uint8, dst *uint8, pos string) (uint8, error) {
	lhs, err := fc.compileExpr(left)
	if err != nil {
		return 0, err
	}
	if !fc.isPinned(lhs) {
		fc.regs.freeTemp(lhs)
	}
	out, err := fc.resultReg(dst)
	if err != nil {
		return 0, err
	}
	fc.markDiv(pos)
	fc.emit(bytecode.EncodeABC(op, out, lhs, imm))
	return out, nil
}

func isCmpOp(k stmt.BinOpKind) bool {
	switch k {
	case stmt.OpEq, stmt.OpNeq, stmt.OpLt, stmt.OpLte, stmt.OpGt, stmt.OpGte:
		return true
	}
	return false
}

// simpleBinOpcode maps a Statement IR BinOpKind to a single-instruction
// bytecode opcode (arithmetic, integer bitwise, and string concat). Comparisons, short-circuit
// logic, and any kind requiring multi-instruction lowering are NOT handled
// here — those have dedicated paths.
func simpleBinOpcode(k stmt.BinOpKind) (bytecode.OpCode, bool) {
	switch k {
	case stmt.OpAdd:
		return bytecode.OpAdd, true
	case stmt.OpSub:
		return bytecode.OpSub, true
	case stmt.OpMul:
		return bytecode.OpMul, true
	case stmt.OpDiv:
		return bytecode.OpDiv, true
	case stmt.OpMod:
		return bytecode.OpMod, true
	case stmt.OpBitAnd:
		return bytecode.OpBand, true
	case stmt.OpBitXor:
		return bytecode.OpBxor, true
	case stmt.OpBitOr:
		return bytecode.OpBor, true
	case stmt.OpShl:
		return bytecode.OpShl, true
	case stmt.OpShr:
		return bytecode.OpShr, true
	case stmt.OpUshr:
		return bytecode.OpUshr, true
	case stmt.OpConcat:
		return bytecode.OpConcat, true
	}
	return 0, false
}

func unOpcode(k stmt.UnOpKind) (bytecode.OpCode, error) {
	switch k {
	case stmt.OpNeg:
		return bytecode.OpNeg, nil
	case stmt.OpNot:
		return bytecode.OpNot, nil
	case stmt.OpBitNot:
		return bytecode.OpBnot, nil
	}
	return 0, fmt.Errorf("compiler: unsupported UnOp %v", k)
}

func (fc *funcCompiler) compileUnOp(e stmt.UnOp) (uint8, error) {
	op, err := unOpcode(e.Op)
	if err != nil {
		return 0, err
	}
	src, err := fc.compileExpr(e.Operand)
	if err != nil {
		return 0, err
	}
	if !fc.isPinned(src) {
		fc.regs.freeTemp(src)
	}
	dst, err := fc.regs.allocTemp()
	if err != nil {
		return 0, err
	}
	fc.emit(bytecode.EncodeABC(op, dst, src, 0))
	return dst, nil
}

// isStringConcatExpr reports whether e is a binary string concatenation
// (stmt.OpConcat or a 2-arg _concat_String builtin call) and returns its
// left and right operands.
func isStringConcatExpr(e stmt.Expr) (stmt.Expr, stmt.Expr, bool) {
	switch x := e.(type) {
	case stmt.BinOp:
		if x.Op == stmt.OpConcat {
			return x.Left, x.Right, true
		}
	case stmt.BuiltinCall:
		if x.Name == "_concat_String" && len(x.Args) == 2 {
			return x.Args[0], x.Args[1], true
		}
	}
	return nil, nil, false
}

// flattenStringConcat collects all leaves of a nested OpConcat /
// _concat_String tree in strictly left-to-right evaluation order.
func flattenStringConcat(e stmt.Expr, out *[]stmt.Expr) {
	if l, r, ok := isStringConcatExpr(e); ok {
		flattenStringConcat(l, out)
		flattenStringConcat(r, out)
		return
	}
	*out = append(*out, e)
}

// compileStringConcatChain compiles a (possibly deeply nested, left- or
// right-associated) string concatenation tree into a single accumulator
// register using OpConcat in O(1) temporary registers (#2315).
func (fc *funcCompiler) compileStringConcatChain(e stmt.Expr) (uint8, error) {
	var parts []stmt.Expr
	flattenStringConcat(e, &parts)

	lhs, err := fc.compileExpr(parts[0])
	if err != nil {
		return 0, err
	}
	rhs, err := fc.compileExpr(parts[1])
	if err != nil {
		return 0, err
	}
	if !fc.isPinned(rhs) {
		fc.regs.freeTemp(rhs)
	}
	if !fc.isPinned(lhs) {
		fc.regs.freeTemp(lhs)
	}
	acc, err := fc.regs.allocTemp()
	if err != nil {
		return 0, err
	}
	fc.emit(bytecode.EncodeABC(bytecode.OpConcat, acc, lhs, rhs))

	for _, p := range parts[2:] {
		next, err := fc.compileExpr(p)
		if err != nil {
			return 0, err
		}
		fc.emit(bytecode.EncodeABC(bytecode.OpConcat, acc, acc, next))
		if !fc.isPinned(next) {
			fc.regs.freeTemp(next)
		}
	}
	return acc, nil
}
