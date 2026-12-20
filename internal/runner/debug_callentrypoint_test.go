package runner

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/sunholo-data/ailang/internal/effects"
	"github.com/sunholo-data/ailang/internal/eval"
	"github.com/sunholo-data/ailang/internal/pipeline"
	"github.com/sunholo-data/ailang/internal/runtime"
)

// #2355: When no DebugSink is attached to EffContext.Debug, CallEntrypoint's
// EffContext.Clone must preserve Debug.log lines in the parent DebugContext
// instead of isolating them in an unflushed clone accumulator.
func TestCallEntrypoint_WithoutDebugSinkPreservesLogsInParent(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "dbg_entry.ail")
	code := `module dbg_entry
import std/debug (log)

export func main() -> int ! {Debug} {
  log("from-entry");
  42
}
`
	if err := os.WriteFile(src, []byte(code), 0o644); err != nil {
		t.Fatal(err)
	}
	res, err := pipeline.Run(pipeline.Config{Mode: pipeline.ModeCheck, RelaxModules: true}, pipeline.Source{Filename: src})
	if err != nil || len(res.Errors) > 0 {
		t.Fatalf("compile: %v %v", err, res.Errors)
	}

	rt := runtime.NewModuleRuntime(".")
	if res.DictReg != nil {
		rt.GetEvaluator().SetDictionaryRegistry(res.DictReg)
	}
	ctx := effects.NewEffContext(nil)
	ctx.Grant(effects.Capability{Name: "Debug"})
	// Intentionally do NOT attach a DebugSink.
	ctx.Debug = effects.NewDebugContext()
	rt.GetEvaluator().SetEffContext(ctx)
	ctx.FnCaller = rt.GetEvaluator().CallValue
	ctx.FnCallerN = rt.GetEvaluator().CallValueN

	for path, loaded := range res.Modules {
		rt.PreloadModule(path, loaded)
	}
	inst, err := rt.LoadAndEvaluate(res.Interface.Module)
	if err != nil {
		t.Fatalf("load/eval: %v", err)
	}
	val, err := runtime.CallEntrypoint(rt, inst, "main", []eval.Value{&eval.UnitValue{}})
	if err != nil {
		t.Fatalf("CallEntrypoint: %v", err)
	}
	if iv, ok := val.(*eval.IntValue); !ok || iv.Value != 42 {
		t.Fatalf("unexpected result: %#v", val)
	}

	logs := ctx.Debug.Collect().Logs
	if len(logs) != 1 {
		t.Fatalf("expected 1 Debug.log line in parent DebugContext, got %d (%+v)", len(logs), logs)
	}
	if logs[0].Message != "from-entry" {
		t.Fatalf("unexpected log message: %q, want %q", logs[0].Message, "from-entry")
	}
}
