package runner

import (
	"context"
	"errors"
	"fmt"

	"github.com/sunholo-data/ailang/internal/effects"
	"github.com/sunholo-data/ailang/internal/eval"
	"github.com/sunholo-data/ailang/internal/iface"
	"github.com/sunholo-data/ailang/internal/pipeline"
	"github.com/sunholo-data/ailang/internal/runlife"
	"github.com/sunholo-data/ailang/internal/runtime"
	"github.com/sunholo-data/ailang/internal/types"
	"github.com/sunholo-data/ailang/pkg/ai"
)

func isUnitParamType(t types.Type) bool {
	con, ok := t.(*types.TCon)
	if !ok {
		return false
	}
	return con.Name == "Unit" || con.Name == "unit" || con.Name == "()"
}

// checkBatchEntrypoint verifies the target entry function takes no parameters.
// --batch passes each input via std/env.getArgs(), so a parameterised entry
// cannot receive batch inputs and would otherwise fail later inside argdecode
// with a confusing ARG_DECODE_MISMATCH error (#2518).
// Note: in TFunc2, a surface 0-arg function `func main() -> ...` is represented
// with a single unit parameter (`()`, `unit`, or `Unit`).
func checkBatchEntrypoint(programIface *iface.Iface, entry string) error {
	if programIface == nil || programIface.Exports == nil {
		return nil
	}
	if entry == "" {
		entry = "main"
	}
	fnExport, exists := programIface.Exports[entry]
	if !exists || fnExport.Type == nil {
		return nil
	}
	fnType, isFn := fnExport.Type.Type.(*types.TFunc2)
	if !isFn || len(fnType.Params) == 0 {
		return nil
	}
	if len(fnType.Params) == 1 && isUnitParamType(fnType.Params[0]) {
		return nil
	}
	return fmt.Errorf("--batch passes each input via getArgs(); entry '%s' must take no parameters (found %d). Remove the parameter and call std/env.getArgs() instead",
		entry, len(fnType.Params))
}

