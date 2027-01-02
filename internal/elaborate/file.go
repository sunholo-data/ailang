package elaborate

import (
	"fmt"
	"strings"

	"github.com/sunholo-data/ailang/internal/ast"
	"github.com/sunholo-data/ailang/internal/core"
	"github.com/sunholo-data/ailang/internal/errors"
)

// checkDuplicateModuleBindings enforces MOD007: no two module-scope declarations
// may share a name once lets and funcs occupy one declaration space (#366). It
// reports the FIRST collision with both declaration positions. Ordering: a let
// colliding with an earlier-declared func (or another let) is reported at the
// let's position, citing the func/let it collides with.
func checkDuplicateModuleBindings(file *ast.File, lets []*ModuleLet, funcs []*FuncSig) error {
	// Position of each module func by name; also catches collisions between
	// user-written functions and synthesized functions (e.g. deriving (Json)).
	funcPos := make(map[string]ast.Pos, len(funcs))
	for _, f := range funcs {
		if f.FuncDecl != nil {
			if prevPos, dup := funcPos[f.Name]; dup {
				return fmt.Errorf("Error %s: func '%s' is declared twice (at %s and %s) "+
					"— a module-scope name may have only one binding.\n"+
					"  Fix: rename or remove the duplicate (deriving (Json) synthesizes encode<Type> and decode<Type>)",
					errors.MOD007, f.Name, posString(prevPos), posString(f.FuncDecl.Position()))
			}
			funcPos[f.Name] = f.FuncDecl.Position()
		}
	}

	seenLet := make(map[string]ast.Pos, len(lets))
	for _, l := range lets {
		if fpos, isFunc := funcPos[l.Name]; isFunc {
			return fmt.Errorf("Error %s: '%s' is declared as both a module-level let (at %s) "+
				"and a func (at %s) — a module-scope name may have only one binding.\n"+
				"  Fix: rename one of them, or fold the let into the func body",
				errors.MOD007, l.Name, posString(l.Pos), posString(fpos))
		}
		if lpos, isLet := seenLet[l.Name]; isLet {
			return fmt.Errorf("Error %s: module-level let '%s' is declared twice (at %s and %s) "+
				"— a module-scope name may have only one binding.\n"+
				"  Fix: rename or remove the duplicate",
				errors.MOD007, l.Name, posString(lpos), posString(l.Pos))
		}
		seenLet[l.Name] = l.Pos
	}
	return nil
}

// posString renders a declaration position as line:col for MOD007 messages.
func posString(p ast.Pos) string {
	return fmt.Sprintf("%d:%d", p.Line, p.Column)
}

// Elaborate transforms a surface program to Core ANF
func (e *Elaborator) Elaborate(prog *ast.Program) (*core.Program, error) {
	// Check new File structure first (for REPL and bare expressions)
	if prog.File != nil && prog.File.Module == nil && len(prog.File.Statements) > 0 {
		// First, process type declarations to register constructors
		for _, stmt := range prog.File.Statements {
			if typeDecl, ok := stmt.(*ast.TypeDecl); ok {
				_, err := e.elaborateTypeDecl(typeDecl)
				if err != nil {
					return nil, fmt.Errorf("failed to process type declaration %s: %w", typeDecl.Name, err)
				}
			}
		}

		// Process bare expressions from REPL
		var coreDecls []core.CoreExpr
		for _, stmt := range prog.File.Statements {
			if expr, ok := stmt.(ast.Expr); ok {
				coreExpr, err := e.elaborateExpr(expr)
				if err != nil {
					return nil, err
				}
				if coreExpr != nil {
					coreDecls = append(coreDecls, coreExpr)
				}
			}
		}
		return &core.Program{Decls: coreDecls, Meta: make(map[string]*core.DeclMeta)}, nil
	}

	// Legacy: check Module field
	if prog.Module == nil {
		// For simple expressions without a module, return empty program
		// Use ElaborateExpr for bare expressions
		return &core.Program{Meta: make(map[string]*core.DeclMeta)}, nil
	}

	var coreDecls []core.CoreExpr
	for _, decl := range prog.Module.Decls {
		coreExpr, err := e.elaborateNode(decl)
		if err != nil {
			return nil, err
		}
		if coreExpr != nil {
			coreDecls = append(coreDecls, coreExpr)
		}
	}

	return &core.Program{Decls: coreDecls, Meta: make(map[string]*core.DeclMeta)}, nil
}

