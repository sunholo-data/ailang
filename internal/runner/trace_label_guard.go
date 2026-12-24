package runner

import (
	"fmt"

	"github.com/sunholo-data/ailang/internal/core"
	"github.com/sunholo-data/ailang/internal/effects"
	"github.com/sunholo-data/ailang/internal/pipeline"
	"github.com/sunholo-data/ailang/internal/runtime"
	ailtrace "github.com/sunholo-data/ailang/internal/trace"
)

// vmTraceLabelGuard refuses the bytecode VM for a traced run of a program
// with labelled values (M-TRACE-LABEL-AWARE).
//
// The evaluator redacts the trace for the dynamic extent of every call the
// static IFC pass marked (core.App.TraceRedact). The bytecode compiler does
// not carry that mark, so on the VM those calls' effect arguments — a secret
// written to a file, sent in a request body — would be recorded verbatim.
// Refusing here makes --bytecode fall back to the evaluator, and makes
// --strict-bytecode fail loudly, rather than writing the value to the trace.
// Untraced runs, and traced programs with no labels, are unaffected.
func vmTraceLabelGuard(rt *runtime.ModuleRuntime, params ModuleExecParams) error {
	ctx, ok := rt.GetEvaluator().GetEffContext().(*effects.EffContext)
	if !ok || !ctx.HasTraceCollector() || params.PipelineResult == nil {
		return nil
	}
	if where := labelledModule(*params.PipelineResult); where != "" {
		return fmt.Errorf("%s passes IFC-labelled values and a trace is being recorded; the bytecode VM does not redact them from the trace (M-TRACE-LABEL-AWARE)", where)
	}
	return nil
}

// labelledModule names a module that passes labelled values, or returns "".
func labelledModule(res pipeline.Result) string {
	for id, mod := range res.Modules {
		if mod != nil && core.HasTraceRedactions(mod.Core) {
			return "module " + id
		}
	}
	if core.HasTraceRedactions(res.Artifacts.Core) {
		return "the entry module"
	}
	return ""
}

// guardSpanValues keeps values out of the exported spans of effect operations
// where the run must not show them: always with AILANG_TRACE_VALUES=off, and in
// a program with labelled values if there is no trace collector. The collector
// knows which calls are labelled (EffContext.PushTraceLabelScope). Without one,
// as when only Cloud Trace is on, no engine does, so every value is hidden.
func guardSpanValues(ctx *effects.EffContext, res pipeline.Result) error {
	if ctx.SpanWrapper == nil {
		return nil
	}
	mode, err := ailtrace.ResolveValueMode("")
	if err != nil {
		return err
	}
	if mode == ailtrace.ValuesRedacted {
		ctx.SpanWrapper = effects.HideSpanValues(ctx.SpanWrapper, "values off")
	} else if !ctx.HasTraceCollector() && labelledModule(res) != "" {
		ctx.SpanWrapper = effects.HideSpanValues(ctx.SpanWrapper, "labelled program")
	}
	return nil
}
