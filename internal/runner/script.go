package runner

import (
	"context"
	"errors"
	"fmt"
	"os"

	"github.com/sunholo-data/ailang/internal/eval"
	"github.com/sunholo-data/ailang/internal/pipeline"
)

// runScript runs a file without a module line: it evaluates every expression
// and prints the last result. The script has no capabilities, whatever --caps says. Like
// runSingle it returns -1 when the run went well.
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
