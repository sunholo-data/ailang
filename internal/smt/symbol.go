package smt

import (
	"fmt"
	"sort"
	"strings"

	"github.com/sunholo-data/ailang/internal/core"
)

// Symbol is an SMT-LIB symbol constructed by the prover (M-VERIFY-SYMBOL-IDENTITY
// Stage 2). Using a distinct type keeps raw AILANG identifiers from reaching
// Z3 declarations or applications unmarked.
type Symbol struct {
	text string
}

// String returns the SMT-LIB symbol text.
func (s Symbol) String() string { return s.text }

// IsZero reports whether s is the zero Symbol.
func (s Symbol) IsZero() bool { return s.text == "" }

// funcKey identifies a user-defined function by (Module, Name).
//
// Module is "" for functions of the checked (root) module and for internal
// encoder-generated names (which start with "$"). For imported modules, Module
// is the canonical module path (e.g. "std/list", "a/good"). Because AILANG
// identifiers never contain ".", String() is a bijection with funcKey.
type funcKey struct {
	Module string
	Name   string
}

// String returns the canonical map key and qualified suffix: "name" for the
// root module, "module.name" for an imported module.
func (k funcKey) String() string {
	if k.Module == "" {
		return k.Name
	}
	return k.Module + "." + k.Name
}

// IsZero reports whether k names no function.
func (k funcKey) IsZero() bool { return k.Name == "" }

// normalizeFuncKey maps a (module, name) pair to its canonical funcKey under
// the checked module path owner. Root-module references normalize to Module=""
// so Var and VarGlobal references to the checked module share one key.
func normalizeFuncKey(module, name, owner string) funcKey {
	if strings.HasPrefix(name, "$") {
		return funcKey{Name: name}
	}
	if module == "" || module == owner {
		return funcKey{Name: name}
	}
	return funcKey{Module: module, Name: name}
}

// normalizeCallKey maps a VarGlobal reference (module, name) to its canonical
// funcKey. When owner != "", only module == "" or module == owner maps to root
// (""). When owner == "" (direct unit-test callers of ResolveCallees /
// EncodeFunction that omit ModulePath), a module absent from imported is the
// root program's own synthetic module label and maps to root ("").
func normalizeCallKey(module, name, owner string, imported map[string]*core.Program) funcKey {
	if strings.HasPrefix(name, "$") {
		return funcKey{Name: name}
	}
	if module == "" || module == owner {
		return funcKey{Name: name}
	}
	if owner == "" && imported[module] == nil {
		return funcKey{Name: name}
	}
	return funcKey{Module: module, Name: name}
}

// funcSymbol constructs the Z3 symbol for an AILANG function (e.g. "$f_clamp0"
// for the checked module, "$f_std/list.map" for an imported module). Names
// already marked with "$" (encoder helpers, unroll levels, $req_/$facts_/$spec_)
// are returned unchanged.
func funcSymbol(module, name string) Symbol {
	if strings.HasPrefix(name, "$") {
		return Symbol{text: name}
	}
	if module != "" {
		return Symbol{text: functionMark + module + "." + name}
	}
	return Symbol{text: functionMark + name}
}

// funcKeySymbol returns the Z3 function symbol for k.
func funcKeySymbol(k funcKey) Symbol {
	return funcSymbol(k.Module, k.Name)
}

// specSymbol constructs the Z3 uninterpreted-function symbol for a contract or
// opaque helper ($spec_<name> or $spec_<module>.<name>).
func specSymbol(module, name string) Symbol {
	return Symbol{text: "$spec_" + funcKey{Module: module, Name: name}.String()}
}

// reqSymbol constructs the Z3 Bool define-fun symbol for a callee's requires.
func reqSymbol(module, name string) Symbol {
	return Symbol{text: "$req_" + funcKey{Module: module, Name: name}.String()}
}

// factsSymbol constructs the Z3 Bool define-fun symbol for a helper's facts.
func factsSymbol(module, name string) Symbol {
	return Symbol{text: "$facts_" + funcKey{Module: module, Name: name}.String()}
}

// fieldSymbol constructs the Z3 selector symbol for a record or constructor field.
func fieldSymbol(name string) Symbol {
	return Symbol{text: smtRecordAccessor(name)}
}

// ctorSymbol constructs the Z3 constructor symbol for an ADT constructor.
func ctorSymbol(name string) Symbol {
	return Symbol{text: name}
}

// activeRootModule is the module path of the checked program during the current
// EncodeFunction call ("" for direct callers that supply no module path).
// activeCurrentModule is the normalized module ("" for root, or imported path)
// of the Core expression currently being encoded so plain Var calls resolve
// within their defining module.
var (
	activeRootModule      string
	activeCurrentModule   string
	activeImportedModules map[string]*core.Program
)

// inCurrentModule switches activeCurrentModule to mod and returns a restore func.
func inCurrentModule(mod string) func() {
	prev := activeCurrentModule
	activeCurrentModule = mod
	return func() { activeCurrentModule = prev }
}

