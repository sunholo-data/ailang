package compiler

import (
	"fmt"
	"math"

	"github.com/sunholo-data/ailang/internal/bytecode"
	"github.com/sunholo-data/ailang/internal/gen/stmt"
)

// The wide form of a function (M-VM-SINGLE-ENGINE, phase 1): code for a function
// that does not fit the ordinary form (limit.go).
//
// Parameters, captures and variables live in slots (bytecode/wide.go), as many
// as the function needs. Every expression leaves its value in register 1; what
// has to wait while another expression is computed waits in a slot. Nothing is
// optimised: such functions are rare, large and mostly run once.
//
// The rules of the language are the ordinary form's: names resolve through the
// same functions, operands are evaluated in the same order, and the same
// built-ins and instructions do the work.

// Registers of the wide form. Register 0 holds the slots.
const (
	wideOut   = 1 // the value of the expression just compiled
	wideRight = 2 // a second operand, and the first argument of a call
	wideThird = 3
)

// wideState is what the compiler knows about a function in the wide form.
type wideState struct {
	scopes   []map[string]int // variable -> slot, innermost last
	next     int              // the first slot not in use
	high     int              // slots needed in all
	captures int              // the slot of the first capture
}

func (w *wideState) lookup(name string) (int, bool) {
	for i := len(w.scopes) - 1; i >= 0; i-- {
		if slot, ok := w.scopes[i][name]; ok {
			return slot, true
		}
	}
	return 0, false
}

// alloc takes n consecutive slots. They are given back by resetting next.
func (w *wideState) alloc(n int) int {
	base := w.next
	w.next += n
	w.high = max(w.high, w.next)
	return base
}

func (w *wideState) bind(name string) int {
	slot := w.alloc(1)
	w.scopes[len(w.scopes)-1][name] = slot
	return slot
}

// compileWideBody is the wide form's compileOrdinaryBody.
func (fc *funcCompiler) compileWideBody(params []stmt.Param, captures []string, packed bool, body []stmt.Stmt, ret stmt.Expr) error {
	w := &wideState{scopes: []map[string]int{{}}}
	fc.wide = w
	for _, p := range params {
		w.bind(p.Name)
	}
	w.captures = w.next
	for _, name := range captures {
		w.bind(name)
	}
	// What the caller passes in registers, and one argument tuple.
	fc.wideRegs(max(wideThird+1, int(fc.proto.NumParams)+int(fc.proto.NumCaptures)+1))

	packedCaptures := uint8(0)
	if packed {
		packedCaptures = 1
	}
	fc.wideOp(bytecode.WideFrame, packedCaptures, 0, 0)
	if err := fc.wideStmts(body); err != nil {
		return err
	}
	if ret != nil {
		if err := fc.wideReturn(ret); err != nil {
			return err
		}
	}
	// Reached only when a body without a result falls off its end.
	fc.emit(bytecode.EncodeABC(bytecode.OpLoadNil, wideOut, 0, 0))
	fc.emit(bytecode.EncodeABC(bytecode.OpReturn, wideOut, 0, 0))
	copy(fc.proto.Instructions, bytecode.EncodeWide(bytecode.WideFrame, packedCaptures, 0, w.high))
	return nil
}

// wideRegs makes room for n registers.
func (fc *funcCompiler) wideRegs(n int) { fc.regs.high = max(fc.regs.high, uint16(n)) }

// --- Instructions -----------------------------------------------------------

func (fc *funcCompiler) wideOp(kind bytecode.WideKind, a, c uint8, operands ...int) {
	for _, inst := range bytecode.EncodeWide(kind, a, c, operands...) {
		fc.emit(inst)
	}
}

func (fc *funcCompiler) loadSlot(reg uint8, slot int) {
	if slot <= math.MaxUint16 {
		fc.emit(bytecode.EncodeABx(bytecode.OpSlotLoad, reg, uint16(slot)))
	} else {
		fc.wideOp(bytecode.WideLoad, reg, 0, slot)
	}
}

