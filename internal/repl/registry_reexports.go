package repl

import (
	"fmt"

	"github.com/sunholo-data/ailang/internal/ast"
	"github.com/sunholo-data/ailang/internal/core"
	"github.com/sunholo-data/ailang/internal/elaborate"
	"github.com/sunholo-data/ailang/internal/iface"
	"github.com/sunholo-data/ailang/internal/importhint"
	"github.com/sunholo-data/ailang/internal/types"
)

// RegistryReexports records what a facade module re-exports via `export import`.
// Re-exported types and constructors are kept out of RegisteredModule.TypeNames
// and ModuleRegistry.constructors so the origin keeps its nominal identity (no
// phantom ADTs or duplicate match arms), matching internal/iface.Reexports.
type RegistryReexports struct {
	// Origins maps each re-exported local name (alias if renamed) to the
	// defining module and original name after following any facade chain.
	Origins map[string]iface.ReexportOrigin
	// Types maps each re-exported local type name to its origin TypeRef.
	Types map[string]types.TypeRef
	// Ctors maps each re-exported local constructor name to its origin
	// CachedConstructor (whose Module is the ADT's defining module).
	Ctors map[string]*CachedConstructor
}

// hasReexports reports whether file contains any `export import` declaration.
func hasReexports(file *ast.File) bool {
	if file == nil {
		return false
	}
	for _, imp := range file.Imports {
		if imp != nil && imp.Reexport {
			return true
		}
	}
	return false
}

// resolveExportRef maps (modName, exportName) to the defining module and name
// when modName re-exports exportName via `export import`.
func (mr *ModuleRegistry) resolveExportRef(modName, exportName string) core.GlobalRef {
	mr.mu.RLock()
	defer mr.mu.RUnlock()
	return mr.resolveExportRefLocked(modName, exportName)
}

// resolveExportRefLocked is resolveExportRef when the caller holds mr.mu.
func (mr *ModuleRegistry) resolveExportRefLocked(modName, exportName string) core.GlobalRef {
	if mod, ok := mr.modules[modName]; ok && mod.Reexports != nil {
		if origin, exists := mod.Reexports.Origins[exportName]; exists {
			return core.GlobalRef{Module: origin.Module, Name: origin.Name}
		}
	}
	return core.GlobalRef{Module: modName, Name: exportName}
}

// lookupTypeRef returns the origin TypeRef of a type declared or re-exported by
// mod.
func (mod *RegisteredModule) lookupTypeRef(name string) (types.TypeRef, bool) {
	if mod == nil {
		return types.TypeRef{}, false
	}
	for _, t := range mod.TypeNames {
		if t == name {
			return types.TypeRef{Module: mod.Name, Name: name}, true
		}
	}
	if mod.Reexports != nil {
		if ref, ok := mod.Reexports.Types[name]; ok {
			return ref, true
		}
	}
	return types.TypeRef{}, false
}

// lookupModuleCtorLocked returns the origin CachedConstructor of a constructor
// declared or re-exported by mod. Caller holds mr.mu.
func (mr *ModuleRegistry) lookupModuleCtorLocked(mod *RegisteredModule, name string) *CachedConstructor {
	if mod == nil {
		return nil
	}
	if c, ok := mr.constructors[ctorKey(mod.Name, name)]; ok {
		return c
	}
	if mod.Reexports != nil {
		if c, ok := mod.Reexports.Ctors[name]; ok {
			return c
		}
	}
	return nil
}