// beginModuleScope sets activeRootModule, activeImportedModules, and resets
// activeCurrentModule for one EncodeFunction call, returning a restore func.
func beginModuleScope(owner string, imported map[string]*core.Program) func() {
	prevRoot, prevCur, prevImp := activeRootModule, activeCurrentModule, activeImportedModules
	activeRootModule = owner
	activeCurrentModule = ""
	activeImportedModules = imported
	return func() {
		activeRootModule = prevRoot
		activeCurrentModule = prevCur
		activeImportedModules = prevImp
	}
}

// resolveCallKey resolves the callee funcKey of an application head (VarGlobal
// or Var) inside currentModule of a verification run with checked module owner.
func resolveCallKey(fn core.CoreExpr, currentModule, owner string, imported map[string]*core.Program) (funcKey, bool) {
	switch f := fn.(type) {
	case *core.VarGlobal:
		if f.Ref.Module == "$builtin" {
			return funcKey{}, false
		}
		return normalizeCallKey(f.Ref.Module, f.Ref.Name, owner, imported), true
	case *core.Var:
		// Synthetic SMT names (prefixed with "$" or already carrying a module
		// qualifier "." from unrolling / HOF specialization) are already keyed.
		if strings.HasPrefix(f.Name, "$") || strings.ContainsRune(f.Name, '.') {
			return funcKey{Name: f.Name}, true
		}
		return normalizeFuncKey(currentModule, f.Name, owner), true
	default:
		return funcKey{}, false
	}
}

// currentCallKey resolves the callee funcKey of fn under the active module scope.
func currentCallKey(fn core.CoreExpr) (funcKey, bool) {
	return resolveCallKey(fn, activeCurrentModule, activeRootModule, activeImportedModules)
}

// findFuncBodyByKey looks up a function's Core body strictly in the module named
// by key (root when key.Module == "", imported[key.Module] otherwise). It never
// falls back across modules.
func findFuncBodyByKey(key funcKey, root *core.Program, imported map[string]*core.Program) (core.CoreExpr, *core.Program) {
	if key.Module == "" {
		if root == nil {
			return nil, nil
		}
		if body := findFuncBody(root, key.Name); body != nil {
			return body, root
		}
		return nil, nil
	}
	imp := imported[key.Module]
	if imp == nil {
		return nil, nil
	}
	if body := findFuncBody(imp, key.Name); body != nil {
		return body, imp
	}
	return nil, nil
}

// sortedProgramPaths returns the keys of imported in sorted order for
// deterministic traversal.
func sortedProgramPaths(imported map[string]*core.Program) []string {
	paths := make([]string, 0, len(imported))
	for path := range imported {
		paths = append(paths, path)
	}
	sort.Strings(paths)
	return paths
}

// sortedFuncKeys returns the keys of m in deterministic (Module, Name) order.
func sortedFuncKeys(m map[funcKey]bool) []funcKey {
	out := make([]funcKey, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Module != out[j].Module {
			return out[i].Module < out[j].Module
		}
		return out[i].Name < out[j].Name
	})
	return out
}

// refersToFuncInModule reports whether global reference ref targets the function
// (module, name) within a run whose checked module is owner. Builtins and
// natively encoded stdlib functions never match.
func refersToFuncInModule(ref core.GlobalRef, module, name, owner string) bool {
	if ref.Name != name || strings.HasPrefix(ref.Module, "$") || nativelyEncoded(ref) {
		return false
	}
	if module == "" && owner == "" {
		return true
	}
	return normalizeFuncKey(ref.Module, ref.Name, owner) == normalizeFuncKey(module, name, owner)
}

// hasQualifiedKey reports whether m uses module-qualified keys (contains ".").
func hasQualifiedKey[V any](m map[string]V) bool {
	for k := range m {
		if strings.ContainsRune(k, '.') {
			return true
		}
	}
	return false
}

// lookupSurfaceEntry retrieves key's value from a surface metadata map.
// Qualified runs (Verify/SatisfyingInputs) key imported functions by
// "module.name"; direct unit-test callers that supply bare maps with no
// qualified keys and no root-module collision still resolve by bare name.
func lookupSurfaceEntry[V any](m map[string]V, key funcKey, root *core.Program) (V, bool) {
	var zero V
	if m == nil {
		return zero, false
	}
	if v, ok := m[key.String()]; ok {
		return v, true
	}
	if key.Module != "" && !hasQualifiedKey(m) && (root == nil || findFuncBody(root, key.Name) == nil) {
		if v, ok := m[key.Name]; ok {
			return v, true
		}
	}
	return zero, false
}

// formatFuncKey returns a human-readable AILANG name for diagnostics.
func formatFuncKey(k funcKey) string {
	if k.Module == "" {
		return k.Name
	}
	return fmt.Sprintf("%s.%s", k.Module, k.Name)
}

// registerVisibleUserFunctions records every top-level user function across
// prog and imported keyed by canonical funcKey.String().
func registerVisibleUserFunctions(prog *core.Program, imported map[string]*core.Program, owner string) {
	if prog == nil {
		return
	}
	for _, name := range collectFunctionNames(prog) {
		activeUserFunctions[name] = true
	}
	for modPath, imp := range imported {
		for _, name := range collectFunctionNames(imp) {
			activeUserFunctions[normalizeFuncKey(modPath, name, owner).String()] = true
		}
	}
}
