package repl

import (
	"strings"
	"testing"
)

// #2525/#2295/#2325 through the REPL/WASM module registry (the CLI cases are
// in internal/pipeline/contract_handoff_test.go): a concrete callback
// contract's compatibility tail is charged to whoever supplies the argument,
// handing the parameter on costs its binder only the contract's labels, and a
// literal's open `! {e}` bounds the labels its body performs.
func TestRegistryContractHandOff(t *testing.T) {
	const leak = "import std/io (println)\nimport std/env (getEnvOr)\n" +
		"func leak(x: int) -> int ! {IO, Env} { println(getEnvOr(\"HOME\", \"unset\")); x }\n" +
		"func apply(g: int -> int ! {IO}, x: int) -> int ! {IO} { g(x) }\n"
	for _, c := range []struct{ name, src, want string }{
		{"named function charged to the caller (#2525)", leak + "export func main() -> int ! {IO} { apply(leak, 1) }\n", "Missing effects: Env"},
		{"named function declared by the caller", leak + "export func main() -> int ! {IO, Env} { apply(leak, 1) }\n", ""},
		{"hand-off to an effect-polymorphic callee (#2295)", "import std/io (println)\n" +
			"func poly(n: int, cb: int -> () ! {e}) -> int ! {e} { cb(n); n }\n" +
			"func step(n: int, cb: int -> () ! {IO}) -> int ! {IO} { poly(n, cb) }\n" +
			"export func main() -> int ! {IO} = step(1, \\x. println(show(x)))\n", ""},
		{"literal's open annotation bounds its labels (#2325)", "import std/io (println)\n" +
			"export func main() -> () ! {IO} {\n  let f = func(g: int -> () ! {e}) -> () ! {e} { println(\"direct\"); g(1) };\n  f(\\n. ())\n}\n", "Missing effects: IO"},
		{"literal's open annotation covering its labels", "import std/io (println)\n" +
			"export func main() -> () ! {IO} {\n  let f = func(g: int -> () ! {e}) -> () ! {IO, e} { println(\"direct\"); g(1) };\n  f(\\n. ())\n}\n", ""},
		// The registry ignored a literal's `! {}` too (#2521's notes): it
		// never received the elaborator's effect annotations.
		{"literal's closed annotation", "import std/io (println)\n" +
			"func apply(f: int -> bool, x: int) -> bool ! {IO} = f(x)\n" +
			"export func main() -> bool ! {IO} = apply(func(y: int) -> bool ! {} { println(\"x\"); y > 0 }, 1)\n", "annotation"},
	} {
		t.Run(c.name, func(t *testing.T) {
			reg := NewModuleRegistry()
			for _, m := range []string{"std/option", "std/result", "std/io", "std/env"} {
				loadStdModule(t, reg, m)
			}
			_, err := reg.LoadModule("m/main", "module m/main\n"+c.src)
			if c.want == "" {
				if err != nil {
					t.Fatalf("must load: %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("want an error containing %q, got %v", c.want, err)
			}
		})
	}
}
