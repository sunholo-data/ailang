package repl

import (
	"fmt"

	"github.com/sunholo-data/ailang/internal/ast"
	"github.com/sunholo-data/ailang/internal/core"
	"github.com/sunholo-data/ailang/internal/elaborate"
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

// bindingExpr is what to evaluate for a top-level Let declaration's value. A
// module's `let x = v` elaborates to `let x = v in x`, whose value is v's;
// a statement `let x = v` of a file without declarations (the expression
// path) elaborates to `let x = v in ()`, whose value is unit, so the binding
// was exported and bound as () (#2548 review). Evaluate v for that one.
func bindingExpr(decl core.CoreExpr) core.CoreExpr {
	if l, ok := decl.(*core.Let); ok {
		if lit, isLit := l.Body.(*core.Lit); isLit && lit.Kind == core.UnitLit {
			return l.Value
		}
	}
	return decl
}
