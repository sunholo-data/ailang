package repl

import (
	"fmt"
	"sort"
	"strings"

	"github.com/sunholo-data/ailang/internal/ast"
	"github.com/sunholo-data/ailang/internal/core"
	"github.com/sunholo-data/ailang/internal/elaborate"
	"github.com/sunholo-data/ailang/internal/importhint"
	"github.com/sunholo-data/ailang/internal/types"
)

// checkScriptImports is MOD018 in the registry, as in the CLI pipeline
// (pipeline/script_imports.go): a module may not import a loaded script, a
// module whose top level evaluates an expression (elaborate.ScriptExpr).
func (mr *ModuleRegistry) checkScriptImports(name string, file *ast.File) error {
	if file == nil {
		return nil
	}
	mr.mu.RLock()
	defer mr.mu.RUnlock()
	for _, imp := range file.Imports {
		if imp == nil || imp.Implicit {
			continue
		}
		if mod, ok := mr.modules[imp.Path]; ok && mod.Script != nil {
			return elaborate.ImportScriptError(name+".ail", imp, imp.Path, mod.Script)
		}
	}
	return nil
}

// checkImportedSymbols reports IMP010 when a module imports a named symbol
// from a loaded module that does not export it as a value, type, or constructor
// (#2559). Without this check, missing or unexported symbols fell through to
// type checking and surfaced as "undefined global variable".
func (mr *ModuleRegistry) checkImportedSymbols(file *ast.File) error {
	if file == nil {
		return nil
	}
	mr.mu.RLock()
	defer mr.mu.RUnlock()
	for _, imp := range file.Imports {
		if imp == nil || imp.Implicit {
			continue
		}
		mod, ok := mr.modules[imp.Path]
		if !ok {
			continue
		}
		if mod.Broken != nil {
			return mod.Broken
		}
		for _, sym := range imp.Symbols {
			if _, exists := mod.Exports[sym]; exists {
				continue
			}
			if _, hasType := mod.lookupTypeRef(sym); hasType || types.IsStructuralTypeOf(sym, imp.Path) {
				continue
			}
			if mr.lookupModuleCtorLocked(mod, sym) != nil {
				continue
			}
			hint := importhint.IMP010Ranked(sym, imp.Path, mr.candidatesForModuleLocked(mod))
			return fmt.Errorf("IMP010: symbol '%s' not exported by '%s'%s", sym, imp.Path, hint)
		}
	}
	return nil
}

// candidatesForModuleLocked builds sorted typed importhint candidates for a
// loaded REPL module. Caller holds mr.mu.
func (mr *ModuleRegistry) candidatesForModuleLocked(mod *RegisteredModule) []importhint.Candidate {
	if mod == nil {
		return nil
	}
	var cands []importhint.Candidate
	for name, exp := range mod.Exports {
		sig := ""
		if exp != nil && exp.Scheme != nil && exp.Scheme.Type != nil {
			sig = types.SafeTypeString(exp.Scheme.Type)
		}
		cands = append(cands, importhint.Candidate{Name: name, Sig: sig, Kind: "func"})
	}
	for _, tname := range mod.TypeNames {
		cands = append(cands, importhint.Candidate{Name: tname, Sig: "type", Kind: "type"})
	}
	if mod.Reexports != nil {
		for tname := range mod.Reexports.Types {
			cands = append(cands, importhint.Candidate{Name: tname, Sig: "type", Kind: "type"})
		}
		for cname, ctor := range mod.Reexports.Ctors {
			cands = append(cands, importhint.Candidate{Name: cname, Sig: formatCachedCtorSig(ctor), Kind: "ctor"})
		}
	}
	prefix := mod.Name + "."
	for key, ctor := range mr.constructors {
		if !strings.HasPrefix(key, prefix) || ctor == nil {
			continue
		}
		cands = append(cands, importhint.Candidate{Name: ctor.CtorName, Sig: formatCachedCtorSig(ctor), Kind: "ctor"})
	}
	sort.Slice(cands, func(i, j int) bool { return cands[i].Name < cands[j].Name })
	return cands
}

