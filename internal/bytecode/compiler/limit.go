package compiler

import (
	"errors"
	"fmt"
	"math"

	"github.com/sunholo-data/ailang/internal/bytecode"
	"github.com/sunholo-data/ailang/internal/gen/stmt"
)

// Limits of the ordinary instruction form, and what happens at them.
//
// A function that needs more registers, operands or jump distance than an
// instruction can name fails with a limitError. compileDecl then compiles it
// again in the wide form (wide.go), which has no such limits. Only that function
// changes form: its callers and the functions inside it keep the fast one.

// maxDirect is the most arguments an ordinary call passes, and the most
// parameters and captures together that arrive in registers. A call needs the
// callee and the arguments side by side in 255 registers; the rest is room for
// the wide form's own.
const maxDirect = 250

// maxRegs is the most registers a prototype can have: NumRegs has 8 bits.
const maxRegs = math.MaxUint8

// limitError says that a function does not fit the ordinary form.
type limitError struct {
	msg string
	fn  int // the function's number (funcCompiler.number), set by compileBody
}

func (e *limitError) Error() string { return e.msg }

func limitErrorf(format string, args ...any) error {
	return &limitError{msg: fmt.Sprintf(format, args...), fn: -1}
}

// setArity records that proto takes n arguments (bytecode.FuncPrototype.Arity).
func setArity(proto *bytecode.FuncPrototype, n int) {
	if n > maxDirect {
		proto.WideParams = n
	} else {
		proto.NumParams = uint8(n)
	}
}

// packsCaptures reports whether a function gets its captures in one tuple. The
// function and whoever makes its closure must agree, so it depends on nothing
// but the two counts. A function that does is in the wide form, and so is every
// function that makes its closure.
func packsCaptures(params, captures int) bool {
	return captures > 0 && params+captures > maxDirect
}

// setSignature records how many parameters and captures proto has, and reports
// whether the captures arrive packed.
func setSignature(proto *bytecode.FuncPrototype, params, captures int) (packed bool) {
	setArity(proto, params)
	packed = packsCaptures(params, captures)
	if packed {
		proto.NumCaptures = 1
	} else {
		proto.NumCaptures = uint8(captures)
	}
	return packed
}

// compileBody compiles a function into fc.proto, which starts with its
// parameters and then its captures. It is the one place that chooses between
// the ordinary and the wide form.
func (fc *funcCompiler) compileBody(params []stmt.Param, captures []string, body []stmt.Stmt, ret stmt.Expr) error {
	packed := setSignature(fc.proto, len(params), len(captures))
	var err error
	if packed || len(params) > maxDirect || fc.wideFns[fc.number] {
		err = fc.compileWideBody(params, captures, packed, body, ret)
	} else {
		err = fc.compileOrdinaryBody(params, captures, body, ret)
	}
	if err == nil && fc.regs.high > maxRegs {
		err = limitErrorf("register allocator: function exceeds %d registers", maxRegs)
	}
	if err == nil && fc.farJump {
		err = limitErrorf("a jump is longer than %d instructions", math.MaxInt16)
	}
	var limit *limitError
	if errors.As(err, &limit) && limit.fn < 0 {
		limit.fn = fc.number
	}
	fc.proto.NumRegs = fc.regs.highWater()
	return err
}

func (fc *funcCompiler) compileOrdinaryBody(params []stmt.Param, captures []string, body []stmt.Stmt, ret stmt.Expr) error {
	// Parameters occupy r0..r(N-1), pinned for the function's lifetime.
	for _, p := range params {
		r, err := fc.regs.allocPinned()
		if err != nil {
			return err
		}
		fc.locals.bind(p.Name, r)
	}
	// Captures follow; the VM writes them there on entry.
	for _, name := range captures {
		r, err := fc.regs.allocPinned()
		if err != nil {
			return err
		}
		fc.locals.bind(name, r)
		if fc.recGroup != nil {
			// Rebuilding a member closure reads the capture REGISTERS, not the
			// names: a body-local `let` may shadow a captured name.
			fc.recCapRegs = append(fc.recCapRegs, r)
		}
	}

	body, ret = inlineBodyCtorTemps(body, ret)
	ret, err := fc.compileStmtsWithRet(body, ret)
	if err != nil {
		return err
	}
	// The Statement IR convention is that every function has a Return
	// expression, nil only when every path through the body returns.
	if ret != nil {
		return fc.compileReturnExpr(ret)
	}
	r, err := fc.regs.allocTemp()
	if err != nil {
		return err
	}
	fc.emit(bytecode.EncodeABC(bytecode.OpLoadNil, r, 0, 0))
	fc.emit(bytecode.EncodeABC(bytecode.OpReturn, r, 0, 0))
	return nil
}
