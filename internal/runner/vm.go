package runner

import (
	"bytes"
	"errors"
	"fmt"
	"os"

	"github.com/sunholo-data/ailang/internal/ast"
	"github.com/sunholo-data/ailang/internal/bytecode"
	"github.com/sunholo-data/ailang/internal/bytecode/compiler"
	"github.com/sunholo-data/ailang/internal/eval"
	"github.com/sunholo-data/ailang/internal/gen/lower"
	"github.com/sunholo-data/ailang/internal/gen/stmt"
	"github.com/sunholo-data/ailang/internal/pipeline"
	"github.com/sunholo-data/ailang/internal/runtime"
	"github.com/sunholo-data/ailang/internal/vm"
)

// FindEntryProto resolves an entry name (e.g. "main") to the prototype the
// ENTRY module defines under that name. entryModule is the entry's key in
// pipeline.Result.Modules (see EntryModuleID); "" means a single-module image,
// whose prototypes carry bare names.
//
// The match is exact. It used to accept any prototype ending in "."+name or
// "_"+name, and returned the first in image order — so an imported module's
// `main` that sorted ahead of the entry module, or a local `run_main` declared
// before `main`, ran in place of the requested entry (ailang#2052).
func FindEntryProto(img *bytecode.BytecodeImage, entryModule, name string) *bytecode.FuncPrototype {
	want := protoName(entryModule, name)
	for _, p := range img.Prototypes {
		if p.Name == want {
			return p
		}
	}
	return nil
}

// protoName is the name of the prototype of a module's function ("" = a
// single-module image).
func protoName(module, name string) string {
	if module == "" {
		return name
	}
	return module + "." + name
}

// EntryModuleID returns the key of the entry module in res.Modules — the
// module prefix CompileBytecodeFromResult stamps on its prototypes — or ""
// when res is single-module. The entry is identified by its Core program,
// which the pipeline shares between Artifacts and the module map.
func EntryModuleID(res pipeline.Result) string {
	if res.Artifacts.Core == nil {
		return ""
	}
	for id, mod := range res.Modules {
		if mod != nil && mod.Core == res.Artifacts.Core {
			return id
		}
	}
	return ""
}

// CompileBytecodeFromResult lowers an already-typechecked pipeline result and
// compiles every function in it to a BytecodeImage, for `ailang disasm`,
// `ailang check --strict-bytecode` and `ailang test`. A run needs only what its
// entry function reaches (compileEntry).
//
// pkgName is the package label stamped onto the resulting stmt.Program; it
// affects only diagnostics and disassembly headers, not name resolution.
func CompileBytecodeFromResult(res pipeline.Result, pkgName string) (*bytecode.BytecodeImage, error) {
	prog, err := lowerResult(res, pkgName)
	if err != nil {
		return nil, err
	}
	return compiler.Compile(prog)
}

// lowerResult lowers a pipeline result to the compiler's input.
func lowerResult(res pipeline.Result, pkgName string) (*stmt.Program, error) {
	if res.Artifacts.Core == nil || res.Artifacts.AST == nil {
		return nil, fmt.Errorf("compile from result: missing AST/Core artifacts")
	}
	if len(res.Modules) > 0 { // the entry module is one of them
		return runtime.LowerModules(res.Modules, pkgName)
	}
	prog := &stmt.Program{Package: pkgName}
	seenTypes := map[string]bool{}
	for _, decl := range res.Artifacts.AST.Decls {
		if td, ok := decl.(*ast.TypeDecl); ok && !seenTypes[td.Name] {
			seenTypes[td.Name] = true
			prog.TypeDecls = append(prog.TypeDecls, lower.LowerTypeDecl(td))
		}
	}
	fileProg, err := lower.LowerProgram(res.Artifacts.Core, res.Artifacts.CoreTI, res.Artifacts.AST, pkgName)
	if err != nil {
		return nil, fmt.Errorf("lower: %w", err)
	}
	prog.FuncDecls = append(prog.FuncDecls, fileProg.FuncDecls...)
	return prog, nil
}

// tryRunEntryViaVM loads the program on the VM and runs its entry function there.
//
// Returns (true, err) when the program ran, or failed while it was loaded: err is
// its own error, or nil. Returns (false, err) when the VM cannot be used, and
// then its entry function has not started. An error of a program that has started
// never moves it to the evaluator, which would repeat its side effects (#506).
func tryRunEntryViaVM(rt *runtime.ModuleRuntime, params ModuleExecParams) (bool, error) {
	if params.PipelineResult == nil {
		return false, fmt.Errorf("internal: bytecodeMode set but pipelineResult is nil")
	}
	if err := vmTraceGuard(rt, params); err != nil {
		return false, err
	}
	// An error in the choice of the entry function is reported after the errors of
	// the top-level values, as it always was.
	entry, entryErr := resolveEntry(params, params.PipelineResult.Artifacts.Core)
	compiled, err := params.shared.compile(func() (*entryImage, error) {
		if entryErr != nil {
			return compileEntry(rt, *params.PipelineResult, "")
		}
		return compileEntry(rt, *params.PipelineResult, entry.name)
	})
	if err != nil {
		return false, err
	}
	if len(compiled.onEvaluator) > 0 {
		if params.StrictBytecode {
			if entryErr != nil {
				return true, entryErr
			}
			return false, StrictEvalOnlyError(entry.name, compiled.onEvaluator)
		}
		return runWithBridge(rt, params, compiled)
	}

	var hotErr error // about machine code, not about the program
	program, err := params.shared.load(func() (*runtime.Program, error) {
		return rt.LoadProgram(compiled.Code, func(machine *vm.VM) (done func(), err error) {
			done, hotErr = compileHot(machine, compiled)
			return done, hotErr
		})
	})
	switch {
	case hotErr != nil || errors.Is(err, runtime.ErrNotCompiled):
		return false, err
	case err != nil:
		return true, fmt.Errorf("module evaluation failed: %w", err)
	case entryErr != nil:
		return true, entryErr
	}
	return runEntryOnVM(rt, params, compiled, entry, program.NewVM(rt.EffContext(), params.MaxRecursionDepth))
}

