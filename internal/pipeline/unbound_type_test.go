package pipeline

import (
	"path/filepath"
	"strings"
	"testing"
)

// #1485: a name in type position that no declaration, import or built-in
// denotes is TC_UNBOUND_TYPE_001. It used to become an opaque type of the
// module that unified with nothing, so the program checked clean and the
// failure surfaced far away. Every place a type is written is covered, and
// every way a name legitimately resolves still checks.
//
// #2372: a program whose top level is an expression (`let … in …`) is type
// checked whatever else the file holds; an import used to route it through
// the declaration path, which bound the let's name and dropped its body
// unchecked. Module-level and letrec annotations constrain their bindings.
//
// Each row runs cold and warm (dependencies served from the compile cache).

const (
	// u/lib exports a record type, an ADT and a function over them.
	ubLib = "module u/lib\n" +
		"export type Row = {a: int, b: float}\n" +
		"export type Shape = Sq(int) | Circ(float)\n" +
		"export pure func mk(a: int) -> Row = {a: a, b: 1.0}\n"
	// u/prime compiles u/lib into the cache for the warm runs.
	ubPrime = "module u/prime\nimport u/lib (mk)\nexport pure func main() -> int = 1\n"
)

func unboundTypeCases() []tnCase {
	with := func(main string) map[string]string {
		return map[string]string{"u/lib.ail": ubLib, "u/prime.ail": ubPrime, "u/main.ail": main}
	}
	c := func(name string, files map[string]string, reject ...string) tnCase {
		return tnCase{name: name, files: files, reject: reject}
	}
	unknown := func(name string) []string {
		return []string{"TC_UNBOUND_TYPE_001", "unknown type '" + name + "'"}
	}
	return []tnCase{
		// ---- #1485: an unknown type name is an error, wherever it is written ----
		c("1485 repro: parameter type", with(
			"module u/main\nexport pure func f(r: Nope) -> float = 1.0\n"), unknown("Nope")...),
		c("1485: return type", with(
			"module u/main\nexport pure func f(x: int) -> Nope = x\n"), unknown("Nope")...),
		c("1485: type constructor applied to arguments", with(
			"module u/main\nexport pure func f(x: Nope[int]) -> int = 1\n"), unknown("Nope")...),
		c("1485: nested in a list, tuple and function type", with(
			"module u/main\nexport pure func f(g: ([Nope], int) -> (int, Nope)) -> int = 1\n"), unknown("Nope")...),
		c("1485: type alias body", with(
			"module u/main\ntype A = Nope\nexport pure func f(x: A) -> int = 1\n"), unknown("Nope")...),
		c("1485: ADT constructor field", with(
			"module u/main\ntype T = MkT(Nope) | Other\nexport pure func main() -> int = 1\n"), unknown("Nope")...),
		c("1485: record field", with(
			"module u/main\ntype R = {x: int, y: Nope}\nexport pure func main() -> int = 1\n"), unknown("Nope")...),
		c("1485: let annotation in a body", with(
			"module u/main\nexport pure func main() -> int {\n  let x: Nope = 1;\n  2\n}\n"), unknown("Nope")...),
		c("1485: function literal parameter", with(
			"module u/main\nexport pure func main() -> int {\n  let f = func(x: Nope) -> int { 1 };\n  2\n}\n"), unknown("Nope")...),
		c("1485: module-level let annotation", with(
			"module u/main\nlet x: Nope = 1\nexport pure func main() -> int = 2\n"), unknown("Nope")...),
		c("1485: letrec annotation", with(
			"module u/main\nexport pure func main() -> int {\n  letrec f: (int) -> Nope = \\n. n;\n  2\n}\n"), unknown("Nope")...),
		c("1485: a typo suggests the type in scope", with(
			"module u/main\nimport u/lib (Row)\nexport pure func f(r: Rows) -> float = r.b\n"),
			append(unknown("Rows"), "did you mean the type `Row`?")...),
		c("1485: a typo of a built-in suggests it", with(
			"module u/main\nexport pure func f(x: Optoin[int]) -> int = 1\n"),
			append(unknown("Optoin"), "did you mean the type `Option`?")...),
		c("1485: after a renamed import, a misspelt name is still unknown", with(
			"module u/main\nimport u/lib (Row as R)\nexport pure func f(r: Rw) -> float = 1.0\n"), unknown("Rw")...),
		c("1485: an unknown name in a file without imports", map[string]string{
			"u/prime.ail": "module u/prime\nexport pure func main() -> int = 1\n",
			"u/main.ail":  "module u/main\nexport pure func f(r: Nope) -> float = 1.0\n"}, unknown("Nope")...),

		// ---- #1485: every legitimate resolution still checks ----
		c("1485 ok: builtin, prelude and structural types", with(
			"module u/main\nexport pure func f(m: Map[string, int], a: Array[int], o: Option[int], "+
				"r: Result[int, string], s: String, i: Int, b: Bool, u: Unit, l: List[int], j: Json) -> int = 0\n")),
		c("1485 ok: type variables, bracketed and implicit", with(
			"module u/main\nexport pure func ident[T](x: T) -> T = x\n"+
				"export pure func first(xs: [a], d: a) -> a = match xs { [] => d, [h, ..._] => h }\n")),
		c("1485 ok: a type declared later in the file", with(
			"module u/main\nexport pure func area(s: Sh) -> int = match s { Box(d) => d.w * d.h }\n"+
				"export pure func main() -> int = area(Box({w: 1, h: 2}))\n"+
				"type Sh = Box(Dims)\ntype Dims = {w: int, h: int}\n")),
		c("1485 ok: recursive and parametric types", with(
			"module u/main\ntype Tree = Leaf | Node(Tree, int, Tree)\ntype Bx[a] = Bx(a)\n"+
				"export pure func size(t: Tree) -> int = match t { Leaf => 0, Node(l, _, r) => size(l) + 1 + size(r) }\n"+
				"export pure func un(b: Bx[int]) -> int = match b { Bx(n) => n }\n")),
		c("1485 ok: imported by name", with(
			"module u/main\nimport u/lib (Row, mk)\nexport pure func f(r: Row) -> float = r.b\n"+
				"export pure func main() -> float = f(mk(1))\n")),
		c("1485 ok: renamed import", with(
			"module u/main\nimport u/lib (Row as R, mk)\nexport pure func f(r: R) -> float = r.b\n"+
				"export pure func main() -> float = f(mk(1))\n")),
		c("1485 ok: exported by an imported module (any import form)", with(
			"module u/main\nimport u/lib (mk)\nexport pure func f(r: Row, s: Shape) -> float = r.b\n")),
		c("1485 ok: qualified through a module alias", with(
			"module u/main\nimport u/lib as L\nexport pure func f(r: L.Row) -> float = r.b\n")),

		// ---- #2372: a top-level expression is checked, with or without imports ----
		c("2372 repro: top-level let…in with an import", with(
			"module u/main\nimport u/lib (mk)\n\nlet add = \\x y. x + y in let result = add(1)(2) in result\n"),
			"TC_ARITY_001"),
		c("2372: top-level let…in beside a func", with(
			"module u/main\nimport u/lib (mk)\nexport pure func one() -> int = 1\n\nlet add = \\x y. x + y in add(1)(2)\n"),
			"TC_ARITY_001"),
		c("2372: top-level let…in without imports", with(
			"module u/main\n\nlet add = \\x y. x + y in let result = add(1)(2) in result\n"),
			"TC_ARITY_001"),
		c("2372: module-level let annotation, with an import", with(
			"module u/main\nimport u/lib (mk)\nlet x: int = \"s\"\n"), "let annotation x"),
		c("2372: module-level let annotation, without imports", with(
			"module u/main\nlet x: int = \"s\"\n"), "let annotation x"),
		c("2372: module-level let annotation beside a func", with(
			"module u/main\nlet x: int = \"s\"\nexport pure func main() -> int = 1\n"), "let annotation x"),
		c("2372: letrec annotation in a body", with(
			"module u/main\nexport pure func main() -> int {\n  letrec f: (int) -> string = \\n. if n == 0 then 0 else f(n - 1) in 1\n}\n"),
			"Num[string]"),
		c("2372: statement letrec annotation in a block", with(
			"module u/main\nexport pure func main() -> int {\n  letrec f: (int) -> string = \\n. if n == 0 then 0 else f(n - 1);\n  1\n}\n"),
			"Num[string]"),
		c("2372: module-level letrec annotation", with(
			"module u/main\nletrec f: (int) -> string = \\n. if n == 0 then 0 else f(n - 1)\nexport pure func main() -> int = 1\n"),
			"Num[string]"),
		c("2372 ok: top-level let…in with an import", with(
			"module u/main\nimport u/lib (mk)\n\nlet add = \\x y. x + y in let result = add(1, 2) in result\n")),
		c("2372 ok: correct module-level and letrec annotations", with(
			"module u/main\nimport u/lib (mk)\nlet x: int = 3\nlet xs: [string] = [\"a\"]\n"+
				"letrec g: (int) -> int = \\n. if n == 0 then 0 else g(n - 1)\n"+
				"export pure func main() -> int {\n  letrec f: (int) -> int = \\n. if n == 0 then 0 else f(n - 1);\n  f(x) + g(1)\n}\n")),
	}
}

