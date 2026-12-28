package runtime

import (
	"fmt"
	"sort"

	"github.com/sunholo-data/ailang/internal/ast"
	"github.com/sunholo-data/ailang/internal/core"
	"github.com/sunholo-data/ailang/internal/gen/lower"
	"github.com/sunholo-data/ailang/internal/gen/stmt"
	"github.com/sunholo-data/ailang/internal/loader"
	"github.com/sunholo-data/ailang/internal/types"
)

// LowerModules lowers type-checked modules, by their identity, to one program
// for the bytecode compiler (M-BYTECODE-MULTIMODULE M1). Every declaration is
// tagged with its module, so that the compiler finds functions, constructors and
// record types across modules, and two modules may use the same name.
//
// pkgName affects only diagnostics and disassembly headers.
func LowerModules(modules map[string]*loader.LoadedModule, pkgName string) (*stmt.Program, error) {
	return lowerModules(modules, pkgName, nil)
}

// lowerModules is LowerModules. If contracts is not nil, it makes the functions for
// the contract clauses of a module: lower.AddContracts or lower.ContractClauses.
func lowerModules(modules map[string]*loader.LoadedModule, pkgName string, contracts func([]stmt.FuncDecl, *core.Program, types.CoreTypeInfo) []stmt.FuncDecl) (*stmt.Program, error) {
	prog := &stmt.Program{Package: pkgName}
	// In sorted order, so that the image is the same on every run.
	ids := make([]string, 0, len(modules))
	for id := range modules {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		mod := modules[id]
		if mod == nil || mod.Core == nil || mod.File == nil {
			continue
		}
		seen := map[string]bool{}
		for _, decl := range mod.File.Decls {
			td, ok := decl.(*ast.TypeDecl)
			if !ok || seen[td.Name] {
				continue
			}
			seen[td.Name] = true
			lowered := lower.LowerTypeDecl(td)
			lowered.Module = id
			prog.TypeDecls = append(prog.TypeDecls, lowered)
		}
		// CoreTI is interface{} in LoadedModule to avoid an import cycle. The
		// pipeline always puts a types.CoreTypeInfo there.
		cti, _ := mod.CoreTI.(types.CoreTypeInfo)
		modProg, err := lower.LowerProgram(mod.Core, cti, mod.File, pkgName)
		if err != nil {
			return nil, fmt.Errorf("lower module %s: %w", id, err)
		}
		if contracts != nil {
			modProg.FuncDecls = append(modProg.FuncDecls, contracts(modProg.FuncDecls, mod.Core, cti)...)
		}
		for i := range modProg.FuncDecls {
			modProg.FuncDecls[i].Module = id
		}
		prog.FuncDecls = append(prog.FuncDecls, modProg.FuncDecls...)
	}
	return prog, nil
}
