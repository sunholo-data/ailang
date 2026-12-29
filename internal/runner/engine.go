package runner

import (
	"fmt"
	"io"
	"os"

	"github.com/sunholo-data/ailang/internal/config"
	"github.com/sunholo-data/ailang/internal/effects"
	"github.com/sunholo-data/ailang/internal/eval"
	"github.com/sunholo-data/ailang/internal/runtime"
	ailtrace "github.com/sunholo-data/ailang/internal/trace"
)

// Which engine runs a program (M-VM-DEFAULT).
//
// The choice has two halves. SelectEngine reads the flags, before the program
// is compiled. The bytecode compiler then says whether this program can use the
// VM. Both are settled before the entry function is called: a program never moves
// to another engine after it has had effects. A trace does not change the choice.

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
	}
	return EngineChoice{Engine: EngineVM, Reason: "default", Auto: true}
}

// The evaluator checks contracts only if its effect context is an
// eval.ContractChecker, and says nothing if it is not. So say it here.
var _ eval.ContractChecker = (*effects.EffContext)(nil)

// EvaluatorDeprecated is the one line that --evaluator writes to stderr.
const EvaluatorDeprecated = "--evaluator is deprecated and will be removed in a later release. If a program needs it, please report it: https://github.com/sunholo-data/ailang/issues"

// WarnEvaluator writes EvaluatorDeprecated, unless warnings are turned off.
func WarnEvaluator(w io.Writer) {
	if !config.QuietWarnings() {
		fmt.Fprintf(w, "%s %s\n", yellow("Warning:"), EvaluatorDeprecated)
	}
}

// fallbackWarning is the one line for a whole program that asked for the VM
// and runs on the evaluator.
func fallbackWarning(why any) string {
	return fmt.Sprintf("%s bytecode path unavailable (%v); falling back to evaluator\n", yellow("⚠"), why)
}

// recordEngine puts the engine that ran the entry function into the trace, and
// into the file the eval harness asked for.
func recordEngine(rt *runtime.ModuleRuntime, engine, reason string) {
	reportEngine(engine)
	if ctx := rt.EffContext(); ctx != nil && ctx.HasTraceCollector() {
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
