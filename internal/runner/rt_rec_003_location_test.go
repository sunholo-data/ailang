package runner

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestRTREC003NamesFunctionAndCaller verifies #2991 on both the bytecode VM and
// the tree-walking evaluator: RT_REC_003 names the recursing function with its
// source location and the first caller outside the recursion, and both engines
// emit the exact same message.
func TestRTREC003NamesFunctionAndCaller(t *testing.T) {
	cases := []struct {
		name        string
		modules     []string
		entry       string
		wantSubstrs []string
		forbid      []string
	}{
		{
			name: "direct recursion (#2991 repro)",
			modules: []string{`module deep
import std/io (println)
pure func count(n: int) -> int = if n == 0 then 0 else 1 + count(n - 1)
pure func helper(n: int) -> int = count(n) + 1
export func main() -> () ! {IO} = println(show(helper(2000)))
`},
			entry: "main",
			wantSubstrs: []string{
				"RT_REC_003: max recursion depth 200 exceeded",
				"in deep.count (deep.ail:3)",
				"called from deep.helper (deep.ail:4)",
			},
		},
		{
			name: "dependency module recursion",
			modules: []string{`module app/main
import std/io (println)
import dep/ui (safeText)
pure func render(n: int) -> int = safeText(n) + 1
export func main() -> () ! {IO} = println(show(render(2000)))
`, `module dep/ui
export pure func safeText(n: int) -> int = if n == 0 then 0 else 1 + safeText(n - 1)
`},
			entry: "main",
			wantSubstrs: []string{
				"RT_REC_003: max recursion depth 200 exceeded",
				"in dep/ui.safeText (dep/ui.ail:2)",
				"called from app/main.render (app/main.ail:4)",
			},
		},
		{
			name: "mutual recursion names caller outside cycle",
			modules: []string{`module mutual
import std/io (println)
pure func evenD(n: int) -> int = if n == 0 then 0 else 1 + oddD(n - 1)
pure func oddD(n: int) -> int = if n == 0 then 0 else 1 + evenD(n - 1)
pure func entryHelper(n: int) -> int = evenD(n) + 1
export func main() -> () ! {IO} = println(show(entryHelper(2000)))
`},
			entry: "main",
			wantSubstrs: []string{
				"RT_REC_003: max recursion depth 200 exceeded",
				"called from mutual.entryHelper (mutual.ail:5)",
			},
		},
		{
			name: "self-recursive entrypoint omits caller",
			modules: []string{`module selfrec
export func main(n: int) -> int = if n == 0 then 0 else 1 + main(n - 1)
`},
			entry: "main",
			wantSubstrs: []string{
				"RT_REC_003: max recursion depth 200 exceeded",
				"in selfrec.main (selfrec.ail:2).",
			},
			forbid: []string{"called from"},
		},
		{
			name: "local letrec recursion names local and enclosing caller",
			modules: []string{`module localrec
import std/io (println)
pure func wrapper(n: int) -> int =
  letrec go = \k. if k == 0 then 0 else 1 + go(k - 1) in go(n) + 1
export func main() -> () ! {IO} = println(show(wrapper(2000)))
`},
			entry: "main",
			wantSubstrs: []string{
				"RT_REC_003: max recursion depth 200 exceeded",
				"in go (localrec.ail:4)",
				"called from localrec.wrapper (localrec.ail:3)",
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Chdir(t.TempDir())
			first := ""
			for _, src := range tc.modules {
				modPath := strings.Fields(src)[1] + ".ail"
				if err := os.MkdirAll(filepath.Dir(modPath), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(modPath, []byte(src), 0o600); err != nil {
					t.Fatal(err)
				}
				if first == "" {
					first = modPath
				}
			}

			argsJSON := "null"
			if tc.name == "self-recursive entrypoint omits caller" {
				argsJSON = "2000"
			}
			baseOpts := Options{
				Filename:          first,
				Entry:             tc.entry,
				Caps:              "IO",
				ArgsJSON:          argsJSON,
				Quiet:             true,
				MaxRecursionDepth: 200,
			}

			vmRun := runWithDefault(t, true, baseOpts)
			evalOpts := baseOpts
			evalOpts.Evaluator = true
			evalRun := runWithDefault(t, true, evalOpts)

			for engine, r := range map[string]engineRun{"VM": vmRun, "evaluator": evalRun} {
				if r.code != 1 {
					t.Fatalf("%s: exit code = %d, want 1 (stderr=%q)", engine, r.code, r.errOut)
				}
				for _, want := range tc.wantSubstrs {
					if !strings.Contains(r.errOut, want) {
						t.Errorf("%s: stderr %q does not contain %q", engine, r.errOut, want)
					}
				}
				for _, bad := range tc.forbid {
					if strings.Contains(r.errOut, bad) {
						t.Errorf("%s: stderr %q should not contain %q", engine, r.errOut, bad)
					}
				}
			}
			if vmRun.errOut != evalRun.errOut {
				t.Errorf("engine mismatch:\nVM:        %q\nevaluator: %q", vmRun.errOut, evalRun.errOut)
			}
		})
	}
}
