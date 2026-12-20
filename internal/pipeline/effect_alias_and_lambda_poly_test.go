package pipeline

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/effects"
	"github.com/sunholo-data/ailang/internal/eval"
	ailruntime "github.com/sunholo-data/ailang/internal/runtime"
)

// #2521: calling an `! {e}` callback parameter through a let/letrec alias (or
// through an `if` selecting between a local pure lambda and the callback) in a
// `pure` body must be rejected just like a direct call `g(x)`. Pure functions
// that merely construct or return an effectful closure without invoking it
// (D3 of M-EFFECT-CALLBACK-TAIL-OWNERSHIP) must continue to pass.
func TestIssue2521_PureBodyRejectsCallbackAliases(t *testing.T) {
	t.Setenv("AILANG_NO_CACHE", "1")

	rejected := map[string]string{
		"let_alias":           "export pure func f[e](g: (int) -> int ! {e}, x: int) -> int { let h = g; h(x) }",
		"letrec_alias":        "export pure func f[e](g: (int) -> int ! {e}, x: int) -> int { letrec h = g in h(x) }",
		"annotated_let_alias": "export pure func f[e](g: (int) -> int ! {e}, x: int) -> int { let h: (int) -> int = g; h(x) }",
		"if_with_local_lam":   "export pure func f[e](g: (int) -> int ! {e}, x: int) -> int { let h = \\y. y; let k = if true then h else g; k(x) }",
	}
	for name, decl := range rejected {
		t.Run("reject_"+name, func(t *testing.T) {
			err := checkModuleSource(t, "m2521", "module m2521\n"+decl+"\n")
			if err == nil || !strings.Contains(err.Error(), "Unresolved effect tail: e") {
				t.Fatalf("want Unresolved effect tail: e, got: %v", err)
			}
		})
	}

	accepted := map[string]string{
		"declared_let_alias":           "export func f[e](g: (int) -> int ! {e}, x: int) -> int ! {e} { let h = g; h(x) }",
		"declared_letrec_alias":        "export func f[e](g: (int) -> int ! {e}, x: int) -> int ! {e} { letrec h = g in h(x) }",
		"declared_annotated_let_alias": "export func f[e](g: (int) -> int ! {e}, x: int) -> int ! {e} { let h: (int) -> int = g; h(x) }",
		"declared_if_with_local_lam":   "export func f[e](g: (int) -> int ! {e}, x: int) -> int ! {e} { let h = \\y. y; let k = if true then h else g; k(x) }",
		// D3: returning/constructing a closure over an alias without invoking it stays allowed.
		"pure_returns_closure_over_alias": "export pure func outer[e](cb: int -> () ! {e}) -> (int -> () ! {e}) { let h = cb; \\n. h(n) }",
	}
	for name, decl := range accepted {
		t.Run("accept_"+name, func(t *testing.T) {
			if err := checkModuleSource(t, "m2521", "module m2521\n"+decl+"\n"); err != nil {
				t.Fatalf("must check clean, got: %v", err)
			}
		})
	}
}

