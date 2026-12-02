package repl

import (
	"fmt"
	"sort"

	"github.com/sunholo-data/ailang/internal/ast"
	"github.com/sunholo-data/ailang/internal/iface"
	"github.com/sunholo-data/ailang/internal/types"
)

// ifcImports resolves the IFC contracts of every value a module imports from
// previously registered modules (M-IFC-CROSS-MODULE M3, #1134), keyed by the
// same names LoadModule binds for elaboration: selective (`gate`), renamed
// (`g` for `gate as g`) and module-alias qualified (`L.gate`). A module or
// export missing from the registry is skipped here; elaboration rejects it.
// The declarations of every other registered module's types, labels included,
// are in scope too (Types), resolved through the module's scope, as in the
// CLI pipeline (pipeline/ifc_imported_types.go).
func (mr *ModuleRegistry) ifcImports(name string, file *ast.File, scope *types.TypeScope) types.IFCImports {
	var out types.IFCImports
	if file == nil {
		return out
	}
	mr.mu.RLock()
	defer mr.mu.RUnlock()
	out.Types = types.NewIFCTypeEnv(scope)
	for _, modName := range sortedModuleNames(mr.modules) {
		if modName != name {
			iface.AddIFCTypes(out.Types, &iface.Iface{Module: modName, IFCTypes: mr.modules[modName].IFCTypes}, false)
		}
	}
	if chosen, _, err := mr.constructorsInScope(name, file); err == nil {
		for bind, c := range chosen {
			out.Types.BindConstructor(bind, c.Module, c.TypeName)
		}
	}
	for _, imp := range file.Imports {
		mod, ok := mr.modules[imp.Path]
		if !ok {
			continue
		}
		if imp.ModuleAlias != "" {
			for exportName, export := range mod.Exports {
				out.Add(imp.ModuleAlias+"."+exportName, imp.Path+"."+exportName, export.IFC)
			}
		}
		for _, sym := range imp.Symbols {
			export, ok := mod.Exports[sym]
			if !ok {
				continue
			}
			bindName := sym
			if alias, ok := imp.SymbolAliases[sym]; ok {
				bindName = alias
			}
			out.Add(bindName, imp.Path+"."+sym, export.IFC)
		}
	}
	return out
}

// ifcExportSummaries computes the IFC summary each export of this module
// publishes to later importers, with this module's own imports in scope so a
// wrapper over an imported producer carries its taint. Exports without a
// surface declaration (constants) take the scheme's explicit metadata.
func ifcExportSummaries(file *ast.File, imports types.IFCImports) (map[string]*types.ImportedIFCSig, error) {
	if file == nil {
		return map[string]*types.ImportedIFCSig{}, nil
	}
	summaries, err := types.AnalyzeModuleIFCWithImports(file, imports)
	if err != nil {
		return nil, fmt.Errorf("IFC export analysis: %w", err)
	}
	return summaries, nil
}

// sortedModuleNames lists registered modules in name order (deterministic).
func sortedModuleNames(m map[string]*RegisteredModule) []string {
	names := make([]string, 0, len(m))
	for n := range m {
		names = append(names, n)
	}
	sort.Strings(names)
	return names
}

func exportIFC(summaries map[string]*types.ImportedIFCSig, name string, scheme *types.Scheme) *types.ImportedIFCSig {
	if s := summaries[name]; s != nil {
		return s
	}
	return types.IFCSummaryFromScheme(scheme)
}
