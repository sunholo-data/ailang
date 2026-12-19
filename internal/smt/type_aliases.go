package smt

import "github.com/sunholo-data/ailang/internal/ast"

// collectASTTypeAliases collects nullary type alias declarations (`type Q = P`)
// across files, first-wins so the root module takes priority over imports.
func collectASTTypeAliases(files ...*ast.File) map[string]ast.Type {
	aliases := make(map[string]ast.Type)
	for _, file := range files {
		if file == nil {
			continue
		}
		for _, decl := range file.Decls {
			td, ok := decl.(*ast.TypeDecl)
			if !ok || len(td.TypeParams) > 0 {
				continue
			}
			alias, ok := td.Definition.(*ast.TypeAlias)
			if !ok || alias.Target == nil {
				continue
			}
			if _, exists := aliases[td.Name]; !exists {
				aliases[td.Name] = alias.Target
			}
		}
	}
	return aliases
}

// resolveASTTypeAliases follows nullary type alias chains (`R -> Q -> P`)
// with a cycle guard, returning a resolved copy without mutating the input AST.
// Record declarations (`type P = { x: int }`) are *ast.RecordType, not
// *ast.TypeAlias, so chains terminate at P and share P's SMT sort.
func resolveASTTypeAliases(t ast.Type, aliases map[string]ast.Type) ast.Type {
	if t == nil || len(aliases) == 0 {
		return t
	}
	return resolveASTTypeAliasesLoop(t, aliases, make(map[string]bool))
}

func resolveASTTypeAliasesLoop(t ast.Type, aliases map[string]ast.Type, visiting map[string]bool) ast.Type {
	if t == nil {
		return nil
	}
	switch ty := t.(type) {
	case *ast.SimpleType:
		target, ok := aliases[ty.Name]
		if !ok || visiting[ty.Name] {
			return ty
		}
		visiting[ty.Name] = true
		resolved := resolveASTTypeAliasesLoop(target, aliases, visiting)
		delete(visiting, ty.Name)
		return resolved
	case *ast.ListType:
		elem := resolveASTTypeAliasesLoop(ty.Element, aliases, visiting)
		if elem == ty.Element {
			return ty
		}
		cp := *ty
		cp.Element = elem
		return &cp
	case *ast.ArrayType:
		elem := resolveASTTypeAliasesLoop(ty.Element, aliases, visiting)
		if elem == ty.Element {
			return ty
		}
		cp := *ty
		cp.Element = elem
		return &cp
	case *ast.TypeApp:
		if len(ty.Args) == 0 {
			if target, ok := aliases[ty.Constructor]; ok && !visiting[ty.Constructor] {
				visiting[ty.Constructor] = true
				resolved := resolveASTTypeAliasesLoop(target, aliases, visiting)
				delete(visiting, ty.Constructor)
				return resolved
			}
			return ty
		}
		changed := false
		args := make([]ast.Type, len(ty.Args))
		for i, a := range ty.Args {
			ra := resolveASTTypeAliasesLoop(a, aliases, visiting)
			args[i] = ra
			if ra != a {
				changed = true
			}
		}
		if !changed {
			return ty
		}
		cp := *ty
		cp.Args = args
		return &cp
	case *ast.RecordType:
		changed := false
		fields := make([]*ast.RecordField, len(ty.Fields))
		for i, f := range ty.Fields {
			if f == nil {
				continue
			}
			rt := resolveASTTypeAliasesLoop(f.Type, aliases, visiting)
			if rt != f.Type {
				changed = true
				fcp := *f
				fcp.Type = rt
				fields[i] = &fcp
			} else {
				fields[i] = f
			}
		}
		if !changed {
			return ty
		}
		cp := *ty
		cp.Fields = fields
		return &cp
	case *ast.TupleType:
		changed := false
		elems := make([]ast.Type, len(ty.Elements))
		for i, el := range ty.Elements {
			rel := resolveASTTypeAliasesLoop(el, aliases, visiting)
			elems[i] = rel
			if rel != el {
				changed = true
			}
		}
		if !changed {
			return ty
		}
		cp := *ty
		cp.Elements = elems
		return &cp
	case *ast.LabelledType:
		base := resolveASTTypeAliasesLoop(ty.Base, aliases, visiting)
		if base == ty.Base {
			return ty
		}
		cp := *ty
		cp.Base = base
		return &cp
	default:
		return ty
	}
}

// resolveFuncDeclAliases returns fd with parameter and return types resolved
// through aliases, cloning only when a type actually changes.
func resolveFuncDeclAliases(fd *ast.FuncDecl, aliases map[string]ast.Type) *ast.FuncDecl {
	if fd == nil || len(aliases) == 0 {
		return fd
	}
	changed := false
	ret := resolveASTTypeAliases(fd.ReturnType, aliases)
	if ret != fd.ReturnType {
		changed = true
	}
	var params []*ast.Param
	for i, p := range fd.Params {
		if p == nil {
			continue
		}
		pt := resolveASTTypeAliases(p.Type, aliases)
		if pt != p.Type {
			if params == nil {
				params = make([]*ast.Param, len(fd.Params))
				copy(params, fd.Params[:i])
			}
			pcp := *p
			pcp.Type = pt
			params[i] = &pcp
			changed = true
		} else if params != nil {
			params[i] = p
		}
	}
	if !changed {
		return fd
	}
	cp := *fd
	cp.ReturnType = ret
	if params != nil {
		cp.Params = params
	}
	return &cp
}
