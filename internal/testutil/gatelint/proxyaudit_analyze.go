package gatelint

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
)

type packageProxyAnalyzer struct {
	tpkg           *types.Package
	fset           *token.FileSet
	files          []*ast.File
	fileRel        map[*ast.File]string
	info           *types.Info
	rtIface        *types.Interface
	firstPartyPkgs map[string]bool

	pkgVarSafe map[types.Object]bool
	covered    map[ast.Node]bool
	findings   []ProxyFinding
}

func (a *packageProxyAnalyzer) run() []ProxyFinding {
	a.pkgVarSafe = a.computePkgVarSafety()
	for _, f := range a.files {
		rel := a.fileRel[f]
		a.checkCustomRoundTrippers(f, rel)
		for _, decl := range f.Decls {
			switch d := decl.(type) {
			case *ast.GenDecl:
				a.checkGenDecl(d, rel)
			case *ast.FuncDecl:
				if d.Body != nil {
					a.checkFunc(d.Name.Name, d.Type, d.Body, rel)
				}
			}
		}
	}
	return a.findings
}

func (a *packageProxyAnalyzer) computePkgVarSafety() map[types.Object]bool {
	pkgScope := a.tpkg.Scope()
	assigned := map[types.Object][]ast.Expr{}
	cleared := map[types.Object]bool{}
	localSafeAll := map[types.Object]bool{}

	for _, f := range a.files {
		for _, decl := range f.Decls {
			if fn, ok := decl.(*ast.FuncDecl); ok && fn.Body != nil {
				for obj := range a.collectLocalSafeVars(fn.Body, nil) {
					localSafeAll[obj] = true
				}
			}
		}
		ast.Inspect(f, func(n ast.Node) bool {
			switch node := n.(type) {
			case *ast.ValueSpec:
				for i, name := range node.Names {
					if obj := a.info.Defs[name]; obj != nil && obj.Parent() == pkgScope && i < len(node.Values) {
						assigned[obj] = append(assigned[obj], node.Values[i])
					}
				}
			case *ast.AssignStmt:
				forEachAssign(node, func(lhs, rhs ast.Expr) {
					if id, ok := lhs.(*ast.Ident); ok {
						if obj := a.info.Uses[id]; obj != nil && obj.Parent() == pkgScope {
							assigned[obj] = append(assigned[obj], rhs)
						}
					}
					if sel, ok := lhs.(*ast.SelectorExpr); ok && a.isFieldOn(sel, "Proxy", "Transport") && a.isNilExpr(rhs) {
						if obj := a.rootObject(sel.X); obj != nil && obj.Parent() == pkgScope {
							cleared[obj] = true
						}
					}
				})
			}
			return true
		})
	}

	safe := make(map[types.Object]bool)
	for obj, exprs := range assigned {
		if cleared[obj] {
			continue
		}
		hasNonNil, allSafe := false, true
		for _, expr := range exprs {
			if !a.isNilExpr(expr) {
				hasNonNil = true
				if !a.isProvablySafeTransport(expr, localSafeAll, nil) {
					allSafe = false
					break
				}
			}
		}
		if hasNonNil && allSafe {
			safe[obj] = true
		}
	}
	return safe
}

// Shape 5: concrete first-party types implementing net/http.RoundTripper.
func (a *packageProxyAnalyzer) checkCustomRoundTrippers(f *ast.File, rel string) {
	for _, decl := range f.Decls {
		gd, ok := decl.(*ast.GenDecl)
		if !ok || gd.Tok != token.TYPE {
			continue
		}
		for _, spec := range gd.Specs {
			ts, ok := spec.(*ast.TypeSpec)
			if !ok {
				continue
			}
			obj, ok := a.info.Defs[ts.Name].(*types.TypeName)
			if !ok || obj.IsAlias() {
				continue
			}
			named, ok := obj.Type().(*types.Named)
			if !ok || isInterfaceType(named) || isNetHTTP(named.Obj(), "Transport") {
				continue
			}
			if types.Implements(named, a.rtIface) || types.Implements(types.NewPointer(named), a.rtIface) {
				a.addFinding(rel, ts.Pos(), ts.Name.Name, KindCustomRoundTripper,
					fmt.Sprintf("type %s implements net/http.RoundTripper; add a reasoned exemption proving it honors HTTP(S)_PROXY", ts.Name.Name))
			}
		}
	}
}

