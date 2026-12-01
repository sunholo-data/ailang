package pipeline

import (
	"github.com/sunholo-data/ailang/internal/ast"
	"github.com/sunholo-data/ailang/internal/elaborate"
	"github.com/sunholo-data/ailang/internal/iface"
	"github.com/sunholo-data/ailang/internal/link"
	"github.com/sunholo-data/ailang/internal/types"
)

// buildTypeScope builds the one type-name resolver of a module
// (M-V1-NOMINAL-TYPE-IDENTITY §4.3). The precedence order itself lives in one
// place, types.TypeScope; this only fills its steps: the module's own types,
// the explicit selective imports, the types of every direct dependency (any
// import form) and the types declared anywhere in the import closure.
func buildTypeScope(file *ast.File, modID string, imports *moduleImports, modLinker *link.ModuleLinker, reach map[string]bool) *types.TypeScope {
	s := types.NewTypeScope(modID)
	for _, name := range elaborate.LocalTypeNames(file) {
		s.BindLocal(name)
	}
	for name, ref := range imports.ExplicitTypes {
		s.BindExplicit(name, ref)
	}
	direct := make(map[string]bool)
	if file != nil {
		for _, imp := range file.Imports {
			// The module the author imported: for a name re-exported by a
			// facade the loader rewrote the import to its origin
			// (ImportDecl.ViaModule keeps the facade). The facade is the
			// direct dependency, so the names it exports — `Hue` for
			// `export import M (Color as Hue)` — are step 5, and the origin
			// is reached through it (review of #2529).
			path := imp.Path
			if imp.ViaModule != "" && modLinker.GetIface(imp.ViaModule) != nil {
				path = imp.ViaModule
			}
			direct[path] = true
			forIfaceTypes(modLinker.GetIface(path), s.AddDirectVia)
		}
	}
	for modPath, ifc := range modLinker.GetLoadedModules() {
		if modPath == "$builtin" || modPath == modID || direct[modPath] || (reach != nil && !reach[modPath]) {
			continue
		}
		forIfaceTypes(ifc, s.AddClosureVia)
	}
	return s
}

// forIfaceTypes calls add for every type an interface exports, with the name
// it is exported under: its declared types, the ADTs of its constructors, and
// the types it re-exports with `export import` (a facade's `Color as Hue`
// exports Hue, denoting the origin's Color; review of #2529).
// add's third argument is the facade for a re-exported type, "" for a
// declared one.
func forIfaceTypes(ifc *iface.Iface, add func(string, types.TypeRef, string)) {
	if ifc == nil {
		return
	}
	for name := range ifc.Types {
		add(name, types.TypeRef{Module: ifc.Module, Name: name}, "")
	}
	for _, c := range ifc.Constructors {
		if c != nil {
			add(c.TypeName, types.TypeRef{Module: ifc.Module, Name: c.TypeName}, "")
		}
	}
	rx := ifc.Reexported
	if rx == nil || rx.Items == nil {
		return
	}
	for name := range rx.Items.Types {
		if o, ok := rx.Origins[name]; ok {
			add(name, types.TypeRef{Module: o.Module, Name: o.Name}, ifc.Module)
			continue
		}
		// A type named only because a constructor of it is re-exported keeps
		// its name; its module is that constructor's origin.
		for ctor, c := range rx.Items.Constructors {
			if o, ok := rx.Origins[ctor]; ok && c != nil && c.TypeName == name {
				add(name, types.TypeRef{Module: o.Module, Name: name}, ifc.Module)
				break
			}
		}
	}
}
