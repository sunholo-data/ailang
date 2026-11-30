package elaborate

import (
	"fmt"
	"strings"

	"github.com/sunholo-data/ailang/internal/ast"
	"github.com/sunholo-data/ailang/internal/errors"
)

// checkTopLevelExprs enforces MOD017 (#2372, #2548): a file with any
// declaration — an import, a func, a test, a property, or a type (a plain
// type in a file without a `module` header is the one exception, see
// scriptLocalType) — is a module, and a module has no top-level expressions. Its
// top level may bind names (`let x = …` and `letrec f = …`, without `in`);
// any other expression there is MOD017, reported before anything is bound.
//
// Such an expression had no single meaning. The elaborator took a `let … in`
// for a module binding and dropped its body unchecked; the runtime bound the
// names of any let it met at module level (so `{ let secret = …; 0 }` or
// `let secret = … in 0` silently replaced `func secret`), and crashed on an
// `if`, a call or a pattern let it cannot bind. A file that is only
// expressions (and module-level lets) declares nothing and is not affected:
// its expressions are checked and evaluated as before.
//
// ElaborateFile calls it on every path, so `check`, `run`, `test` and the
// REPL/WASM registry decide with this one test of the file's shape.
func checkTopLevelExprs(file *ast.File) error {
	decl, declPos, ok := firstDeclaration(file)
	if !ok {
		return nil
	}
	for _, list := range [][]ast.Node{file.Decls, file.Statements} {
		for _, node := range list {
			expr, isExpr := node.(ast.Expr)
			if !isExpr || isModuleBinding(expr) {
				continue
			}
			return topLevelExprError(file, expr, decl, declPos)
		}
	}
	return nil
}

// isModuleBinding reports whether a top-level expression is a binding the
// module (and the runtime) binds by name: a let or letrec without `in`.
func isModuleBinding(expr ast.Expr) bool {
	switch e := expr.(type) {
	case *ast.Let:
		return e.Body == nil
	case *ast.LetRec:
		return e.Body == nil
	}
	return false
}

// firstDeclaration describes the declaration that makes the file a module,
// the earliest in source order, for the MOD017 message.
func firstDeclaration(file *ast.File) (string, ast.Pos, bool) {
	var (
		what  string
		at    ast.Pos
		found bool
	)
	consider := func(w string, p ast.Pos) {
		if !found || p.Line < at.Line || (p.Line == at.Line && p.Column < at.Column) {
			what, at, found = w, p, true
		}
	}
	for _, imp := range file.Imports {
		if imp.Implicit {
			continue // injected by the loader (the prelude), not written
		}
		path := imp.Path
		if imp.ViaModule != "" {
			path = imp.ViaModule // as written, before the re-export rewrite
		}
		consider("import "+path, imp.Pos)
	}
	for _, fn := range file.Funcs {
		if strings.HasPrefix(fn.Name, "__namedtest_") {
			// `ailang test` compiles each test and property into such a func.
			consider("a test", fn.Pos)
			continue
		}
		consider("func "+fn.Name, fn.Pos)
	}
	for _, list := range [][]ast.Node{file.Decls, file.Statements} {
		for _, node := range list {
			if _, isExpr := node.(ast.Expr); isExpr || node == nil {
				continue
			}
			switch d := node.(type) {
			case *ast.TypeDecl:
				if scriptLocalType(file, d) {
					continue
				}
				consider("type "+d.Name, d.Pos)
			case *ast.TestDecl:
				consider(fmt.Sprintf("test %q", d.Name), d.Pos)
			case *ast.PropertyDecl:
				consider(fmt.Sprintf("property %q", d.Name), d.Position())
			default:
				consider("declaration", node.Position())
			}
		}
	}
	return what, at, found
}

// scriptLocalType reports whether a type declaration leaves the file a
// script: a file without a `module` header cannot be imported, so a plain
// type it declares (not exported, nothing derived) only serves its own
// top-level expressions, which `check` and `run` both evaluate
// (examples/runnable/patterns.ail). With a header the file is a module that
// other modules import, and a type makes it one (s7 of the #2548 review: an
// importer of a types-only module crashed on its top-level expression).
func scriptLocalType(file *ast.File, d *ast.TypeDecl) bool {
	return file.Module == nil && !d.Exported && len(d.Deriving) == 0
}

func topLevelExprError(file *ast.File, expr ast.Expr, decl string, declPos ast.Pos) error {
	pos := expr.Position()
	if pos.File == "" {
		pos.File = file.Path
	}
	shown := topLevelExprText(expr)
	fix := "move it into a func (e.g. `export func main() -> … { … }`), or delete it"
	switch e := expr.(type) {
	case *ast.Let:
		fix = fmt.Sprintf("bind it at module level without `in` (`let %s = …`), or %s", e.Name, fix)
	case *ast.LetRec:
		fix = fmt.Sprintf("bind it at module level without `in` (`letrec %s = …`), or %s", e.Name, fix)
	case *ast.LetPattern:
		fix = "a pattern let is not a module binding: bind each name with its own `let x = …`, or " + fix
	}
	return fmt.Errorf("Error %s at %s:%d:%d: top-level expression `%s` in a module: this file declares %s (at %d:%d), "+
		"so its top level binds names (`let x = …`, `letrec f = …`) and never evaluates an expression.\n"+
		"  Fix: %s",
		errors.MOD017, pos.File, pos.Line, pos.Column, shown, decl, declPos.Line, declPos.Column, fix)
}

// topLevelExprText is a short rendering of a top-level expression for the
// MOD017 message: its head for a block, a conditional, a match or a let, the
// expression itself (shortened) otherwise.
func topLevelExprText(expr ast.Expr) string {
	switch e := expr.(type) {
	case *ast.Block:
		return "{ … }"
	case *ast.If:
		return "if … then … else …"
	case *ast.Match:
		return "match … { … }"
	case *ast.Let:
		return "let " + e.Name + " = … in …"
	case *ast.LetRec:
		return "letrec " + e.Name + " = … in …"
	case *ast.LetPattern:
		if e.Body == nil {
			return "let " + fmt.Sprint(e.Pattern) + " = …"
		}
		return "let " + fmt.Sprint(e.Pattern) + " = … in …"
	}
	shown := strings.Join(strings.Fields(fmt.Sprint(expr)), " ")
	if len(shown) > 40 {
		shown = shown[:37] + "..."
	}
	return shown
}