func (fc *funcCompiler) storeSlot(slot int, reg uint8) {
	if slot <= math.MaxUint16 {
		fc.emit(bytecode.EncodeABx(bytecode.OpSlotStore, reg, uint16(slot)))
	} else {
		fc.wideOp(bytecode.WideStore, reg, 0, slot)
	}
}

func (fc *funcCompiler) loadConst(reg uint8, v bytecode.Value) {
	if idx := fc.localConst(v); idx <= math.MaxUint16 {
		fc.emit(bytecode.EncodeABx(bytecode.OpLoadConst, reg, uint16(idx)))
	} else {
		fc.wideOp(bytecode.WideConst, reg, 0, idx)
	}
}

func (fc *funcCompiler) loadField(dst, src uint8, idx int) {
	if idx <= math.MaxUint8 {
		fc.emit(bytecode.EncodeABC(bytecode.OpGetField, dst, src, uint8(idx)))
	} else {
		fc.wideOp(bytecode.WideField, dst, src, idx)
	}
}

// wideJump emits a jump to be aimed by landJump. A jump on a condition is an
// ordinary one over the far jump.
func (fc *funcCompiler) wideJump() int {
	at := len(fc.proto.Instructions)
	fc.wideOp(bytecode.WideJump, 0, 0, 0)
	return at
}

func (fc *funcCompiler) wideJumpIfFalse(reg uint8) int {
	fc.emit(bytecode.EncodeASBx(bytecode.OpJumpIfFalse, reg, 1))
	skip := fc.emitJumpPlaceholder(bytecode.OpJump, 0)
	at := fc.wideJump()
	fc.patchJump(skip)
	return at
}

// landJump aims the jump at index at to the next instruction.
func (fc *funcCompiler) landJump(at int) {
	target := len(fc.proto.Instructions)
	copy(fc.proto.Instructions[at:], bytecode.EncodeWide(bytecode.WideJump, 0, 0, target))
}

// --- Statements -------------------------------------------------------------

// wideBlock compiles statements in a scope of their own, after bind, which may
// be nil, has declared what the scope starts with.
func (fc *funcCompiler) wideBlock(stmts []stmt.Stmt, bind func()) error {
	w := fc.wide
	next := w.next
	w.scopes = append(w.scopes, map[string]int{})
	if bind != nil {
		bind()
	}
	err := fc.wideStmts(stmts)
	w.scopes = w.scopes[:len(w.scopes)-1]
	w.next = next
	return err
}

func (fc *funcCompiler) wideStmts(stmts []stmt.Stmt) error {
	for i := 0; i < len(stmts); i++ {
		d, ok := stmts[i].(stmt.VarDecl)
		if !ok || len(d.RecGroup) == 0 {
			if err := fc.wideStmt(stmts[i]); err != nil {
				return err
			}
			continue
		}
		group, err := recGroupAt(stmts, i)
		if err != nil {
			return err
		}
		if err := fc.wideRecGroup(group); err != nil {
			return err
		}
		i += len(group) - 1
	}
	return nil
}

func (fc *funcCompiler) wideStmt(s stmt.Stmt) error {
	prevLine := fc.currentLine
	if l := stmtLine(s); l > 0 {
		fc.currentLine = l
	}
	defer func() { fc.currentLine = prevLine }()

	switch s := s.(type) {
	case stmt.VarDecl:
		if err := fc.wideExpr(s.Value); err != nil {
			return err
		}
		fc.storeSlot(fc.wide.bind(s.Name), wideOut)
		return nil
	case stmt.AssignStmt:
		slot, ok := fc.wide.lookup(s.Name)
		if !ok {
			return fmt.Errorf("compiler: assignment to unbound variable %q", s.Name)
		}
		if err := fc.wideExpr(s.Value); err != nil {
			return err
		}
		fc.storeSlot(slot, wideOut)
		return nil
	case stmt.ReturnStmt:
		return fc.wideReturn(s.Value)
	case stmt.ExprStmt:
		return fc.wideExpr(s.Value)
	case stmt.IfStmt:
		return fc.wideBranches(s.Cond,
			func() error { return fc.wideBlock(s.Then, nil) },
			func() error { return fc.wideBlock(s.Else, nil) })
	case stmt.SwitchStmt:
		return fc.wideSwitch(s)
	case stmt.MatchFail:
		if err := fc.wideExpr(s.Scrutinee); err != nil {
			return err
		}
		fc.wideOp(bytecode.WideMatchFail, wideOut, 0, fc.localConst(matchPosition(s)))
		return nil
	}
	return fmt.Errorf("compiler: unsupported statement %T", s)
}