func TestUnboundType_Cold(t *testing.T) {
	for _, c := range unboundTypeCases() {
		t.Run(c.name, func(t *testing.T) {
			root := t.TempDir()
			t.Chdir(root)
			writeNominalFiles(t, root, c.files)
			res, err := Run(Config{Mode: ModeCheck, NoCache: true}, Source{Filename: "u/main.ail"})
			assertTypeNameVerdict(t, c, res, err)
		})
	}
}

func TestUnboundType_Warm(t *testing.T) {
	for _, c := range unboundTypeCases() {
		t.Run(c.name, func(t *testing.T) {
			root := t.TempDir()
			t.Chdir(root)
			t.Setenv("AILANG_CACHE_DIR", filepath.Join(root, "cache"))
			writeNominalFiles(t, root, c.files)
			if _, err := Run(Config{Mode: ModeCheck}, Source{Filename: "u/prime.ail"}); err != nil {
				t.Fatalf("prime compile: %v", err)
			}
			var (
				res Result
				err error
			)
			out := capturePipelineStderr(func() {
				res, err = Run(Config{Mode: ModeCheck, DebugCompile: true}, Source{Filename: "u/main.ail"})
			})
			assertTypeNameVerdict(t, c, res, err)
			if _, ok := c.files["u/lib.ail"]; ok && strings.Contains(c.files["u/main.ail"], "import u/lib") &&
				!strings.Contains(out, "[CACHE] u/lib: SKIP") {
				t.Errorf("warm run did not serve u/lib from the cache; the verdict was not measured warm")
			}
		})
	}
}
