package pipeline

// #2297: the TC_CONTRACT_002 message names a parameter's effect row as the
// declaration wrote it (`! {e}`). Inference may have renamed it: unifying two
// open rows binds BOTH tails to a fresh `ρuN` (RowUnifier.UnifyRows), so after
// `let h: (int) -> int = g` — the annotation's implicit row meets g's `e` —
// the clause's requirement reads `! {ρu1}`, and the clause's own types do not
// link ρu1 back to e (g's use is typed `ρu3`). A clause declares no row
// variables, and the rows of unannotated callbacks are charged to the caller,
// so an unresolved tail it still requires can only be a row a parameter
// WROTE. When the parameters the clause reads wrote exactly one row variable,
// that is its name. Display only: the check itself is unchanged.

import (
	"fmt"

	"github.com/sunholo-data/ailang/internal/ast"
	"github.com/sunholo-data/ailang/internal/core"
	"github.com/sunholo-data/ailang/internal/types"
)

// writtenRowVarsRead is the set of effect row variables written in the
// declared types of the parameters of funcName that clause reads.
func writtenRowVarsRead(surface *ast.File, funcName string, clause core.CoreExpr) map[string]bool {
	written := map[string]ast.Type{}
	if surface != nil {
		for _, fn := range surface.Funcs {
			if fn == nil || fn.Name != funcName {
				continue
			}
			for _, p := range fn.Params {
				if p != nil && p.Pattern == nil && p.Type != nil {
					written[p.Name] = p.Type
				}
			}
		}
	}
	out := map[string]bool{}
	if len(written) == 0 {
		return out
	}
	for name := range core.FreeVars(clause) {
		if at, ok := written[name]; ok {
			collectWrittenRowVars(at, out)
		}
	}
	return out
}

// collectWrittenRowVars adds the row variables written on the arrows of t.
// Cycle-safety: ast.Type is a finite tree, and the walk follows it.
func collectWrittenRowVars(t ast.Type, out map[string]bool) {
	switch a := t.(type) {
	case nil:
		return
	case *ast.SimpleType, *ast.TypeVar:
		return
	case *ast.LabelledType:
		collectWrittenRowVars(a.Base, out)
	case *ast.FuncType:
		for _, eff := range a.Effects {
			if eff.IsRowVar || writtenRowVar(eff.Name) {
				out[eff.Name] = true
			}
		}
		for _, p := range a.Params {
			collectWrittenRowVars(p, out)
		}
		collectWrittenRowVars(a.Return, out)
	case *ast.ListType:
		collectWrittenRowVars(a.Element, out)
	case *ast.ArrayType:
		collectWrittenRowVars(a.Element, out)
	case *ast.TupleType:
		for _, el := range a.Elements {
			collectWrittenRowVars(el, out)
		}
	case *ast.TypeApp:
		for _, arg := range a.Args {
			collectWrittenRowVars(arg, out)
		}
	case *ast.RecordType:
		for _, f := range a.Fields {
			if f != nil {
				collectWrittenRowVars(f.Type, out)
			}
		}
	default:
		panic(fmt.Sprintf("collectWrittenRowVars: unhandled ast.Type %T", t))
	}
}

// renameInternalTail is row with an inference-made tail (writtenRowVar false)
// shown as the one written row variable in written, when there is exactly one.
func renameInternalTail(row *types.Row, written map[string]bool) *types.Row {
	if row == nil || row.Tail == nil || writtenRowVar(row.Tail.Name) || len(written) != 1 {
		return row
	}
	out := cloneEffectRow(row)
	tail := *row.Tail
	for name := range written {
		tail.Name = name
	}
	out.Tail = &tail
	return out
}
