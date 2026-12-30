package pipeline

import (
	"errors"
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
// #2372: a top-level `let … in …` in a module with functions or imports is
// MOD017. It used to bind its name at module level and drop its body
// unchecked (the runtime also bound the name, replacing a func of the same
// name); a file of top-level expressions alone is still checked and kept.
// Module-level and letrec annotations constrain their bindings.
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
	// Scripts (MOD018 for an importer): header-less with a local type and a
	// let…in; a let then a block that rebinds it; a module-headed file of
	// expressions only. u/letsonly has lets only, so it is not a script.
	ubScript      = "type Shape = Circle(int) | Sq(int)\nlet area = \\s. match s { Circle(r) => r * r * 3, Sq(w) => w * w } in area(Circle(2))\n"
	ubScriptBlock = "type T = A | B\nlet k = 5\n{ let k = 99; 0 }\n"
	ubExprModule  = "module u/exprmod\nlet k = 5\nk + 1\n"
	ubLetsOnly    = "let k = 5\nlet f = \\x. x + k\n"
	// u/tonly declares only a type, beside a top-level let…in (MOD017).
	ubTypesOnly = "module u/tonly\nexport type T = A | B\nlet f = \\x. x in f(A)\n"
	// u/dep has a top-level let…in beside a func (MOD017 for its importers).
	ubDep = "module u/dep\nexport pure func greet() -> string = \"hello\"\nlet greet = \\u. \"hijacked\" in 0\n"
	// lib/facade re-exports lib/color's types under other names; lib/outer
	// re-exports the facade's.
	ubColor = "module lib/color\nexport type Color = Red | Green | Blue\nexport type Point = {x: int, y: int}\n" +
		"export pure func name(c: Color) -> string = match c { Red => \"r\", Green => \"g\", Blue => \"b\" }\n" +
		"export pure func origin() -> Point = {x: 0, y: 0}\n"
	ubFacade      = "module lib/facade\nexport import lib/color (Color as Hue, Point as Pt, Red, name, origin)\n"
	ubOuter       = "module lib/outer\nexport import lib/facade (Hue, Pt, name, origin)\n"
	ubFacadePrime = "module u/prime\nimport lib/outer (origin)\nimport lib/facade (name)\nexport pure func main() -> int = 1\n"
	// lib/rec3 declares its own Hue; lib/via2 reaches it for an importer
	// (an indirect Hue). lib/paint declares its own Color, reached through
	// lib/via3. lib/ctoronly re-exports only a constructor of lib/color.Color.
	ubRec3     = "module lib/rec3\nexport type Hue = {h: int}\nexport pure func other() -> int = 1\n"
	ubVia2     = "module lib/via2\nimport lib/rec3 (other)\nexport pure func go() -> int = other()\n"
	ubPaint    = "module lib/paint\nexport type Color = Paint(int)\nexport type Point = {z: int}\nexport pure func dab() -> Color = Paint(1)\n"
	ubVia3     = "module lib/via3\nimport lib/paint (dab)\nexport pure func dab2() -> int = 1\n"
	ubCtorOnly = "module lib/ctoronly\nexport import lib/color (Red as Crimson, name)\n"
)

