package smt_test

import (
	"flag"
	"fmt"
	"math/rand"
	"os"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/smt"
)

// A larger or different run, for a search rather than a regression test:
//
//	go test ./internal/smt -run TestGeneratedProgramsAgreeWithVM -args -agree-seed=7 -agree-programs=2000
var (
	agreeSeed     = flag.Int64("agree-seed", 2741, "seed of the generated programs")
	agreePrograms = flag.Int("agree-programs", 240, "number of generated programs")
)

// genLibraries define functions and a type under names the main module also
// uses, with other meanings: resolving a call by its bare name picks the wrong body.
var genLibraries = map[string]string{
	"gen_a": `module gen_a
export type Item = { n: int, tag: string }
export pure func adjust(x: int) -> int { x + 100 }
export pure func label(x: int) -> string { if x > 0 then "A+" else "A-" }
export pure func item(x: int) -> Item { { n: x, tag: if x > 0 then "é" else "-" } }
export pure func twiceA(x: int) -> int { let once = x + 100; once + 100 }
`,
	"gen_b": `module gen_b
export pure func adjust(x: int) -> int { x * 3 }
export pure func label(x: int) -> string { if x > 5 then "é" else "B" }
export pure func twiceB(x: int) -> int { let once = x * 3; once * 3 }
`,
}

const genPrelude = `import gen_a as A
import gen_b as B
import gen_a (twiceA, item)
import gen_b (twiceB)
import std/string as S
import std/list as L
import std/string (substring, startsWith)
import std/list (nthOr)
import std/option (getOrElse)

type Shape = Dot | Box(int) | Tag(string, int) | Pair(int, bool)
type Rec = { n: int, s: string, ok: bool, xs: [int], shape: Shape }

pure func adjust(x: int) -> int { 0 - x }
pure func label(x: int) -> string { if x == 0 then "zero" else "\\" }
pure func size(sh: Shape) -> int {
  match sh { Dot => 0, Box(k) => if k > 3 then k * 2 else k, Tag(t, k) => S.length(t) + k, Pair(k, f) => if f then k else 0 - k }
}
pure func mk(n: int, s: string) -> Rec { { n: n, s: s, ok: n > 0, xs: [n, n + 1], shape: if n > 2 then Box(n) else Tag(s, n) } }

`

// programGen writes a random, well-typed function body. Every operation in it
// is exact in the encoder and total at runtime, so nearly all programs are decided.
type programGen struct {
	r     *rand.Rand
	vars  map[string][]string // visible names by type; later ones shadow
	fresh int
	// outside lets the program use what the verifier refuses today: a call to a
	// function that shares its name with one in another module, and a guard on a
	// constructor with fields. Refusing is fine; a wrong answer is not.
	outside bool
}

func (g *programGen) pick(options ...func() string) string { return options[g.r.Intn(len(options))]() }

func (g *programGen) variable(typ string) string {
	names := g.vars[typ]
	return names[g.r.Intn(len(names))]
}

// scoped renders body with name bound at typ, hiding any other use of the name.
func (g *programGen) scoped(name, typ string, body func() string) string {
	saved := g.vars
	g.vars = map[string][]string{}
	for t, names := range saved {
		for _, n := range names {
			if n != name {
				g.vars[t] = append(g.vars[t], n)
			}
		}
	}
	g.vars[typ] = append(g.vars[typ], name)
	defer func() { g.vars = saved }()
	return body()
}

// binder is a new name, or one of the names that are already in use. The
// parameters stay visible, so every type always has a variable.
func (g *programGen) binder() string {
	if g.r.Intn(2) == 0 {
		return []string{"k", "v"}[g.r.Intn(2)]
	}
	g.fresh++
	return fmt.Sprintf("w%d", g.fresh)
}

func (g *programGen) literal(typ string) string {
	pick := func(values ...string) string { return values[g.r.Intn(len(values))] }
	switch typ {
	case "int":
		return pick("0", "1", "2", "5", "(0 - 3)")
	case "bool":
		return pick("true", "false")
	case "string":
		return pick(`""`, `"a"`, `"é"`, `"ab"`, `"\\"`)
	case "[int]":
		return pick("[]", "[4]", "[1, 0 - 2, 3]")
	case "Shape":
		return pick("Dot", "Box(4)", `Tag("é", 1)`, "Pair(2, false)")
	}
	return `mk(3, "a")`
}

