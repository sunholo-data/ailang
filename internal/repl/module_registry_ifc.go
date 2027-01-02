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
			iface.AddIFCTypes(out.Types, mr.ifcTypeView(modName), false)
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
			for member, ctor := range mod.exportedCtors {
				out.Types.BindConstructor(imp.ModuleAlias+"."+member, ctor.Module, ctor.TypeName)
			}
			for exportName, export := range mod.Exports {
				ref := mr.resolveExportRefLocked(imp.Path, exportName)
				out.Add(imp.ModuleAlias+"."+exportName, ref.Module+"."+ref.Name, export.IFC)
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
			ref := mr.resolveExportRefLocked(imp.Path, sym)
			out.Add(bindName, ref.Module+"."+ref.Name, export.IFC)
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

// ifcTypeView is what a registered module offers importers' IFC pass, in the
// shape the CLI reads it from an interface: the labelled declarations it
// published (iface.PublishedIFCTypes, the same decision as the CLI), then its
// label-free alias bodies and constructors for the types those do not cover.
// iface.AddIFCTypes reads both, so the CLI and the REPL build one environment
// by one rule. The caller holds mr.mu.
func (mr *ModuleRegistry) ifcTypeView(modName string) *iface.Iface {
	mod := mr.modules[modName]
	view := &iface.Iface{
		Module:       modName,
		IFCTypes:     mod.IFCTypes,
		TypeAliases:  mod.TypeAliases,
		AliasParams:  mod.TypeAliasParams,
		Constructors: map[string]*iface.ConstructorScheme{},
	}
	for _, c := range mr.constructors {
		if c == nil || c.Module != modName {
			continue
		}
		var result types.Type = &types.TCon{Name: c.TypeName, Module: c.Module}
		if len(c.TypeParamNames) > 0 {
			args := make([]types.Type, len(c.TypeParamNames))
			for i, p := range c.TypeParamNames {
				args[i] = &types.TVar2{Name: p, Kind: types.Star}
			}
			result = &types.TApp{Constructor: result, Args: args}
		}
		view.Constructors[c.CtorName] = &iface.ConstructorScheme{TypeName: c.TypeName, CtorName: c.CtorName, FieldTypes: c.FieldTypes, ResultType: result, Arity: c.Arity}
	}
	return view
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
