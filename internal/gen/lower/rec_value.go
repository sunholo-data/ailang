package lower

import (
	"github.com/sunholo-data/ailang/internal/core"
	"github.com/sunholo-data/ailang/internal/gen/stmt"
	"github.com/sunholo-data/ailang/internal/types"
)

// cellPrefix starts the name of the cell of a recursive value. A Core variable
// of such a name is a read of the cell (lowerVar).
const cellPrefix = "$cell:"

// lowerRecGroup lowers the bindings of a local letrec.
//
// Function literals become consecutive declarations that share a RecGroup, and
// the bytecode compiler ties the knot (bytecode/compiler/letrec.go). A group
// with any other value, such as `letrec f = twice(\n. ... f(n - 1) ...)`, runs
// as on the evaluator (evalCoreLetRec): a cell for each name, the values in
// order, each put in its cell. The values read the cells; the code after them
// reads the names.
func lowerRecGroup(c *core.LetRec, cti types.CoreTypeInfo) []stmt.Stmt {
	_, line := spanOf(c)
	group := recGroupNames(c)
	functions := true
	for _, b := range c.Bindings {
		value := b.Value
		if dict, ok := value.(*core.DictAbs); ok { // erased (lowerExpr)
			value = dict.Body
		}
		if _, ok := value.(*core.Lambda); !ok {
			functions = false
		}
	}
	var stmts []stmt.Stmt
	cells := make(map[string]string, len(group))
	if !functions {
		for _, name := range group {
			cells[name] = cellPrefix + name
			stmts = append(stmts, stmt.VarDecl{
				Name: cells[name], Value: stmt.BuiltinCall{Name: stmt.CellNew}, Line: line,
			})
		}
	}
	for _, b := range c.Bindings {
		decl := stmt.VarDecl{Name: b.Name, Type: resolveBindingType(b, cti), Line: line}
		if _, l := spanOf(b.Value); l > 0 {
			decl.Line = l
		}
		if functions {
			decl.Value = lowerExpr(b.Value, cti)
			decl.RecGroup = group
		} else {
			before, value := flattenValue(core.RenameFree(b.Value, cells), cti)
			stmts = append(stmts, before...)
			decl.Value = stmt.BuiltinCall{
				Name: stmt.CellSet,
				Args: []stmt.Expr{stmt.VarRef{Name: cells[b.Name]}, value},
			}
		}
		stmts = append(stmts, decl)
	}
	return stmts
}

// blockExpr lowers a let, letrec or match where one expression is needed: as a
// function without parameters, called on the spot. Elaboration names every
// operand that is not an atom, so programs do not get here; dropping the
// bindings, as this once did, would be a silent wrong answer.
func blockExpr(e core.CoreExpr, cti types.CoreTypeInfo) stmt.Expr {
	body, ret := FlattenBlock(e, cti)
	return stmt.Call{Func: stmt.Lambda{Body: body, Return: ret}}
}
