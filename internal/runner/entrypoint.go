package runner

import (
	"fmt"
	"os"
	"sort"
	"sync"

	"github.com/sunholo-data/ailang/internal/core"
	"github.com/sunholo-data/ailang/internal/eval"
	"github.com/sunholo-data/ailang/internal/iface"
	"github.com/sunholo-data/ailang/internal/loader"
	"github.com/sunholo-data/ailang/internal/pipeline"
	"github.com/sunholo-data/ailang/internal/runtime"
	"github.com/sunholo-data/ailang/internal/runtime/argdecode"
	"github.com/sunholo-data/ailang/internal/types"
)

// ModuleExecParams contains all parameters needed for module execution.
type ModuleExecParams struct {
	Filename          string
	Iface             *iface.Iface
	Modules           map[string]*loader.LoadedModule
	Entry             string
	ArgsJSON          string
	Print             bool
	NoPrint           bool
	MaxRecursionDepth int

	// BytecodeMode runs the entry on the VM: ExecuteModuleEntrypoint compiles
	// the module to bytecode and bridges any function the compiler could not
	// lower to the evaluator. PipelineResult must then be non-nil: the compile
	// reuses its AST/Core/CoreTI.
	BytecodeMode bool
	// EngineReason and EngineAuto are SelectEngine's Reason and Auto.
	EngineReason   string
	EngineAuto     bool
	StrictBytecode bool
	Quiet          bool
	PipelineResult *pipeline.Result
	bytecodeWarns  *bytecodeWarnDeduper
	shared         *programOnce // nil: this run compiles and loads its own
}

// quietEngine reports that nobody asked for an engine, or for details. A
// program that then runs on the evaluator does so without a word; the trace
// and --verbose still say why.
func (p ModuleExecParams) quietEngine() bool { return p.EngineAuto && p.Quiet }

type bytecodeWarnDeduper struct {
	mu   sync.Mutex
	seen map[string]bool
}

func newBytecodeWarnDeduper() *bytecodeWarnDeduper {
	return &bytecodeWarnDeduper{seen: make(map[string]bool)}
}

func (p ModuleExecParams) shouldEmitBytecodeWarn(msg string) bool {
	if p.bytecodeWarns == nil {
		return true
	}
	p.bytecodeWarns.mu.Lock()
	defer p.bytecodeWarns.mu.Unlock()
	if p.bytecodeWarns.seen[msg] {
		return false
	}
	p.bytecodeWarns.seen[msg] = true
	return true
}

// ExecuteModuleEntrypoint loads a module, resolves the entrypoint, and executes it.
func ExecuteModuleEntrypoint(rt *runtime.ModuleRuntime, params ModuleExecParams) error {
	// Set recursion depth limit
	if params.MaxRecursionDepth > 0 {
		rt.SetMaxRecursionDepth(params.MaxRecursionDepth)
	}

	// Pre-load modules from pipeline result
	if params.Modules != nil {
		for path, loaded := range params.Modules {
			rt.PreloadModule(path, loaded)
		}
	}

	engineReason := params.EngineReason
	if params.BytecodeMode {
		ranOnVM, vmErr := tryRunEntryViaVM(rt, params)
		if ranOnVM {
			return vmErr // nil on success
		}
		if params.StrictBytecode {
			return fmt.Errorf("bytecode execution failed: %w", vmErr)
		}
		engineReason = vmErr.Error()
	}

	// The evaluator loads the modules, and runs the entry function.
	inst, err := rt.LoadAndEvaluate(params.Iface.Module)
	if err != nil {
		return fmt.Errorf("module evaluation failed: %w", err)
	}
	entry, err := resolveEntry(params, inst.Core)
	if err != nil {
		return err
	}
	if params.BytecodeMode {
		// Asked for by name, losing the VM is a warning even under --quiet
		// (run's default). Otherwise only the --verbose line below says so.
		msg := fallbackWarning(engineReason)
		if !params.EngineAuto && params.shouldEmitBytecodeWarn(msg) {
			fmt.Fprint(os.Stderr, msg)
		}
	}
	recordEngine(rt, EngineEvaluator, engineReason)
	if !params.Quiet {
		fmt.Fprintf(os.Stderr, "%s Running %s on the evaluator (%s)\n", green("✓"), params.Filename, engineReason)
	}

	// Call the entrypoint function
	execResult, err := runtime.CallEntrypoint(rt, inst, entry.name, entry.args)
	if err != nil {
		return fmt.Errorf("execution failed: %w", err)
	}

	// Print result if not Unit and not suppressed
	if execResult.Type() != "unit" && !params.NoPrint {
		if params.Print {
			fmt.Println(eval.Show(execResult))
		}
	}

	return nil
}

