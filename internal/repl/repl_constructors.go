package repl

import (
	"fmt"
	"maps"

	"github.com/sunholo-data/ailang/internal/ast"
	"github.com/sunholo-data/ailang/internal/core"
	"github.com/sunholo-data/ailang/internal/runtime"
	"github.com/sunholo-data/ailang/internal/types"
)

// Constructors are compiled as ADT factories, not runtime value exports.
func (mr *ModuleRegistry) promptConstructors(mod *RegisteredModule) map[string]*CachedConstructor {
	mr.mu.RLock()
	defer mr.mu.RUnlock()
	out := make(map[string]*CachedConstructor)
	for _, c := range mr.constructors {
		if c.Module == mod.Name {
			out[c.CtorName] = c
		}
	}
	if mod.Reexports != nil {
		maps.Copy(out, mod.Reexports.Ctors)
	}
	return out
}

func (r *REPL) bindConstructor(name string, c *CachedConstructor) {
	if r.constructors == nil {
		r.constructors = make(map[string]*CachedConstructor)
	}
	r.constructors[name] = c
}

// Each input gets a fresh checker. Register the same factory schemes and
// pattern metadata as the module loader, limited to the prompt's bindings.
func (r *REPL) registerConstructorTypes(tc *types.CoreTypeChecker) {
	if len(r.constructors) == 0 {
		return
	}
	names, modules := map[string]string{}, map[string]string{}
	params := map[string]int{}
	for bind, c := range r.constructors {
		if bind == c.CtorName {
			names[c.CtorName], modules[c.CtorName] = c.TypeName, c.Module
		}
		params[types.NominalKey(c.Module, c.TypeName)] = c.TypeParamCount
		key := core.ADTFactoryKey(c.Module, c.TypeName, c.CtorName)
		tc.SetGlobalType(key, types.BuildConstructorFactoryScheme(c.Module, c.TypeName, c.Arity, c.TypeParamCount, c.TypeParamNames, c.FieldTypes))
	}
	tc.SetConstructorTypes(names)
	tc.SetConstructorModules(modules)
	tc.SetADTTypeParams(params)
}

// The VM needs the declarations for its tag tables. All prompt inputs share
// one module identity, so extending it must preserve the earlier types.
func (r *REPL) declareConstructors(module string, file *ast.File, local map[string]*CachedConstructor) error {
	decls := r.typeDecls
	for _, stmt := range file.Statements {
		td, ok := stmt.(*ast.TypeDecl)
		if !ok {
			continue
		}
		for _, old := range decls {
			if old.(*ast.TypeDecl).Name == td.Name {
				return fmt.Errorf("type %s already declared in this session", td.Name)
			}
		}
		decls = append(decls, td)
	}
	for _, c := range local {
		if prev := r.constructors[c.CtorName]; prev != nil && prev.Module == module {
			return fmt.Errorf("constructor %s already declared in this session", c.CtorName)
		}
	}
	iface := declaredTypes(module, nil, nil, r.constructors)
	maps.Copy(iface.Constructors, declaredTypes(module, nil, nil, local).Constructors)
	if err := r.registry.session.Load(module, runtime.SessionModule{Core: &core.Program{}, File: &ast.File{Statements: decls}, Interface: iface}); err != nil {
		return err
	}
	r.registry.session.Settle(false)
	r.typeDecls = decls
	for _, c := range local {
		r.bindConstructor(c.CtorName, c)
		if r.importedFrom == nil {
			r.importedFrom = make(map[string]string)
		}
		r.importedFrom[c.CtorName] = module
	}
	return nil
}
