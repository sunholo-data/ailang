package compiler

import (
	"fmt"
	"math"
	"strings"
	"unicode"

	"github.com/sunholo-data/ailang/internal/bytecode"
	"github.com/sunholo-data/ailang/internal/gen/stmt"
)

// BuiltinTable is the native OpBuiltinCall name table, shared with the VM
// through internal/bytecode (see bytecode.BuiltinNames).
var BuiltinTable = bytecode.BuiltinNames

// AdaptedBuiltinTable is the adapted extension of the index space (#1447).
var AdaptedBuiltinTable = bytecode.AdaptedBuiltinNames

// builtinIndex maps a builtin's IR name to its OpBuiltinCall/OpBuiltinCallExt
// index: native BuiltinTable entries first, then AdaptedBuiltinTable (#1447).
// OpBuiltinCall addresses 0..255; OpBuiltinCallExt addresses 256..511.
var builtinIndex = func() map[string]uint16 {
	total := len(BuiltinTable) + len(AdaptedBuiltinTable)
	if total > 512 {
		panic(fmt.Sprintf("bytecode compiler: %d native+adapted builtins exceed the 512-entry OpBuiltinCall/Ext index space", total))
	}
	m := make(map[string]uint16, total)
	for i, name := range BuiltinTable {
		m[name] = uint16(i)
	}
	for i, name := range AdaptedBuiltinTable {
		m[name] = uint16(len(BuiltinTable) + i)
	}
	return m
}()

// HOFBuiltinTable is the OpBuiltinCallHOF name table (bytecode.HOFBuiltinNames).
var HOFBuiltinTable = bytecode.HOFBuiltinNames

var hofBuiltinIndex = func() map[string]uint8 {
	m := make(map[string]uint8, len(HOFBuiltinTable))
	for i, name := range HOFBuiltinTable {
		m[name] = uint8(i)
	}
	return m
}()

var effectBuiltinIndex = func() map[string]uint8 {
	m := make(map[string]uint8, len(bytecode.EffectBuiltinNames))
	for i, name := range bytecode.EffectBuiltinNames {
		m[name] = uint8(i)
	}
	return m
}()

// isLowerPassDictFallback reports whether name has the shape that the
// lower pass uses when it FAILS to resolve a dictionary method. Two
// patterns:
//
//   - `_dict_<method>` — produced by lowerDictApp when the dict is a
//     polymorphic *core.Var (DictAbs param) that wasn't monomorphized.
//   - `_<Class>_<Type>_<method>` (e.g., `_Fractional_Float_mul`) — produced
//     by the lowerDictMethod fall-through when the (className, method)
//     pair has no concrete BinOp/UnOp lowering. We detect this by the
//     leading `_` followed by an UPPERCASE letter, which never occurs
//     in legitimate pure builtins (`_show`, `_len`, `_list_*`,
//     `_concat_String`).
//
// These names indicate a *lower-pass bug*, not a missing runtime feature.
// Emitting `OpBuiltinTrap` for them would defer the failure to runtime
// and mask the regression. We make them a compile error instead.
func isLowerPassDictFallback(name string) bool {
	if strings.HasPrefix(name, "_dict_") {
		return true
	}
	if len(name) >= 2 && name[0] == '_' && unicode.IsUpper(rune(name[1])) {
		return true
	}
	return false
}