// ElaborateExpr transforms a single expression to Core ANF (for testing)
func (e *Elaborator) ElaborateExpr(expr ast.Expr) (core.CoreExpr, error) {
	return e.elaborateExpr(expr)
}

// ModuleLet represents a module-level let binding
type ModuleLet struct {
	Name  string
	Type  ast.Type // the annotation of `let x: T = ...`, or nil
	Value ast.Expr
	Pos   ast.Pos
}

// collectModuleLets extracts module-level let/letrec bindings from file
// statements. These become first-class SCC nodes (M-MODULE-LET-FUNC-RESOLUTION,
// #366) so their values resolve module-scope names exactly as func bodies do.
//
// A module-level `letrec` (parsed as *ast.LetRec with no `in` body) is collected
// the same way: its self-reference is discovered by findReferences, so Tarjan
// makes it a self-recursive singleton and it is emitted as core.LetRec — a
// recursive lambda binds correctly; a self-referential non-lambda (`letrec x =
// x + 1`) hits the runtime's strict-eval cycle detector (an honest cycle error),
// never a false "undefined variable".
func collectModuleLets(file *ast.File) []*ModuleLet {
	var lets []*ModuleLet
	for _, stmt := range file.Statements {
		switch e := stmt.(type) {
		case *ast.Let:
			// A top-level let…in never gets here in a module: checkTopLevelExprs
			// rejects it (MOD017, #2372) before module bindings are collected.
			lets = append(lets, &ModuleLet{
				Name:  e.Name,
				Type:  e.Type,
				Value: e.Value,
				Pos:   e.Position(),
			})
		case *ast.LetRec:
			// Only a module-level letrec (no `in` body) is a declaration; a
			// let…in / letrec…in expression is a value and stays an expression.
			if e.Body == nil {
				lets = append(lets, &ModuleLet{
					Name:  e.Name,
					Type:  e.Type,
					Value: e.Value,
					Pos:   e.Position(),
				})
			}
		}
	}
	return lets
}

