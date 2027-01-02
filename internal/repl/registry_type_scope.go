package repl

import (
	"sort"

	"github.com/sunholo-data/ailang/internal/ast"
	"github.com/sunholo-data/ailang/internal/elaborate"
	"github.com/sunholo-data/ailang/internal/types"
)

// typeScope builds the type-name resolver of a module loaded into the
// registry. The precedence is types.TypeScope's (the CLI pipeline's): the
// module's own types, types named by a selective import, built-ins and the
// prelude, the types of directly imported modules, then the types of every
// other loaded module (the registry has no import closure; every loaded
// module is reachable). Two candidates at one step are TC_AMBIGUOUS_TYPE_001.
//
// Two explicit imports binding one bare type name to different modules are
// MOD015, as in the CLI pipeline (returned as the error).
func (mr *ModuleRegistry) typeScope(name string, file *ast.File) (*types.TypeScope, error) {
	s := types.NewTypeScope(name)
	for _, n := range elaborate.LocalTypeNames(file) {
		s.BindLocal(n)
	}
	mr.mu.RLock()
	defer mr.mu.RUnlock()
	declares := func(modName, typeName string) (types.TypeRef, bool) {
		mod, ok := mr.modules[modName]
		if !ok {
			return types.TypeRef{}, false
		}
		return mod.lookupTypeRef(typeName)
	}
	direct := map[string]bool{}
	sites := map[string]elaborate.ImportSite{}
	if file != nil {
		for _, imp := range file.Imports {
			direct[imp.Path] = true
			for _, sym := range imp.Symbols {
				ref, ok := declares(imp.Path, sym)
				if !ok {
					continue
				}
				bind := sym
				if alias, ok := imp.SymbolAliases[sym]; ok {
					bind = alias
				}
				site := elaborate.ImportSite{Path: imp.Path, Sym: sym, Pos: imp.Pos}
				if prev, dup := sites[bind]; dup && (prev.Path != imp.Path || prev.Sym != sym) {
					first, second := prev, site
					if second.Path < first.Path {
						first, second = second, first
					}
					return nil, elaborate.ImportImportCollision(file, "type", bind, first, second)
				}
				sites[bind] = site
				s.BindExplicit(bind, ref)
			}
		}
	}
	for modName, mod := range mr.modules {
		if modName == name {
			continue
		}
		for _, t := range mod.TypeNames {
			ref := types.TypeRef{Module: modName, Name: t}
			if direct[modName] {
				s.AddDirect(ref)
			} else {
				s.AddClosure(ref)
			}
		}
		if mod.Reexports != nil {
			for aliasName, ref := range mod.Reexports.Types {
				if direct[modName] {
					s.AddDirectVia(aliasName, ref, modName)
				} else {
					s.AddClosureVia(aliasName, ref, modName)
				}
			}
		}
	}
	return s, nil
}

// constructorsInScope decides, for each constructor name the registry knows,
// which loaded module's constructor a module being loaded means — with the
// CLI pipeline's rule: imported by name > offered by exactly one directly
// imported module > offered by exactly one loaded module. A name two modules
// offer at the deciding step is returned in ambiguous (patterns resolve it by
// the scrutinee's type; an expression using it is TC_AMBIGUOUS_CTOR_001).
// Caller holds mr.mu.
//
// Two explicit imports binding one bare constructor name to different modules
// are MOD015.
func (mr *ModuleRegistry) constructorsInScope(name string, file *ast.File) (chosen map[string]*CachedConstructor, ambiguous map[string][]types.CtorCandidate, err error) {
	byName := map[string][]*CachedConstructor{}
	for _, c := range mr.constructors {
		if c.Module == name {
			continue // reloading: the module's own constructors are declared again
		}
		byName[c.CtorName] = append(byName[c.CtorName], c)
	}
	explicit := map[string]*CachedConstructor{}
	sites := map[string]elaborate.ImportSite{}
	direct := map[string]bool{}
	if file != nil {
		for _, imp := range file.Imports {
			direct[imp.Path] = true
			mod := mr.modules[imp.Path]
			for _, sym := range imp.Symbols {
				c := mr.constructors[ctorKey(imp.Path, sym)]
				if c == nil && mod != nil && mod.Reexports != nil {
					c = mod.Reexports.Ctors[sym]
					if ref, ok := mod.Reexports.Types[sym]; ok {
						direct[ref.Module] = true
					}
				}
				if c != nil {
					bind := sym
					if alias, ok := imp.SymbolAliases[sym]; ok {
						bind = alias
					}
					site := elaborate.ImportSite{Path: imp.Path, Sym: sym, Pos: imp.Pos}
					if prev, dup := sites[bind]; dup && (prev.Path != imp.Path || prev.Sym != sym) {
						first, second := prev, site
						if second.Path < first.Path {
							first, second = second, first
						}
						return nil, nil, elaborate.ImportImportCollision(file, "constructor", bind, first, second)
					}
					sites[bind] = site
					explicit[bind] = c
				}
			}
			if imp.ModuleAlias != "" && mod != nil && mod.Reexports != nil {
				for _, c := range mod.Reexports.Ctors {
					if c != nil {
						direct[c.Module] = true
					}
				}
			}
		}
	}
	chosen = map[string]*CachedConstructor{}
	ambiguous = map[string][]types.CtorCandidate{}
	for bind, c := range explicit {
		chosen[bind] = c
	}
	for ctorName, cands := range byName {
		if _, ok := chosen[ctorName]; ok {
			continue
		}
		var near []*CachedConstructor
		for _, c := range cands {
			if direct[c.Module] {
				near = append(near, c)
			}
		}
		pick := near
		if len(pick) == 0 {
			pick = cands
		}
		if len(pick) == 1 {
			chosen[ctorName] = pick[0]
			continue
		}
		sort.Slice(pick, func(i, j int) bool { return pick[i].Module < pick[j].Module })
		list := make([]types.CtorCandidate, len(pick))
		for i, c := range pick {
			list[i] = types.CtorCandidate{Module: c.Module, TypeName: c.TypeName, Arity: c.Arity}
		}
		ambiguous[ctorName] = list // no candidate is "chosen": the typechecker decides
	}
	return chosen, ambiguous, nil
}

// ctorKey keys the registry's constructor table: one entry per (module,
// constructor), so loading a module that declares a same-named constructor no
// longer replaces another module's.
func ctorKey(module, ctor string) string { return module + "::" + ctor }

// exportedConstructors keeps private ADTs out of qualified access (#3019).
func exportedConstructors(file *ast.File, local map[string]*CachedConstructor, rx *RegistryReexports) map[string]*CachedConstructor {
	if file == nil || (len(local) == 0 && rx == nil) {
		return nil
	}
	public := map[string]bool{}
	for _, nodes := range [][]ast.Node{file.Decls, file.Statements} {
		for _, node := range nodes {
			if td, ok := node.(*ast.TypeDecl); ok && td.Exported {
				public[td.Name] = true
			}
		}
	}
	out := make(map[string]*CachedConstructor)
	if rx != nil {
		for name, ctor := range rx.Ctors {
			out[name] = ctor
		}
	}
	for _, ctor := range local {
		if public[ctor.TypeName] {
			out[ctor.CtorName] = ctor
		}
	}
	return out
}
