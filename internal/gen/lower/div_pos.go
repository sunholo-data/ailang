package lower

import (
	"github.com/sunholo-data/ailang/internal/core"
	"github.com/sunholo-data/ailang/internal/gen/stmt"
)

// withDivPos gives a lowered / or % the source position of the Core node it
// came from. It is the position the evaluator puts in RT001 for that node
// (eval.attachDivZeroPos), so both engines name the same place.
func withDivPos(lowered stmt.Expr, from core.CoreExpr) stmt.Expr {
	b, ok := lowered.(stmt.BinOp)
	if !ok || (b.Op != stmt.OpDiv && b.Op != stmt.OpMod) || b.Pos != "" {
		return lowered
	}
	pos := from.OriginalSpan()
	if pos.Line == 0 {
		pos = from.Span()
	}
	if pos.Line > 0 {
		b.Pos = pos.String()
	}
	return b
}
