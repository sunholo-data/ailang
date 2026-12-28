package compiler

import (
	"fmt"
	"math"
	"slices"

	"github.com/sunholo-data/ailang/internal/bytecode"
	"github.com/sunholo-data/ailang/internal/gen/stmt"
)

// compileCall lowers a function call.
//
// Calling convention (matches the Phase 2B VM):
//   - Allocate a contiguous block: [callee, arg0, arg1, ..., argN-1]
//   - For top-level functions referenced by name: emit OpClosure into the
//     callee slot to materialize a closure value pointing at the prototype.
//   - For first-class function values (a VarRef to a parameter or let-bound
//     variable holding a function): MOVE the closure value into the callee slot.
//   - Emit each argument expression directly into its target slot via
//     compileExprIntoSlot.
//   - Emit OpCall callee, B=arity, C=1 (one result; the callee slot becomes
//     the result register on return).
func (fc *funcCompiler) compileCall(e stmt.Call) (uint8, error) {
	arity := len(e.Args)

	// Resolve the callee. Two cases:
	//   1. Top-level function reference (VarRef name matches funcIdx, and not
	//      a local). Emit OpClosure for it. Also handle GlobalRef.
	//   2. First-class value (VarRef to a local/param, Lambda, etc.). Emit a
	//      MOVE from its source register into the callee slot.
	calleeKind, calleeName, err := fc.classifyCallee(e.Func)
	if err != nil {
		return 0, err
	}

	// Allocate the contiguous frame: callee + args.
	base, err := fc.regs.allocContig(arity + 1)
	if err != nil {
		return 0, err
	}

	// Materialize callee into base.
	direct, isDirect, err := fc.directCallee(calleeKind, calleeName, arity)
	if err != nil {
		return 0, err
	}
	if !isDirect {
		if err := fc.materializeCallee(base, calleeKind, calleeName, e.Func); err != nil {
			return 0, err
		}
	}

	// Materialize args into base+1, base+2, ...
	for i, arg := range e.Args {
		if err := fc.compileExprIntoSlot(arg, base+uint8(i+1)); err != nil {
			return 0, err
		}
	}

	// CALL: A=base, B=arity, C=1 (single result lands back in `base`).
	fc.callSite(e.Name, e.Redact)
	if isDirect {
		fc.emit(bytecode.EncodeABC(bytecode.OpCallDirect, base, uint8(arity), direct))
	} else {
		fc.emit(bytecode.EncodeABC(bytecode.OpCall, base, uint8(arity), 1))
	}

	// Free arg registers; the result occupies `base` and stays live.
	if arity > 0 {
		fc.regs.freeContig(base+1, arity)
	}
	return base, nil
}

// calleeKind classifies how to materialize a call's function expression.
type calleeKind int

const (
	calleeTopLevel calleeKind = iota // emit OpClosure with NestedProtos[idx]
	calleeValue                      // emit MOVE from a register
	calleeRec                        // rebuild a letrec member's closure (letrec.go)
)

// classifyCallee inspects the Call.Func expression and decides whether the
// callee is a top-level prototype reference or a first-class value.
//
// Canonical-name resolution:
//   - Local variable shadows always take precedence (handles `apply(f, x)`
//     where f is a parameter holding a closure).
//   - Bare VarRef (lowered from an intra-module core.Var) is looked up
//     under the current function's module: canonical(currentModule, name).
//     Fall back to bare `name` for single-module programs where
//     currentModule is empty.
//   - GlobalRef (lowered from a cross-module core.VarGlobal) is looked up
//     under its explicit module: canonical(ex.Module, ex.Name).
//
// All of these keys must match what compiler.go Phase 1 registered.
func (fc *funcCompiler) classifyCallee(e stmt.Expr) (calleeKind, string, error) {
	switch ex := e.(type) {
	case stmt.VarRef:
		// Local variable shadows take precedence — `apply(f, x)` where f is
		// a parameter must NOT resolve to a top-level function of the same name.
		if _, ok := fc.locals.lookup(ex.Name); ok {
			return calleeValue, ex.Name, nil
		}
		// A member of the enclosing local letrec group is the next scope
		// out. It must win over a top-level function of the same name
		// (M-VM-COVERAGE G1b).
		if _, ok := fc.recMember(ex.Name); ok {
			return calleeRec, ex.Name, nil
		}
		// Try the current module first so intra-module calls in a
		// multi-module image hit the right prototype even when another
		// module has a function of the same bare name.
		canonical := canonicalFuncName(fc.currentModule, ex.Name)
		if _, ok := fc.funcIdx[canonical]; ok {
			return fc.topLevelCallee(canonical)
		}
		// Fall back to the bare name for single-module programs and for
		// top-level helpers that were registered without a module prefix.
		if _, ok := fc.funcIdx[ex.Name]; ok {
			return fc.topLevelCallee(ex.Name)
		}
		// Last: the implicit prelude, which every binding above shadows.
		if key, ok, err := fc.preludeFunc(ex.Name); err != nil || ok {
			return calleeTopLevel, key, err
		}
		return 0, "", fmt.Errorf("compiler: call to unbound name %q", ex.Name)
	case stmt.GlobalRef:
		if ex.Module == "$builtin" {
			key, err := fc.builtinFunc(ex.Name)
			if err != nil {
				return 0, "", err
			}
			return calleeTopLevel, key, nil
		}
		canonical := canonicalFuncName(ex.Module, ex.Name)
		if _, ok := fc.funcIdx[canonical]; ok {
			return fc.topLevelCallee(canonical)
		}
		// Some same-package GlobalRefs may have been registered with a
		// bare name (e.g. when lower pass omits Module). Try that too.
		if _, ok := fc.funcIdx[ex.Name]; ok {
			return fc.topLevelCallee(ex.Name)
		}
		return 0, "", fmt.Errorf("compiler: call to unknown global %q", canonical)
	}
	// Lambda or other expressions: evaluate as a value.
	return calleeValue, "", nil
}