var genTypes = []string{"int", "bool", "string", "[int]", "Shape", "Rec"}

func (g *programGen) expr(typ string, depth int) string {
	if depth == 0 {
		if g.r.Intn(4) == 0 {
			return g.literal(typ)
		}
		return g.variable(typ)
	}
	sub := func(t string) string { return g.expr(t, depth-1) }
	// Half of the time a construct that works at every type, else an operation.
	if g.r.Intn(2) == 0 {
		return g.pick(
			func() string { return fmt.Sprintf("(if %s then %s else %s)", sub("bool"), sub(typ), sub(typ)) },
			func() string {
				name, t := g.binder(), genTypes[g.r.Intn(len(genTypes))]
				value := sub(t)
				return fmt.Sprintf("{ let %s = %s; %s }", name, value, g.scoped(name, t, func() string { return sub(typ) }))
			},
			func() string { return g.matchShape(typ, depth) },
			func() string { return g.matchShape(typ, depth) },
			func() string {
				name := g.binder()
				some := g.scoped(name, "int", func() string { return fmt.Sprintf("Some(%s) => %s", name, sub(typ)) })
				return fmt.Sprintf("(match %s { %s, None => %s })", g.option(depth), some, sub(typ))
			},
			func() string { return g.matchGuards(typ, depth) },
			func() string { return g.matchGuards(typ, depth) },
			func() string {
				first, second := g.binder(), "z"
				body := g.scoped(first, "int", func() string {
					return g.scoped(second, "string", func() string { return sub(typ) })
				})
				return fmt.Sprintf("(match (%s, %s) { (%s, %s) => %s })", sub("int"), sub("string"), first, second, body)
			},
		)
	}
	two := func(format, t string) func() string {
		return func() string { return fmt.Sprintf(format, sub(t), sub(t)) }
	}
	one := func(format, t string) func() string {
		return func() string { return fmt.Sprintf(format, sub(t)) }
	}
	switch typ {
	case "int":
		return g.pick(two("(%s + %s)", "int"), two("(%s - %s)", "int"), one("(%s * 2)", "int"), one("(%s / 2)", "int"), one("(%s %% 3)", "int"),
			one("adjust(%s)", "int"), one(g.qualified("A.adjust"), "int"), one(g.qualified("B.adjust"), "int"), one("twiceA(%s)", "int"), one("twiceB(%s)", "int"),
			one("item(%s).n", "int"), one("S.length(%s)", "string"), one("L.length(%s)", "[int]"), one("size(%s)", "Shape"), one("%s.n", "Rec"),
			func() string { return fmt.Sprintf("nthOr(%s, %s, 7)", sub("[int]"), sub("int")) },
			func() string { return fmt.Sprintf("getOrElse(%s, %s)", g.option(depth), sub("int")) })
	case "bool":
		return g.pick(two("(%s < %s)", "int"), two("(%s == %s)", "int"), two("(%s >= %s)", "int"), two("(%s && %s)", "bool"), two("(%s || %s)", "bool"),
			one("(not %s)", "bool"), two("(%s == %s)", "string"), two("startsWith(%s, %s)", "string"), one("%s.ok", "Rec"))
	case "string":
		return g.pick(two(`"${%s}${%s}"`, "string"), one("label(%s)", "int"), one(g.qualified("A.label"), "int"), one(g.qualified("B.label"), "int"),
			one("item(%s).tag", "int"), one("%s.s", "Rec"), one("substring(%s, 0 - 1, 1)", "string"), one("show(%s)", "int"))
	case "[int]":
		return g.pick(two("(%s ++ %s)", "[int]"), two("[%s, %s]", "int"), one("%s.xs", "Rec"),
			func() string { return fmt.Sprintf("(%s :: %s)", sub("int"), sub("[int]")) })
	case "Shape":
		return g.pick(one("Box(%s)", "int"), one("%s.shape", "Rec"),
			func() string { return fmt.Sprintf("Tag(%s, %s)", sub("string"), sub("int")) },
			func() string { return fmt.Sprintf("Pair(%s, %s)", sub("int"), sub("bool")) })
	}
	return g.pick(
		func() string { return fmt.Sprintf("mk(%s, %s)", sub("int"), sub("string")) },
		func() string {
			return fmt.Sprintf("{ n: %s, s: %s, ok: %s, xs: %s, shape: %s }", sub("int"), sub("string"), sub("bool"), sub("[int]"), sub("Shape"))
		},
		func() string {
			return fmt.Sprintf("{ %s | n: %s, shape: %s }", g.variable("Rec"), sub("int"), sub("Shape"))
		})
}

