package runner

import (
	"github.com/sunholo-data/ailang/internal/core"
	"github.com/sunholo-data/ailang/internal/effects"
	"github.com/sunholo-data/ailang/internal/pipeline"
	ailtrace "github.com/sunholo-data/ailang/internal/trace"
)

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