// topLevelCallee classifies a call to top-level binding key. Calling a value
// binding (`let f = compose(g, h)`, then `f(x)`) calls the function it holds,
// so its value is computed first, like any first-class callee.
func (fc *funcCompiler) topLevelCallee(key string) (calleeKind, string, error) {
	if fc.isValueDecl(key) {
		return calleeValue, key, nil
	}
	return calleeTopLevel, key, nil
}

// directCallee returns the nested-prototype index for CALL_DIRECT when the
// callee is a top-level function called with exactly the arguments it takes.
// Every other call goes through a closure value (M-VM-OPERAND-FORMS).
func (fc *funcCompiler) directCallee(kind calleeKind, name string, arity int) (uint8, bool, error) {
	if kind != calleeTopLevel {
		return 0, false, nil
	}
	protoIdx := fc.funcIdx[name]
	if proto := fc.img.Prototypes[protoIdx]; int(proto.NumParams) != arity || proto.NumCaptures != 0 {
		return 0, false, nil
	}
	idx, err := fc.lookupNestedProto(protoIdx)
	if err != nil || idx > math.MaxUint8 {
		return 0, false, err
	}
	return uint8(idx), true, nil
}

// materializeCallee writes the function value into the callee slot of a
// pre-allocated call frame.
func (fc *funcCompiler) materializeCallee(slot uint8, kind calleeKind, name string, raw stmt.Expr) error {
	if kind == calleeRec {
		idx, _ := fc.recMember(name)
		return fc.emitRecClosure(slot, idx)
	}
	if kind == calleeTopLevel {
		// Look up (or register) the prototype index in the current function's
		// NestedProtos table. The same top-level function may appear multiple
		// times in the same body, so dedupe.
		nestedIdx, err := fc.lookupNestedProto(fc.funcIdx[name])
		if err != nil {
			return err
		}
		fc.emit(bytecode.EncodeABx(bytecode.OpClosure, slot, nestedIdx))
		// OpClosure with NumCaptures=0 (true for top-level functions) consumes
		// no following pseudo-MOVEs, so this is a complete instruction.
		return nil
	}
	// First-class value: evaluate the expression and copy into slot.
	src, err := fc.compileExpr(raw)
	if err != nil {
		return err
	}
	if src != slot {
		fc.emit(bytecode.EncodeABC(bytecode.OpMove, slot, src, 0))
	}
	if !fc.isPinned(src) && src != slot {
		fc.regs.freeTemp(src)
	}
	return nil
}

// lookupNestedProto returns the index of imageProtoIdx in the current function's
// NestedProtos table, appending if necessary. Returns the local index suitable
// for an OpClosure Bx field.
func (fc *funcCompiler) lookupNestedProto(imageProtoIdx int) (uint16, error) {
	idx := fc.nestedProto(imageProtoIdx)
	if idx > math.MaxUint16 {
		return 0, limitErrorf("nested proto table overflow")
	}
	return uint16(idx), nil
}

// nestedProto is lookupNestedProto for an operand of any size.
func (fc *funcCompiler) nestedProto(imageProtoIdx int) int {
	if fc.edges != nil {
		fc.edges[imageProtoIdx] = true
	}
	if i := slices.Index(fc.proto.NestedProtos, imageProtoIdx); i >= 0 {
		return i
	}
	fc.proto.NestedProtos = append(fc.proto.NestedProtos, imageProtoIdx)
	return len(fc.proto.NestedProtos) - 1
}

