package repl

import (
	"github.com/sunholo-data/ailang/internal/ast"
	"github.com/sunholo-data/ailang/internal/core"
)

// diagnosticCtorTypes builds the diagnostic-only Constructor → ADT map from
// all loaded modules other than name, matching pipeline_module_imports.go
// (AllCtorTypes) so TC_MATCH_001 and foreign-constructor diagnostics run
// identically in the REPL/WASM registry (#2530).
//
// Always returns a non-nil map: a nil map disables TC_MATCH_001 in
// types.CoreTypeChecker.checkCtorPatternScope. A name defined by two different
// ADTs is recorded as "" (ambiguous), matching the CLI pipeline.
func (mr *ModuleRegistry) diagnosticCtorTypes(name string) map[string]string {
	out := make(map[string]string)
	mr.mu.RLock()
	defer mr.mu.RUnlock()
	for _, c := range mr.constructors {
		if c == nil || c.Module == name {
			continue
		}
		if prev, seen := out[c.CtorName]; seen && prev != c.TypeName {
			out[c.CtorName] = ""
		} else if !seen {
			out[c.CtorName] = c.TypeName
		}
	}
	return out
}

// moduleFuncNames returns the module-level function names declared in file,
// matching pipeline_module_compile.go (#327 interim diagnostic, #2530).
func moduleFuncNames(file *ast.File) map[string]bool {
	if file == nil || len(file.Funcs) == 0 {
		return nil
	}
	names := make(map[string]bool, len(file.Funcs))
	for _, fn := range file.Funcs {
		if fn != nil {
			names[fn.Name] = true
		}
	}
	if len(names) == 0 {
		return nil
	}
	return names
}

// importedHas reports whether a previously loaded module defines a top-level
// binding (export or numeric variant), matching pipeline.modulePipelineState.importedHas
// (#2378, #2530).
func (mr *ModuleRegistry) importedHas(module, name string) (has, known bool, why string) {
	mr.mu.RLock()
	defer mr.mu.RUnlock()
	mod, ok := mr.modules[module]
	if !ok || mod == nil {
		return false, false, ""
	}
	if _, exists := mod.Exports[name]; exists {
		return true, true, ""
	}
	if _, exists := mod.InternalValues[name]; exists {
		return true, true, ""
	}
	return false, true, mod.NumVariantMissing[name]
}

// declBindingNames extracts the top-level binding names from a linked Core
// declaration. Reading from the linked declaration (not pre-variant coreProg)
// keeps Step 7 aligned after numeric variants are inserted (#2530).
func declBindingNames(decl core.CoreExpr) []string {
	switch d := decl.(type) {
	case *core.Let:
		return []string{d.Name}
	case *core.LetRec:
		names := make([]string, 0, len(d.Bindings))
		for _, b := range d.Bindings {
			names = append(names, b.Name)
		}
		return names
	default:
		return nil
	}
}
