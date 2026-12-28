package repl

import (
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/sunholo-data/ailang/internal/ast"
	"github.com/sunholo-data/ailang/internal/iface"
	"github.com/sunholo-data/ailang/internal/types"
)

// LoadModule compiles and registers a module from source code, and returns the
// names of its exports.
//
// If the module was loaded before, the new one takes its place, and the modules
// that import it are compiled again to use it. One of those that no longer compiles
// cannot be used until it is loaded again, or the module that it imports is.
func (mr *ModuleRegistry) LoadModule(name, sourceCode string) ([]string, error) {
	before, again := mr.GetModule(name)
	exports, err := mr.load(name, sourceCode)
	if err != nil || !again {
		return exports, err
	}
	after, _ := mr.GetModule(name)
	otherTypes := !sameTypes(before.Types, after.Types)
	for _, mod := range mr.importersOf(name) {
		var err error
		types.WithOwnTypeCheckBudget(mod.Name, func() { _, err = mr.load(mod.Name, mod.Source) })
		if err != nil {
			broken := *mod
			broken.Broken = fmt.Errorf("module %s does not work with %s, which was loaded again: %w", mod.Name, name, err)
			mr.mu.Lock()
			mr.modules[mod.Name] = &broken
			mr.mu.Unlock()
		}
	}
	mr.session.Settle(otherTypes)
	return exports, nil
}

// importersOf returns the modules that import name, also through others. Each comes
// after those that it imports itself.
func (mr *ModuleRegistry) importersOf(name string) []*RegisteredModule {
	mr.mu.RLock()
	defer mr.mu.RUnlock()
	all := make([]string, 0, len(mr.modules))
	for path := range mr.modules {
		all = append(all, path)
	}
	sort.Strings(all)
	var out []*RegisteredModule
	reaches := map[string]bool{name: true}
	seen := map[string]bool{name: true}
	var visit func(path string) bool
	visit = func(path string) bool {
		mod := mr.modules[path]
		if seen[path] || mod == nil {
			return reaches[path]
		}
		seen[path] = true // also ends a cycle, which modules loaded one by one can form
		for _, imported := range mod.Imports {
			reaches[path] = visit(imported) || reaches[path]
		}
		if reaches[path] {
			out = append(out, mod)
		}
		return reaches[path]
	}
	for _, path := range all {
		visit(path)
	}
	return out
}

func importedPaths(file *ast.File) []string {
	if file == nil {
		return nil
	}
	var paths []string
	for _, imp := range file.Imports {
		if imp != nil && !slices.Contains(paths, imp.Path) {
			paths = append(paths, imp.Path)
		}
	}
	return paths
}

// declaredTypes describes the types that a module declares.
func declaredTypes(module string, aliases map[string]types.Type, params map[string][]string, ctors map[string]*CachedConstructor) *iface.Iface {
	out := iface.NewIface(module)
	for name, t := range aliases {
		out.TypeAliases[name], out.AliasParams[name] = t, params[name]
	}
	for _, c := range ctors {
		if c.Module != module {
			continue
		}
		var result types.Type = &types.TCon{Name: c.TypeName, Module: module}
		if len(c.TypeParamNames) > 0 {
			args := make([]types.Type, len(c.TypeParamNames))
			for i, p := range c.TypeParamNames {
				args[i] = &types.TVar2{Name: p, Kind: types.Star}
			}
			result = &types.TApp{Constructor: result, Args: args}
		}
		out.Constructors[c.CtorName] = &iface.ConstructorScheme{TypeName: c.TypeName, CtorName: c.CtorName, FieldTypes: c.FieldTypes, ResultType: result, Arity: c.Arity}
	}
	return out
}

// sameTypes reports whether two forms of a module declare the same types.
func sameTypes(a, b *iface.Iface) bool {
	return describeTypes(a) == describeTypes(b)
}

func describeTypes(m *iface.Iface) string {
	var lines []string
	for name, t := range m.TypeAliases {
		lines = append(lines, fmt.Sprintf("%s%v = %s", name, m.AliasParams[name], t))
	}
	for name, c := range m.Constructors {
		lines = append(lines, fmt.Sprintf("%s | %s %v", c.ResultType, name, c.FieldTypes))
	}
	sort.Strings(lines)
	return strings.Join(lines, "\n")
}
