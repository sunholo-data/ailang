package elaborate

import (
	"fmt"

	"github.com/sunholo-data/ailang/internal/ast"
	"github.com/sunholo-data/ailang/internal/errors"
)

// ScriptExpr returns the first top-level expression of a script, or nil when
// the file is not one. A script is a file whose top level evaluates an
// expression: no declaration makes it a module (checkTopLevelExprs), yet it
// has a top-level expression that is not a `let`/`letrec` binding. `check`
// and `run` evaluate a script, but nothing can import one: an importer would
// bind or evaluate that expression at module level, which neither the
// runtime nor the REPL/WASM registry can do (#2548 review, MOD018). A module
// with a top-level expression is MOD017 in its own right, so it is not a
// script here.
func ScriptExpr(file *ast.File) ast.Expr {
	if _, _, isModule := firstDeclaration(file); isModule {
		return nil
	}
	first, _ := topLevelExprs(file)
	return first
}

// ImportScriptError is MOD018: imp, in the importing file importer, names
// the script target (target is its path, expr its first top-level
// expression, ScriptExpr).
func ImportScriptError(importer string, imp *ast.ImportDecl, target string, expr ast.Expr) error {
	at := imp.Pos
	if at.File == "" {
		at.File = importer
	}
	path := imp.Path
	if imp.ViaModule != "" {
		path = imp.ViaModule
	}
	ep := expr.Position()
	return fmt.Errorf("Error %s at %s:%d:%d: import %s: %s is a script, not a module: its top level evaluates the expression `%s` (at %d:%d), "+
		"and a script cannot be imported — an importer would bind or evaluate that expression at module level.\n"+
		"  Fix: in %s, move the expression into a func (or delete it), so that its top level only declares (`let x = …`, `func`, `type`)",
		errors.MOD018, at.File, at.Line, at.Column, path, target, TopLevelExprText(expr), ep.Line, ep.Column, target)
}
