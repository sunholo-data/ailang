package runner

import (
	"fmt"

	"github.com/sunholo-data/ailang/internal/bytecode"
	"github.com/sunholo-data/ailang/internal/pipeline"
	"github.com/sunholo-data/ailang/internal/runtime"
)

// entryImage is a program compiled to bytecode for one entry function. Nothing
// writes to it once it is made, so one entryImage may serve many runs.
type entryImage struct {
	*runtime.Code
	proto *bytecode.FuncPrototype // the entry function, nil if there is none
	// evalOnly lists the evaluator-only functions the entry can reach, and
	// onEvaluator those that it or a top-level value can reach.
	evalOnly, onEvaluator []bytecode.EvalOnlyEntry
}

// compileEntry compiles the entry function of res, what it reaches, and the
// top-level values of the program. A panic in the lower pass or the compiler is
// an error like any other, so that a run that is not strict continues on the
// evaluator. entry is "" when the program has no usable entry function: its
// values are computed all the same.
func compileEntry(rt *runtime.ModuleRuntime, res pipeline.Result, entry string) (compiled *entryImage, err error) {
	defer func() {
		if r := recover(); r != nil {
			compiled, err = nil, fmt.Errorf("compile: compile panic: %v", r)
		}
	}()
	if res.Interface == nil || len(res.Modules) == 0 {
		return nil, fmt.Errorf("compile: the program is not a module")
	}
	exports := []string{}
	if entry != "" {
		exports = append(exports, entry)
	}
	code, err := rt.CompileProgram(res.Interface.Module, res.Modules, exports...)
	if err != nil {
		return nil, fmt.Errorf("compile: %w", err)
	}
	compiled = &entryImage{Code: code}
	if entry == "" {
		compiled.onEvaluator = code.EvalOnly()
		return compiled, nil
	}
	if compiled.proto = code.Export(entry); compiled.proto == nil {
		return nil, fmt.Errorf("entry function %q not found in bytecode image", entry)
	}
	compiled.evalOnly = code.Image.EvalOnlyReachable([]int{code.Image.ProtoIndex(compiled.proto)})
	compiled.onEvaluator = code.EvalOnly(compiled.proto)
	return compiled, nil
}

// batchShared is what the items of one --batch run share. They all run the same
// entry function of the same program with the same options; everything that an
// item can change is made anew for each (ExecuteBatchItem).
type batchShared struct {
	warns   *bytecodeWarnDeduper
	program *programOnce
}

func newBatchShared() *batchShared {
	return &batchShared{warns: newBytecodeWarnDeduper(), program: &programOnce{}}
}

// programOnce compiles and loads a program for the first item that needs it, and
// keeps the result for the items after it. The items run one by one. A nil
// programOnce keeps nothing.
type programOnce struct {
	compiled *entryImage
	err      error
	compiles int

	loaded *runtime.Program
	loads  int
}

// compile keeps an error too: every item gets it.
func (o *programOnce) compile(do func() (*entryImage, error)) (*entryImage, error) {
	if o == nil {
		return do()
	}
	if o.compiles == 0 {
		o.compiles++
		o.compiled, o.err = do()
	}
	return o.compiled, o.err
}

// load keeps only what is the same for every item. A program that logs with
// Debug while it is loaded does so for each.
func (o *programOnce) load(do func() (*runtime.Program, error)) (*runtime.Program, error) {
	if o == nil {
		return do()
	}
	if o.loaded != nil {
		return o.loaded, nil
	}
	o.loads++
	program, err := do()
	if err == nil && !program.Effects {
		o.loaded = program
	}
	return program, err
}