// wideBranches compiles cond and then one of two continuations.
func (fc *funcCompiler) wideBranches(cond stmt.Expr, then, otherwise func() error) error {
	if err := fc.wideExpr(cond); err != nil {
		return err
	}
	toElse := fc.wideJumpIfFalse(wideOut)
	if err := then(); err != nil {
		return err
	}
	toEnd := fc.wideJump()
	fc.landJump(toElse)
	if err := otherwise(); err != nil {
		return err
	}
	fc.landJump(toEnd)
	return nil
}

func (fc *funcCompiler) wideSwitch(s stmt.SwitchStmt) error {
	info, err := fc.adtInfo(s.ADTModule, s.ADTName, "switch")
	if err != nil {
		return err
	}
	w := fc.wide
	next := w.next
	defer func() { w.next = next }()
	if err := fc.wideExpr(s.Scrutinee); err != nil {
		return err
	}
	scrutinee, tag := w.alloc(1), w.alloc(1)
	fc.storeSlot(scrutinee, wideOut)
	fc.emit(bytecode.EncodeABC(bytecode.OpGetTag, wideOut, wideOut, 0))
	fc.storeSlot(tag, wideOut)

	var toEnd []int
	for _, c := range s.Cases {
		ordinal, ok := info.tagOrdinal[c.Tag]
		if !ok {
			return fmt.Errorf("compiler: unknown tag %s.%s in switch case", adtKey(s.ADTModule, s.ADTName), c.Tag)
		}
		fc.loadSlot(wideOut, tag)
		fc.loadConst(wideRight, bytecode.NewInt(int64(ordinal)))
		fc.emit(bytecode.EncodeABC(bytecode.OpEq, wideOut, wideOut, wideRight))
		toNext := fc.wideJumpIfFalse(wideOut)
		if err := fc.wideBlock(c.Body, func() {
			fc.loadSlot(wideRight, scrutinee)
			for _, b := range c.Bindings {
				fc.loadField(wideOut, wideRight, b.FieldIndex)
				fc.storeSlot(w.bind(b.Name), wideOut)
			}
		}); err != nil {
			return err
		}
		toEnd = append(toEnd, fc.wideJump())
		fc.landJump(toNext)
	}
	if err := fc.wideBlock(s.Default, nil); err != nil {
		return err
	}
	for _, at := range toEnd {
		fc.landJump(at)
	}
	return nil
}

// wideReturn compiles an expression in tail position.
func (fc *funcCompiler) wideReturn(e stmt.Expr) error {
	switch e := e.(type) {
	case stmt.IfExpr:
		return fc.wideBranches(e.Cond,
			func() error { return fc.wideReturn(e.Then) },
			func() error { return fc.wideReturn(e.Else) })
	case stmt.Call:
		// As in compileReturnExpr, a function with a frame keeps it pushed.
		if err := fc.wideCall(e, fc.proto.Frame == nil); err != nil {
			return err
		}
	default:
		if err := fc.wideExpr(e); err != nil {
			return err
		}
	}
	fc.emit(bytecode.EncodeABC(bytecode.OpReturn, wideOut, 0, 0))
	return nil
}

// --- Expressions ------------------------------------------------------------

