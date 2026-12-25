package runner

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"sort"

	"github.com/sunholo-data/ailang/internal/ast"
	"github.com/sunholo-data/ailang/internal/bytecode"
	"github.com/sunholo-data/ailang/internal/bytecode/compiler"
	"github.com/sunholo-data/ailang/internal/effects"
	"github.com/sunholo-data/ailang/internal/eval"
	"github.com/sunholo-data/ailang/internal/gen/lower"
	"github.com/sunholo-data/ailang/internal/gen/stmt"
	"github.com/sunholo-data/ailang/internal/pipeline"
	"github.com/sunholo-data/ailang/internal/runtime"
	"github.com/sunholo-data/ailang/internal/types"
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
	prog := &stmt.Program{Package: pkgName}

	// M-BYTECODE-MULTIMODULE M1: if the pipeline loaded additional modules
	// (imports from the entry file), lower every reachable module and merge
	// the results into a single stmt.Program. Each module's FuncDecls are
	// tagged with its module path so the compiler can canonicalize funcIdx
	// keys and cross-module GlobalRefs resolve without bridging.
	//
	// Ordering: modules are lowered in sorted path order so the resulting
	// image is deterministic across runs. TypeDecls from every module are
	// deduplicated by name (later modules lose the race — single-source-of
	// -truth per name is the contract).
	seenTypes := map[string]bool{}

	if len(res.Modules) > 0 {
		// Multi-module mode. Each LoadedModule already carries Core, CoreTI,
		// and the surface AST. The entry module is included in res.Modules,
		// so we do NOT additionally lower res.Artifacts.Core here (that would
		// double-register its FuncDecls and fail funcIdx canonicalization).
		modIDs := make([]string, 0, len(res.Modules))
		for id := range res.Modules {
			modIDs = append(modIDs, id)
		}
		sort.Strings(modIDs)

		for _, modID := range modIDs {
			mod := res.Modules[modID]
			if mod == nil || mod.Core == nil || mod.File == nil {
				continue
			}
			// TypeDecls: walk the module's AST and register each unique type
			// declaration. Tag with the module name so cross-module ADT/record
			// lookups (M3) can find the right entry.
			for _, decl := range mod.File.Decls {
				td, ok := decl.(*ast.TypeDecl)
				if !ok {
					continue
				}
				canonicalType := modID + "." + td.Name
				if seenTypes[canonicalType] {
					continue
				}
				seenTypes[canonicalType] = true
				lowered := lower.LowerTypeDecl(td)
				lowered.Module = modID
				prog.TypeDecls = append(prog.TypeDecls, lowered)
			}

			// CoreTI is stored as interface{} in LoadedModule to avoid an
			// import cycle; the pipeline always puts a types.CoreTypeInfo
			// there, so the assertion is safe.
			cti, _ := mod.CoreTI.(types.CoreTypeInfo)
			modProg, err := lower.LowerProgram(mod.Core, cti, mod.File, pkgName)
			if err != nil {
				return nil, fmt.Errorf("lower module %s: %w", modID, err)
			}
			// Tag every FuncDecl with its source module so the compiler
			// keys funcIdx by the canonical "module.name" form.
			for i := range modProg.FuncDecls {
				modProg.FuncDecls[i].Module = modID
			}
			prog.FuncDecls = append(prog.FuncDecls, modProg.FuncDecls...)
		}
		return prog, nil
	}

	// Single-file mode: no imported modules, lower the entry Core directly.
	for _, decl := range res.Artifacts.AST.Decls {
		td, ok := decl.(*ast.TypeDecl)
		if !ok || seenTypes[td.Name] {
			continue
		}
		seenTypes[td.Name] = true
		prog.TypeDecls = append(prog.TypeDecls, lower.LowerTypeDecl(td))
	}
	fileProg, err := lower.LowerProgram(res.Artifacts.Core, res.Artifacts.CoreTI, res.Artifacts.AST, pkgName)
	if err != nil {
		return nil, fmt.Errorf("lower: %w", err)
	}
	prog.FuncDecls = append(prog.FuncDecls, fileProg.FuncDecls...)
	return prog, nil
}

