package repl

import (
	"os"
	"path/filepath"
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
		// The #2542 review probes, which must agree with the CLI.
		{"review v06: pattern-bound callee", leak + "func pick(o: Option[(int -> int ! {IO}, int) -> int ! {IO}]) -> int ! {IO} = match o { Some(ff) => ff(leak, 1), None => 0 }\nexport func main() -> int ! {IO} = pick(Some(apply))\n", "Missing effects: Env"},
		{"review s01: value at a wider type", leak + "func callWith(f: (int -> int ! {IO, Env}, int) -> int ! {IO}, x: int) -> int ! {IO} = f(leak, x)\nexport func main() -> int ! {IO} = callWith(apply, 1)\n", "Missing effects: Env"},
		{"review t04: stored in an annotated record", leak + "type Ports = { run: (int -> int ! {IO, Env}, int) -> int ! {IO} }\nexport func main() -> int ! {IO} { let p: Ports = { run: apply }; p.run(leak, 1) }\n", "Missing effects: Env"},
		{"review t11: stored in a returned record", leak + "func mkPorts() -> { run: (int -> int ! {IO, Env}, int) -> int ! {IO} } = { run: apply }\nexport func main() -> int ! {IO} = mkPorts().run(leak, 1)\n", "Missing effects: Env"},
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

// #2546 through the registry: an importer meets the same open contract as the
// CLI (a declared extra is accepted, an undeclared one is charged).
func TestRegistryImportedContractHandOff(t *testing.T) {
	const lib = "module x/lib\nimport std/io (println)\nimport std/env (getEnvOr)\n" +
		"export func leak(x: int) -> int ! {IO, Env} { println(getEnvOr(\"HOME\", \"unset\")); x }\n" +
		"export func apply(g: int -> int ! {IO}, x: int) -> int ! {IO} { g(x) }\n"
	for _, c := range []struct{ name, main, want string }{
		{"declared", "export func main() -> int ! {IO, Env} = apply(leak, 1)\n", ""},
		{"undeclared", "export func main() -> int ! {IO} = apply(leak, 1)\n", "Missing effects: Env"},
	} {
		t.Run(c.name, func(t *testing.T) {
			reg := NewModuleRegistry()
			for _, m := range []string{"std/option", "std/result", "std/io", "std/env"} {
				loadStdModule(t, reg, m)
			}
			if _, err := reg.LoadModule("x/lib", lib); err != nil {
				t.Fatalf("lib: %v", err)
			}
			_, err := reg.LoadModule("x/main", "module x/main\nimport x/lib (leak, apply)\n"+c.main)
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

// The #2542 round-2 review probes (internal/pipeline/testdata/contract_handoff,
// a contract in a callback's RESULT and siblings) through the registry: each
// is rejected with the same message as on the CLI
// (TestContractHandOffReviewProbes).
func TestRegistryContractHandOffReviewProbes(t *testing.T) {
	paths, err := filepath.Glob(filepath.Join("..", "pipeline", "testdata", "contract_handoff", "*.ail"))
	if err != nil || len(paths) == 0 {
		t.Fatalf("no probes: %v", err)
	}
	for _, p := range paths {
		t.Run(filepath.Base(p), func(t *testing.T) {
			src, err := os.ReadFile(p)
			if err != nil {
				t.Fatal(err)
			}
			// A Windows checkout (`* text=auto`) has CRLF: parse line-ending agnostic.
			text := strings.ReplaceAll(string(src), "\r\n", "\n")
			lines := strings.SplitN(text, "\n", 3)
			want, _ := strings.CutPrefix(lines[1], "-- want: ")
			_, msg, _ := strings.Cut(want, " | ")
			if len(lines) > 2 && strings.Contains(lines[2], "registry: skip") {
				t.Skip(strings.TrimPrefix(lines[2], "-- "))
			}
			reg := NewModuleRegistry()
			for _, m := range []string{"std/option", "std/result", "std/io", "std/env", "std/list"} {
				loadStdModule(t, reg, m)
			}
			_, err = reg.LoadModule(strings.TrimPrefix(lines[0], "module "), text)
			if want == "accept" {
				if err != nil {
					t.Fatalf("must load: %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), msg) {
				t.Fatalf("want an error containing %q, got %v", msg, err)
			}
		})
	}
}