// runWithBridge is tryRunEntryViaVM for a program with functions that the
// compiler could not compile. They run on the evaluator, which then has to load
// the modules too. The VM computes the top-level values it reads.
func runWithBridge(rt *runtime.ModuleRuntime, params ModuleExecParams, compiled *entryImage) (bool, error) {
	inst, err := rt.LoadAndEvaluate(params.Iface.Module)
	if err != nil {
		return true, fmt.Errorf("module evaluation failed: %w", err)
	}
	entry, err := resolveEntry(params, inst.Core)
	if err != nil {
		return true, err
	}
	machine := vm.NewVM(compiled.Image)
	machine.Effects = rt.EffContext()
	if params.MaxRecursionDepth > 0 {
		machine.MaxStack = params.MaxRecursionDepth
	}
	connectEvaluator(machine, rt, inst, rt.GetEvaluator())
	if !compiled.proto.EvalOnly {
		return runEntryOnVM(rt, params, compiled, entry, machine)
	}

	// If the entry itself is EvalOnly the VM adds nothing on top of the
	// evaluator: runtime.CallEntrypoint gives the normal per-request fork,
	// global resolver and goroutine registration. The entry then has run on the
	// evaluator, so its error is final (#1545). Same wording as that path.
	announceVM(params, entry.name, compiled.evalOnly)
	recordEngine(rt, EngineEvaluator, compiled.proto.EvalReason)
	result, err := runtime.CallEntrypoint(rt, inst, entry.name, entry.args)
	if err != nil {
		return true, fmt.Errorf("execution failed: %w", err)
	}
	if !params.NoPrint && params.Print && result != nil && result.Type() != "unit" {
		fmt.Println(eval.Show(result))
	}
	return true, nil
}

// announceVM says on stderr that the VM runs the program, and what it hands over.
//
// Asked for by name, the VM says which functions run on the evaluator. As the
// default it says so only with --verbose, even when that is the entry function:
// the result is the same, and whoever runs the program cannot change it.
func announceVM(params ModuleExecParams, entry string, evalOnly []bytecode.EvalOnlyEntry) {
	if !params.Quiet {
		fmt.Fprintf(os.Stderr, "%s Running %s via bytecode VM\n", green("✓"), params.Filename)
	}
	if params.quietEngine() {
		return
	}
	var buf bytes.Buffer
	if !params.Quiet {
		WarnEvalOnlyVerbose(&buf, entry, evalOnly)
	} else {
		WarnEvalOnly(&buf, entry, evalOnly)
	}
	if msg := buf.String(); msg != "" && params.shouldEmitBytecodeWarn(msg) {
		fmt.Fprint(os.Stderr, msg)
	}
}

// runEntryOnVM runs the entry function on machine and prints its result.
func runEntryOnVM(rt *runtime.ModuleRuntime, params ModuleExecParams, compiled *entryImage, entry *entryCall, machine *vm.VM) (bool, error) {
	proto := compiled.proto
	if proto == nil {
		return false, fmt.Errorf("entry function %q not found in bytecode image", entry.name)
	}
	args := make([]bytecode.Value, 0, len(entry.args))
	for i, a := range entry.args {
		bv, err := machine.FromEval(a)
		if err != nil {
			return false, fmt.Errorf("entry arg %d: %w", i, err)
		}
		args = append(args, bv)
	}
	if int(proto.NumParams) != len(args) {
		return false, fmt.Errorf("entry %q expects %d args, got %d", entry.name, proto.NumParams, len(args))
	}
	announceVM(params, entry.name, compiled.evalOnly)
	reason := params.EngineReason
	if n := len(compiled.evalOnly); n > 0 {
		reason = fmt.Sprintf("%s; %d function(s) on the evaluator", reason, n)
	}
	recordEngine(rt, EngineVM, reason)

	done, err := compileHot(machine, compiled)
	if err != nil {
		return false, err
	}
	defer done()
	result, err := machine.Run(proto, args)
	if err != nil {
		// The wording is the evaluator's; --verbose adds the instruction.
		var trap *vm.VMError
		if !params.Quiet && errors.As(err, &trap) {
			fmt.Fprintln(os.Stderr, trap.Detail())
		}
		return true, fmt.Errorf("execution failed: %w", err)
	}
	printVMResult(result, params)
	return true, nil
}

// printVMResult mirrors the evaluator path's print policy for VM-side
// results: skip Unit, honor --no-print, and render the return value with
// `show` (vm.Show, the same renderer as the evaluator path's eval.Show), so
// the two engines print byte-identical text (M-V1-SHOW-TOTAL M4).
// bytecode.Value.String() is debug-oriented and never reaches stdout.
func printVMResult(v bytecode.Value, params ModuleExecParams) {
	if params.NoPrint || v.Tag == bytecode.TagUnit || !params.Print {
		return
	}
	fmt.Println(vm.Show(v))
}
