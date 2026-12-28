package runner

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"os"

	"github.com/sunholo-data/ailang/internal/core"
	"github.com/sunholo-data/ailang/internal/eval"
	"github.com/sunholo-data/ailang/internal/iface"
	"github.com/sunholo-data/ailang/internal/loader"
	"github.com/sunholo-data/ailang/internal/pipeline"
	"github.com/sunholo-data/ailang/internal/types"
)

// scriptEntry names the function that runs a script. No program can have it.
const scriptEntry = "$script"

// runScript runs a file without a module line: it computes the first expression
// and prints it. The script has no capabilities, whatever --caps says. Like
// runSingle it returns -1 when the run went well.
func runScript(ctx context.Context, result pipeline.Result, opts Options) int {
	if result.Artifacts.Core == nil || len(result.Artifacts.Core.Decls) == 0 {
		return -1 // nothing but comments
	}
	script, err := scriptModule(result)
	if err != nil {
		fmt.Fprintf(os.Stderr, "%s: %v\n", red("Error"), err)
		return 1
	}
	opts.Entry, opts.ArgsJSON, opts.Caps = scriptEntry, "null", ""
	return runSingle(ctx, script, opts, nil, "")
}

// reportRunError prints an error of the entry function or of loading.
func reportRunError(err error, opts Options) {
	var failed *executionError
	if opts.Entry == scriptEntry && errors.As(err, &failed) {
		// Without the place that the VM adds: it would name scriptEntry.
		err = errors.New("evaluation error: " + eval.ErrorText(failed.err))
		if opts.JSONOutput {
			HandleStructuredError(err, opts.Compact)
			return
		}
	}
	fmt.Fprintf(os.Stderr, "%s: %v\n", red("Error"), err)
}

// scriptModule gives the result of the pipeline for a script the form of a
// module, whose one export computes the first expression.
func scriptModule(result pipeline.Result) (pipeline.Result, error) {
	root := result.Modules[result.RootModuleKey]
	if root == nil {
		return result, fmt.Errorf("script %s was not compiled", result.RootModuleKey)
	}
	first := root.Core.Decls[0]
	node := core.CoreNode{NodeID: first.ID(), CoreSpan: first.Span(), OrigSpan: first.OriginalSpan()}
	prog := *root.Core
	prog.Decls = []core.CoreExpr{&core.Let{
		CoreNode: node,
		Name:     scriptEntry,
		Value:    &core.Lambda{CoreNode: node, Params: []string{"_"}, Body: first},
	}}
	run := &types.TFunc2{Return: types.TUnit} // its result is only shown
	module := iface.NewIface(result.RootModuleKey)
	if root.Iface != nil {
		copied := *root.Iface
		module = &copied
	}
	module.Module = result.RootModuleKey
	module.Exports = map[string]*iface.IfaceItem{scriptEntry: {Name: scriptEntry, Type: &types.Scheme{Type: run}}}

	script := &loader.LoadedModule{}
	*script = *root
	script.Core, script.Iface = &prog, module
	result.Modules = maps.Clone(result.Modules)
	result.Modules[result.RootModuleKey] = script
	result.Artifacts.Core, result.Interface = &prog, module
	return result, nil
}
