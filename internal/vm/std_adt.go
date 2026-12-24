package vm

import (
	"io/fs"
	"strings"
	"sync"

	"github.com/sunholo-data/ailang/internal/ast"
	"github.com/sunholo-data/ailang/internal/bytecode"
	"github.com/sunholo-data/ailang/internal/lexer"
	"github.com/sunholo-data/ailang/internal/parser"
	"github.com/sunholo-data/ailang/std"
)

// stdADTTypes describes every ADT of the standard library by "module.Type",
// read once from the embedded source. The compiler assigns VM tags from the
// same declaration order.
var stdADTTypes = sync.OnceValue(func() map[string]*bytecode.ADTType {
	out := map[string]*bytecode.ADTType{}
	_ = fs.WalkDir(std.FS, ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".ail") {
			return nil
		}
		src, err := fs.ReadFile(std.FS, path)
		if err != nil {
			return nil
		}
		p := parser.New(lexer.New(string(src), path))
		file := p.ParseFile()
		if file == nil || file.Module == nil || len(p.Errors()) > 0 {
			return nil
		}
		for _, decl := range file.Decls {
			td, ok := decl.(*ast.TypeDecl)
			if !ok {
				continue
			}
			adt, ok := td.Definition.(*ast.AlgebraicType)
			if !ok {
				continue
			}
			ctors := make([]string, len(adt.Constructors))
			for i, c := range adt.Constructors {
				ctors[i] = c.Name
			}
			out[file.Module.Path+"."+td.Name] = bytecode.NewADTType(file.Module.Path, td.Name, ctors...)
		}
		return nil
	})
	return out
})

// stdADTType returns the description of a std type, or nil. The types that Go
// built-ins make on the VM are found without reading the library.
func stdADTType(module, name string) *bytecode.ADTType {
	if !strings.HasPrefix(module, "std/") {
		return nil
	}
	for _, t := range bytecode.StdADTTypes {
		if t.Name == name && t.Module == module {
			return t
		}
	}
	return stdADTTypes()[module+"."+name]
}