// qualified is a call format for a library function, or for the main module's own
// function of the same name when the program stays inside the fragment.
func (g *programGen) qualified(name string) string {
	if !g.outside {
		name = name[2:]
	}
	return name + "(%s)"
}

func (g *programGen) option(depth int) string {
	return fmt.Sprintf("(if %s then Some(%s) else None)", g.expr("bool", depth-1), g.expr("int", depth-1))
}

// arm is one match arm whose pattern binds names (name, type, name, type, ...),
// visible in its guard and body.
func (g *programGen) arm(typ string, depth int, pattern string, guarded bool, names ...string) string {
	body := func() string {
		guard := ""
		if guarded {
			guard = " if " + g.expr("bool", depth-1)
		}
		return pattern + guard + " => " + g.expr(typ, depth-1)
	}
	for i := 0; i < len(names); i += 2 {
		inner, name, t := body, names[i], names[i+1]
		body = func() string { return g.scoped(name, t, inner) }
	}
	return body()
}

// matchGuards tries guarded arms in order: literals, one of them twice, and a
// variable, whose guard reads it or an outer binding.
func (g *programGen) matchGuards(typ string, depth int) string {
	k := g.binder()
	arms := []string{
		g.arm(typ, depth, "2", true),
		g.arm(typ, depth, k, true, k, "int"),
		g.arm(typ, depth, "2", false),
		g.arm(typ, depth, "0", g.r.Intn(2) == 0),
		g.arm(typ, depth, "_", true),
		g.arm(typ, depth, "_", false),
	}
	return fmt.Sprintf("(match %s { %s })", g.expr("int", depth-1), strings.Join(arms, ", "))
}

func (g *programGen) matchShape(typ string, depth int) string {
	k := g.binder()
	arms := []string{
		g.arm(typ, depth, "Tag(z, "+k+")", false, "z", "string", k, "int"),
		g.arm(typ, depth, "Box("+k+")", false, k, "int"),
	}
	if g.outside {
		arms = append([]string{g.arm(typ, depth, "Box("+k+")", true, k, "int"), g.arm(typ, depth, "Dot", true)}, arms...)
	}
	if g.r.Intn(2) == 0 {
		arms = append(arms, g.arm(typ, depth, "Pair(_, y)", false, "y", "bool"))
	}
	arms = append(arms, g.arm(typ, depth, "_", false))
	return fmt.Sprintf("(match %s { %s })", g.expr("Shape", depth-1), strings.Join(arms, ", "))
}

var genInputs = [][]string{
	{`0`, `""`, `false`, `[]`, `Dot`, `mk(0, "é")`},
	{`5`, `"éa"`, `true`, `[3, 1]`, `Box(4)`, `mk(7, "")`},
	{`0 - 2`, `"a\\"`, `true`, `[0 - 1]`, `Tag("ab", 2)`, `mk(1, "ab")`},
	{`2`, `"ab"`, `false`, `[2, 2, 9]`, `Pair(3, true)`, `{ mk(2, "x") | shape: Pair(1, false) }`},
}

type genProgram struct {
	name, result, body string
	outside            bool
}

// function is the program as a function of no parameters, on one of the inputs.
func (p genProgram) function(name string, input []string, contract string) string {
	return fmt.Sprintf("pure func %s() -> %s %s{\n  let a = %s; let s = %s; let b = %s; let xs = %s; let sh = %s; let r = %s;\n  %s\n}\n",
		name, p.result, contract, input[0], input[1], input[2], input[3], input[4], input[5], p.body)
}

func generateProgram(seed int64, i int) genProgram {
	r := rand.New(rand.NewSource(seed + int64(i)*1_000_003))
	g := &programGen{r: r, outside: i%8 == 0, vars: map[string][]string{
		"int": {"a"}, "string": {"s"}, "bool": {"b"}, "[int]": {"xs"}, "Shape": {"sh"}, "Rec": {"r"},
	}}
	result := []string{"int", "bool", "string", "[int]"}[r.Intn(4)]
	return genProgram{fmt.Sprintf("p%d", i), result, g.expr(result, 2+r.Intn(2)), g.outside}
}