// ExecuteBatchItem runs one batch input with a fresh runtime and effect context.
// The pipeline result (compilation) is reused — only the execution is per-input.
// M-PERF7: This avoids re-compiling 19 modules per input file.
//
// routingPolicy and attr are resolved once per batch run by the caller (the
// declared mode is the same for every input because the same entry function
// is invoked).
func ExecuteBatchItem(ctx context.Context, result pipeline.Result, input string, opts Options,
	routingPolicy *ai.AIRoutingPolicy, attr *ai.Attribution) (err error) {

	// Fresh runtime per input — prevents state leaks between batch items
	rt := runtime.NewModuleRuntime(".")

	// Each input gets its own args: the input path is the sole program argument
	effCtx := effects.NewEffContext([]string{input})
	effCtx.PkgAssets = result.PkgAssets
	defer effCtx.CloseFSRoot() // this batch item owns its sandbox root
	stopSignals := func() {}
	defer func() {
		if cleanupErr := effCtx.CloseWorkers(); cleanupErr != nil {
			runlife.RecordFailure(cleanupErr)
			err = errors.Join(err, fmt.Errorf("worker cleanup: %w", cleanupErr))
		}
		FlushDebugOutput(effCtx, opts.DebugLogLevel, input)
		stopSignals()
	}()
	effCtx.Debug = effects.NewDebugContext()
	effects.DebugSink{MinLevel: opts.DebugLogLevel, Label: input}.Attach(effCtx.Debug) // W nil: current os.Stderr
	if err := GrantCapabilities(effCtx, opts.Caps); err != nil {
		return err
	}

	effCtx.GoCtx = ctx

	if opts.NoBudgets {
		effCtx.DisableBudgets = true
	}

	// Set up effect handlers
	opts.stores.attach(effCtx)
	if err := SetupNet(effCtx, opts.Net); err != nil {
		return err
	}
	if err := SetupStreamHandler(effCtx, opts.Stream); err != nil {
		return err
	}
	effCtx.BindWorkerScope()
	if err := SetupFSLimit(effCtx, opts.FSMaxBytes); err != nil {
		return err
	}
	if err := SetupProcessHandler(effCtx, opts.Process.Timeout, opts.Process.Allowlist, opts.Process.MaxOutput); err != nil {
		return fmt.Errorf("process handler setup: %w", err)
	}
	ApplyPolicy(effCtx, opts.Policy)
	if opts.AIHandler != nil {
		if err := opts.AIHandler(effCtx, routingPolicy, attr); err != nil {
			return fmt.Errorf("AI handler setup: %w", err)
		}
	}
	// Debug is auto-granted as a ghost effect in NewEffContext() — no conditional setup needed
	if opts.VerifyContracts {
		effCtx.Contracts = effects.NewContractContextWithMode(effects.ContractModePanic)
	}

	// Process environment variable flags. The exit signal (--write-env-snapshot)
	// is ignored per item, as it always was in batch mode; a flag error aborts
	// the whole run (the caller checks for *EnvFlagError).
	if _, err := SetupEnvContext(effCtx, opts.Env); err != nil {
		return err
	}

	if err := runlife.Bind(effCtx.ShutdownWorkersContext); err != nil {
		return err
	}
	if opts.TerminalSignalExit != nil {
		stopSignals = effCtx.InstallWorkerSignalHandler(func(code int) { runlife.Complete(effCtx.CloseWorkers()); opts.TerminalSignalExit(code) })
	}

	rt.GetEvaluator().SetEffContext(effCtx)

	// Wire function callers for builtins that invoke AILANG closures
	{
		evaluator := rt.GetEvaluator()
		effCtx.FnCaller = evaluator.CallValue
		effCtx.FnCallerN = evaluator.CallValueN
	}

	if opts.BinopShim {
		rt.GetEvaluator().SetExperimentalBinopShim(true)
	}
	if result.DictReg != nil {
		rt.GetEvaluator().SetDictionaryRegistry(result.DictReg)
	}

	if err := checkBatchEntrypoint(result.Interface, opts.Entry); err != nil {
		return err
	}

	// Execute module entrypoint
	// M-BYTECODE-BATCH: thread --bytecode / --strict-bytecode and the
	// precompiled pipeline result through so each batch item runs on the
	// VM path (via tryRunEntryViaVM). The BytecodeImage is currently
	// recompiled per item because CompileBytecodeFromResult is cheap
	// relative to per-item runtime setup; a shared-image optimization is
	// tracked for a follow-up.
	choice := SelectEngine(opts, defaultToVM)
	execParams := ModuleExecParams{
		Filename:          opts.Filename,
		Iface:             result.Interface,
		Modules:           result.Modules,
		Entry:             opts.Entry,
		ArgsJSON:          opts.ArgsJSON,
		Print:             opts.Print,
		NoPrint:           opts.NoPrint,
		MaxRecursionDepth: opts.MaxRecursionDepth,
		BytecodeMode:      choice.Engine == EngineVM,
		EngineReason:      choice.Reason,
		EngineAuto:        choice.Auto,
		StrictBytecode:    opts.StrictBytecode,
		Quiet:             opts.Quiet,
		PipelineResult:    &result,
		bytecodeWarns:     opts.bytecodeWarns,
	}
	return runBatchItemEntrypoint(rt, execParams)
}

// runBatchItemEntrypoint executes one batch item's entrypoint, converting the
// exit() sentinel panic into a per-item outcome.
//
// #607: exit() raises a *eval.EvalExitCode sentinel panic (effects/io.go). The
// single-file run path recovers it (Run) and turns it into a clean exit code;
// ExecuteBatchItem called ExecuteModuleEntrypoint directly, so the sentinel
// unwound through the whole batch loop — the process died with rc=2 and a raw
// Go stack, and every remaining input was silently skipped. That is the
// guard-the-helper-miss-the-call-site shape: the recover existed, one call
// site did not have it.
//
// Batch mode's contract is per-item isolation — the "Batch complete: X/Y
// succeeded" summary already promises it — so a non-zero exit fails THAT item
// (the caller counts it and continues to the next input) and exit(0) succeeds.
// Non-exit panics are re-raised unchanged: a genuine crash must stay loud.
func runBatchItemEntrypoint(rt *runtime.ModuleRuntime, params ModuleExecParams) error {
	return RecoverBatchItemExit(func() error {
		return ExecuteModuleEntrypoint(rt, params)
	})
}

// RecoverBatchItemExit runs one batch item and maps the exit() sentinel panic
// onto that item's error result. Split out from runBatchItemEntrypoint so each
// branch is reachable from a unit test without standing up a module runtime.
func RecoverBatchItemExit(run func() error) (err error) {
	defer func() {
		r := recover()
		if r == nil {
			return
		}
		ec, ok := r.(*eval.EvalExitCode)
		if !ok {
			panic(r) // re-panic: not an exit(), so it is a real crash
		}
		if ec.Code != 0 {
			err = fmt.Errorf("program called exit(%d)", ec.Code)
			return
		}
		err = nil // exit(0) — the item finished successfully
	}()
	return run()
}
