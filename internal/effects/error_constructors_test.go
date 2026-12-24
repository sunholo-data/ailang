package effects_test

import (
	"go/ast"
	goparser "go/parser"
	"go/token"
	"io/fs"
	"strconv"
	"strings"
	"testing"

	ailast "github.com/sunholo-data/ailang/internal/ast"
	"github.com/sunholo-data/ailang/internal/lexer"
	"github.com/sunholo-data/ailang/internal/parser"
	"github.com/sunholo-data/ailang/std"
)

// An error value built in Go with a constructor its AILANG type lacks matches
// no arm of a complete match, and cannot reach the VM at all. net.go did that
// with InvalidMethod.
func TestErrorConstructorsExistInStdlib(t *testing.T) {
	helpers := map[string][2]string{ // helper: module file, type
		"makeNetError":         {"net.ail", "NetError"},
		"makeResultErr":        {"net.ail", "NetError"},
		"makeStreamErr":        {"stream.ail", "StreamErrorKind"},
		"makeEnvError":         {"env.ail", "EnvError"},
		"makeProcessError":     {"process.ail", "ProcessError"},
		"makeProcessResultErr": {"process.ail", "ProcessError"},
		"WorkerCancelFailure":  {"process.ail", "WorkerCancelError"},
		"terminalErr":          {"terminal.ail", "TerminalError"},
	}
	declared := map[string]map[string]bool{}
	for helper, where := range helpers {
		declared[helper] = stdConstructors(t, where[0], where[1])
	}
	denials := stdConstructors(t, "process.ail", "ProcessError")
	used := map[string]bool{}
	fset := token.NewFileSet()
	pkgs, err := goparser.ParseDir(fset, ".", func(f fs.FileInfo) bool { return !strings.HasSuffix(f.Name(), "_test.go") }, 0)
	if err != nil {
		t.Fatal(err)
	}
	check := func(e ast.Expr, what string, ok map[string]bool) {
		lit, isLit := e.(*ast.BasicLit)
		if !isLit {
			return
		}
		name, err := strconv.Unquote(lit.Value)
		if err != nil {
			t.Fatal(err)
		}
		used[what] = true
		if !ok[name] {
			t.Errorf("%s: %s uses constructor %q, which its AILANG type does not have", fset.Position(lit.Pos()), what, name)
		}
	}
	for _, pkg := range pkgs {
		ast.Inspect(pkg, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.CallExpr:
				if id, ok := n.Fun.(*ast.Ident); ok && declared[id.Name] != nil && len(n.Args) > 0 {
					check(n.Args[0], id.Name, declared[id.Name])
				}
			case *ast.CompositeLit:
				if id, ok := n.Type.(*ast.Ident); ok && id.Name == "ProcessDenial" {
					for _, el := range n.Elts {
						if kv, ok := el.(*ast.KeyValueExpr); ok && kv.Key.(*ast.Ident).Name == "Ctor" {
							check(kv.Value, "ProcessDenial", denials)
						}
					}
				}
			}
			return true
		})
	}
	for helper := range helpers {
		if !used[helper] && helper != "makeNetError" { // called with a variable only
			t.Errorf("%s is called nowhere with a literal: update this test", helper)
		}
	}
}

func stdConstructors(t *testing.T, file, typeName string) map[string]bool {
	t.Helper()
	src, err := fs.ReadFile(std.FS, file)
	if err != nil {
		t.Fatal(err)
	}
	parsed := parser.New(lexer.New(string(src), file)).ParseFile()
	out := map[string]bool{}
	for _, d := range parsed.Decls {
		if td, ok := d.(*ailast.TypeDecl); ok && td.Name == typeName {
			for _, c := range td.Definition.(*ailast.AlgebraicType).Constructors {
				out[c.Name] = true
			}
		}
	}
	if len(out) == 0 {
		t.Fatalf("no constructors of %s in %s", typeName, file)
	}
	return out
}