func formatCachedCtorSig(ctor *CachedConstructor) string {
	if ctor == nil {
		return ""
	}
	res := ctor.TypeName
	if len(ctor.TypeParamNames) > 0 {
		res = fmt.Sprintf("%s[%s]", ctor.TypeName, strings.Join(ctor.TypeParamNames, ", "))
	}
	if len(ctor.FieldTypes) == 0 {
		return res
	}
	if len(ctor.FieldTypes) == 1 {
		return fmt.Sprintf("%s -> %s", types.SafeTypeString(ctor.FieldTypes[0]), res)
	}
	fields := make([]string, len(ctor.FieldTypes))
	for i, ft := range ctor.FieldTypes {
		fields[i] = types.SafeTypeString(ft)
	}
	return fmt.Sprintf("(%s) -> %s", strings.Join(fields, ", "), res)
}

// normalizeModuleBindingDecls rewrites headerless module `let x = v` bindings
// (elaborated via Elaborate as `let x = v in ()`) to `let x = v in x`, matching
// ElaborateFile. Without this, core.IsModuleDecl returns false, so literal-only
// module constants like `let k = 5` fail to default and export an unconstrained
// type variable αN (#2559). Non-binding script expressions are left untouched.
func normalizeModuleBindingDecls(decls []core.CoreExpr, binding []bool) {
	for i, decl := range decls {
		if binding != nil && !binding[i] {
			continue
		}
		l, ok := decl.(*core.Let)
		if !ok {
			continue
		}
		lit, isLit := l.Body.(*core.Lit)
		if !isLit || lit.Kind != core.UnitLit {
			continue
		}
		l.Body = &core.Var{
			CoreNode: lit.CoreNode,
			Name:     l.Name,
		}
	}
}

// extractDeclScheme reads a declaration's inferred scheme from typeEnv.
// Non-value lets (e.g., `let k = 1 + 2`) are stored as bare types.Type rather
// than *types.Scheme (value restriction); wrap them as a monomorphic Scheme so
// exports never carry a nil scheme (#2559).
func extractDeclScheme(typeEnv *types.TypeEnv, name string) *types.Scheme {
	result, err := typeEnv.Lookup(name)
	if err != nil {
		return nil
	}
	switch v := result.(type) {
	case *types.Scheme:
		return v
	case types.Type:
		return &types.Scheme{Type: v}
	default:
		return nil
	}
}

// buildCachedCtors converts elaborated local constructor metadata into the
// registry's module-qualified cache format so both Step 7 evaluation and
// post-load registration share the exact same table (#2559).
func buildCachedCtors(elabCtors map[string]*elaborate.ConstructorInfo) map[string]*CachedConstructor {
	if len(elabCtors) == 0 {
		return nil
	}
	out := make(map[string]*CachedConstructor, len(elabCtors))
	for ctorName, ctorInfo := range elabCtors {
		out[ctorKey(ctorInfo.Module, ctorName)] = &CachedConstructor{
			TypeName:       ctorInfo.TypeName,
			Module:         ctorInfo.Module,
			CtorName:       ctorInfo.CtorName,
			Arity:          ctorInfo.Arity,
			TypeParamCount: ctorInfo.TypeParamCount,
			TypeParamNames: ctorInfo.TypeParamNames,
			FieldTypes:     ctorInfo.FieldTypes,
		}
	}
	return out
}

// bindingDecls reports, for each top-level Core declaration of a script,
// whether it is a module binding (a `let`/`letrec` without `in`) whose name
// the module may bind and export. A script's other top-level expressions —
// a `let … in …`, a block — elaborate to a core.Let named like the binding
// they shadow, but their value is the expression's result: binding or
// exporting it under that name exported the wrong value (#2548 review). A
// file that is not a script elaborates only bindings: nil (all of them).
//
// The script path elaborates one declaration per top-level expression, in
// order (Elaborator.Elaborate / ElaborateFile's expression path); a count
// that does not match is an internal error, not a reason to guess.
func bindingDecls(file *ast.File, decls []core.CoreExpr) ([]bool, error) {
	if elaborate.ScriptExpr(file) == nil {
		return nil, nil
	}
	var binding []bool
	for _, node := range file.Statements {
		if expr, ok := node.(ast.Expr); ok {
			binding = append(binding, elaborate.IsModuleBinding(expr))
		}
	}
	if len(binding) != len(decls) {
		return nil, fmt.Errorf("internal error: script has %d top-level expressions but %d declarations", len(binding), len(decls))
	}
	return binding, nil
}