// ElaborateFile transforms a complete file with module structure to Core ANF
func (e *Elaborator) ElaborateFile(file *ast.File) (prog *core.Program, err error) {
	e.typeAnnotationErr = nil
	e.checkBodies = nil
	e.ensureTypeScope(file)
	// A type alias may not refer to itself (TC_TYPE_ALIAS_CYCLE_001): checked
	// before any alias is registered or expanded.
	if err := e.checkAliasCycles(file); err != nil {
		return nil, err
	}
	// EXT004 (#2390): no engine runs an extern function. Checked before the
	// module-less branch below, which would otherwise drop file.Funcs silently.
	if err := checkNoExternFuncs(file); err != nil {
		return nil, err
	}
	// MOD017 (#2372, #2548): a file with any declaration is a module, and a
	// module's top level only binds names. Checked before the module-less
	// branch below and before anything is bound, on every path.
	if err := checkTopLevelExprs(file); err != nil {
		return nil, err
	}
	defer func() {
		if e.typeAnnotationErr != nil {
			prog, err = nil, e.typeAnnotationErr
		}
	}()
	// For REPL/simple cases without module or funcs
	if file.Module == nil || (len(file.Imports) == 0 && len(file.Funcs) == 0 && !fileHasDerivingJson(file)) {
		// First, process type declarations to register constructors
		for _, stmt := range file.Statements {
			if typeDecl, ok := stmt.(*ast.TypeDecl); ok {
				_, err := e.elaborateTypeDecl(typeDecl)
				if err != nil {
					if strings.HasPrefix(err.Error(), "TC_") || strings.HasPrefix(err.Error(), "IMP_") {
						return nil, err
					}
					return nil, fmt.Errorf("failed to process type declaration %s: %w", typeDecl.Name, err)
				}
			}
		}
		if fileHasDerivingJson(file) {
			if _, err := e.synthesizeDerivedJsonDecls(file); err != nil {
				return nil, err
			}
		}

		// A headerless script has one entry expression (#3109). Use ordinary
		// block semantics for sequencing, binding scope and the final value.
		// Files containing only bindings remain importable as modules.
		var exprs []ast.Expr
		for _, stmt := range file.Statements {
			if expr, ok := stmt.(ast.Expr); ok {
				exprs = append(exprs, expr)
			}
		}
		if file.Module == nil && len(exprs) > 1 && ScriptExpr(file) != nil {
			exprs = []ast.Expr{&ast.Block{Pos: exprs[0].Position(), Exprs: exprs}}
		}
		var coreDecls []core.CoreExpr
		for _, expr := range exprs {
			coreExpr, err := e.elaborateExpr(expr)
			if err != nil {
				return nil, err
			}
			coreDecls = append(coreDecls, coreExpr)
		}
		if file.Module != nil { // a module of test blocks only (#2232)
			if err := e.elaborateCheckBodies(file); err != nil {
				return nil, err
			}
		}
		return &core.Program{Decls: coreDecls, Meta: make(map[string]*core.DeclMeta)}, nil
	}

	// First, process type declarations to register constructors
	// This must happen before function elaboration so constructors are available
	for _, decl := range file.Decls {
		if typeDecl, ok := decl.(*ast.TypeDecl); ok {
			_, err := e.elaborateTypeDecl(typeDecl)
			if err != nil {
				if strings.HasPrefix(err.Error(), "TC_") || strings.HasPrefix(err.Error(), "IMP_") {
					return nil, err
				}
				return nil, fmt.Errorf("failed to process type declaration %s: %w", typeDecl.Name, err)
			}
		}
	}

	// M-AI-GO-TO-LANGUAGE: Synthesize encode<Type>/decode<Type> for deriving (Json)
	// before collecting module function signatures and building the SCC call graph.
	derivedCodecRefs, err := e.synthesizeDerivedJsonDecls(file)
	if err != nil {
		return nil, err
	}

	// Collect module-level let bindings BEFORE function elaboration
	// These must be in scope for function bodies (M-BUG-MODULE-LET-SCOPE fix)
	moduleLets := collectModuleLets(file)

	// Build symbol table and imports map
	funcs := collectFuncSigs(file)
	imports := collectImports(file)
	symbols := make(map[string]*FuncSig)
	for _, f := range funcs {
		symbols[f.Name] = f
	}

	// MOD007 (M-MODULE-LET-FUNC-RESOLUTION, #366): now that module lets and funcs
	// share ONE declaration space (unified SCC), a name declared as both a let and
	// a func — or as two lets — is an ambiguous binding. Silent shadowing here is a
	// soundness trap, so fail loudly with both positions BEFORE elaboration.
	if err := checkDuplicateModuleBindings(file, moduleLets, funcs); err != nil {
		return nil, err
	}

	// Load imported modules and add their exports to symbols
	if e.moduleLoader != nil {
		var binds []importBinding
		for _, imp := range file.Imports {
			// Selective imports only: `import M as L` binds no bare names.
			for _, sym := range imp.Symbols {
				decl, err := e.moduleLoader.GetImportExport(imp, sym)
				if err != nil {
					// Preserve structured error reports without wrapping
					return nil, err
				}
				// Use the alias name if present, otherwise the original name
				// ("import foo (bar as baz)" binds "baz", not "bar").
				bindName := sym
				if alias, ok := imp.SymbolAliases[sym]; ok {
					bindName = alias
				}
				b := importBinding{name: bindName, orig: sym, path: imp.Path, mod: imp.ModuleAlias, pos: imp.Pos, kind: importValue}
				if decl == nil {
					// A type or a constructor. Types and constructors are handled by
					// the type checker and linker; constructors still take part in
					// the MOD015 collision check.
					if !e.importIsConstructor(imp.Path, sym) {
						continue
					}
					b.kind = importCtor
					binds = append(binds, b)
					continue
				}
				binds = append(binds, b)
				// Convert imported func to FuncSig
				// The GetExport already returns *ast.FuncDecl
				symbols[bindName] = astFuncToSig(decl)
				// Mark as imported using the bind name
				imports[bindName] = imp.Path + "/" + sym
			}
		}
		// MOD015 (#1467): an imported bare name that a module-level func, let or
		// constructor also binds is ambiguous — a compile error. Raised before
		// anything reads symbols/imports, so the import entries written above for
		// a colliding name are never used.
		if err := checkImportCollisions(file, binds, moduleLets, funcs); err != nil {
			return nil, err
		}
	}

	// Validate that every type referenced by deriving (Json) has encode<T>/decode<T>
	// in scope (derived, manually defined, or imported) before SCC elaboration (#2534).
	if err := e.checkDerivedJsonCodecRefs(file, derivedCodecRefs, symbols, moduleLets); err != nil {
		return nil, err
	}

	// Shadow any $builtin entry in globalEnv that this module declares itself
	// (func or module-level let), so the module's own declaration wins over the
	// builtin (#2538). Desugar-synthesized references set ResolveAsBuiltin and
	// bypass globalEnv, so "${x}" interpolation and deriving (Json) keep calling
	// $builtin. Restored on return in case the Elaborator is reused.
	shadowed := e.shadowLocalBuiltins(funcs, moduleLets)
	defer e.restoreGlobalEnv(shadowed)

	// M-MODULE-LET-FUNC-RESOLUTION (#366): module-level lets are first-class
	// call-graph nodes, not a wrapping special case. Build a name->let lookup so
	// the SCC emitter can tell funcs from lets and emit each in dependency order.
	letByName := make(map[string]*ModuleLet, len(moduleLets))
	for _, ml := range moduleLets {
		letByName[ml.Name] = ml
	}

	// Build call graph for SCC detection over BOTH funcs and module lets.
	graph := BuildCallGraph(funcs, moduleLets, symbols, imports)

	// Find SCCs for mutual recursion
	sccs := graph.SCCs()

	// Emit each SCC in topological order. Every node is either a module func
	// (emitted as a lambda-valued let/letrec binding) or a module let (emitted
	// with its elaborated value). Interleaving lets and funcs in dependency
	// order is what lets a module-let value resolve a module func — the fix.
	var coreDecls []core.CoreExpr
	meta := make(map[string]*core.DeclMeta)

	// emitFuncMeta records DeclMeta/contracts for a func node. Let nodes carry no
	// contracts and must NOT collide with func-keyed meta.
	emitFuncMeta := func(f *FuncSig) error {
		astFunc := findASTFunc(file, f.Name)
		if astFunc == nil {
			return nil
		}
		// Contracts reference the function's parameters by name (#1467).
		e.pushScope(f.Params...)
		contracts, err := e.elaborateContracts(astFunc.Properties)
		e.popScope()
		if err != nil {
			return fmt.Errorf("elaborating contracts for %s: %w", f.Name, err)
		}
		dm := &core.DeclMeta{
			Name:      f.Name,
			IsExport:  astFunc.IsExport,
			IsPure:    astFunc.IsPure,
			Contracts: contracts,
		}
		if astFunc.VerifyDepth != nil {
			dm.VerifyDepth = *astFunc.VerifyDepth
		}
		meta[f.Name] = dm
		return nil
	}

	// bindingValue elaborates the core value for a node: a lambda for funcs, the
	// elaborated value expression for module lets.
	bindingValue := func(nodeName string) (core.CoreExpr, ast.Pos, error) {
		if f, isFunc := symbols[nodeName]; isFunc {
			if err := emitFuncMeta(f); err != nil {
				return nil, ast.Pos{}, err
			}
			lambda, err := e.funcToLambda(f)
			if err != nil {
				return nil, ast.Pos{}, err
			}
			return lambda, f.FuncDecl.Position(), nil
		}
		ml := letByName[nodeName]
		value, err := e.elaborateExpr(ml.Value)
		if err != nil {
			return nil, ast.Pos{}, fmt.Errorf("error elaborating module-level let '%s': %w", ml.Name, err)
		}
		return value, ml.Pos, nil
	}

	for _, scc := range sccs {
		if len(scc) == 1 && !isSelfRecursive(scc[0], symbols, letByName) {
			// Single non-recursive node -> Let
			nodeName := scc[0]
			value, pos, err := bindingValue(nodeName)
			if err != nil {
				return nil, err
			}
			letNode := &core.Let{
				CoreNode: e.makeNode(pos),
				Name:     nodeName,
				Value:    value,
				Body: &core.Var{
					CoreNode: e.makeNode(pos),
					Name:     nodeName,
				},
			}
			// `let x: T = v` at module level: the annotation constrains the
			// binding as it does inside a function (#2372; it was dropped).
			if ml, isLet := letByName[nodeName]; isLet {
				e.annotateLet(letNode.ID(), ml.Type)
			}
			coreDecls = append(coreDecls, letNode)
		} else {
			// Mutual or self-recursive group -> LetRec.
			//
			// Tarjan yields SCC members in reverse topological (post-)order, so a
			// self/mutual-recursive group that mixes lets and funcs is bound
			// together. The runtime LetRec evaluator (eval_expressions.go) handles
			// non-lambda RHS with a strict-eval self-cycle detector, so a module
			// letrec self-reference emits an honest cycle error rather than a false
			// "undefined variable" (see #366 M2 decision).
			var bindings []core.RecBinding
			for _, nodeName := range scc {
				value, _, err := bindingValue(nodeName)
				if err != nil {
					return nil, err
				}
				if ml, isLet := letByName[nodeName]; isLet {
					e.annotateRecBinding(value, ml.Type) // #2372
				}
				bindings = append(bindings, core.RecBinding{
					Name:  nodeName,
					Value: value,
				})
			}
			coreDecls = append(coreDecls, &core.LetRec{
				CoreNode: e.makeNode(ast.Pos{Line: 0, Column: 0}),
				Bindings: bindings,
				Body: &core.Lit{
					CoreNode: e.makeNode(ast.Pos{Line: 0, Column: 0}),
					Kind:     core.UnitLit,
					Value:    nil,
				},
			})
		}
	}

	// Add any non-func, non-let statements (e.g., a bare main() call). These are
	// emitted AFTER all func/let decls, so they see every module binding via the
	// forward-threaded env — no wrapping needed.
	for _, stmt := range file.Statements {
		if expr, ok := stmt.(ast.Expr); ok {
			// Skip module-let decls (let, and bodyless letrec) — handled above by
			// the SCC emitter. Any other top-level expression of a module was
			// rejected (MOD017) before this point.
			if _, isLet := expr.(*ast.Let); isLet {
				continue
			}
			if lr, isLetRec := expr.(*ast.LetRec); isLetRec && lr.Body == nil {
				continue
			}
			coreExpr, err := e.elaborateExpr(expr)
			if err != nil {
				return nil, err
			}
			coreDecls = append(coreDecls, coreExpr)
		}
	}

	// #2232: test blocks, properties and inline rows, for type checking only.
	if err := e.elaborateCheckBodies(file); err != nil {
		return nil, err
	}

	return &core.Program{Decls: coreDecls, Meta: meta}, nil
}