// compileBuiltinCall lowers a stmt.BuiltinCall into either OpBuiltinCall
// (for builtins listed in BuiltinTable) or OpBuiltinTrap (for any other
// effectful/unsupported builtin — these will be wired through the
// evaluator in Phase 2E).
func (fc *funcCompiler) compileBuiltinCall(e stmt.BuiltinCall) (uint8, error) {
	// Flatten nested _concat_String / OpConcat chains into a single
	// accumulator register using OpConcat so N-part string interpolation
	// or concat trees use O(1) temporary registers instead of O(N) (#2315).
	if e.Name == "_concat_String" && len(e.Args) == 2 {
		return fc.compileStringConcatChain(e)
	}
	if op, n, ok := listForm(e); ok {
		return fc.emitImmediate(op, e.Args[0], n, nil, "")
	}
	if cell, ok := cellOps[e.Name]; ok {
		return fc.compileCellOp(cell, e.Args)
	}
	op, idx, err := builtinOp(e.Name)
	if err != nil {
		return 0, err
	}
	n := len(e.Args)
	if n > 255 {
		return 0, limitErrorf("builtin %s has %d args, exceeds 255", e.Name, n)
	}

	// Allocate dst followed by n contiguous arg registers (matches OpMakeADT
	// layout: VM reads args from R[A+1..A+C]).
	block, err := fc.regs.allocContig(n + 1)
	if err != nil {
		return 0, err
	}
	dst := block
	for i, arg := range e.Args {
		if err := fc.compileExprIntoSlot(arg, dst+uint8(i+1)); err != nil {
			return 0, err
		}
	}
	if n > 0 {
		fc.regs.freeContig(dst+1, n)
	}
	fc.builtinSite(op, e.Redact)
	fc.emit(bytecode.EncodeABC(op, dst, idx, uint8(n)))
	return dst, nil
}

// builtinOp returns the call instruction for a built-in and its operand B, or
// why the VM cannot call it.
func builtinOp(name string) (bytecode.OpCode, uint8, error) {
	if idx, isPure := builtinIndex[name]; isPure {
		if idx < 256 {
			return bytecode.OpBuiltinCall, uint8(idx), nil
		}
		return bytecode.OpBuiltinCallExt, uint8(idx - 256), nil
	}
	if isLowerPassDictFallback(name) {
		return 0, 0, fmt.Errorf(
			"compiler: builtin %q is a lower-pass dict-resolution fallback, "+
				"not a real builtin. This indicates that internal/gen/lower "+
				"failed to resolve a typeclass method to a concrete operation. "+
				"Add a branch to lowerDictMethod (or fix the upstream class "+
				"resolution) instead of expecting this to trap at runtime",
			name)
	}
	// A HOF builtin takes closure arguments.
	if idx, ok := hofBuiltinIndex[name]; ok {
		return bytecode.OpBuiltinCallHOF, idx, nil
	}
	if idx, ok := effectBuiltinIndex[name]; ok {
		return bytecode.OpEffectCall, idx, nil
	}
	// A pure registry builtin that is neither native nor adapted: say so, with
	// the reason, instead of calling it effectful (#1447).
	if spec, ok := bytecode.PureBuiltinSpec(name); ok {
		return 0, 0, fmt.Errorf("compiler: pure builtin %q has no VM implementation (%s)", name, bytecode.AdaptReason(spec.Type()))
	}
	// Effectful / not-yet-wired builtins cannot be executed by the VM. Returning
	// a compile error here causes the enclosing proto to be tagged EvalOnly by
	// compiler.go Phase 2, which in turn causes the bridge to dispatch the whole
	// function through the evaluator at call time. That is the correct behavior
	// until M-BYTECODE-2E wires effectful builtins natively into the VM.
	return 0, 0, fmt.Errorf("compiler: effectful builtin %q not yet wired (Phase 2E)", name)
}

// listForm returns the instruction for a builtin call that list patterns lower
// to, when its position is a constant that fits in a byte.
func listForm(e stmt.BuiltinCall) (op bytecode.OpCode, n uint8, ok bool) {
	switch {
	case e.Name == "_len" && len(e.Args) == 1:
		return bytecode.OpListLen, 0, true
	case e.Name == "_list_get" && len(e.Args) == 2:
		op = bytecode.OpListGet
	case e.Name == "_list_tail" && len(e.Args) == 2:
		op = bytecode.OpListTail
	default:
		return 0, 0, false
	}
	lit, isLit := e.Args[1].(stmt.LitInt)
	if !isLit || lit.Value < 0 || lit.Value > math.MaxUint8 {
		return 0, 0, false
	}
	return op, uint8(lit.Value), true
}
