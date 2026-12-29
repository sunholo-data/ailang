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
// expressions (and module-level lets) declares nothing and is a script:
// it may evaluate one expression after its bindings.
//
// ElaborateFile calls it on every path, so `check`, `run`, `test` and the
// REPL/WASM registry decide with this one test of the file's shape.
func checkTopLevelExprs(file *ast.File) error {
	decl, declPos, ok := firstDeclaration(file)
	if !ok {
		// The script runner evaluates a single result. Reject extra expressions
		// before type checking so check and run agree (#3109).
		var first ast.Expr
		for _, stmt := range file.Statements {
			expr, ok := stmt.(ast.Expr)
			if !ok || IsModuleBinding(expr) {
				continue
			}
			if first != nil {
				pos := expr.Position()
				return fmt.Errorf("Error %s at %s:%d:%d: a script can evaluate only one top-level expression (first at %d:%d). Wrap the expressions in a block { …; … }",
					errors.MOD017, pos.File, pos.Line, pos.Column, first.Position().Line, first.Position().Column)
			}
			first = expr
		}
		return nil
	}
	if expr := firstTopLevelExpr(file); expr != nil {
		return topLevelExprError(file, expr, decl, declPos)
	}
	return nil
}

// firstTopLevelExpr is the first top-level expression of a file that is not a
// module binding, or nil.
func firstTopLevelExpr(file *ast.File) ast.Expr {
	if file == nil {
		return nil
	}
	for _, list := range [][]ast.Node{file.Decls, file.Statements} {
		for _, node := range list {
			if expr, isExpr := node.(ast.Expr); isExpr && !IsModuleBinding(expr) {
				return expr
			}
		}
	}
	return nil
}

// IsModuleBinding reports whether a top-level expression is a binding the
// module (and the runtime) binds by name: a let or letrec without `in`.
func IsModuleBinding(expr ast.Expr) bool {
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
// script: a file without a `module` header whose types are local (not
// exported) is a script of top-level expressions, which `check` and `run`
// both evaluate (examples/runnable/patterns.ail); `deriving (Eq)` keeps it
// one. `deriving (Json)` does not: it synthesizes encode/decode functions,
// which put the file on the declaration path. With a header the file is a
// module and a type makes it one (s7 of the #2548 review: an importer of a
// types-only module crashed on its top-level expression). A script cannot
// be imported (MOD018, ImportScriptError).
func scriptLocalType(file *ast.File, d *ast.TypeDecl) bool {
	return file.Module == nil && !d.Exported && !hasDeriveKind(d, ast.DeriveJson)
}

func topLevelExprError(file *ast.File, expr ast.Expr, decl string, declPos ast.Pos) error {
	pos := expr.Position()
	if pos.File == "" {
		pos.File = file.Path
	}
	shown := TopLevelExprText(expr)
	fix := "move it into a func (e.g. `export func main() -> … { … }`), or delete it"
	switch e := expr.(type) {
	case *ast.Let:
		fix = fmt.Sprintf("bind it at module level without `in` (`let %s = …`), or %s", e.Name, fix)
	case *ast.LetRec:
		fix = fmt.Sprintf("bind it at module level without `in` (`letrec %s = …`), or %s", e.Name, fix)
	case *ast.LetPattern:
		fix = "a pattern let is not a module binding: bind each name with its own `let x = …`, or " + fix
	}
	where := "in a file that declares"
	if file.Module != nil {
		where = "in module " + file.Module.Path + ", which declares"
	}
	return fmt.Errorf("Error %s at %s:%d:%d: top-level expression `%s` %s %s (at %d:%d): "+
		"a file with declarations binds names at its top level (`let x = …`, `letrec f = …`) and never evaluates an expression there.\n"+
		"  Fix: %s",
		errors.MOD017, pos.File, pos.Line, pos.Column, shown, where, decl, declPos.Line, declPos.Column, fix)
}

// TopLevelExprText is a short rendering of a top-level expression for
// diagnostics: its head for a block, a conditional, a match or a let, the
// expression itself (shortened) otherwise.
func TopLevelExprText(expr ast.Expr) string {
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