// #2404: a local unannotated let-bound pure lambda stays effect-polymorphic
// (`∀a ε. a -{ε}-> a`) so each use instantiates independently and unifies with
// effectful lambdas in `if` branches and list literals.
func TestIssue2404_LocalLetLambdaEffectPolymorphic(t *testing.T) {
	t.Setenv("AILANG_NO_CACHE", "1")

	t.Run("check_accept", func(t *testing.T) {
		cases := map[string]string{
			"if_branch": `module m8
import std/io (println)
func p(t: string, v: int) -> int ! {IO} { println(t); v }
func ap(f: (int) -> int, x: int) -> int ! {IO} = f(x)
export func main() -> () ! {IO} {
  let h = \x. x;
  let g = if true then h else (\y. p("t", y));
  println(show(ap(g, 3)))
}
`,
			"list_element": `module m8
import std/io (println)
func p(t: string, v: int) -> int ! {IO} { println(t); v }
func ap(f: (int) -> int, x: int) -> int ! {IO} = f(x)
export func main() -> () ! {IO} {
  let h = \x. x;
  let fs = [h, \y. p("t", y)];
  match fs { [] => (), f :: _ => println(show(ap(f, 3))) }
}
`,
			"reused_pure_and_effectful": `module m8
import std/io (println)
func p(t: string, v: int) -> int ! {IO} { println(t); v }
func ap(f: (int) -> int, x: int) -> int ! {IO} = f(x)
export func main() -> () ! {IO} {
  let h = \x. x;
  let a = h(5);
  let g = if true then h else (\y. p("t", y));
  println(show(ap(g, a)))
}
`,
			"direct_call": `module m8
export pure func main() -> int {
  let h = \x. x;
  h(42)
}
`,
			"if_both_h": `module m8
export pure func main() -> int {
  let h = \x. x;
  let g = if true then h else h;
  g(42)
}
`,
		}
		for name, src := range cases {
			t.Run(name, func(t *testing.T) {
				if err := checkModuleSource(t, "m8", src); err != nil {
					t.Fatalf("must check clean, got: %v", err)
				}
			})
		}
	})

	t.Run("run_if_and_list", func(t *testing.T) {
		for name, src := range map[string]string{
			"if_branch": `module m8
import std/io (println)
func p(t: string, v: int) -> int ! {IO} { println(t); v }
func ap(f: (int) -> int, x: int) -> int ! {IO} = f(x)
export func main() -> int ! {IO} {
  let h = \x. x;
  let g = if true then h else (\y. p("t", y));
  ap(g, 3)
}
`,
			"list_element": `module m8
import std/io (println)
func p(t: string, v: int) -> int ! {IO} { println(t); v }
func ap(f: (int) -> int, x: int) -> int ! {IO} = f(x)
export func main() -> int ! {IO} {
  let h = \x. x;
  let fs = [h, \y. p("t", y)];
  match fs { [] => 0, f :: _ => ap(f, 3) }
}
`,
		} {
			t.Run(name, func(t *testing.T) {
				file := filepath.Join(t.TempDir(), "m8.ail")
				if err := os.WriteFile(file, []byte(src), 0644); err != nil {
					t.Fatalf("write temp module: %v", err)
				}
				res, err := Run(Config{Mode: ModeCheck, RelaxModules: true, NoCache: true}, Source{Filename: file, Code: src})
				if err != nil || len(res.Errors) > 0 {
					t.Fatalf("compile failed: err=%v res=%+v", err, res.Errors)
				}
				rt := ailruntime.NewModuleRuntime(".")
				effCtx := effects.NewEffContext(nil)
				effCtx.Grant(effects.NewCapability("IO"))
				rt.GetEvaluator().SetEffContext(effCtx)
				entryMod := ""
				for moduleID, loaded := range res.Modules {
					rt.PreloadModule(moduleID, loaded)
					if loaded.File != nil && loaded.File.Module != nil && loaded.File.Module.Path == "m8" {
						entryMod = moduleID
					}
				}
				if entryMod == "" {
					t.Fatalf("m8 module missing from result.Modules")
				}
				inst, err := rt.LoadAndEvaluate(entryMod)
				if err != nil {
					t.Fatalf("load runtime entry: %v", err)
				}
				val, err := ailruntime.CallEntrypoint(rt, inst, "main", []eval.Value{})
				if err != nil {
					t.Fatalf("call main failed: %v", err)
				}
				if got := val.String(); got != "3" {
					t.Fatalf("main() = %q, want %q", got, "3")
				}
			})
		}
	})

	t.Run("soundness_guards", func(t *testing.T) {
		guards := []struct {
			name, src, want string
		}{
			{
				name: "explicit_pure_still_closed",
				src: `module m8
import std/io (println)
func p(t: string, v: int) -> int ! {IO} { println(t); v }
export func main() -> () ! {IO} {
  let h = func(x: int) -> int ! {} { x };
  let _g = if true then h else (\y. p("t", y));
  ()
}
`,
				want: "closed row {} does not permit",
			},
			{
				name: "list_io_callback_rejected_in_pure",
				src: `module m8
import std/io (println)
func noisy(y: int) -> int ! {IO} { println("leak"); y }
export func main() -> int {
  let ap = \gs. match gs { [] => 0, g :: rest => g(41) };
  ap([noisy])
}
`,
				want: "Missing effects: IO",
			},
			{
				name: "list_e_literal_performing_io_rejected",
				src: `module m8
import std/io (println)
export func main() -> int {
  let ap = \gs. match gs { [] => 0, g :: rest => g(41) };
  ap([func(x: int) -> int ! {e} { println("leak"); x + 1 }])
}
`,
				want: "Missing effects: IO",
			},
		}
		for _, g := range guards {
			t.Run(g.name, func(t *testing.T) {
				err := checkModuleSource(t, "m8", g.src)
				if err == nil || !strings.Contains(err.Error(), g.want) {
					t.Fatalf("want error containing %q, got: %v", g.want, err)
				}
			})
		}
	})
}