func (a *packageProxyAnalyzer) checkGenDecl(d *ast.GenDecl, rel string) {
	if d.Tok != token.VAR {
		return
	}
	for _, spec := range d.Specs {
		vs, ok := spec.(*ast.ValueSpec)
		if !ok {
			continue
		}
		if len(vs.Values) == 0 {
			for _, name := range vs.Names {
				if obj := a.info.Defs[name]; obj != nil && isNetHTTPType(obj.Type(), false, "Transport") {
					a.addFinding(rel, vs.Pos(), "", KindZeroTransport,
						fmt.Sprintf("zero-value %s has nil Proxy — construct with Proxy: http.ProxyFromEnvironment", obj.Type()))
				}
			}
			continue
		}
		for _, val := range vs.Values {
			a.inspectSubtree(val, "", nil, nil, nil, rel)
		}
	}
}

func (a *packageProxyAnalyzer) checkFunc(funcName string, funcType *ast.FuncType, body *ast.BlockStmt, rel string) {
	configured, cleared := a.analyzeBlockProxyConfig(body)
	localSafe := a.collectLocalSafeVars(body, configured)
	flaggedVars := make(map[types.Object]bool, len(cleared))
	for obj := range cleared {
		delete(localSafe, obj)
		flaggedVars[obj] = true
	}
	if funcType != nil && funcType.Params != nil {
		for _, field := range funcType.Params.List {
			for _, name := range field.Names {
				if obj := a.info.Defs[name]; obj != nil {
					localSafe[obj] = true
				}
			}
		}
	}
	// Pass A: Shape 3 before Shapes 1 & 2 so `c.Transport = &http.Transport{}` reports once.
	a.inspectPostAssignments(body, funcName, localSafe, rel)
	// Pass B: Shapes 1 & 2 (literals, new, zero-value vars, inline http.Client, nested FuncLits).
	a.inspectSubtree(body, funcName, configured, localSafe, flaggedVars, rel)
	// Pass C: Shape 4 (transport-returning factories).
	a.checkFactoryReturns(funcName, funcType, body, localSafe, flaggedVars, rel)
}

func (a *packageProxyAnalyzer) analyzeBlockProxyConfig(body *ast.BlockStmt) (configured, cleared map[types.Object]bool) {
	configured, cleared = make(map[types.Object]bool), make(map[types.Object]bool)
	ast.Inspect(body, func(n ast.Node) bool {
		if assign, ok := n.(*ast.AssignStmt); ok {
			forEachAssign(assign, func(lhs, rhs ast.Expr) {
				if sel, ok := lhs.(*ast.SelectorExpr); ok && a.isFieldOn(sel, "Proxy", "Transport") && a.isNilExpr(rhs) {
					if obj := a.rootObject(sel.X); obj != nil {
						cleared[obj] = true
					}
				}
			})
		}
		return true
	})

	ast.Inspect(body, func(n ast.Node) bool {
		blk, ok := n.(*ast.BlockStmt)
		if !ok {
			return true
		}
		pending := map[types.Object]bool{}
		for _, stmt := range blk.List {
			if assign, ok := stmt.(*ast.AssignStmt); ok && len(assign.Lhs) == 1 && len(assign.Rhs) == 1 {
				if sel, ok := assign.Lhs[0].(*ast.SelectorExpr); ok {
					if obj := a.rootObject(sel.X); obj != nil && pending[obj] {
						if a.isFieldOn(sel, "Proxy", "Transport") {
							if !a.isNilExpr(assign.Rhs[0]) && !cleared[obj] {
								configured[obj] = true
								delete(pending, obj)
							}
							continue
						}
						if !nodeUsesObject(assign.Rhs[0], obj, a.info) {
							continue
						}
					}
				}
			}
			for obj := range pending {
				if nodeUsesObject(stmt, obj, a.info) {
					delete(pending, obj)
				}
			}
			a.recordPendingTransports(stmt, pending)
		}
		return true
	})
	return configured, cleared
}

func (a *packageProxyAnalyzer) recordPendingTransports(stmt ast.Stmt, pending map[types.Object]bool) {
	switch s := stmt.(type) {
	case *ast.AssignStmt:
		forEachAssign(s, func(lhs, rhs ast.Expr) {
			if id, ok := lhs.(*ast.Ident); ok {
				if obj := a.identObj(id); obj != nil {
					if u := unwrapAddr(rhs); a.isNewHTTPTransport(u) || a.isNilProxyTransportLit(u) {
						pending[obj] = true
					}
				}
			}
		})
	case *ast.DeclStmt:
		if gd, ok := s.Decl.(*ast.GenDecl); ok && gd.Tok == token.VAR {
			for _, spec := range gd.Specs {
				if vs, ok := spec.(*ast.ValueSpec); ok && len(vs.Values) == 0 {
					for _, name := range vs.Names {
						if obj := a.info.Defs[name]; obj != nil && isNetHTTPType(obj.Type(), false, "Transport") {
							pending[obj] = true
						}
					}
				}
			}
		}
	}
}

