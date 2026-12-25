package runner

import (
	"fmt"

	"github.com/sunholo-data/ailang/internal/bytecode"
	"github.com/sunholo-data/ailang/internal/bytecode/compiler"
	"github.com/sunholo-data/ailang/internal/gen/stmt"
	"github.com/sunholo-data/ailang/internal/pipeline"
)

// entryImage is a program compiled to bytecode for one entry function. Nothing
// writes to it once it is made: what a run computes, top-level values included,
// belongs to that run's VM. So one entryImage may serve many runs.
type entryImage struct {
	img   *bytecode.BytecodeImage
	proto *bytecode.FuncPrototype // the entry function
	// evalOnly lists the evaluator-only functions the entry can reach.
	evalOnly []bytecode.EvalOnlyEntry
	// prog is what img was made from, for compiling hot functions further.
	prog *stmt.Program
}

// compileEntry compiles what entry reaches in res. A panic in the lower pass or
// the compiler is an error like any other, so that a run that is not strict
// continues on the evaluator.
func compileEntry(res pipeline.Result, pkgName, entry string) (compiled *entryImage, err error) {
	defer func() {
		if r := recover(); r != nil {
			compiled, err = nil, fmt.Errorf("compile: compile panic: %v", r)
		}
	}()
	prog, err := lowerResult(res, pkgName)
	if err != nil {
		return nil, fmt.Errorf("compile: %w", err)
	}
	entryModule := EntryModuleID(res)
	if entryModule == "" && len(res.Modules) > 0 {
		return nil, fmt.Errorf("internal: entry module not found among %d compiled modules", len(res.Modules))
	}
	img, err := compiler.CompileReachable(prog, protoName(entryModule, entry))
	if err != nil {
		return nil, fmt.Errorf("compile: %w", err)
	}
	proto := FindEntryProto(img, entryModule, entry)
	if proto == nil {
		return nil, fmt.Errorf("entry function %q not found in bytecode image", entry)
	}
	return &entryImage{img, proto, img.EvalOnlyReachable([]int{img.ProtoIndex(proto)}), prog}, nil
}

// batchShared is what the items of one --batch run share. They all run the same
// entry function of the same program with the same options; everything that an
// item can change is made anew for each (ExecuteBatchItem).
type batchShared struct {
	warns *bytecodeWarnDeduper
	image *imageOnce
}

func newBatchShared() *batchShared {
	return &batchShared{warns: newBytecodeWarnDeduper(), image: &imageOnce{}}
}

// imageOnce compiles an image for the first item that needs it and keeps the
// result, or the error, for the items after it. The items run one by one.
type imageOnce struct {
	compiled *entryImage
	err      error
	compiles int
}

func (o *imageOnce) get(compile func() (*entryImage, error)) (*entryImage, error) {
	if o == nil {
		return compile()
	}
	if o.compiles == 0 {
		o.compiles++
		o.compiled, o.err = compile()
	}
	return o.compiled, o.err
}
