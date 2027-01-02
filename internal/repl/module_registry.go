package repl

import (
	"fmt"
	"sync"

	"github.com/sunholo-data/ailang/internal/ast"
	"github.com/sunholo-data/ailang/internal/effects"
	"github.com/sunholo-data/ailang/internal/eval"
	"github.com/sunholo-data/ailang/internal/iface"
	"github.com/sunholo-data/ailang/internal/runtime"
	"github.com/sunholo-data/ailang/internal/types"
)

// ModuleRegistry stores compiled modules for REPL access.
// It enables loading AILANG modules in the browser via ailangLoadModule()
// and makes their exports available for subsequent ailangEval() calls.
type ModuleRegistry struct {
	mu           sync.RWMutex
	modules      map[string]*RegisteredModule
	constructors map[string]*CachedConstructor // Cached constructors from all loaded modules
	effContext   *effects.EffContext           // Shared effect context for InvokeExport (set by WASM)
	session      *runtime.Session              // the program: all modules, and what the prompt defined
}

// CachedConstructor stores constructor info for cross-module import resolution
type CachedConstructor struct {
	TypeName       string
	Module         string // the ADT's defining module (M-V1-NOMINAL-TYPE-IDENTITY)
	CtorName       string
	Arity          int
	TypeParamCount int
	TypeParamNames []string
	FieldTypes     []types.Type
}

// RegisteredModule represents a compiled and evaluated AILANG module.
type RegisteredModule struct {
	Name            string                // Module name (e.g., "invoice_processor")
	Source          string                // Original source code
	Exports         map[string]*Export    // Exported functions and values
	TypeAliases     map[string]types.Type // Type aliases declared in this module (for cross-module signature resolution)
	TypeAliasParams map[string][]string   // Parameter names for parameterized type aliases declared in this module
	// TypeNames: the types this module declares, so importers resolve a bare
	// name to this module (M-V1-NOMINAL-TYPE-IDENTITY).
	TypeNames []string
	// Only constructors of exported types are visible through a module alias.
	exportedCtors map[string]*CachedConstructor
	// Newtypes: aliases in TypeAliases that are single-constructor ADTs
	// wrapping a record (field access only; they stay nominal).
	Newtypes map[string]bool
	// Script: the first top-level expression when the module is a script
	// (elaborate.ScriptExpr), which no module may import (MOD018); nil for
	// a module.
	Script ast.Expr
	// IFCTypes: the module's type declarations with their IFC labels, which
	// importers' IFC pass reads (TypeAliases and the constructor cache are
	// label-free: they feed type checking).
	IFCTypes map[string]*iface.IFCTypeDecl
	// Reexports: entries this facade module re-exports via `export import`.
	Reexports *RegistryReexports
	// Variants names the compiled numeric variants (e.g. inc$numF), which other
	// modules call and which are not exports (#2530).
	Variants map[string]bool
	// NumVariantMissing records exported variants that could not be compiled
	// and why, matching core.Program.NumVariantMissing (#2378, #2530).
	NumVariantMissing map[string]string
	// Imports are the paths of the modules it imports.
	Imports []string
	// Types describes the types it declares, for the values that Go code passes.
	Types *iface.Iface
	// Broken says why the module cannot be used: one that it imports was loaded
	// again, and it does not compile with that.
	Broken error
}

// Export represents a single exported function or value from a module.
type Export struct {
	Name   string                // Export name
	Scheme *types.Scheme         // Type signature for type checking
	IFC    *types.ImportedIFCSig // IFC contract importers are checked against (#1134)
}

// NewModuleRegistry creates an empty module registry.
func NewModuleRegistry() *ModuleRegistry {
	mr := &ModuleRegistry{
		modules:      make(map[string]*RegisteredModule),
		constructors: make(map[string]*CachedConstructor),
	}
	mr.session = runtime.NewSession(func() *effects.EffContext {
		if mr.effContext != nil {
			return mr.effContext
		}
		return effects.NewEffContext(nil)
	})
	return mr
}

// HostEffect says that the host has registered its own operations for an effect.
func (mr *ModuleRegistry) HostEffect(name string) { mr.session.HostEffect(name) }

// SetEffContext sets the shared effect context used by InvokeExport.
// This allows WASM-configured effect handlers (AI, IO, etc.) to be available
// when calling module exports.
func (mr *ModuleRegistry) SetEffContext(ctx *effects.EffContext) {
	mr.effContext = ctx
}

// GetExport retrieves a specific export from a loaded module.
func (mr *ModuleRegistry) GetExport(moduleName, funcName string) (*Export, error) {
	mr.mu.RLock()
	defer mr.mu.RUnlock()

	mod, ok := mr.modules[moduleName]
	if !ok {
		return nil, fmt.Errorf("module %s not loaded (use ailangLoadModule first)", moduleName)
	}
	if mod.Broken != nil {
		return nil, mod.Broken
	}

	exp, ok := mod.Exports[funcName]
	if !ok {
		return nil, fmt.Errorf("symbol %s not exported by %s", funcName, moduleName)
	}

	return exp, nil
}

// ExportValue returns the value of an export. A function can be called at any time,
// and stays the one it is now.
func (mr *ModuleRegistry) ExportValue(moduleName, name string) (eval.Value, error) {
	if _, err := mr.GetExport(moduleName, name); err != nil {
		return nil, err
	}
	ref := mr.resolveExportRef(moduleName, name)
	return mr.session.Binding(ref.Module, ref.Name)
}

// GetModule retrieves a loaded module by name.
func (mr *ModuleRegistry) GetModule(name string) (*RegisteredModule, bool) {
	mr.mu.RLock()
	defer mr.mu.RUnlock()
	mod, ok := mr.modules[name]
	return mod, ok
}

// ListModules returns the names of all loaded modules.
func (mr *ModuleRegistry) ListModules() []string {
	mr.mu.RLock()
	defer mr.mu.RUnlock()

	names := make([]string, 0, len(mr.modules))
	for name := range mr.modules {
		names = append(names, name)
	}
	return names
}

// formatArgument converts an eval.Value to its AILANG source representation
func formatArgument(v eval.Value) string {
	switch val := v.(type) {
	case *eval.IntValue:
		return fmt.Sprintf("%d", val.Value)
	case *eval.FloatValue:
		return fmt.Sprintf("%g", val.Value)
	case *eval.StringValue:
		return fmt.Sprintf("%q", val.Value)
	case *eval.BoolValue:
		if val.Value {
			return "true"
		}
		return "false"
	default:
		return fmt.Sprintf("%v", v)
	}
}