func (a *packageProxyAnalyzer) collectLocalSafeVars(body *ast.BlockStmt, configured map[types.Object]bool) map[types.Object]bool {
	safe := make(map[types.Object]bool, len(configured))
	for obj := range configured {
		safe[obj] = true
	}
	for pass := 0; pass < 3; pass++ {
		changed := false
		mark := func(id *ast.Ident, rhs ast.Expr) {
			if obj := a.identObj(id); obj != nil && !safe[obj] && a.isProvablySafeTransport(rhs, safe, a.pkgVarSafe) {
				safe[obj] = true
				changed = true
			}
		}
		ast.Inspect(body, func(n ast.Node) bool {
			switch s := n.(type) {
			case *ast.AssignStmt:
				if len(s.Lhs) == 2 && len(s.Rhs) == 1 {
					if id, ok := s.Lhs[0].(*ast.Ident); ok {
						mark(id, s.Rhs[0])
					}
					return true
				}
				forEachAssign(s, func(lhs, rhs ast.Expr) {
					if id, ok := lhs.(*ast.Ident); ok {
						mark(id, rhs)
					}
				})
			case *ast.ValueSpec:
				for i, name := range s.Names {
					if i < len(s.Values) {
						mark(name, s.Values[i])
					}
				}
			}
			return true
		})
		if !changed {
			break
		}
	}
	return safe
}

func (a *packageProxyAnalyzer) inspectPostAssignments(body *ast.BlockStmt, funcName string, localSafe map[types.Object]bool, rel string) {
	ast.Inspect(body, func(n ast.Node) bool {
		if _, isLit := n.(*ast.FuncLit); isLit {
			return false
		}
		assign, ok := n.(*ast.AssignStmt)
		if !ok {
			return true
		}
		forEachAssign(assign, func(lhs, rhs ast.Expr) {
			sel, ok := lhs.(*ast.SelectorExpr)
			if !ok {
				return
			}
			if a.isFieldOn(sel, "Proxy", "Transport") && a.isNilExpr(rhs) {
				a.addFinding(rel, assign.Pos(), funcName, KindProxyNilAssign,
					"assigning nil to http.Transport.Proxy clears proxy routing and dials past HTTP(S)_PROXY")
			} else if a.isFieldOn(sel, "Transport", "Client") && !a.isNilExpr(rhs) && !a.isProvablySafeTransport(rhs, localSafe, a.pkgVarSafe) {
				a.covered[unwrapAddr(rhs)] = true
				a.addFinding(rel, assign.Pos(), funcName, KindPostAssign,
					"post-construction http.Client.Transport assignment does not provably honor HTTP(S)_PROXY")
			}
		})
		return true
	})
}