// simpleInto loads e into reg when that touches no other register, and reports
// whether it did.
func (fc *funcCompiler) simpleInto(reg uint8, e stmt.Expr) bool {
	switch e := e.(type) {
	case stmt.LitInt:
		fc.loadConst(reg, bytecode.NewInt(e.Value))
	case stmt.LitFloat:
		fc.loadConst(reg, bytecode.NewFloat(e.Value))
	case stmt.LitBool:
		fc.loadConst(reg, bytecode.NewBool(e.Value))
	case stmt.LitString:
		fc.loadConst(reg, bytecode.NewString(e.Value))
	case stmt.LitUnit:
		fc.emit(bytecode.EncodeABC(bytecode.OpLoadNil, reg, 0, 0))
	case stmt.VarRef:
		slot, ok := fc.wide.lookup(e.Name)
		if !ok {
			return false
		}
		fc.loadSlot(reg, slot)
	default:
		return false
	}
	return true
}

// widePair leaves left in wideOut and right in wideRight, evaluated in this
// order.
func (fc *funcCompiler) widePair(left, right stmt.Expr) error {
	if err := fc.wideExpr(left); err != nil {
		return err
	}
	return fc.wideSecond(right)
}

// wideSecond evaluates right into wideRight and keeps wideOut.
func (fc *funcCompiler) wideSecond(right stmt.Expr) error {
	if fc.simpleInto(wideRight, right) {
		return nil
	}
	w := fc.wide
	next := w.next
	left := w.alloc(1)
	fc.storeSlot(left, wideOut)
	if err := fc.wideExpr(right); err != nil {
		return err
	}
	fc.emit(bytecode.EncodeABC(bytecode.OpMove, wideRight, wideOut, 0))
	fc.loadSlot(wideOut, left)
	w.next = next
	return nil
}

// wideList evaluates exprs into consecutive new slots and returns the first.
// The caller gives the slots back.
func (fc *funcCompiler) wideList(exprs []stmt.Expr) (int, error) {
	base := fc.wide.alloc(len(exprs))
	for i, e := range exprs {
		if err := fc.wideExpr(e); err != nil {
			return 0, err
		}
		fc.storeSlot(base+i, wideOut)
	}
	return base, nil
}

// wideExpr compiles e into wideOut.
func (fc *funcCompiler) wideExpr(e stmt.Expr) error {
	if fc.simpleInto(wideOut, e) {
		return nil
	}
	w := fc.wide
	next := w.next
	defer func() { w.next = next }()

	switch e := e.(type) {
	case stmt.VarRef:
		if idx, ok := fc.recMember(e.Name); ok {
			fc.wideRecClosure(idx)
			return nil
		}
		key, err := fc.outerKey(e.Name)
		if err != nil {
			return err
		}
		fc.wideTopLevelRef(key)
		return nil
	case stmt.GlobalRef:
		key, err := fc.globalKey(e)
		if err != nil {
			return err
		}
		fc.wideTopLevelRef(key)
		return nil
	case stmt.BinOp:
		return fc.wideBinOp(e)
	case stmt.UnOp:
		return fc.wideUnOp(e)
	case stmt.IfExpr:
		return fc.wideBranches(e.Cond,
			func() error { return fc.wideExpr(e.Then) },
			func() error { return fc.wideExpr(e.Else) })
	case stmt.Call:
		return fc.wideCall(e, false)
	case stmt.Lambda:
		return fc.wideLambda(e)
	case stmt.ListLit:
		base, err := fc.wideList(e.Elems)
		fc.wideOp(bytecode.WideList, wideOut, 0, base, len(e.Elems))
		return err
	case stmt.TupleLit:
		if len(e.Elems) == 0 {
			return fmt.Errorf("compiler: empty tuple literal")
		}
		base, err := fc.wideList(e.Elems)
		fc.wideOp(bytecode.WideTuple, wideOut, 0, base, len(e.Elems))
		return err
	case stmt.ArrayLit:
		return fc.wideBuiltin("__array_from_list", []stmt.Expr{stmt.ListLit(e)})
	case stmt.Cons:
		if err := fc.widePair(e.Head, e.Tail); err != nil {
			return err
		}
		fc.emit(bytecode.EncodeABC(bytecode.OpCons, wideOut, wideOut, wideRight))
		return nil
	case stmt.RecordLit:
		if len(e.Fields) == 0 {
			return fmt.Errorf("compiler: empty record literal")
		}
		return fc.wideFields(bytecode.WideRecord, sortedFields(e.Fields), nil)
	case stmt.RecordUpdate:
		if err := fc.wideExpr(e.Base); err != nil {
			return err
		}
		base := w.alloc(1)
		fc.storeSlot(base, wideOut)
		return fc.wideFields(bytecode.WideUpdate, e.Fields, &base)
	case stmt.FieldAccess:
		return fc.wideFieldAccess(e)
	case stmt.ADTConstructor:
		tag, typeIdx, err := fc.constructorOf(e)
		if err != nil {
			return err
		}
		base, err := fc.wideList(e.Args)
		fc.wideOp(bytecode.WideADT, wideOut, 0, base, len(e.Args), tag, typeIdx)
		return err
	case stmt.ADTTagEq:
		ordinal, err := fc.resolveTagOrdinal(e.TypeModule, e.TypeName, e.Tag)
		if err != nil {
			return err
		}
		if err := fc.wideExpr(e.Value); err != nil {
			return err
		}
		fc.emit(bytecode.EncodeABC(bytecode.OpGetTag, wideOut, wideOut, 0))
		fc.loadConst(wideRight, bytecode.NewInt(int64(ordinal)))
		fc.emit(bytecode.EncodeABC(bytecode.OpEq, wideOut, wideOut, wideRight))
		return nil
	case stmt.BuiltinCall:
		return fc.wideBuiltin(e.Name, e.Args)
	}
	return fmt.Errorf("compiler: unsupported expression %T", e)
}