// findASTFunc finds the AST function declaration by name
func findASTFunc(file *ast.File, name string) *ast.FuncDecl {
	for _, fn := range file.Funcs {
		if fn.Name == name {
			return fn
		}
	}
	return nil
}

// collectFuncSigs extracts function signatures from file
// astFuncToSig converts an AST FuncDecl to a FuncSig
func astFuncToSig(f *ast.FuncDecl) *FuncSig {
	// Extract parameter names
	params := make([]string, len(f.Params))
	for i, p := range f.Params {
		params[i] = p.Name
	}

	return &FuncSig{
		Name:     f.Name,
		NodeSID:  "", // TODO: Calculate surface SID
		Body:     f.Body,
		Params:   params,
		IsPure:   f.IsPure,
		IsExport: f.IsExport,
		Tests:    f.Tests,
		Props:    f.Properties,
		FuncDecl: f,
	}
}

func collectFuncSigs(file *ast.File) []*FuncSig {
	var funcs []*FuncSig
	for _, f := range file.Funcs {
		// No extern reaches here: ElaborateFile rejects them first (EXT004).
		funcs = append(funcs, astFuncToSig(f))
	}
	return funcs
}

// collectImports builds import name map
func collectImports(file *ast.File) map[string]string {
	imports := make(map[string]string)
	for _, imp := range file.Imports {
		if imp.Symbols != nil {
			// Selective import
			for _, sym := range imp.Symbols {
				imports[sym] = imp.Path + "/" + sym
			}
		}
		// TODO: Handle wildcard imports
	}
	return imports
}