// tryRunEntryViaVM compiles what the entry function reaches to bytecode
// (reusing the pipeline result that the evaluator path already produced, and in
// a --batch run the image of the first item) and runs it on the VM. Functions
// the compiler couldn't lower are dispatched back to the evaluator through
// bytecodeBridge — that bridge requires the module instance to already be
// evaluated, which is why this helper runs *after* rt.LoadAndEvaluate.
//
// Returns (true, nil) on a successful VM run (result already printed).
// Returns (true, err) when an evaluator-only entry ran on the evaluator and
// failed — that is the final outcome; the caller must not re-run it.
// Returns (false, err) when the bytecode path could not be used at all
// (compile failure for the entry, missing prototype, unsupported arity).
// Runtime VM errors that occur after dispatch starts are returned as
// (true, err) so the caller never replays side effects on the evaluator (#506).
func tryRunEntryViaVM(rt *runtime.ModuleRuntime, inst *runtime.ModuleInstance, params ModuleExecParams, entry string, args []eval.Value) (bool, error) {
	if params.PipelineResult == nil {
		return false, fmt.Errorf("internal: bytecodeMode set but pipelineResult is nil")
	}
	if err := vmTraceGuard(rt, params); err != nil {
		return false, err
	}

	compiled, err := params.image.get(func() (*entryImage, error) {
		return compileEntry(*params.PipelineResult, params.Iface.Module, entry)
	})
	if err != nil {
		return false, err
	}
	proto, evalOnly := compiled.proto, compiled.evalOnly

	// Strict-VM coverage report: every evaluator-only function the entry can
	// reach. Strict mode rejects the image here, before dispatch, instead of
	// trapping mid-run on the first CALL; non-strict mode says what it bridges
	// rather than falling back silently.
	if params.StrictBytecode && len(evalOnly) > 0 {
		return false, StrictEvalOnlyError(entry, evalOnly)
	}

	machine := vm.NewVM(compiled.img)
	bcArgs := make([]bytecode.Value, 0, len(args))
	for i, a := range args {
		bv, err := machine.FromEval(a)
		if err != nil {
			return false, fmt.Errorf("entry arg %d: %w", i, err)
		}
		bcArgs = append(bcArgs, bv)
	}

	// The lower pass synthesizes a Unit parameter for nullary functions so
	// they round-trip through the call ABI. Pad if needed.
	if proto.NumParams == 1 && len(bcArgs) == 0 {
		bcArgs = []bytecode.Value{bytecode.Unit()}
	}
	if int(proto.NumParams) != len(bcArgs) {
		return false, fmt.Errorf("entry %q expects %d args, got %d", entry, proto.NumParams, len(bcArgs))
	}

	if !params.Quiet {
		fmt.Fprintf(os.Stderr, "%s Running %s via bytecode VM\n", green("✓"), params.Filename)
	}

	// Asked for by name, the VM says which functions it hands over. As the
	// default it says so only with --verbose, even when that is the entry function:
	// the result is the same, and whoever runs the program cannot change it.
	if !params.StrictBytecode && !params.quietEngine() {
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

	effCtx, _ := rt.GetEvaluator().GetEffContext().(*effects.EffContext)
	if effCtx != nil {
		machine.Effects = effCtx
	}
	if params.MaxRecursionDepth > 0 {
		machine.MaxStack = params.MaxRecursionDepth
	}
	// Wire the eval bridge in non-strict mode so EvalOnly stubs trap back
	// to the evaluator. In strict mode, leaving Interop nil makes any trap
	// a loud VM error.
	if !params.StrictBytecode {
		connectEvaluator(machine, rt, inst, rt.GetEvaluator())
	}

	switch {
	case proto.EvalOnly:
		recordEngine(rt, EngineEvaluator, proto.EvalReason)
	case len(evalOnly) > 0:
		recordEngine(rt, EngineVM, fmt.Sprintf("%s; %d function(s) on the evaluator", params.EngineReason, len(evalOnly)))
	default:
		recordEngine(rt, EngineVM, params.EngineReason)
	}

	// If the entry itself is EvalOnly the VM adds nothing on top of the
	// evaluator — dispatch through runtime.CallEntrypoint directly so we
	// get the normal per-request evaluator fork, global resolver setup and
	// goroutine-evaluator registration. Going through bridge.CallEvalFunc
	// here (which was the original fallback) skips those steps and
	// subtly breaks effects that depend on resolver/fork state — e.g.
	// Process subprocess stdout ordering.
	if proto.EvalOnly { // strict mode already returned: the entry is in evalOnly
		result, err := runtime.CallEntrypoint(rt, inst, entry, args)
		if err != nil {
			// The entry already ran on the evaluator: this IS the evaluator's
			// outcome. Report it as ran (true) so the caller does not fall
			// back and run the same entry — and its side effects — a second
			// time (#1545). Same wording as the evaluator path.
			return true, fmt.Errorf("execution failed: %w", err)
		}
		if !params.NoPrint && params.Print && result != nil && result.Type() != "unit" {
			fmt.Println(eval.Show(result))
		}
		return true, nil
	}

	done, err := compileHot(machine, compiled)
	if err != nil {
		return false, err
	}
	defer done()
	result, err := machine.Run(proto, bcArgs)
	if err != nil {
		// PARITY-B4 (#506): once the entry has started, an error is the
		// program's outcome. Never fall back and repeat its side effects.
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