// wideFields builds a record, or the record in slot base with fields replaced.
func (fc *funcCompiler) wideFields(kind bytecode.WideKind, fields []stmt.FieldInit, base *int) error {
	values := make([]stmt.Expr, len(fields))
	for i, f := range fields {
		values[i] = f.Value
	}
	from, err := fc.wideList(values)
	if err != nil {
		return err
	}
	operands := []int{from, len(fields)}
	for _, f := range fields {
		operands = append(operands, fc.localConst(bytecode.NewString(f.Name)))
	}
	if base != nil {
		fc.loadSlot(wideRight, *base)
	}
	fc.wideOp(kind, wideOut, wideRight, operands...)
	return nil
}

func (fc *funcCompiler) wideFieldAccess(e stmt.FieldAccess) error {
	idx := fc.fieldIndex(e)
	if idx < 0 {
		return fc.wideBuiltin("_record_get", []stmt.Expr{e.Record, stmt.LitString{Value: e.Field}})
	}
	if err := fc.wideExpr(e.Record); err != nil {
		return err
	}
	fc.loadField(wideOut, wideOut, idx)
	return nil
}

func (fc *funcCompiler) wideUnOp(e stmt.UnOp) error {
	op, err := unOpcode(e.Op)
	if err != nil {
		return err
	}
	if err := fc.wideExpr(e.Operand); err != nil {
		return err
	}
	fc.emit(bytecode.EncodeABC(op, wideOut, wideOut, 0))
	return nil
}

