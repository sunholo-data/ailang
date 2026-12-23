package runner

import (
	"errors"
	"fmt"
	"os"

	"github.com/sunholo-data/ailang/internal/config"
	"github.com/sunholo-data/ailang/internal/effects"
	"github.com/sunholo-data/ailang/internal/runtime"
	ailtrace "github.com/sunholo-data/ailang/internal/trace"
)

// Which engine runs a program (M-VM-DEFAULT).
//
// The choice has two halves. SelectEngine reads the flags, before the program
// is compiled. vmTraceGuard and the bytecode compiler then say whether this
// program can use the VM. Both are settled before the entry function is
// called: a program never moves to another engine after it has had effects.

// defaultToVM makes the VM the engine of a plain `ailang run` (M-VM-DEFAULT,
// Phase 3). Setting it to false undoes the switch. Only tests change it.
var defaultToVM = true

// Engine names, as recorded in the trace.
const (
	EngineEvaluator = "evaluator"
	EngineVM        = "vm"
)

// EngineChoice is what the flags ask for.
type EngineChoice struct {
	Engine string
	Reason string // why, in a few words
	// Auto is set when nobody asked for the VM by name. It then gives way to
	// the evaluator where it lacks a feature, instead of refusing, and does not
	// warn about single functions that cross over.
	Auto bool
}

// SelectEngine applies the flags. preferVM is defaultToVM, a parameter so that
// tests cover both defaults.
func SelectEngine(opts Options, preferVM bool) EngineChoice {
	switch {
	case opts.StrictBytecode:
		return EngineChoice{Engine: EngineVM, Reason: "--strict-bytecode"}
	case opts.BytecodeMode:
		return EngineChoice{Engine: EngineVM, Reason: "--bytecode"}
	case opts.Evaluator:
		return EngineChoice{Engine: EngineEvaluator, Reason: "--evaluator"}
	case !preferVM:
		return EngineChoice{Engine: EngineEvaluator, Reason: "default"}
	case opts.VerifyContracts:
		return EngineChoice{Engine: EngineEvaluator, Reason: "--verify-contracts runs on the evaluator (#2616)"}
	}
	return EngineChoice{Engine: EngineVM, Reason: "default", Auto: true}
}

// vmTraceGuard refuses the VM for a trace it would record incompletely: one
// with privacy labels (vmTraceLabelGuard) or one that asks for function calls,
// which only the evaluator records.
func vmTraceGuard(rt *runtime.ModuleRuntime, params ModuleExecParams) error {
	if err := vmTraceLabelGuard(rt, params); err != nil {
		return traceNeedsEvaluator{err}
	}
	if ctx, ok := rt.GetEvaluator().GetEffContext().(*effects.EffContext); ok && ctx.RecordsFunctionCalls() {
		return traceNeedsEvaluator{errors.New("the deep trace tier records every function call, and only the evaluator does that")}
	}
	return nil
}

// traceNeedsEvaluator marks a refusal that follows from the trace flags. With
// the VM as the default it is not worth a warning: the user asked for the trace.
type traceNeedsEvaluator struct{ error }

// fallbackWarning is the one line for a whole program that asked for the VM
// and runs on the evaluator.
func fallbackWarning(why any) string {
	return fmt.Sprintf("%s bytecode path unavailable (%v); falling back to evaluator\n", yellow("⚠"), why)
}

// recordEngine puts the engine that ran the entry function into the trace, and
// into the file the eval harness asked for.
func recordEngine(rt *runtime.ModuleRuntime, engine, reason string) {
	reportEngine(engine)
	if ctx, ok := rt.GetEvaluator().GetEffContext().(*effects.EffContext); ok && ctx.HasTraceCollector() {
		ctx.Trace.SetEngine(ailtrace.Engine{Name: engine, Reason: reason})
	}
}

// reportEngine writes engine to the AILANG_ENGINE_REPORT file, if there is one.
func reportEngine(engine string) {
	path := config.EngineReport()
	if path == "" {
		return
	}
	if err := os.WriteFile(path, []byte(engine), 0o600); err != nil {
		fmt.Fprintf(os.Stderr, "%s: %s: %v\n", yellow("Warning"), config.EnvEngineReport, err)
	}
}
