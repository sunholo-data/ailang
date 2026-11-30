package elaborate

import (
	"fmt"

	"github.com/sunholo-data/ailang/internal/ast"
	"github.com/sunholo-data/ailang/internal/errors"
)

// checkNoTopLevelLetIn rejects a top-level `let … in …` (also `letrec … in`
// and `let (a, b) = … in`) in a module that has functions or imports: MOD017
// (#2372). ElaborateFile calls it on that path only. A file of top-level
// expressions alone (no funcs, no imports) evaluates them and is unaffected.
//
// The shape had no single meaning: the elaborator took the let for a module
// binding and dropped its body unchecked, the runtime bound the name at module
// level (silently replacing a func of the same name), and a body that was not
// a name or a literal crashed `run`. A module binding is `let x = …` without
// `in`; an expression to evaluate belongs in a func.
func checkNoTopLevelLetIn(file *ast.File) error {
	for _, stmt := range file.Statements {
		var (
			shape string
			name  string
			pos   ast.Pos
		)
		switch s := stmt.(type) {
		case *ast.Let:
			if s.Body == nil {
				continue
			}
			shape, name, pos = "let", s.Name, s.Pos
		case *ast.LetRec:
			if s.Body == nil {
				continue
			}
			shape, name, pos = "letrec", s.Name, s.Pos
		case *ast.LetPattern:
			if s.Body == nil {
				continue
			}
			shape, name, pos = "let", fmt.Sprint(s.Pattern), s.Pos
		default:
			continue
		}
		if pos.File == "" {
			pos.File = file.Path
		}
		fix := "move the expression into a func (e.g. `export func main() -> … { … }`)"
		if _, isPattern := stmt.(*ast.LetPattern); !isPattern {
			fix = fmt.Sprintf("bind it at module level without `in` (`%s %s = …`), or %s", shape, name, fix)
		}
		return fmt.Errorf("Error %s at %s:%d:%d: top-level `%s %s = … in …` in a module with functions or imports: "+
			"a `let … in` expression is not a module binding, and such a module never evaluates it.\n"+
			"  Fix: %s",
			errors.MOD017, pos.File, pos.Line, pos.Column, shape, name, fix)
	}
	return nil
}