func (fc *funcCompiler) wideBinOp(e stmt.BinOp) error {
	switch e.Op {
	case stmt.OpAnd, stmt.OpOr:
		if err := fc.wideExpr(e.Left); err != nil {
			return err
		}
		test := uint8(wideOut)
		if e.Op == stmt.OpOr {
			test = wideRight
			fc.emit(bytecode.EncodeABC(bytecode.OpNot, test, wideOut, 0))
		}
		toEnd := fc.wideJumpIfFalse(test)
		if err := fc.wideExpr(e.Right); err != nil {
			return err
		}
		fc.landJump(toEnd)
		return nil
	case stmt.OpConcat:
		return fc.wideConcat(e)
	}
	if op, imm, ok := immediateForm(e); ok {
		if err := fc.wideExpr(e.Left); err != nil {
			return err
		}
		fc.markDiv(e.Pos)
		fc.emit(bytecode.EncodeABC(op, wideOut, wideOut, imm))
	} else {
		if err := fc.widePair(e.Left, e.Right); err != nil {
			return err
		}
		op, ok := simpleBinOpcode(e.Op)
		left, right := uint8(wideOut), uint8(wideRight)
		if isCmpOp(e.Op) {
			var swap bool
			op, swap = cmpOpcode(e.Op)
			if swap {
				left, right = right, left
			}
		} else if !ok {
			return fmt.Errorf("compiler: unsupported BinOp %v", e.Op)
		}
		fc.markDiv(e.Pos)
		fc.emit(bytecode.EncodeABC(op, wideOut, left, right))
	}
	if e.Op == stmt.OpNeq {
		fc.emit(bytecode.EncodeABC(bytecode.OpNot, wideOut, wideOut, 0))
	}
	return nil
}

// wideConcat joins the strings of a tree of concatenations from left to right.
func (fc *funcCompiler) wideConcat(e stmt.Expr) error {
	var parts []stmt.Expr
	flattenStringConcat(e, &parts)
	if err := fc.wideExpr(parts[0]); err != nil {
		return err
	}
	for _, p := range parts[1:] {
		if err := fc.wideSecond(p); err != nil {
			return err
		}
		fc.emit(bytecode.EncodeABC(bytecode.OpConcat, wideOut, wideOut, wideRight))
	}
	return nil
}

// --- Calls and functions ----------------------------------------------------

// wideArgs evaluates args into the registers from wideRight on, for an
// instruction that counts them.
func (fc *funcCompiler) wideArgs(args []stmt.Expr) error {
	fc.wideRegs(wideRight + len(args))
	base, err := fc.wideList(args)
	if err != nil {
		return err
	}
	for i := range args {
		fc.loadSlot(uint8(wideRight+i), base+i)
	}
	return nil
}

func (fc *funcCompiler) wideBuiltin(name string, args []stmt.Expr) error {
	call := stmt.BuiltinCall{Name: name, Args: args}
	if kind, ok := cellOps[name]; ok {
		return fc.wideCellOp(kind, args)
	}
	if _, _, ok := isStringConcatExpr(call); ok {
		return fc.wideConcat(call)
	}
	if op, n, ok := listForm(call); ok {
		if err := fc.wideExpr(args[0]); err != nil {
			return err
		}
		fc.emit(bytecode.EncodeABC(op, wideOut, wideOut, n))
		return nil
	}
	op, idx, err := builtinOp(name)
	if err != nil {
		return err
	}
	if len(args) > maxDirect {
		return fmt.Errorf("compiler: builtin %s has %d args", name, len(args))
	}
	if err := fc.wideArgs(args); err != nil {
		return err
	}
	fc.emit(bytecode.EncodeABC(op, wideOut, idx, uint8(len(args))))
	return nil
}

func (fc *funcCompiler) wideCellOp(kind bytecode.WideKind, args []stmt.Expr) error {
	cell := uint8(0)
	switch kind {
	case bytecode.WideCellGet:
		cell = wideOut
		if err := fc.wideExpr(args[0]); err != nil {
			return err
		}
	case bytecode.WideCellSet:
		cell = wideRight
		if err := fc.widePair(args[1], args[0]); err != nil {
			return err
		}
	}
	fc.wideOp(kind, wideOut, cell)
	return nil
}