func (a *packageProxyAnalyzer) inspectSubtree(
	root ast.Node, funcName string, configured, localSafe, flaggedVars map[types.Object]bool, rel string,
) {
	ast.Inspect(root, func(n ast.Node) bool {
		if n == nil {
			return false
		}
		if fl, ok := n.(*ast.FuncLit); ok && n != root {
			a.checkFunc(funcName, fl.Type, fl.Body, rel)
			return false
		}
		switch node := n.(type) {
		case *ast.AssignStmt:
			forEachAssign(node, func(lhs, rhs ast.Expr) {
				if id, ok := lhs.(*ast.Ident); ok {
					if obj := a.identObj(id); obj != nil {
						u := unwrapAddr(rhs)
						if configured[obj] {
							a.covered[u] = true
						} else if flaggedVars != nil && (a.isNewHTTPTransport(u) || a.isNilProxyTransportLit(u)) {
							flaggedVars[obj] = true
						}
					}
				}
			})
		case *ast.ValueSpec:
			if len(node.Values) == 0 {
				for _, name := range node.Names {
					if obj := a.info.Defs[name]; obj != nil && isNetHTTPType(obj.Type(), false, "Transport") && !configured[obj] {
						if flaggedVars != nil {
							flaggedVars[obj] = true
						}
						a.addFinding(rel, node.Pos(), funcName, KindZeroTransport,
							fmt.Sprintf("zero-value %s has nil Proxy — construct with Proxy: http.ProxyFromEnvironment", obj.Type()))
					}
				}
			}
		case *ast.CompositeLit:
			if a.covered[node] {
				return true
			}
			if a.isNilProxyTransportLit(node) {
				a.covered[node] = true
				a.addFinding(rel, node.Pos(), funcName, KindNilProxyLiteral,
					"http.Transport with a nil Proxy dials past HTTP(S)_PROXY — set Proxy: http.ProxyFromEnvironment")
			} else if isNetHTTPType(a.info.TypeOf(node), true, "Client") {
				for _, elt := range node.Elts {
					kv, ok := elt.(*ast.KeyValueExpr)
					if !ok {
						continue
					}
					if key, ok := kv.Key.(*ast.Ident); !ok || key.Name != "Transport" {
						continue
					}
					rhs, u := kv.Value, unwrapAddr(kv.Value)
					if !a.isNilExpr(rhs) && !a.isProvablySafeTransport(rhs, localSafe, a.pkgVarSafe) &&
						!a.isNilProxyTransportLit(u) && !a.isNewHTTPTransport(u) {
						a.covered[u] = true
						a.addFinding(rel, kv.Pos(), funcName, KindPostAssign,
							"http.Client.Transport field assigned an unverified transport — set Proxy: http.ProxyFromEnvironment")
					}
				}
			}
		case *ast.CallExpr:
			if !a.covered[node] && a.isNewHTTPTransport(node) {
				a.covered[node] = true
				a.addFinding(rel, node.Pos(), funcName, KindNewTransport,
					"new(http.Transport) initializes Proxy to nil and dials past HTTP(S)_PROXY — set Proxy: http.ProxyFromEnvironment")
			}
		}
		return true
	})
}

// Shape 4: functions returning *http.Transport / http.Transport / http.RoundTripper.
func (a *packageProxyAnalyzer) checkFactoryReturns(
	funcName string, funcType *ast.FuncType, body *ast.BlockStmt, localSafe, flaggedVars map[types.Object]bool, rel string,
) {
	if funcType == nil || funcType.Results == nil {
		return
	}
	type resultSlot struct {
		index int
		name  types.Object
		typ   types.Type
	}
	var slots []resultSlot
	idx := 0
	for _, field := range funcType.Results.List {
		t := a.info.TypeOf(field.Type)
		isTarget := isNetHTTPType(t, true, "Transport") || isNetHTTPType(t, false, "RoundTripper")
		if len(field.Names) == 0 {
			if isTarget {
				slots = append(slots, resultSlot{index: idx, typ: t})
			}
			idx++
			continue
		}
		for _, name := range field.Names {
			if isTarget {
				slots = append(slots, resultSlot{index: idx, name: a.info.Defs[name], typ: t})
			}
			idx++
		}
	}
	if len(slots) == 0 {
		return
	}

	ast.Inspect(body, func(n ast.Node) bool {
		if _, isLit := n.(*ast.FuncLit); isLit {
			return false
		}
		ret, ok := n.(*ast.ReturnStmt)
		if !ok {
			return true
		}
		if len(ret.Results) == 0 {
			for _, slot := range slots {
				if slot.name != nil && !localSafe[slot.name] && !flaggedVars[slot.name] {
					a.addFinding(rel, ret.Pos(), funcName, KindTransportFactory,
						fmt.Sprintf("transport factory %q returns %s without a provably configured Proxy", funcName, slot.typ))
				}
			}
			return true
		}
		for _, slot := range slots {
			if slot.index >= len(ret.Results) {
				continue
			}
			expr, u := ret.Results[slot.index], unwrapAddr(ret.Results[slot.index])
			if obj := a.rootObject(u); obj != nil && flaggedVars[obj] {
				continue
			}
			if !a.isNilExpr(expr) && !a.covered[u] && !a.isProvablySafeTransport(expr, localSafe, a.pkgVarSafe) {
				a.addFinding(rel, ret.Pos(), funcName, KindTransportFactory,
					fmt.Sprintf("transport factory %q returns unverified %s — must provably honor HTTP(S)_PROXY", funcName, slot.typ))
			}
		}
		return true
	})
}

func forEachAssign(s *ast.AssignStmt, fn func(lhs, rhs ast.Expr)) {
	for i := 0; i < len(s.Lhs) && i < len(s.Rhs); i++ {
		fn(s.Lhs[i], s.Rhs[i])
	}
}
