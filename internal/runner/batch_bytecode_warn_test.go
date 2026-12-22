package runner

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/effects"
	"github.com/sunholo-data/ailang/internal/pipeline"
	"github.com/sunholo-data/ailang/internal/runtime"
)

func TestBatchBytecode_DeduplicatesBridgeAndFallbackWarnings(t *testing.T) {
	t.Run("evaluator-bridge warning emitted once per batch run", func(t *testing.T) {
		root := t.TempDir()
		t.Chdir(root)

		src := `module batch_bridge_warn
import std/io (println)
import std/env (getArgs)
import std/list (takeMap, length)

pure func viaEvalOnly(n: int) -> int = n * length(takeMap(1, \x. x, [n]))

export func main() -> () ! {IO, Env} {
  let _ = getArgs();
  println(show(viaEvalOnly(7)))
}
`
		entry := filepath.Join(root, "batch_bridge_warn.ail")
		if err := os.WriteFile(entry, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}

		opts := Options{
			Filename:     entry,
			Entry:        "main",
			ArgsJSON:     "null",
			Caps:         "IO,Env",
			Batch:        true,
			BytecodeMode: true,
			NoPrint:      true,
			Quiet:        true,
			ProgramArgs:  []string{"in1", "in2", "in3"},
		}

		// First batch run: 3 inputs, warning emitted exactly once.
		var code1 int
		stderr1 := captureStderr(t, func() {
			code1 = Run(t.Context(), opts)
		})
		if code1 != 0 {
			t.Fatalf("first batch run exited %d; stderr:\n%s", code1, stderr1)
		}
		if got := strings.Count(stderr1, "evaluator-only function(s) reachable from main"); got != 1 {
			t.Fatalf("first batch: bridge warning count = %d, want 1; stderr:\n%s", got, stderr1)
		}

		// Second batch run: deduplication is per-batch, not process-global.
		var code2 int
		stderr2 := captureStderr(t, func() {
			code2 = Run(t.Context(), opts)
		})
		if code2 != 0 {
			t.Fatalf("second batch run exited %d; stderr:\n%s", code2, stderr2)
		}
		if got := strings.Count(stderr2, "evaluator-only function(s) reachable from main"); got != 1 {
			t.Fatalf("second batch: bridge warning count = %d, want 1; stderr:\n%s", got, stderr2)
		}
	})

	t.Run("unbridgeable ADT entry warning emitted once per batch run", func(t *testing.T) {
		root := t.TempDir()
		t.Chdir(root)
		if err := os.MkdirAll("bf", 0o755); err != nil {
			t.Fatal(err)
		}
		modOpt := `module bf/opt
import std/list (takeMap, length)

export type Option = Algo(int)

export pure func unwrapAlgo(o: Option) -> int = match o {
  Algo(n) => n * length(takeMap(1, \x. x, [n]))
}
`
		modMain := `module bf/main
import std/io (println)
import std/env (getArgs)
import bf/opt (Option, Algo, unwrapAlgo)

export func main() -> () ! {IO, Env} {
  let _ = getArgs();
  println(show(unwrapAlgo(Algo(42))))
}
`
		if err := os.WriteFile(filepath.Join("bf", "opt.ail"), []byte(modOpt), 0o644); err != nil {
			t.Fatal(err)
		}
		entry := filepath.Join(root, "bf", "main.ail")
		if err := os.WriteFile(entry, []byte(modMain), 0o644); err != nil {
			t.Fatal(err)
		}

		opts := Options{
			Filename:     entry,
			Entry:        "main",
			ArgsJSON:     "null",
			Caps:         "IO,Env",
			Batch:        true,
			BytecodeMode: true,
			NoPrint:      true,
			Quiet:        true,
			ProgramArgs:  []string{"in1", "in2", "in3"},
		}

		var code int
		stderr := captureStderr(t, func() {
			code = Run(t.Context(), opts)
		})
		if code != 0 {
			t.Fatalf("batch unbridgeable ADT run exited %d; stderr:\n%s", code, stderr)
		}
		if got := strings.Count(stderr, "evaluator-only function(s) reachable from main"); got != 1 {
			t.Fatalf("bridge warning count = %d, want 1; stderr:\n%s", got, stderr)
		}
	})

	t.Run("bytecode fallback warning emitted once per batch deduper", func(t *testing.T) {
		root := t.TempDir()
		t.Chdir(root)
		src := `module bf_fallback
import std/io (println)
export func main() -> () ! {IO} = println("ok")
`
		entry := filepath.Join(root, "bf_fallback.ail")
		if err := os.WriteFile(entry, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		res, err := pipeline.Run(pipeline.Config{Mode: pipeline.ModeCheck, NoCache: true}, pipeline.Source{Filename: entry})
		if err != nil || len(res.Errors) > 0 {
			t.Fatalf("compile: %v %v", err, res.Errors)
		}

		deduper := newBytecodeWarnDeduper()
		stderr := captureStderr(t, func() {
			for range 3 {
				var out bytes.Buffer
				rt := runtime.NewModuleRuntime(".")
				ctx := effects.NewEffContext(nil)
				ctx.Grant(effects.Capability{Name: "IO"})
				ctx.IOWriter = &out
				rt.GetEvaluator().SetEffContext(ctx)
				err := ExecuteModuleEntrypoint(rt, ModuleExecParams{
					Filename:       entry,
					Iface:          res.Interface,
					Modules:        res.Modules,
					Entry:          "main",
					ArgsJSON:       "null",
					NoPrint:        true,
					Quiet:          true,
					BytecodeMode:   true,
					PipelineResult: nil, // forces pre-dispatch bytecode unavailable fallback
					bytecodeWarns:  deduper,
				})
				if err != nil {
					t.Fatalf("ExecuteModuleEntrypoint: %v", err)
				}
			}
		})
		if got := strings.Count(stderr, "bytecode path unavailable"); got != 1 {
			t.Fatalf("fallback warning count = %d, want 1; stderr:\n%s", got, stderr)
		}
	})
}
