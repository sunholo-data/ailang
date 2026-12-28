package lower

import "github.com/sunholo-data/ailang/internal/gen/stmt"

// binaryIntOperatorBuiltins matches exact registry names after operator and
// explicit builtin calls have both resolved to a $builtin global.
var binaryIntOperatorBuiltins = map[string]stmt.BinOpKind{
	"bitwiseAnd_Int":        stmt.OpBitAnd,
	"bitwiseXor_Int":        stmt.OpBitXor,
	"bitwiseOr_Int":         stmt.OpBitOr,
	"shiftLeft_Int":         stmt.OpShl,
	"shiftRight_Int":        stmt.OpShr,
	"shiftRightLogical_Int": stmt.OpUshr,
	"mod_Int":               stmt.OpMod,
	"div_Int":               stmt.OpDiv, // in a forall, which has no dictionaries
}

func lowerIntOperatorBuiltin(name string, args []stmt.Expr) stmt.Expr {
	switch len(args) {
	case 1:
		if name == "bitwiseNot_Int" {
			return stmt.UnOp{Op: stmt.OpBitNot, Operand: args[0]}
		}
	case 2:
		if op, ok := binaryIntOperatorBuiltins[name]; ok {
			return stmt.BinOp{Op: op, Left: args[0], Right: args[1]}
		}
	}
	return nil
}
