package vm

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// The bridge turns a value a host function built (`Ok(...)`, a StreamEvent)
// into a VM value by its type, and the evaluator never looks at that type. So
// a host function that leaves it out works on the evaluator and fails on the
// VM, after its effects have happened: std/ai.callResult did. Every such
// literal in the host packages must name a constructor that std/ declares.
func TestHostADTsNameTheirStdType(t *testing.T) {
	fset := token.NewFileSet()
	checked := 0
	for _, dir := range []string{"../effects", "../builtins", "../apiserver", "../eval", "../../cmd/ailang"} {
		err := filepath.WalkDir(filepath.FromSlash(dir), func(path string, _ fs.DirEntry, err error) error {
			if err != nil || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return err
			}
			file, err := parser.ParseFile(fset, path, nil, 0)
			if err != nil {
				return err
			}
			ast.Inspect(file, func(n ast.Node) bool {
				lit, ok := n.(*ast.CompositeLit)
				if !ok || !isTaggedValue(lit.Type) {
					return true
				}
				checked++
				if problem := hostADTProblem(lit); problem != "" {
					t.Errorf("%s: %s", fset.Position(lit.Pos()), problem)
				}
				return true
			})
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if checked < 150 {
		t.Errorf("only %d TaggedValue literals found; the scan is broken", checked)
	}
}

func isTaggedValue(typ ast.Expr) bool {
	switch typ := typ.(type) {
	case *ast.SelectorExpr:
		return typ.Sel.Name == "TaggedValue"
	case *ast.Ident:
		return typ.Name == "TaggedValue"
	}
	return false
}

func hostADTProblem(lit *ast.CompositeLit) string {
	field, given := map[string]string{}, map[string]bool{}
	for _, elt := range lit.Elts {
		kv, ok := elt.(*ast.KeyValueExpr)
		if !ok {
			return "use field names"
		}
		name := kv.Key.(*ast.Ident).Name
		given[name] = true
		if s, ok := kv.Value.(*ast.BasicLit); ok {
			field[name], _ = strconv.Unquote(s.Value)
		}
	}
	module, typ, ctor := field["ModulePath"], field["TypeName"], field["CtorName"]
	switch {
	case given["TypeName"] && typ == "":
		return "" // computed: a user's constructor, not a host value
	case !given["ModulePath"] || !given["TypeName"]:
		return "set ModulePath and TypeName: the VM cannot convert " + ctor + " without them"
	case module == "":
		return ""
	case ctor == "":
		if stdADTType(module, typ) == nil {
			return module + " declares no type " + typ
		}
	default:
		if t := stdADTType(module, typ); t == nil || !slices.Contains(t.Ctors, ctor) {
			return module + "." + typ + " has no constructor " + ctor
		}
	}
	return ""
}
