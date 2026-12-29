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
// module, whose one export evaluates all expressions and returns the last.
func ScriptModule(result Result) (Result, error) {
	root := result.Modules[result.RootModuleKey]
	if root == nil {
		return result, fmt.Errorf("script %s was not compiled", result.RootModuleKey)
	}
	decls := root.Core.Decls
	if len(decls) == 0 {
		return result, fmt.Errorf("script %s has no expressions", result.RootModuleKey)
	}
	// Strict lets preserve evaluation order and propagate errors even when
	// the script discards an intermediate value. "$" is reserved for generated names.
	body := decls[len(decls)-1]
	for i := len(decls) - 2; i >= 0; i-- {
		expr := decls[i]
		body = &core.Let{
			CoreNode: core.CoreNode{NodeID: expr.ID(), CoreSpan: expr.Span(), OrigSpan: expr.OriginalSpan()},
			Name:     fmt.Sprintf("$discard%d", i),
			Value:    expr,
			Body:     body,
		}
	}
	first := decls[0]
	node := core.CoreNode{NodeID: first.ID(), CoreSpan: first.Span(), OrigSpan: first.OriginalSpan()}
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