// wideCall compiles a call. A tail call that the VM can make in place does not
// come back; the caller emits a RETURN for the others.
func (fc *funcCompiler) wideCall(e stmt.Call, tail bool) error {
	w := fc.wide
	next := w.next
	defer func() { w.next = next }()

	n := len(e.Args)
	if err := fc.wideExpr(e.Func); err != nil {
		return err
	}
	callee := w.alloc(1)
	fc.storeSlot(callee, wideOut)
	if n > maxDirect {
		base, err := fc.wideList(e.Args)
		if err != nil {
			return err
		}
		fc.loadSlot(wideOut, callee)
		kind := bytecode.WideCall
		if tail {
			kind = bytecode.WideTailCall
		}
		fc.wideOp(kind, wideOut, 0, base, n)
		return nil
	}
	if err := fc.wideArgs(e.Args); err != nil {
		return err
	}
	fc.loadSlot(wideOut, callee)
	if tail {
		fc.emit(bytecode.EncodeABC(bytecode.OpTailCall, wideOut, uint8(n), 0))
	} else {
		fc.emit(bytecode.EncodeABC(bytecode.OpCall, wideOut, uint8(n), 1))
	}
	return nil
}

// wideTopLevelRef is compileTopLevelRef.
func (fc *funcCompiler) wideTopLevelRef(key string) {
	idx := fc.nestedProto(fc.funcIdx[key])
	value := fc.isValueDecl(key)
	switch {
	case idx > math.MaxUint16 && value:
		fc.wideOp(bytecode.WideValue, wideOut, 0, idx)
	case idx > math.MaxUint16:
		fc.wideOp(bytecode.WideClosure, wideOut, 0, 0, 0, idx)
	case value:
		fc.emit(bytecode.EncodeABx(bytecode.OpLoadValue, wideOut, uint16(idx)))
	default:
		fc.emit(bytecode.EncodeABx(bytecode.OpClosure, wideOut, uint16(idx)))
	}
}

// wideClosure makes the closure of a prototype whose n captures are in the
// slots from base on.
func (fc *funcCompiler) wideClosure(imageIdx, base, n int) {
	packed := uint8(0)
	if packsCaptures(fc.img.Prototypes[imageIdx].Arity(), n) {
		packed = 1
	}
	fc.wideOp(bytecode.WideClosure, wideOut, packed, base, n, fc.nestedProto(imageIdx))
}

// wideRecClosure is emitRecClosure.
func (fc *funcCompiler) wideRecClosure(imageIdx int) {
	fc.wideClosure(imageIdx, fc.wide.captures, fc.recCaptures)
}

// wideCaptures copies those of the free variables that this function can supply
// into consecutive new slots, and returns their names and the first slot.
func (fc *funcCompiler) wideCaptures(free []string) (captures []string, base int) {
	w := fc.wide
	for _, name := range free {
		_, local := w.lookup(name)
		_, member := fc.recMember(name)
		if local || member {
			captures = append(captures, name)
		}
	}
	base = w.alloc(len(captures))
	for i, name := range captures {
		if slot, ok := w.lookup(name); ok {
			fc.loadSlot(wideOut, slot)
		} else {
			idx, _ := fc.recMember(name)
			fc.wideRecClosure(idx)
		}
		fc.storeSlot(base+i, wideOut)
	}
	return captures, base
}

func (fc *funcCompiler) wideLambda(lam stmt.Lambda) error {
	captures, base := fc.wideCaptures(freeVarsLambda(lam))
	idx, err := fc.compileLambdaProto(lam, captures)
	if err != nil {
		return err
	}
	fc.wideClosure(idx, base, len(captures))
	return nil
}

func (fc *funcCompiler) wideRecGroup(group []stmt.VarDecl) error {
	prevLine := fc.currentLine
	defer func() { fc.currentLine = prevLine }()
	if group[0].Line > 0 {
		fc.currentLine = group[0].Line
	}
	lams, free, err := recGroupLambdas(group)
	if err != nil {
		return err
	}
	w := fc.wide
	first := w.alloc(len(group))
	next := w.next
	captures, base := fc.wideCaptures(free)
	members, err := fc.compileRecMembers(group, lams, captures)
	if err != nil {
		return err
	}
	for i, d := range group {
		fc.wideClosure(members[d.Name], base, len(captures))
		fc.storeSlot(first+i, wideOut)
	}
	w.next = next
	for i, d := range group {
		w.scopes[len(w.scopes)-1][d.Name] = first + i
	}
	return nil
}