// compileExprIntoSlot evaluates e and ensures the result lands in dst. If
// the natural register for the result is already dst (rare), no copy is
// emitted; otherwise an OpMove copies the value.
func (fc *funcCompiler) compileExprIntoSlot(e stmt.Expr, dst uint8) error {
	var src uint8
	var err error
	if b, ok := e.(stmt.BinOp); ok {
		src, err = fc.compileBinOpInto(b, &dst)
	} else {
		src, err = fc.compileExpr(e)
	}
	if err != nil {
		return err
	}
	if src != dst {
		fc.emit(bytecode.EncodeABC(bytecode.OpMove, dst, src, 0))
	}
	if !fc.isPinned(src) && src != dst {
		fc.regs.freeTemp(src)
	}
	return nil
}

// --- Tail call detection ----------------------------------------------------
//
// A ReturnStmt whose Value is a Call to a known top-level function is lowered
// as OpTailCall, which reuses the current frame instead of pushing a new one.
// Tail call eligibility is conservative:
//   - The call's callee must be a known top-level function (calleeTopLevel),
//     since the VM's TAIL_CALL semantics expect a closure value as A.
//   - First-class function values (calleeValue) also work because the VM
//     reads R[A] as a closure regardless.

// compileReturnExpr lowers an expression in tail position. The result is
// guaranteed to leave the function via OpReturn or OpTailCall — no instruction
// after this point in the current control-flow path will execute.
//
// Tail-recursive cases:
//   - Call         → emit OpTailCall
//   - IfExpr       → recursively compile each branch in tail position
//   - everything else → compile as a value and emit OpReturn
//
// A function that declares a frame (proto.Frame: @limit/@min, Rand mode,
// Net scope, ensures) never emits OpTailCall: its frame must stay pushed for the
// callee's whole extent, as on the evaluator, which never replaces a moded
// frame (eval_apply.go). Its tail calls are an ordinary CALL + RETURN. So are
// those of a top-level value.
func (fc *funcCompiler) compileReturnExpr(e stmt.Expr) error {
	switch ex := e.(type) {
	case stmt.Call:
		if !fc.tailCalls() {
			break
		}
		_, err := fc.compileTailReturn(ex)
		return err
	case stmt.IfExpr:
		// Tail-position if: each branch returns directly. We do NOT need a
		// jump-over-else because both branches terminate the function.
		condReg, err := fc.compileExpr(ex.Cond)
		if err != nil {
			return err
		}
		condIsTemp := !fc.isPinned(condReg)
		jumpToElse := fc.emitJumpPlaceholder(bytecode.OpJumpIfFalse, condReg)
		if condIsTemp {
			fc.regs.freeTemp(condReg)
		}
		// Then branch in tail position.
		if err := fc.compileReturnExpr(ex.Then); err != nil {
			return err
		}
		fc.patchJump(jumpToElse)
		// Else branch in tail position.
		return fc.compileReturnExpr(ex.Else)
	}
	r, err := fc.compileExpr(e)
	if err != nil {
		return err
	}
	fc.emit(bytecode.EncodeABC(bytecode.OpReturn, r, 0, 0))
	// Control never falls through a RETURN, so its value register is free for
	// the code that follows (the next arm of a tail if/else-if chain). Keeping
	// it leaked one register per arm and fragmented the frame until a wide
	// record rebuild could not find a contiguous block (#1736).
	if !fc.isPinned(r) {
		fc.regs.freeTemp(r)
	}
	return nil
}

// tailCalls reports whether a call may take the place of the function's frame.
func (fc *funcCompiler) tailCalls() bool { return fc.proto.Frame.Replaceable() && !fc.value }

func (fc *funcCompiler) compileTailReturn(call stmt.Call) (bool, error) {
	arity := len(call.Args)
	calleeKind, calleeName, err := fc.classifyCallee(call.Func)
	if err != nil {
		return false, err
	}
	base, err := fc.regs.allocContig(arity + 1)
	if err != nil {
		return false, err
	}
	direct, isDirect, err := fc.directCallee(calleeKind, calleeName, arity)
	if err != nil {
		return false, err
	}
	if !isDirect {
		if err := fc.materializeCallee(base, calleeKind, calleeName, call.Func); err != nil {
			return false, err
		}
	}
	for i, arg := range call.Args {
		if err := fc.compileExprIntoSlot(arg, base+uint8(i+1)); err != nil {
			return false, err
		}
	}
	// TAIL_CALL: A=base, B=arity. The VM reuses the current frame.
	fc.callSite(call.Name, call.Redact)
	if isDirect {
		fc.emit(bytecode.EncodeABC(bytecode.OpTailCallDirect, base, uint8(arity), direct))
	} else {
		fc.emit(bytecode.EncodeABC(bytecode.OpTailCall, base, uint8(arity), 0))
	}
	// Note: no register cleanup — the frame is gone after this instruction.
	return true, nil
}