// disagreements runs programs on the VM on every input, and asks the verifier to
// prove the VM's answers. It returns what is wrong and how many it decided.
func disagreements(t *testing.T, programs []genProgram) (problems []string, decided, total int) {
	t.Helper()
	var defs strings.Builder
	var calls []string
	for _, p := range programs {
		show := "show(%s())"
		if p.result == "string" {
			show = "encode(js(%s()))"
		}
		var prints []string
		for j, in := range genInputs {
			name := fmt.Sprintf("%s_%d", p.name, j)
			defs.WriteString(p.function(name, in, ""))
			prints = append(prints, fmt.Sprintf("  println("+show+")", name))
		}
		fmt.Fprintf(&defs, "func out_%s() -> () ! {IO} {\n%s\n}\n", p.name, strings.Join(prints, ";\n"))
		calls = append(calls, "  out_"+p.name+"()")
	}
	code, stdout, stderr := runOnVM(t, "module run\nimport std/json (encode, js)\n"+genPrelude+defs.String()+
		"export func main() -> () ! {IO} {\n"+strings.Join(calls, ";\n")+"\n}\n")
	answers := strings.Split(strings.TrimSuffix(stdout, "\n"), "\n")
	if code != 0 || len(answers) != len(programs)*len(genInputs) {
		t.Fatalf("generated programs did not run (%d answers): %s\n%s", len(answers), stderr, defs.String())
	}
	var claims strings.Builder
	for i, p := range programs {
		for j, in := range genInputs {
			answer := answers[i*len(genInputs)+j]
			claims.WriteString("export " + p.function(fmt.Sprintf("t%d_%d", i, j), in, "ensures { result == "+answer+" } "))
			if j == i%len(genInputs) {
				// If this is proved too, the encoding contradicts itself and proves anything.
				claims.WriteString("export " + p.function(fmt.Sprintf("not%d", i), in, "ensures { result != "+answer+" } "))
			}
		}
	}
	src := "module agree\n" + genPrelude + claims.String()
	if err := os.WriteFile("agree.ail", []byte(src), 0o600); err != nil {
		t.Fatal(err)
	}
	results := map[string]smt.VerifyResult{}
	for _, r := range verifyCompiled(t, compileForVerify(t, "agree.ail", src), smt.VerifyOptions{RecursiveDepth: 2}).Results {
		results[r.Function] = r
	}
	for i, p := range programs {
		if results[fmt.Sprintf("not%d", i)].Status == "verified" {
			problems = append(problems, fmt.Sprintf("%s is proved to return something else than the VM does\n%s", p.name, p.function(p.name, genInputs[i%len(genInputs)], "")))
		}
		for j, in := range genInputs {
			if !p.outside {
				total++
			}
			switch r := results[fmt.Sprintf("t%d_%d", i, j)]; r.Status {
			case "verified":
				if !p.outside {
					decided++
				}
			case "inconclusive", "skipped":
				t.Logf("%s input %d: %s: %s", p.name, j, r.Status, r.Reason)
			default:
				problems = append(problems, fmt.Sprintf("%s: the VM gives %s, the verifier reports %s %s\n%s", p.name, answers[i*len(genInputs)+j], r.Status, r.Reason, p.function(p.name, in, "")))
			}
		}
	}
	return problems, decided, total
}

// TST-VRA-08: programs that combine guards, shadowed names, records, ADTs,
// helpers and imports of the same name mean the same to the verifier and the VM.
func TestGeneratedProgramsAgreeWithVM(t *testing.T) {
	if !smt.Z3Available() {
		t.Skip("Z3 unavailable")
	}
	t.Chdir(t.TempDir())
	writeGenLibraries(t)
	const batch = 40
	decided, total := 0, 0
	for lo := 0; lo < *agreePrograms; lo += batch {
		var programs []genProgram
		for i := lo; i < min(lo+batch, *agreePrograms); i++ {
			programs = append(programs, generateProgram(*agreeSeed, i))
		}
		problems, d, n := disagreements(t, programs)
		decided, total = decided+d, total+n
		for _, p := range problems {
			t.Errorf("seed %d: %s", *agreeSeed, p)
		}
	}
	t.Logf("%d programs, %d of %d runs decided", *agreePrograms, decided, total)
	if decided*100 < total*90 {
		t.Errorf("only %d of %d runs decided, want 90%%: the encoder lost precision, or the generator left the fragment", decided, total)
	}
}

func writeGenLibraries(t *testing.T) {
	t.Helper()
	for name, src := range genLibraries {
		if err := os.WriteFile(name+".ail", []byte(src), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}
