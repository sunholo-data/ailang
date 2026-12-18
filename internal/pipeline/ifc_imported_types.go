package pipeline

import (
	"github.com/sunholo-data/ailang/internal/iface"
	"github.com/sunholo-data/ailang/internal/link"
	"github.com/sunholo-data/ailang/internal/types"
)

// ifcImportedTypes gives a module's IFC pass the declarations of the types it
// can name from other modules, labels included: every type declared in its
// import closure (`reach`), resolved by the module's own type scope, and the
// imported constructors it binds. Without them a label on a field of an
// imported record or ADT was ⊥ in the importer, so labelled data reached a
// sink the same-module program is refused at.
func ifcImportedTypes(scope *types.TypeScope, modLinker *link.ModuleLinker, reach map[string]bool, modID string, imports *moduleImports) *types.IFCTypeEnv {
	env := types.NewIFCTypeEnv(scope)
	loaded := modLinker.GetLoadedModules()
	for _, embedded := range []bool{false, true} {
		for _, modPath := range sortedIfaceKeys(loaded) {
			if modPath == "$builtin" || modPath == modID || (reach != nil && !reach[modPath]) {
				continue
			}
			iface.AddIFCTypes(env, loaded[modPath], embedded)
		}
	}
	for local, info := range imports.ImportedCtorInfos {
		if info != nil {
			env.BindConstructor(local, info.Module, info.TypeName)
		}
	}
	return env
}
