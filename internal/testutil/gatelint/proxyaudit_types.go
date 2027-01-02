package gatelint

import (
	"go/ast"
	"go/token"
	"go/types"
)

func (a *packageProxyAnalyzer) isProvablySafeTransport(expr ast.Expr, localSafe, pkgSafe map[types.Object]bool) bool {
	if expr == nil {
		return false
	}
	expr = unwrapParens(expr)
	if u, ok := expr.(*ast.UnaryExpr); ok && u.Op == token.AND {
		return a.isProvablySafeTransport(u.X, localSafe, pkgSafe)
	}
	switch e := expr.(type) {
	case *ast.CompositeLit:
		t := a.info.TypeOf(e)
		if isNetHTTPType(t, true, "Transport") {
			return a.hasNonNilProxy(e)
		}
		return a.isFirstPartyCustomRT(t)
	case *ast.Ident:
		obj := a.info.Uses[e]
		return obj != nil && (localSafe[obj] || pkgSafe[obj] || a.isFirstPartyCustomRT(obj.Type()))
	case *ast.SelectorExpr:
		if sel := a.info.Selections[e]; sel != nil {
			return isNetHTTPType(sel.Type(), false, "RoundTripper") || a.isFirstPartyCustomRT(sel.Type())
		}
		obj := a.info.Uses[e.Sel]
		return obj != nil && (isNetHTTP(obj, "DefaultTransport") || pkgSafe[obj] || a.isFirstPartyCustomRT(obj.Type()))
	case *ast.TypeAssertExpr:
		return a.isProvablySafeTransport(e.X, localSafe, pkgSafe)
	case *ast.CallExpr:
		if a.isNewHTTPTransport(e) {
			return false
		}
		if sel, ok := unwrapParens(e.Fun).(*ast.SelectorExpr); ok && sel.Sel.Name == "Clone" && isNetHTTPType(a.info.TypeOf(e), true, "Transport") {
			return a.isProvablySafeTransport(sel.X, localSafe, pkgSafe)
		}
		if a.isFirstPartyCall(e) {
			res := a.info.TypeOf(e)
			return isNetHTTPType(res, true, "Transport") || isNetHTTPType(res, false, "RoundTripper") || a.isFirstPartyCustomRT(res)
		}
		return a.isFirstPartyCustomRT(a.info.TypeOf(e))
	}
	return false
}

func (a *packageProxyAnalyzer) isFirstPartyCall(call *ast.CallExpr) bool {
	var obj types.Object
	switch fn := unwrapParens(call.Fun).(type) {
	case *ast.Ident:
		obj = a.info.Uses[fn]
	case *ast.SelectorExpr:
		if sel := a.info.Selections[fn]; sel != nil {
			obj = sel.Obj()
		} else {
			obj = a.info.Uses[fn.Sel]
		}
	}
	return obj != nil && obj.Pkg() != nil && a.firstPartyPkgs[obj.Pkg().Path()]
}

func (a *packageProxyAnalyzer) isFirstPartyCustomRT(t types.Type) bool {
	named := namedType(t, true)
	if named == nil || named.Obj() == nil || named.Obj().Pkg() == nil || isInterfaceType(named) {
		return false
	}
	return a.firstPartyPkgs[named.Obj().Pkg().Path()] &&
		(types.Implements(named, a.rtIface) || types.Implements(types.NewPointer(named), a.rtIface))
}

func (a *packageProxyAnalyzer) isNilProxyTransportLit(expr ast.Expr) bool {
	lit, ok := unwrapParens(expr).(*ast.CompositeLit)
	return ok && isNetHTTPType(a.info.TypeOf(lit), true, "Transport") && !a.hasNonNilProxy(lit)
}

func (a *packageProxyAnalyzer) hasNonNilProxy(lit *ast.CompositeLit) bool {
	for _, elt := range lit.Elts {
		if kv, ok := elt.(*ast.KeyValueExpr); ok {
			if key, ok := kv.Key.(*ast.Ident); ok && key.Name == "Proxy" {
				return !a.isNilExpr(kv.Value)
			}
		}
	}
	return false
}

func (a *packageProxyAnalyzer) isNewHTTPTransport(expr ast.Expr) bool {
	call, ok := unwrapParens(expr).(*ast.CallExpr)
	if !ok {
		return false
	}
	id, ok := unwrapParens(call.Fun).(*ast.Ident)
	if !ok {
		return false
	}
	b, ok := a.info.Uses[id].(*types.Builtin)
	return ok && b.Name() == "new" && isNetHTTPType(a.info.TypeOf(call), true, "Transport")
}

func (a *packageProxyAnalyzer) isFieldOn(sel *ast.SelectorExpr, field, httpType string) bool {
	s := a.info.Selections[sel]
	return sel.Sel.Name == field && s != nil && isNetHTTPType(s.Recv(), true, httpType)
}

func (a *packageProxyAnalyzer) isNilExpr(expr ast.Expr) bool {
	expr = unwrapParens(expr)
	if tv, ok := a.info.Types[expr]; ok && tv.IsNil() {
		return true
	}
	id, ok := expr.(*ast.Ident)
	if !ok {
		return false
	}
	_, isNil := a.info.Uses[id].(*types.Nil)
	return isNil
}

func (a *packageProxyAnalyzer) rootObject(expr ast.Expr) types.Object {
	if id, ok := unwrapParens(expr).(*ast.Ident); ok {
		return a.identObj(id)
	}
	return nil
}

func (a *packageProxyAnalyzer) identObj(id *ast.Ident) types.Object {
	if obj := a.info.Defs[id]; obj != nil {
		return obj
	}
	return a.info.Uses[id]
}

func (a *packageProxyAnalyzer) addFinding(rel string, pos token.Pos, fn string, kind FindingKind, detail string) {
	a.findings = append(a.findings, ProxyFinding{
		Path: rel, Line: a.fset.Position(pos).Line, Func: fn, Kind: kind, Detail: detail,
	})
}

func unwrapParens(expr ast.Expr) ast.Expr {
	for {
		p, ok := expr.(*ast.ParenExpr)
		if !ok {
			return expr
		}
		expr = p.X
	}
}

func unwrapAddr(expr ast.Expr) ast.Expr {
	expr = unwrapParens(expr)
	if u, ok := expr.(*ast.UnaryExpr); ok && u.Op == token.AND {
		return unwrapParens(u.X)
	}
	return expr
}

func nodeUsesObject(node ast.Node, target types.Object, info *types.Info) bool {
	found := false
	ast.Inspect(node, func(n ast.Node) bool {
		if found {
			return false
		}
		if id, ok := n.(*ast.Ident); ok && info.Uses[id] == target {
			found = true
			return false
		}
		return true
	})
	return found
}

func namedType(t types.Type, deref bool) *types.Named {
	if t == nil {
		return nil
	}
	t = types.Unalias(t)
	if deref {
		if ptr, ok := t.(*types.Pointer); ok {
			t = types.Unalias(ptr.Elem())
		}
	}
	named, _ := t.(*types.Named)
	return named
}

func isInterfaceType(named *types.Named) bool {
	_, ok := named.Underlying().(*types.Interface)
	return ok
}

func isNetHTTP(obj types.Object, name string) bool {
	return obj != nil && obj.Pkg() != nil && obj.Pkg().Path() == "net/http" && obj.Name() == name
}

func isNetHTTPType(t types.Type, deref bool, name string) bool {
	named := namedType(t, deref)
	return named != nil && isNetHTTP(named.Obj(), name)
}
