package runner

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRecursionLimitNamesFunctionAndCaller(t *testing.T) {
	assertBothEngines := func(t *testing.T, baseOpts Options, wantSubstr string, forbidCaller bool) {
		t.Helper()
		if baseOpts.ArgsJSON == "" {
			baseOpts.ArgsJSON = "null"
		}
		evalOpts := baseOpts
		evalOpts.Evaluator = true
		vmOpts := baseOpts
		vmOpts.BytecodeMode = true
		vmOpts.StrictBytecode = true

		evalRes := runWithDefault(t, false, evalOpts)
		vmRes := runWithDefault(t, false, vmOpts)

		for _, tc := range []struct {
			engine string
			code   int
			errOut string
		}{
			{EngineEvaluator, evalRes.code, evalRes.errOut},
			{EngineVM, vmRes.code, vmRes.errOut},
		} {
			if tc.code != 1 {
				t.Fatalf("%s: exit = %d, want 1 (stderr: %s)", tc.engine, tc.code, tc.errOut)
			}
			if !strings.Contains(tc.errOut, wantSubstr) {
				t.Errorf("%s: stderr = %q, want substring %q", tc.engine, tc.errOut, wantSubstr)
			}
			if forbidCaller && strings.Contains(tc.errOut, "called from") {
				t.Errorf("%s: expected no caller when entry recurses directly, got %q", tc.engine, tc.errOut)
			}
		}
		if evalRes.errOut != vmRes.errOut {
			t.Errorf("engine diagnostic mismatch:\neval: %q\nvm:   %q", evalRes.errOut, vmRes.errOut)
		}
	}

	t.Run("self_recursion_with_caller_2991", func(t *testing.T) {
		t.Chdir(t.TempDir())
		src := strings.Join([]string{
			"module deep",
			"import std/io (println)",
			"pure func count(n: int) -> int = if n == 0 then 0 else 1 + count(n - 1)",
			"pure func helper(n: int) -> int = count(n) + 1",
			"export func main() -> () ! {IO} = println(show(helper(200)))",
			"",
		}, "\n")
		if err := os.WriteFile("deep.ail", []byte(src), 0o600); err != nil {
			t.Fatal(err)
		}
		assertBothEngines(
			t,
			Options{Filename: "deep.ail", Entry: "main", Caps: "IO", Quiet: true, MaxRecursionDepth: 50},
			"RT_REC_003: max recursion depth 50 exceeded in deep.count (deep.ail:3), called from deep.helper (deep.ail:4). First check for infinite recursion",
			false,
		)
	})

	t.Run("compiled_wasm_kernel_recursion", func(t *testing.T) {
		t.Chdir(t.TempDir())
		t.Setenv("AILANG_COMPILE", "always")
		src := strings.Join([]string{
			"module deep_wasm",
			"import std/io (println)",
			"pure func count(n: int) -> int = if n == 0 then 0 else 1 + count(n - 1)",
			"pure func helper(n: int) -> int = count(n) + 1",
			"export func main() -> () ! {IO} = println(show(helper(200)))",
			"",
		}, "\n")
		if err := os.WriteFile("deep_wasm.ail", []byte(src), 0o600); err != nil {
			t.Fatal(err)
		}
		assertBothEngines(
			t,
			Options{Filename: "deep_wasm.ail", Entry: "main", Caps: "IO", Quiet: true, MaxRecursionDepth: 50},
			"RT_REC_003: max recursion depth 50 exceeded in deep_wasm.count (deep_wasm.ail:3), called from deep_wasm.helper (deep_wasm.ail:4). First check for infinite recursion",
			false,
		)
	})

	t.Run("mutual_recursion_reports_caller_outside_cycle", func(t *testing.T) {
		t.Chdir(t.TempDir())
		src := strings.Join([]string{
			"module mutual",
			"import std/io (println)",
			"pure func isEven(n: int) -> int = if n == 0 then 1 else 1 + isOdd(n - 1)",
			"pure func isOdd(n: int) -> int = if n == 0 then 0 else 1 + isEven(n - 1)",
			"pure func helper(n: int) -> int = isEven(n) + 1",
			"export func main() -> () ! {IO} = println(show(helper(200)))",
			"",
		}, "\n")
		if err := os.WriteFile("mutual.ail", []byte(src), 0o600); err != nil {
			t.Fatal(err)
		}
		assertBothEngines(
			t,
			Options{Filename: "mutual.ail", Entry: "main", Caps: "IO", Quiet: true, MaxRecursionDepth: 50},
			"RT_REC_003: max recursion depth 50 exceeded in mutual.isEven (mutual.ail:3), called from mutual.helper (mutual.ail:5). First check for infinite recursion",
			false,
		)
	})

	t.Run("local_letrec_recursion", func(t *testing.T) {
		t.Chdir(t.TempDir())
		src := strings.Join([]string{
			"module localrec",
			"import std/io (println)",
			"pure func outer(n: int) -> int = {",
			"  letrec loop = \\k. if k == 0 then 0 else 1 + loop(k - 1)",
			"  in loop(n) + 1",
			"}",
			"export func main() -> () ! {IO} = println(show(outer(200)))",
			"",
		}, "\n")
		if err := os.WriteFile("localrec.ail", []byte(src), 0o600); err != nil {
			t.Fatal(err)
		}
		assertBothEngines(
			t,
			Options{Filename: "localrec.ail", Entry: "main", Caps: "IO", Quiet: true, MaxRecursionDepth: 50},
			"RT_REC_003: max recursion depth 50 exceeded in loop (localrec.ail:4), called from localrec.outer (localrec.ail:5). First check for infinite recursion",
			false,
		)
	})

	t.Run("cross_module_dependency_recursion", func(t *testing.T) {
		t.Chdir(t.TempDir())
		if err := os.MkdirAll(filepath.Join("demo", "ui"), 0o755); err != nil {
			t.Fatal(err)
		}
		depSrc := strings.Join([]string{
			"module demo/ui/text",
			"export pure func safeText(n: int) -> int = if n == 0 then 0 else 1 + safeText(n - 1)",
			"",
		}, "\n")
		appSrc := strings.Join([]string{
			"module app",
			"import std/io (println)",
			"import demo/ui/text (safeText)",
			"pure func render(n: int) -> int = safeText(n) + 1",
			"export func main() -> () ! {IO} = println(show(render(200)))",
			"",
		}, "\n")
		uiPath := filepath.Join("demo", "ui", "text.ail")
		if err := os.WriteFile(uiPath, []byte(depSrc), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile("app.ail", []byte(appSrc), 0o600); err != nil {
			t.Fatal(err)
		}
		assertBothEngines(
			t,
			Options{Filename: "app.ail", Entry: "main", Caps: "IO", Quiet: true, MaxRecursionDepth: 50},
			"RT_REC_003: max recursion depth 50 exceeded in demo/ui/text.safeText ("+uiPath+":2), called from app.render (app.ail:4). First check for infinite recursion",
			false,
		)
	})

	t.Run("direct_entry_recursion_omits_caller", func(t *testing.T) {
		t.Chdir(t.TempDir())
		src := strings.Join([]string{
			"module direct",
			"export pure func main(n: int) -> int = if n == 0 then 0 else 1 + main(n - 1)",
			"",
		}, "\n")
		if err := os.WriteFile("direct.ail", []byte(src), 0o600); err != nil {
			t.Fatal(err)
		}
		assertBothEngines(
			t,
			Options{Filename: "direct.ail", Entry: "main", ArgsJSON: "200", Quiet: true, MaxRecursionDepth: 50},
			"RT_REC_003: max recursion depth 50 exceeded in direct.main (direct.ail:2). First check for infinite recursion",
			true,
		)
	})
}
