package compiler

import (
	"github.com/sunholo-data/ailang/internal/bytecode"
	"github.com/sunholo-data/ailang/internal/gen/stmt"
)

// A recursive value that is not a function literal, such as
// `letrec f = twice(\n. ... f(n - 1) ...)`, has no closure to rebuild the way
// letrec.go does. The lowering (lower/rec_value.go) gives it a cell: reads of
// the name inside its own definition read the cell, which is filled when the
// definition has been computed. A read before that is RT_REC_001, as on the
// evaluator.
//
// cellOps are the names the lowering uses. They are operations of the compiler,
// not built-ins: no program can write one.
var cellOps = map[string]bytecode.WideKind{
	stmt.CellNew: bytecode.WideCellNew,
	stmt.CellGet: bytecode.WideCellGet,
	stmt.CellSet: bytecode.WideCellSet,
}

// compileCellOp compiles a cell operation in the ordinary form. CellSet yields
// the value it stores.
func (fc *funcCompiler) compileCellOp(kind bytecode.WideKind, args []stmt.Expr) (uint8, error) {
	var cell uint8
	var err error
	if len(args) > 0 {
		if cell, err = fc.compileExpr(args[0]); err != nil {
			return 0, err
		}
	}
	var out uint8
	if kind == bytecode.WideCellSet {
		out, err = fc.compileExprToFresh(args[1])
	} else {
		out, err = fc.regs.allocTemp()
	}
	if err != nil {
		return 0, err
	}
	fc.wideOp(kind, out, cell)
	if len(args) > 0 && !fc.isPinned(cell) {
		fc.regs.freeTemp(cell)
	}
	return out, nil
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