// isSelfRecursive checks whether a module node (func OR let) references its own
// name in its body/value. Self-recursive nodes must be emitted as LetRec so the
// name is in scope for its own definition (a recursive func) or so the runtime's
// strict-eval cycle detector fires an honest error (a self-referential let, #366).
func isSelfRecursive(name string, symbols map[string]*FuncSig, lets map[string]*ModuleLet) bool {
	var body ast.Expr
	var params []string
	if f, ok := symbols[name]; ok && f != nil {
		body, params = f.Body, f.Params
	} else if ml, ok := lets[name]; ok && ml != nil {
		body = ml.Value
	} else {
		return false
	}

	for _, ref := range findFreeReferences(body, withBound(nil, params...)) {
		if ref == name {
			return true
		}
	}
	return false
}

// shadowLocalBuiltins removes any $builtin entry from globalEnv whose name is
// declared by this module (as a func or module-level let) so the module's own
// declaration shadows the builtin (#2538). Returns the removed entries for
// restoreGlobalEnv.
func (e *Elaborator) shadowLocalBuiltins(funcs []*FuncSig, lets []*ModuleLet) map[string]core.GlobalRef {
	var saved map[string]core.GlobalRef
	shadow := func(name string) {
		if ref, ok := e.globalEnv[name]; ok && ref.Module == "$builtin" {
			if saved == nil {
				saved = make(map[string]core.GlobalRef)
			}
			saved[name] = ref
			delete(e.globalEnv, name)
		}
	}
	for _, f := range funcs {
		shadow(f.Name)
	}
	for _, ml := range lets {
		shadow(ml.Name)
	}
	return saved
}

func (e *Elaborator) restoreGlobalEnv(saved map[string]core.GlobalRef) {
	for name, ref := range saved {
		e.globalEnv[name] = ref
	}
}

// makeNodeFromFunc creates CoreNode from FuncSig
func (e *Elaborator) makeNodeFromFunc(f *FuncSig) core.CoreNode {
	pos := f.FuncDecl.Position()
	return e.makeNode(pos)
}
