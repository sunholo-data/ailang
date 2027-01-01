package runner

import (
	"context"
	"errors"
	"fmt"
	"os"

	"github.com/sunholo-data/ailang/internal/bytecode"
	"github.com/sunholo-data/ailang/internal/elaborate"
	"github.com/sunholo-data/ailang/internal/eval"
	"github.com/sunholo-data/ailang/internal/pipeline"
	"github.com/sunholo-data/ailang/internal/vm"
)

// runScript runs a file without a module line: it computes its expressions and
// then prints the value of each. The script has no capabilities, whatever --caps
// says. Like runSingle it returns -1 when the run went well.
func runScript(ctx context.Context, result pipeline.Result, opts Options) int {
	if result.Artifacts.Core == nil || len(result.Artifacts.Core.Decls) == 0 {
		return -1 // nothing but comments
	}
	script, err := pipeline.ScriptModule(result)
	if err != nil {
		fmt.Fprintf(os.Stderr, "%s: %v\n", red("Error"), err)
		return 1
	}
	opts.Entry, opts.ArgsJSON, opts.Caps = pipeline.ScriptEntry, "null", ""
	return runSingle(ctx, script, opts, nil, "")
}

// severalValues reports whether the entry function computes the values of
// several expressions of a script, as a tuple.
func severalValues(params ModuleExecParams) bool {
	if params.Entry != pipeline.ScriptEntry || params.PipelineResult == nil {
		return false
	}
	root := params.PipelineResult.Modules[params.PipelineResult.RootModuleKey]
	return root != nil && elaborate.ScriptValues(root.File) > 1
}

// printResult prints what the evaluator computed, unless it is unit or the run
// prints no result. Each value of a script has its own line.
func printResult(result eval.Value, params ModuleExecParams) {
	if params.NoPrint || !params.Print || result == nil {
		return
	}
	values := []eval.Value{result}
	if tuple, ok := result.(*eval.TupleValue); ok && severalValues(params) {
		values = tuple.Elements
	}
	for _, v := range values {
		if v.Type() != "unit" {
			fmt.Println(eval.Show(v))
		}
	}
}

// printVMResult is printResult for what the VM computed. It renders a value with
// `show` (vm.Show, the same renderer as eval.Show), so the two engines print
// byte-identical text (M-V1-SHOW-TOTAL M4). bytecode.Value.String() is
// debug-oriented and never reaches stdout.
func printVMResult(result bytecode.Value, params ModuleExecParams) {
	if params.NoPrint || !params.Print {
		return
	}
	values := []bytecode.Value{result}
	if result.Tag == bytecode.TagTuple && severalValues(params) {
		values = result.AsTuple()
	}
	for _, v := range values {
		if v.Tag != bytecode.TagUnit {
			fmt.Println(vm.Show(v))
		}
	}
}

// reportRunError prints an error of the entry function or of loading.
func reportRunError(err error, opts Options) {
	var failed *executionError
	if opts.Entry == pipeline.ScriptEntry && errors.As(err, &failed) {
		// Without the place that the VM adds: it would name pipeline.ScriptEntry.
		err = errors.New("evaluation error: " + eval.ErrorText(failed.err))
		if opts.JSONOutput {
			HandleStructuredError(err, opts.Compact)
			return
		}
	}
	fmt.Fprintf(os.Stderr, "%s: %v\n", red("Error"), err)
}