// buildRegistryReexportsLocked validates and resolves all `export import`
// declarations in file against already-loaded modules. Caller holds mr.mu.
// Re-exported values/functions are copied into exports (under their local
// name) unless shadowed by a local declaration; types and constructors are
// recorded on the returned RegistryReexports pointing to their origin.
func (mr *ModuleRegistry) buildRegistryReexportsLocked(
	modName string,
	file *ast.File,
	exports map[string]*Export,
	localCtors map[string]*elaborate.ConstructorInfo,
) (*RegistryReexports, error) {
	if !hasReexports(file) {
		return nil, nil
	}
	localTypes := make(map[string]bool)
	for _, t := range elaborate.LocalTypeNames(file) {
		localTypes[t] = true
	}
	rx := &RegistryReexports{
		Origins: make(map[string]iface.ReexportOrigin),
		Types:   make(map[string]types.TypeRef),
		Ctors:   make(map[string]*CachedConstructor),
	}
	for _, imp := range file.Imports {
		if imp == nil || !imp.Reexport {
			continue
		}
		srcMod, ok := mr.modules[imp.Path]
		if !ok {
			return nil, fmt.Errorf("module %s not loaded (re-exported by %s)", imp.Path, modName)
		}
		for _, sym := range imp.Symbols {
			local := sym
			if imp.SymbolAliases != nil {
				if alias := imp.SymbolAliases[sym]; alias != "" {
					local = alias
				}
			}
			srcExp := srcMod.Exports[sym]
			srcTypeRef, hasType := srcMod.lookupTypeRef(sym)
			srcCtor := mr.lookupModuleCtorLocked(srcMod, sym)
			if srcExp == nil && !hasType && srcCtor == nil {
				hint := importhint.IMP010Ranked(sym, imp.Path, mr.candidatesForModuleLocked(srcMod))
				return nil, fmt.Errorf("IMP010: symbol %s is not exported by %s (re-exported by %s)%s", sym, imp.Path, modName, hint)
			}
			origin := iface.ReexportOrigin{Module: srcMod.Name, Name: sym, MovedTo: imp.MovedTo}
			if srcMod.Reexports != nil {
				if up, exists := srcMod.Reexports.Origins[sym]; exists {
					origin.Module, origin.Name = up.Module, up.Name
					if origin.MovedTo == "" {
						origin.MovedTo = up.MovedTo
					}
				}
			}
			if err := mr.checkReexportCycleLocked(modName, local, origin); err != nil {
				return nil, err
			}
			if srcExp != nil {
				if _, isLocal := exports[local]; !isLocal {
					exports[local] = &Export{
						Name:   local,
						Scheme: srcExp.Scheme,
						IFC:    srcExp.IFC,
					}
					rx.Origins[local] = origin
				}
			}
			if hasType && !localTypes[local] {
				rx.Types[local] = srcTypeRef
				if _, exists := rx.Origins[local]; !exists {
					if _, isLocal := exports[local]; !isLocal {
						rx.Origins[local] = origin
					}
				}
			}
			if srcCtor != nil {
				if _, isLocal := localCtors[local]; !isLocal {
					rx.Ctors[local] = srcCtor
					if _, exists := rx.Origins[local]; !exists {
						if _, isLocalExp := exports[local]; !isLocalExp {
							rx.Origins[local] = origin
						}
					}
				}
			}
		}
	}
	if len(rx.Origins) == 0 && len(rx.Types) == 0 && len(rx.Ctors) == 0 {
		return nil, nil
	}
	return rx, nil
}

// checkReexportCycleLocked detects re-export cycles (MOD016) that can occur
// when reloading a module to re-export from a module that already re-exports
// from it. Caller holds mr.mu.
func (mr *ModuleRegistry) checkReexportCycleLocked(modName, local string, origin iface.ReexportOrigin) error {
	seen := map[string]bool{modName + "." + local: true}
	cur := origin
	for {
		hop := cur.Module + "." + cur.Name
		if seen[hop] {
			return fmt.Errorf("MOD016: re-export cycle: %s.%s -> %s", modName, local, hop)
		}
		seen[hop] = true
		nextMod, ok := mr.modules[cur.Module]
		if !ok || nextMod.Reexports == nil {
			return nil
		}
		next, exists := nextMod.Reexports.Origins[cur.Name]
		if !exists {
			return nil
		}
		cur = next
	}
}
