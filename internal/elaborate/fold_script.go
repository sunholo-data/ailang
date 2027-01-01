package elaborate

import (
	"fmt"

	"github.com/sunholo-data/ailang/internal/ast"
)

// ScriptValues counts the expressions that a script without a module line
// evaluates: those at its top level that are not `let`/`letrec` bindings. It is
// 0 for any other file.
func ScriptValues(file *ast.File) int {
	if file == nil || file.Module != nil || ScriptExpr(file) == nil {
		return 0
	}
	n := 0
	for _, stmt := range file.Statements {
		if expr, ok := stmt.(ast.Expr); ok && !IsModuleBinding(expr) {
			n++
		}
	}
	return n
}

// FoldScript makes one expression of the top level of a script, so that all of
// it is checked and evaluated as the program it reads as: a binding is in scope
// in the rest of the file, and a `let … in` nowhere else. The value of the
// expression is the script's only value, or a tuple of them in source order if
// there are several (ScriptValues).
//
//	let x = 3        let x = 3 in
//	x + 1       =>   let $value1 = x + 1 in
//	x * 2            let $value2 = x * 2 in ($value1, $value2)
//
// Any other file, and a script of one expression, is returned as it is. The
// input is never changed.
func FoldScript(file *ast.File) *ast.File {
	values := ScriptValues(file)
	if values == 0 {
		return file
	}
	var exprs []ast.Expr
	var rest []ast.Node
	for _, stmt := range file.Statements {
		if expr, ok := stmt.(ast.Expr); ok {
			exprs = append(exprs, expr)
		} else {
			rest = append(rest, stmt)
		}
	}
	if len(exprs) == 1 {
		return file
	}

	names := make([]ast.Expr, 0, values)
	steps := make([]ast.Expr, len(exprs)) // each a let without a body
	for i, expr := range exprs {
		if IsModuleBinding(expr) {
			steps[i] = expr
			continue
		}
		name := fmt.Sprintf("$value%d", len(names)+1) // no program can have it
		names = append(names, &ast.Identifier{Name: name, Pos: expr.Position()})
		steps[i] = &ast.Let{Name: name, Value: expr, Pos: expr.Position()}
	}
	folded := names[0]
	if values > 1 {
		folded = &ast.Tuple{Elements: names, Pos: exprs[0].Position()}
	}
	for i := len(steps) - 1; i >= 0; i-- {
		switch step := steps[i].(type) {
		case *ast.Let:
			let := *step
			let.Body = folded
			folded = &let
		case *ast.LetRec:
			let := *step
			let.Body = folded
			folded = &let
		}
	}

	out := *file
	out.Statements = append(rest, folded)
	return &out
}
