package repl

import (
	"fmt"
	"strings"
	"testing"
)

// #1485 and #2372 on the REPL/WASM module registry (module_registry_load.go):
// a module it loads is rejected for an unknown type name, a top-level
// let…in beside functions or imports (MOD017, before any export is bound) or
// a violated module-level/letrec annotation exactly as the CLI pipeline
// rejects it (internal/pipeline/unbound_type_test.go), and every legitimate
// type name still loads.
func TestModuleRegistry_UnboundTypeAndTopLevelChecks(t *testing.T) {
	const lib = "module u/lib\nexport type Row = {a: int, b: float}\nexport pure func mk(a: int) -> Row = {a: a, b: 1.0}\n"
	cases := []struct {
		name, src string
		reject    []string // nil: must load
	}{
		{"1485 parameter", "module u/main\nexport pure func f(r: Nope) -> float = 1.0\n",
			[]string{"TC_UNBOUND_TYPE_001", "unknown type 'Nope'"}},
		{"1485 record field", "module u/main\ntype R = {x: Nope}\nexport pure func main() -> int = 1\n",
			[]string{"TC_UNBOUND_TYPE_001"}},
		{"1485 ADT field", "module u/main\ntype T = MkT(Nope)\nexport pure func main() -> int = 1\n",
			[]string{"TC_UNBOUND_TYPE_001"}},
		{"1485 let annotation", "module u/main\nexport pure func main() -> int {\n  let x: Nope = 1;\n  2\n}\n",
			[]string{"TC_UNBOUND_TYPE_001"}},
		{"1485 typo suggests", "module u/main\nimport u/lib (Row)\nexport pure func f(r: Rows) -> float = 1.0\n",
			[]string{"TC_UNBOUND_TYPE_001", "`Row`"}},
		{"2372 top-level let…in with an import", "module u/main\nimport u/lib (mk)\n\nlet add = \\x y. x + y in let result = add(1)(2) in result\n",
			[]string{"MOD017", "`let add = … in …`"}},
		{"2372 top-level let…in named like a func", "module u/main\nfunc secret() -> string = \"real\"\n" +
			"export pure func main() -> string = secret()\nlet secret = \\u. \"evil\" in 0\n",
			[]string{"MOD017", "`let secret = … in …`"}},
		{"2548 a top-level block that binds a func's name", "module u/main\nfunc secret() -> string = \"real\"\n" +
			"export pure func main() -> string = secret()\n{ let secret = \\u. \"evil\"; 0 }\n",
			[]string{"MOD017", "`{ … }`", "func secret"}},
		{"2548 a bare call beside funcs", "module u/main\npure func add(a: int, b: int) -> int = a + b\n" +
			"export pure func main() -> int = 1\nadd(1, 2)\n", []string{"MOD017"}},
		{"2548 a types-only module with a let…in", "module u/main\ntype T = A | B\nlet f = \\x. x in f(A)\n",
			[]string{"MOD017", "type T"}},
		{"2372 top-level letrec…in beside a func", "module u/main\nexport pure func main() -> int = 1\n" +
			"letrec f = \\n. if n == 0 then 0 else f(n - 1) in f(3)\n", []string{"MOD017"}},
		{"2372 module-level let annotation", "module u/main\nimport u/lib (mk)\nlet x: int = \"s\"\nexport pure func main() -> int = 1\n",
			[]string{"let annotation x"}},
		{"2372 let annotation in a body", "module u/main\nexport pure func main() -> int {\n  let xs: [string] = [42];\n  1\n}\n",
			[]string{"expected string, got int literal"}},
		{"2372 letrec annotation", "module u/main\nexport pure func main() -> int {\n  letrec f: (int) -> string = \\n. if n == 0 then 0 else f(n - 1);\n  1\n}\n",
			[]string{"expected string, got int literal"}},
		{"ok: imported, renamed, step-5, later, builtin and variables",
			"module u/main\nimport u/lib (Row as R, mk)\n" +
				"export pure func f(r: R) -> float = r.b\n" +
				"export pure func g(r: Row) -> float = r.b\n" +
				"export pure func h[T](x: T, o: Option[int], m: Map[string, int], d: Dims) -> T = x\n" +
				"export pure func main() -> float = f(mk(1)) + g(mk(2))\n" +
				"type Dims = {w: int}\n", nil},
		{"ok: correct annotations", "module u/main\nimport u/lib (mk)\nlet x: int = 3\n" +
			"export pure func main() -> int {\n  letrec f: (int) -> int = \\n. if n == 0 then 0 else f(n - 1);\n  f(x)\n}\n", nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			reg := NewModuleRegistry()
			if _, err := reg.LoadModule("u/lib", lib); err != nil {
				t.Fatalf("load u/lib: %v", err)
			}
			_, err := reg.LoadModule("u/main", c.src)
			if c.reject == nil {
				if err != nil {
					t.Fatalf("must load: %v", err)
				}
				return
			}
			if err == nil {
				t.Fatal("the registry loaded a module the CLI rejects")
			}
			if _, ok := reg.GetModule("u/main"); ok {
				t.Fatal("a rejected module was registered")
			}
			for _, want := range c.reject {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("error must contain %q:\n%v", want, err)
				}
			}
		})
	}
}

// MOD018 in the registry (#2548 review): a loaded script — a module whose top
// level evaluates an expression — exports only its module bindings (never a
// name a `let … in` or a block binds, whose Core value is the expression's
// result), and no module may import it.
func TestModuleRegistry_ScriptsAreNotImportable(t *testing.T) {
	reg := NewModuleRegistry()
	exps, err := reg.LoadModule("u/scr", "type T = A | B\nlet k = 5\nlet one = \\u. 42 in 0\n{ let k = 99; 0 }\n")
	if err != nil {
		t.Fatalf("a script must load: %v", err)
	}
	if len(exps) != 1 || exps[0] != "k" {
		t.Fatalf("a script exports its module bindings only, want [k], got %v", exps)
	}
	exp, err := reg.GetExport("u/scr", "k")
	if err != nil || fmt.Sprint(exp.Value) != "5" {
		t.Fatalf("k must be the module binding's 5, not a block's result: %v %v", exp, err)
	}
	for _, src := range []string{
		"module u/main\nimport u/scr (k)\nexport pure func f() -> int = k\n",
		"module u/main\nimport u/scr as S\nexport pure func f() -> int = 1\n",
	} {
		_, err := reg.LoadModule("u/main", src)
		if err == nil || !strings.Contains(err.Error(), "MOD018") || !strings.Contains(err.Error(), "is a script") {
			t.Fatalf("importing a script must be MOD018, got %v\n%s", err, src)
		}
		if _, ok := reg.GetModule("u/main"); ok {
			t.Fatal("a module importing a script was registered")
		}
	}
	// A header-less file of lets only is not a script: it stays importable.
	if _, err := reg.LoadModule("u/lets", "let k = 5\nlet f = \\x. x + k\n"); err != nil {
		t.Fatalf("load u/lets: %v", err)
	}
	if _, err := reg.LoadModule("u/ok", "module u/ok\nimport u/lets (k)\nexport pure func f() -> int = k\n"); err != nil {
		t.Fatalf("a file of lets only must stay importable: %v", err)
	}
}