func unboundTypeCases() []tnCase {
	with := func(main string) map[string]string {
		return map[string]string{"u/lib.ail": ubLib, "u/prime.ail": ubPrime, "u/main.ail": main, "u/dep.ail": ubDep, "u/tonly.ail": ubTypesOnly,
			"u/scr.ail": ubScript, "u/scrblock.ail": ubScriptBlock, "u/exprmod.ail": ubExprModule, "u/letsonly.ail": ubLetsOnly}
	}
	facade := func(main string) map[string]string {
		return map[string]string{"lib/color.ail": ubColor, "lib/facade.ail": ubFacade, "lib/outer.ail": ubOuter,
			"lib/rec3.ail": ubRec3, "lib/via2.ail": ubVia2, "lib/paint.ail": ubPaint, "lib/via3.ail": ubVia3,
			"lib/ctoronly.ail": ubCtorOnly, "u/prime.ail": ubFacadePrime, "u/main.ail": main}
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

		// ---- #1485: a type a facade re-exports resolves like any exported type ----
		c("1485 ok: renamed re-export, other names imported from the facade", facade(
			"module u/main\nimport lib/facade (name, origin)\nexport pure func f(c: Hue) -> string = name(c)\n"+
				"export pure func g(p: Pt) -> int = p.x\nexport pure func main() -> int = g(origin())\n")),
		c("1485 ok: renamed re-export through a facade of a facade", facade(
			"module u/main\nimport lib/outer (origin)\nexport pure func g(p: Pt) -> int = p.x\n"+
				"export pure func main() -> int = g(origin())\n")),
		c("1485 ok: renamed re-export imported by name", facade(
			"module u/main\nimport lib/facade (Hue, name)\nexport pure func f(c: Hue) -> string = name(c)\n")),
		c("1485: a local type of the re-exported name wins (step 1), and is not the origin's", facade(
			"module u/main\nimport lib/facade (origin)\ntype Pt = {y: int}\n"+
				"export pure func g(p: Pt) -> int = p.y\nexport pure func main() -> int = g(origin())\n"), "record field"),
		c("1485 ok: a facade is a direct import, so its Hue beats an indirect module's Hue", facade(
			"module u/main\nimport lib/facade (origin)\nimport lib/via2 (go)\nexport pure func f(x: Hue) -> int = 1\n")),
		c("1485: a facade's Hue and another imported module's Hue are ambiguous", facade(
			"module u/main\nimport lib/facade (origin)\nimport lib/rec3 (other)\nexport pure func f(x: Hue) -> int = 1\n"),
			"TC_AMBIGUOUS_TYPE_001", "lib/facade (re-exporting lib/color.Color)", "import lib/facade (Hue)", "import lib/rec3 (Hue as Rec3Hue)"),
		c("1485 ok: the ambiguity's fix, importing the facade's Hue by name", facade(
			"module u/main\nimport lib/facade (Hue, origin)\nimport lib/rec3 (other)\nexport pure func f(x: Hue) -> int = 1\n")),
		c("1485 ok: the ambiguity's other fix, renaming the other Hue", facade(
			"module u/main\nimport lib/facade (origin)\nimport lib/rec3 (Hue as RecHue, other)\nexport pure func f(x: RecHue) -> int = x.h\n")),
		c("1485: an origin type the facade does not re-export is indirect (step 6), like any other", facade(
			"module u/main\nimport lib/facade (origin)\nimport lib/via3 (dab2)\nexport pure func f(p: Point) -> int = 1\n"),
			"TC_AMBIGUOUS_TYPE_001", "lib/color (indirect)", "lib/paint (indirect)"),
		c("1485 ok: the type of a re-exported constructor is the facade's, beating an indirect one", facade(
			"module u/main\nimport lib/ctoronly (name)\nimport lib/via3 (dab2)\nexport pure func f(c: Color) -> string = name(c)\n")),
		c("1485: the facade's name for a type is not the origin's", facade(
			"module u/main\nimport lib/facade (name)\nexport pure func f(c: Colour) -> string = name(c)\n"),
			unknown("Colour")...),

		c("3109: multiple script expressions", with("1 + 1\n2 + 2\n"), "MOD017", "2:3", "one top-level expression"),
		// ---- #2372: a top-level let…in is an expression; in a module with
		// functions or imports it is MOD017, before anything is bound ----
		c("2372 repro: top-level let…in with an import", with(
			"module u/main\nimport u/lib (mk)\n\nlet add = \\x y. x + y in let result = add(1)(2) in result\n"),
			"MOD017", "`let add = … in …`", "without `in`"),
		c("2372: a correct top-level let…in with an import is MOD017 too", with(
			"module u/main\nimport u/lib (mk)\n\nlet add = \\x y. x + y in let result = add(1, 2) in result\n"),
			"MOD017"),
		c("2372: top-level let…in beside main (base ran main, ignoring it)", with(
			"module u/main\nexport pure func main() -> int = 1\n\nlet add = \\x y. x + y in add(1, 2)\n"),
			"MOD017"),
		c("2372: top-level let…in named like a func (base: MOD007; must not replace the func)", with(
			"module u/main\nfunc secret() -> string = \"real\"\nexport pure func main() -> string = secret()\n"+
				"let secret = \\u. \"evil\" in 0\n"), "MOD017", "`let secret = … in …`"),
		c("2372: top-level let…in named like main", with(
			"module u/main\nexport pure func main() -> int = 1\nlet main = \\u. 42 in 0\n"), "MOD017"),
		c("2372: a func reading a top-level let…in's name (base printed 5)", with(
			"module u/main\nlet x = 5 in x\nexport pure func main() -> int = x\n"), "MOD017", "`let x = … in …`"),
		c("2372: top-level letrec…in beside a func", with(
			"module u/main\nexport pure func main() -> int = 1\nletrec f = \\n. if n == 0 then 0 else f(n - 1) in f(3)\n"),
			"MOD017", "`letrec f = … in …`"),
		c("2372: top-level pattern let…in beside a func", with(
			"module u/main\nexport pure func main() -> int = 1\nlet (a, b) = (1, 2) in a + b\n"), "MOD017"),
		c("2372: top-level let…in in an imported module", with(
			"module u/main\nimport u/dep (greet)\nexport pure func main() -> string = greet()\n"),
			"MOD017", "u/dep.ail"),
		// ---- #2548: any top-level expression of a module (a file with any
		// declaration) is MOD017, naming the declaration that makes it one ----
		c("2548: a block that binds a func's name (base ran it in place of the func)", with(
			"module u/main\nfunc secret() -> string = \"real\"\nexport pure func main() -> string = secret()\n"+
				"{ let secret = \\u. \"evil\"; 0 }\n"), "MOD017", "`{ … }`", "func secret (at 2:1)"),
		c("2548: a top-level if (base: runtime crash *core.If)", with(
			"module u/main\nexport pure func main() -> int = 1\nif true then 1 else 0\n"), "MOD017", "`if … then … else …`"),
		c("2548: a bare call (base: runtime crash *core.App)", with(
			"module u/main\npure func add(a: int, b: int) -> int = a + b\nexport pure func main() -> int = 1\nadd(1, 2)\n"),
			"MOD017", "move it into a func"),
		c("2548: a bare literal", with(
			"module u/main\nexport pure func main() -> int = 1\n42\n"), "MOD017", "`42`"),
		c("2548: a bare name", with(
			"module u/main\nexport pure func main() -> int = 1\nmain\n"), "MOD017", "`main`"),
		c("2548: a bodyless pattern let (base: runtime crash *core.Match)", with(
			"module u/main\nexport pure func main() -> int = 1\nlet (a, b) = (1, 2)\n"),
			"MOD017", "a pattern let is not a module binding"),
		c("2548: a types-only module with a let…in", with(
			"module u/main\ntype T = A | B\nlet f = \\x. x in f(A)\n"), "MOD017", "type T (at 2:1)"),
		c("2548: an import of a types-only module with a top-level expression", with(
			"module u/main\nimport u/tonly (T, A)\nexport pure func main() -> int = 1\n"), "MOD017", "u/tonly.ail"),
		c("2548: a tests-only module with a let…in names the test", with(
			"module u/main\nlet secret = \\u. 1 in 0\ntest \"t\" { 1 == 1 }\n"), "MOD017", "test \"t\" (at 3:1)"),
		c("2548: an imports-only module with a let…in names the import", with(
			"module u/main\nimport u/lib (mk)\nlet f = \\x. x in 0\n"), "MOD017", "import u/lib (at 2:1)"),
		c("2548 ok: module-level lets and letrecs beside funcs", with(
			"module u/main\nimport u/lib (mk)\nlet base = 10\nletrec down = \\n. if n == 0 then 0 else down(n - 1)\n"+
				"export pure func main() -> int = base + down(3)\n")),
		c("2548 ok: a script without a module header may derive Eq for a local type", with(
			"type C = R | G deriving (Eq)\nlet same = R == R in same\n")),
		c("2548: deriving Json makes a header-less file a module", with(
			"type C = { n: int } deriving (Json)\nlet x = 1 in x\n"), "MOD017", "in a file that declares type C"),
		c("2548: a property-only module with a let…in names the property", with(
			"module u/main\nproperty \"p\" {\n  forall(x: int) => x == x\n}\nlet y = 1 in y\n"), "MOD017", "property \"p\" (at 2:1)"),
		c("2548: a header-less file says 'in a file', not 'in a module'", with(
			"import u/lib (mk)\n42\n"), "MOD017", "in a file that declares import u/lib"),

		// ---- MOD018: a script (a file whose top level evaluates an
		// expression) cannot be imported, through any import form ----
		c("2548 MOD018: a header-less script with a local type, imported through an alias", with(
			"module u/main\nimport u/scr as S\nexport pure func main() -> int = 1\n"),
			"MOD018", "import u/scr", "is a script", "`let area = … in …`"),
		c("2548 MOD018: a script whose block rebinds a let, imported by name", with(
			"module u/main\nimport u/scrblock (k)\nexport pure func main() -> int = k\n"), "MOD018", "`{ … }`"),
		c("2548 MOD018: a module-headed file of expressions only, imported", with(
			"module u/main\nimport u/exprmod (k)\nexport pure func main() -> int = k\n"), "MOD018", "u/exprmod"),
		c("2548 ok: a header-less file of lets only is importable", with(
			"module u/main\nimport u/letsonly as L\nexport pure func main() -> int = 1\n")),
		c("2548 ok: a script without a module header may declare local types", with(
			"type Opt[a] = Som(a) | Non\n\nmatch Som(42) {\n  Som(n) => n,\n  Non => 0\n}\n")),
		c("2548: a script without a module header that exports a type is a module", with(
			"export type Opt[a] = Som(a) | Non\n\nmatch Som(42) {\n  Som(n) => n,\n  Non => 0\n}\n"), "MOD017", "type Opt"),
		c("2548: a script without a module header that imports is a module", with(
			"import u/lib (mk)\n\nlet r = mk(1) in r.a\n"), "MOD017", "import u/lib"),
		c("2548 ok: an expression file of lets and expressions only", with(
			"module u/main\nlet x = 5\nlet y = x + 1\n{ let z = y; z * 2 }\n")),
		c("2372: an expression file without imports or funcs is still type checked", with(
			"module u/main\n\nlet add = \\x y. x + y in let result = add(1)(2) in result\n"),
			"TC_ARITY_001"),
		c("2372 ok: an expression file without imports or funcs", with(
			"module u/main\n\nlet add = \\x y. x + y in let result = add(1, 2) in result\n")),
		c("2372 ok: a module-level let (no in) beside a func", with(
			"module u/main\nimport u/lib (mk)\nlet add = \\x y. x + y\nexport pure func main() -> int = add(1, 2)\n")),
		c("2372: module-level let annotation, with an import", with(
			"module u/main\nimport u/lib (mk)\nlet x: int = \"s\"\n"), "let annotation x"),
		c("2372: module-level let annotation, without imports", with(
			"module u/main\nlet x: int = \"s\"\n"), "let annotation x"),
		c("2372: module-level let annotation beside a func", with(
			"module u/main\nlet x: int = \"s\"\nexport pure func main() -> int = 1\n"), "let annotation x"),
		c("2372: letrec annotation in a body", with(
			"module u/main\nexport pure func main() -> int {\n  letrec f: (int) -> string = \\n. if n == 0 then 0 else f(n - 1) in 1\n}\n"),
			"expected string, got int literal"),
		c("2372: statement letrec annotation in a block", with(
			"module u/main\nexport pure func main() -> int {\n  letrec f: (int) -> string = \\n. if n == 0 then 0 else f(n - 1);\n  1\n}\n"),
			"expected string, got int literal"),
		c("2372: module-level letrec annotation", with(
			"module u/main\nletrec f: (int) -> string = \\n. if n == 0 then 0 else f(n - 1)\nexport pure func main() -> int = 1\n"),
			"expected string, got int literal"),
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
			assertTypeNameVerdict(t, c, res, slashErr(err))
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
			assertTypeNameVerdict(t, c, res, slashErr(err))
			if _, ok := c.files["u/lib.ail"]; ok && strings.Contains(c.files["u/main.ail"], "import u/lib") &&
				!strings.Contains(out, "[CACHE] u/lib: SKIP") {
				t.Errorf("warm run did not serve u/lib from the cache; the verdict was not measured warm")
			}
			if m := c.files["u/main.ail"]; (strings.Contains(m, "import lib/facade") || strings.Contains(m, "import lib/outer")) &&
				!strings.Contains(out, "[CACHE] lib/facade: SKIP") {
				t.Errorf("warm run did not serve lib/facade from the cache; the re-exports were not measured warm")
			}
		})
	}
}

// slashErr writes the file paths in a diagnostic with forward slashes, so a
// row naming a file ("u/dep.ail") matches on Windows too, where the
// diagnostic carries the OS path (u\dep.ail).
func slashErr(err error) error {
	if err == nil {
		return nil
	}
	return errors.New(filepath.ToSlash(err.Error()))
}
