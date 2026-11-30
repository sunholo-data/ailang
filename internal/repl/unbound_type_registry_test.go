package repl

import (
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
			[]string{"Num[string]"}},
		{"2372 letrec annotation", "module u/main\nexport pure func main() -> int {\n  letrec f: (int) -> string = \\n. if n == 0 then 0 else f(n - 1);\n  1\n}\n",
			[]string{"Num[string]"}},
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