// entryCall is the entry function of a run and its arguments.
type entryCall struct {
	name string
	args []eval.Value
}

// resolveEntry finds the entry function in the interface of the module, checks
// that it can be one, and decodes its arguments. prog is the module's Core.
func resolveEntry(params ModuleExecParams, prog *core.Program) (*entryCall, error) {
	entry := params.Entry
	fnExport, exists := params.Iface.Exports[entry]

	if !exists {
		// Auto-select entrypoint if possible
		if entry == "main" {
			var zeroArgFuncs []string
			for name, export := range params.Iface.Exports {
				if export.Type != nil {
					if fnType, isFn := export.Type.Type.(*types.TFunc2); isFn {
						if len(fnType.Params) == 0 {
							zeroArgFuncs = append(zeroArgFuncs, name)
						}
					}
				}
			}

			// Case 1: Exactly one zero-arg function
			if len(zeroArgFuncs) == 1 {
				entry = zeroArgFuncs[0]
				fnExport = params.Iface.Exports[entry]
				exists = true
			} else if len(zeroArgFuncs) > 1 {
				// Case 2: Multiple zero-arg functions, try "test"
				for _, name := range zeroArgFuncs {
					if name == "test" {
						entry = name
						fnExport = params.Iface.Exports[entry]
						exists = true
						break
					}
				}
			}
		}

		if !exists {
			exportNames := []string{}
			for name := range params.Iface.Exports {
				exportNames = append(exportNames, name)
			}
			sort.Strings(exportNames)
			return nil, fmt.Errorf("entrypoint '%s' not found in module\nAvailable exports: %v", entry, exportNames)
		}
	}

	// Check function type
	scheme := fnExport.Type
	if scheme == nil {
		return nil, fmt.Errorf("entrypoint '%s' has no type information", entry)
	}

	fnType, isFn := scheme.Type.(*types.TFunc2)
	if !isFn {
		return nil, fmt.Errorf("entrypoint '%s' is not a function (has type %s)", entry, scheme.Type)
	}

	// Check arity
	arity, err := runtime.BindingArity(prog, entry)
	if err != nil {
		return nil, fmt.Errorf("entrypoint '%s' is not a function: %w", entry, err)
	}
	if arity > 1 {
		return nil, fmt.Errorf("entrypoint '%s' takes %d parameters. v0.2.0 supports 0 or 1.\nSuggestion: wrap as 'wrapper(p:{...}) -> ...' and pass --args-json", entry, arity)
	}

	// Decode arguments
	args, err := decodeEntrypointArgs(params.ArgsJSON, fnType, entry, params.Iface.TypeAliasFor)
	if err != nil {
		return nil, err
	}
	return &entryCall{name: entry, args: args}, nil
}

// decodeEntrypointArgs decodes JSON arguments based on function type signature
// aliases expands named parameter types (`type Args = {…}`) from the entry
// module's interface.
func decodeEntrypointArgs(argsJSON string, fnType *types.TFunc2, entry string, aliases argdecode.AliasLookup) ([]eval.Value, error) {
	var args []eval.Value

	if len(fnType.Params) == 0 {
		// M-DX10: Zero-arg functions in surface syntax are actually unit-arg in core
		// Pass unit argument for entry invocation
		if argsJSON != "null" {
			return nil, fmt.Errorf("entrypoint '%s' takes no arguments, but --args-json was provided", entry)
		}
		args = []eval.Value{&eval.UnitValue{}} // Unit-argument model
	} else if len(fnType.Params) == 1 {
		// Single-arg function - decode JSON to match parameter type
		argVal, err := argdecode.DecodeJSONWithAliases(argsJSON, fnType.Params[0], aliases)
		if err != nil {
			return nil, fmt.Errorf("failed to decode arguments: %w", err)
		}
		args = []eval.Value{argVal}
	} else {
		// Multi-arg functions not yet supported
		return nil, fmt.Errorf("entrypoint '%s' has %d parameters (only 0 or 1 supported in v0.2.0)", entry, len(fnType.Params))
	}

	return args, nil
}

// PrintNonModuleResult prints the result of non-module file execution.
func PrintNonModuleResult(value eval.Value, print, noprint bool) {
	if value != nil && value.Type() != "unit" && !noprint {
		if print {
			fmt.Println(eval.Show(value))
		}
	}
}
