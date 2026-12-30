package pipeline

import (
	"fmt"
	"maps"

	"github.com/sunholo-data/ailang/internal/core"
	"github.com/sunholo-data/ailang/internal/iface"
	"github.com/sunholo-data/ailang/internal/loader"
	"github.com/sunholo-data/ailang/internal/types"
)

// ScriptEntry names the function that runs a script. No program can have it.
const ScriptEntry = "$script"

// ScriptModule gives the result of the pipeline for a script the form of a
// module, whose one export evaluates the script block.
func ScriptModule(result Result) (Result, error) {
	root := result.Modules[result.RootModuleKey]
	if root == nil || root.Core == nil {
		return result, fmt.Errorf("script %s was not compiled", result.RootModuleKey)
	}
	// Binding-only files are importable, so their bindings are separate
	// declarations. When run directly, sequence them without mutating the
	// compiled module or losing the scope of an earlier binding.
	decls := root.Core.Decls
	if len(decls) == 0 {
		return result, fmt.Errorf("script %s has no expression", result.RootModuleKey)
	}
	body := decls[len(decls)-1]
	for i := len(decls) - 2; i >= 0; i-- {
		switch d := decls[i].(type) {
		case *core.Let:
			binding := *d
			binding.Body = body
			body = &binding
		case *core.LetRec:
			binding := *d
			binding.Body = body
			body = &binding
		default:
			return result, fmt.Errorf("script %s has an unexpected declaration %T", result.RootModuleKey, d)
		}
	}
	node := core.CoreNode{NodeID: body.ID(), CoreSpan: body.Span(), OrigSpan: body.OriginalSpan()}
	prog := *root.Core
	prog.Decls = []core.CoreExpr{&core.Let{
		CoreNode: node,
		Name:     ScriptEntry,
		Value:    &core.Lambda{CoreNode: node, Params: []string{"_"}, Body: body},
	}}
	run := &types.TFunc2{Return: types.TUnit} // its result is only shown
	module := iface.NewIface(result.RootModuleKey)
	if root.Iface != nil {
		copied := *root.Iface
		module = &copied
	}
	module.Module = result.RootModuleKey
	module.Exports = map[string]*iface.IfaceItem{ScriptEntry: {Name: ScriptEntry, Type: &types.Scheme{Type: run}}}

	script := &loader.LoadedModule{}
	*script = *root
	script.Core, script.Iface = &prog, module
	result.Modules = maps.Clone(result.Modules)
	result.Modules[result.RootModuleKey] = script
	result.Artifacts.Core, result.Interface = &prog, module
	return result, nil
}
