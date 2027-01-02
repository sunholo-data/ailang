package vm_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/pipeline"
	"github.com/sunholo-data/ailang/internal/runner"
	"github.com/sunholo-data/ailang/internal/runtime"
)

func compileRecursionCase(t *testing.T, filename string, isScript bool) (pipeline.Result, string) {
	t.Helper()
	res, err := pipeline.Run(
		pipeline.Config{Mode: pipeline.ModeCheck, RelaxModules: true, NoCache: true},
		pipeline.Source{Filename: filename},
	)
	if err != nil {
		t.Fatalf("compile %s: %v", filename, err)
	}
	entry := "main"
	if isScript {
		res, err = pipeline.ScriptModule(res)
		if err != nil {
			t.Fatalf("ScriptModule(%s): %v", filename, err)
		}
		entry = pipeline.ScriptEntry
	}
	return res, entry
}

func execRecursionCase(res pipeline.Result, filename, entry string, useVM bool, limit int) error {
	rt := runtime.NewModuleRuntime(".")
	if res.DictReg != nil {
		rt.SetDictionaryRegistry(res.DictReg)
	}
	return runner.ExecuteModuleEntrypoint(rt, runner.ModuleExecParams{
		Filename:          filename,
		Iface:             res.Interface,
		Modules:           res.Modules,
		Entry:             entry,
		ArgsJSON:          "null",
		Quiet:             true,
		NoPrint:           true,
		MaxRecursionDepth: limit,
		BytecodeMode:      useVM,
		StrictBytecode:    useVM,
		PipelineResult:    &res,
	})
}

// TestRecursionLimitNamesFunctionAndCaller (#2991): RT_REC_003 must name the
// function that recursed and its file:line, plus the first caller outside the
// recursion cycle, identically on both the bytecode VM and the evaluator.
func TestRecursionLimitNamesFunctionAndCaller(t *testing.T) {
	cases := []struct {
		name      string
		files     map[string]string
		entryFile string
		isScript  bool
		want      string
		forbid    []string
	}{
		{
			name: "direct_recursion_from_caller",
			files: map[string]string{
				"deep.ail": `module deep
-- repro for #2991
pure func count(n: int) -> int = if n == 0 then 0 else 1 + count(n - 1)
pure func helper(n: int) -> int = count(n) + 1
export pure func main() -> int = helper(200)
`,
			},
			entryFile: "deep.ail",
			want:      "RT_REC_003: max recursion depth 40 exceeded in count (deep.ail:3), called from helper (deep.ail:4).",
		},
		{
			name: "cross_module_dependency_recursion",
			files: map[string]string{
				"lib/text.ail": `module lib/text
export pure func safeText(n: int) -> int = if n == 0 then 0 else 1 + safeText(n - 1)
`,
				"app.ail": `module app
import lib/text (safeText)
pure func render(n: int) -> int = safeText(n) + 1
export pure func main() -> int = render(200)
`,
			},
			entryFile: "app.ail",
			want:      "RT_REC_003: max recursion depth 40 exceeded in lib/text.safeText (lib/text.ail:2), called from render (app.ail:3).",
		},
		{
			name: "mutual_recursion_reports_caller_outside_cycle",
			files: map[string]string{
				"mutual.ail": `module mutual
pure func even(n: int) -> int = if n == 0 then 0 else 1 + odd(n - 1)
pure func odd(n: int) -> int = if n == 0 then 0 else 1 + even(n - 1)
pure func start(n: int) -> int = even(n) + 1
export pure func main() -> int = start(200)
`,
			},
			entryFile: "mutual.ail",
			want:      ", called from start (mutual.ail:4).",
		},
		{
			name: "entry_self_recursion_has_no_outer_caller",
			files: map[string]string{
				"self.ail": `module self
export pure func main() -> int = 1 + main()
`,
			},
			entryFile: "self.ail",
			want:      "RT_REC_003: max recursion depth 40 exceeded in main (self.ail:2).",
			forbid:    []string{"called from"},
		},
		{
			name: "recursion_through_hof_callback",
			files: map[string]string{
				"hof.ail": `module hof
import std/list (map)
pure func down(n: int) -> int = if n == 0 then 0 else match map(\x. down(n - 1) + x, [1]) { [v] => v, _ => 0 }
pure func outer(n: int) -> int = down(n) + 1
export pure func main() -> int = outer(200)
`,
			},
			entryFile: "hof.ail",
			want:      "RT_REC_003: max recursion depth 40 exceeded in down (hof.ail:3), called from outer (hof.ail:4).",
			forbid:    []string{"callback error", "$lambda", "<lambda>"},
		},
		{
			name: "tail_called_wrapper_preserves_wrapper_caller",
			files: map[string]string{
				"tailwrap.ail": `module tailwrap
pure func count(n: int) -> int = if n == 0 then 0 else 1 + count(n - 1)
pure func wrap(n: int) -> int = count(n)
export pure func main() -> int = wrap(200) + 1
`,
			},
			entryFile: "tailwrap.ail",
			want:      "RT_REC_003: max recursion depth 40 exceeded in count (tailwrap.ail:2), called from wrap (tailwrap.ail:3).",
		},
		{
			name: "script_local_letrec_hides_synthetic_script_entry",
			files: map[string]string{
				"script.ail": "letrec f = \\n. n + f(n) in f(1)\n",
			},
			entryFile: "script.ail",
			isScript:  true,
			want:      "RT_REC_003: max recursion depth 40 exceeded in f (script.ail:1).",
			forbid:    []string{"$script", "called from"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Chdir(t.TempDir())
			for path, content := range tc.files {
				if dir := filepath.Dir(path); dir != "." {
					if err := os.MkdirAll(dir, 0o755); err != nil {
						t.Fatal(err)
					}
				}
				if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
					t.Fatal(err)
				}
			}

			res, entry := compileRecursionCase(t, tc.entryFile, tc.isScript)
			var evalMsg, vmMsg string
			for _, engine := range []struct {
				name  string
				useVM bool
			}{
				{"evaluator", false},
				{"vm", true},
			} {
				err := execRecursionCase(res, tc.entryFile, entry, engine.useVM, 40)
				if err == nil {
					t.Fatalf("%s: expected RT_REC_003 error, got nil", engine.name)
				}
				msg := err.Error()
				if !strings.Contains(msg, tc.want) {
					t.Errorf("%s: err = %q\nwant substring %q", engine.name, msg, tc.want)
				}
				for _, bad := range tc.forbid {
					if strings.Contains(msg, bad) {
						t.Errorf("%s: err = %q\nmust not contain %q", engine.name, msg, bad)
					}
				}
				if engine.useVM {
					vmMsg = msg
				} else {
					evalMsg = msg
				}
			}
			if evalMsg != vmMsg {
				t.Errorf("engine error mismatch:\nevaluator: %q\nvm:        %q", evalMsg, vmMsg)
			}
		})
	}
}
