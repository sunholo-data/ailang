package smt_test

import (
	"flag"
	"fmt"
	"math/rand"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/pipeline"
	"github.com/sunholo-data/ailang/internal/smt"
)

// Names must not change what a proof means (M-VERIFY-SYMBOL-IDENTITY). Each program
// takes its names from a few that Z3, the encoder or another part of the program
// also uses. The VM says what the program means; the verifier may refuse a
// program, and may not contradict the VM. A longer search:
//
//	go test ./internal/smt -run TestClashingNamesAgreeWithVM -args -clash-seed=7 -clash-programs=2000
var (
	clashSeed     = flag.Int64("clash-seed", 3017, "seed of the programs with clashing names")
	clashPrograms = flag.Int("clash-programs", 60, "number of programs with clashing names")
)

// Names of functions, variables and fields, and names of types and constructors.
var (
	clashLower = strings.Fields(`div abs ite to_real to_int is_int rem store distinct xor implies iff bvadd
 result _hof_h _hof_t _hof_acc _hof_r _hof_xs_1 _list_reverse_0 mk_Rec mk_Tuple2 x v w n key value six len five inc
 f f_0 f_1 f_2 _map_spec_f`)
	clashUpper = strings.Fields(`Mk Mk_0 Mk_1 Mk_0_0 Nu No Wrap Rec Amt Item Tuple2 Tuple2_0 Tuple2_1 Record_v Record_v_w Err_0`)
	clashCtors = strings.Fields(`mk div mk_Rec result abs store`) // a type's first constructor may be lower case
)

type clashVar struct{ name, typ string }

type clashFunc struct {
	call string   // how the main module writes it: name, or A.name
	name string   // the bare name, which a local variable can hide ("" if qualified)
	in   []string // parameter types
	out  string
}

type clashModule struct {
	src          strings.Builder
	alias, base  string // type alias and what it stands for
	record, a, b string // record type and its fields, a : base and b : int
	taken        map[string]bool
	funcs        []clashFunc
}

type clashGen struct {
	r            *rand.Rand
	lower, upper []string
	vars         []clashVar // later ones hide earlier ones
	funcs        []clashFunc
	ctors        [5]string // c0(int, int) | c1(int) | c2, and c3(T) | c4
	field        [2]string // the main module's record { field[0]: int, field[1]: int }
	used         map[string]bool
	types        map[string]bool // type and constructor names in use
	theme        int
	forced       string // the name of the next function defined, if not ""
}

// Each program has one theme: a kind of clash too rare to come up by chance.
const (
	themeOperator    = iota // a function named like an operator the encoder writes
	themeLocal              // a local function value with the name of another function
	themeAlias              // two modules define one alias differently
	themeRecord             // two modules define one record differently
	themeBinder             // a lambda captures a variable named like the encoder's own
	themeConstructor        // a constructor named like another's accessor
	themeForall             // a quantified variable with the name of a function
	themes
)

func (g *clashGen) n(k int) int { return g.r.Intn(k) }

func (g *clashGen) name(from []string, taken map[string]bool) string {
	for range 50 {
		if n := from[g.n(len(from))]; !taken[n] {
			taken[n] = true
			return n
		}
	}
	n := fmt.Sprintf("%s_%d", strings.TrimLeft(from[0], "_"), len(taken)+10)
	taken[n] = true
	return n
}

// function picks a function name. The verifier refuses a call when two modules
// define its name, so a name in use elsewhere is seldom taken again.
func (g *clashGen) function(taken map[string]bool, exported bool) string {
	n := g.lower[g.n(len(g.lower))]
	if g.forced != "" {
		n, g.forced = g.forced, ""
		delete(g.used, n)
	}
	if taken[n] || exported && n[0] == '_' || g.used[n] && g.n(40) > 0 {
		n = fmt.Sprintf("fn%d", len(g.used))
	}
	taken[n], g.used[n] = true, true
	return n
}

func (g *clashGen) scoped(name, typ string, body func() string) string {
	saved := g.vars
	g.vars = append(slices.Clone(saved), clashVar{name, typ})
	defer func() { g.vars = saved }()
	return body()
}

func (g *clashGen) hidden(name string) bool {
	return name != "" && slices.ContainsFunc(g.vars, func(v clashVar) bool { return v.name == name })
}

func (g *clashGen) visible(typ string) []string {
	var out []string
	for i, v := range g.vars {
		later := g.vars[i+1:]
		if v.typ == typ && !slices.ContainsFunc(later, func(o clashVar) bool { return o.name == v.name }) {
			out = append(out, v.name)
		}
	}
	return out
}

func (g *clashGen) local() string { return g.lower[g.n(len(g.lower))] }

func (g *clashGen) leaf(typ string) string {
	if names := g.visible(typ); len(names) > 0 && g.n(4) > 0 {
		return names[g.n(len(names))]
	}
	switch typ {
	case "int":
		return []string{"0", "1", "2", "3", "7", "10"}[g.n(6)]
	case "float":
		return []string{"0.5", "1.0", "2.5"}[g.n(3)]
	}
	return []string{"true", "false"}[g.n(2)]
}

// call applies a random visible function with the given result type.
func (g *clashGen) call(typ string, depth int) (string, bool) {
	var fits []clashFunc
	for _, f := range g.funcs {
		if f.out == typ && !g.hidden(f.name) {
			fits = append(fits, f)
		}
	}
	if len(fits) == 0 {
		return "", false
	}
	f := fits[g.n(len(fits))]
	args := make([]string, len(f.in))
	for i, t := range f.in {
		if fields, ok := strings.CutPrefix(t, "record "); ok {
			p := strings.Fields(fields) // name type name type
			args[i] = fmt.Sprintf("{ %s: %s, %s: %s }", p[0], g.expr(p[1], depth-1), p[2], g.expr(p[3], depth-1))
			continue
		}
		args[i] = g.expr(t, depth-1)
	}
	return f.call + "(" + strings.Join(args, ", ") + ")", true
}

// functionValue names a local variable that holds a function with the given number
// of int parameters.
func (g *clashGen) functionValue(arity int) string {
	if g.theme == themeLocal {
		for _, f := range g.funcs {
			if f.name != "" && len(f.in) == arity {
				return f.name
			}
		}
	}
	return g.local()
}

func (g *clashGen) shape(depth int) string {
	switch g.n(3) {
	case 0:
		return fmt.Sprintf("%s(%s, %s)", g.ctors[0], g.expr("int", depth-1), g.expr("int", depth-1))
	case 1:
		return fmt.Sprintf("%s(%s)", g.ctors[1], g.expr("int", depth-1))
	}
	return g.ctors[2]
}

func (g *clashGen) expr(typ string, depth int) string {
	if depth <= 0 {
		return g.leaf(typ)
	}
	sub := func(t string) string { return g.expr(t, depth-1) }
	if g.n(3) == 0 {
		if c, ok := g.call(typ, depth); ok {
			return c
		}
	}
	switch g.n(6) {
	case 0:
		n, t := g.local(), []string{"int", "bool", "float"}[g.n(3)]
		value := sub(t)
		return fmt.Sprintf("{ let %s = %s; %s }", n, value, g.scoped(n, t, func() string { return sub(typ) }))
	case 1: // a local variable that holds a function
		if typ == "int" {
			for _, f := range g.funcs {
				if f.out == "int" && len(f.in) < 2 && !slices.ContainsFunc(f.in, func(t string) bool { return t != "int" }) && !g.hidden(f.name) && g.n(2) == 0 {
					n, arg := g.functionValue(len(f.in)), ""
					return fmt.Sprintf("{ let %s = %s; %s }", n, f.call, g.scoped(n, "function", func() string {
						if len(f.in) == 1 {
							arg = sub("int")
						}
						return fmt.Sprintf("%s(%s)", n, arg)
					}))
				}
			}
		}
	case 2:
		return fmt.Sprintf("(if %s then %s else %s)", sub("bool"), sub(typ), sub(typ))
	case 3:
		a, b := g.local(), g.local()
		for b == a {
			b = g.local()
		}
		two := g.scoped(a, "int", func() string { return g.scoped(b, "int", func() string { return sub(typ) }) })
		one := g.scoped(a, "int", func() string { return sub(typ) })
		return fmt.Sprintf("(match %s { %s(%s, %s) => %s, %s(%s) => %s, %s => %s })", g.shape(depth), g.ctors[0], a, b, two, g.ctors[1], a, one, g.ctors[2], sub(typ))
	}
	list := func() string { return fmt.Sprintf("[%s, %s]", sub("int"), sub("int")) }
	lambda := func(t string) string {
		n := g.local()
		return fmt.Sprintf(`\%s. %s`, n, g.scoped(n, "int", func() string { return sub(t) }))
	}
	switch typ {
	case "int":
		switch g.n(9) {
		case 0, 1:
			return fmt.Sprintf("(%s / %d)", sub("int"), 2+g.n(9))
		case 2:
			return fmt.Sprintf("(%s %% 3)", sub("int"))
		case 3:
			return fmt.Sprintf("L.length(L.filter(%s, %s))", lambda("bool"), list())
		case 4:
			a, b := g.local(), g.local()
			for b == a {
				b = g.local()
			}
			body := g.scoped(a, "int", func() string { return g.scoped(b, "int", func() string { return sub("int") }) })
			return fmt.Sprintf(`L.foldl(\%s %s. %s, %s, %s)`, a, b, body, sub("int"), list())
		case 5:
			return fmt.Sprintf("{ let rr: Own = { %s: %s, %s: %s }; rr.%s }", g.field[0], sub("int"), g.field[1], sub("int"), g.field[g.n(2)])
		case 6:
			return fmt.Sprintf("(%s - %s)", sub("int"), sub("int"))
		}
		return fmt.Sprintf("(%s + %s)", sub("int"), sub("int"))
	case "float":
		return fmt.Sprintf("(%s + %s)", sub("float"), sub("float"))
	}
	switch g.n(6) {
	case 0:
		return fmt.Sprintf("(%s(%s) == %s(%s))", g.ctors[3], g.shape(depth), g.ctors[3], g.shape(depth))
	case 1:
		return fmt.Sprintf("L.%s(%s, %s)", []string{"any", "all"}[g.n(2)], lambda("bool"), list())
	case 2:
		return fmt.Sprintf("(%s < %s)", sub("float"), sub("float"))
	case 3:
		return fmt.Sprintf("(%s == L.map(%s, %s))", list(), lambda("int"), list())
	case 4:
		return fmt.Sprintf("((%s, %s) == (%s, %s))", sub("int"), sub("bool"), sub("int"), sub("bool"))
	}
	return fmt.Sprintf("(%s <= %s)", sub("int"), sub("int"))
}

// define adds a function. Its body sees only its own parameters and functions defined before it.
func (g *clashGen) define(m *clashModule, export, prefix string, in []string, out, body string) {
	name := g.function(m.taken, export != "")
	saved, params := g.vars, make([]string, len(in))
	g.vars = nil
	seen := map[string]bool{}
	if callee, _, ok := strings.Cut(body, "("); ok {
		seen[callee] = true // a parameter must not hide the function the body calls
	}
	types := slices.Clone(in)
	for i, t := range in {
		p := g.name(g.lower, seen)
		if t == m.record {
			types[i] = fmt.Sprintf("record %s %s %s int", m.a, m.base, m.b)
			body = strings.ReplaceAll(body, "$", p+"."+m.a)
		} else {
			if t == m.alias {
				types[i] = m.base
			}
			body = strings.ReplaceAll(body, "$", p)
			g.vars = append(g.vars, clashVar{p, types[i]})
		}
		params[i] = p + ": " + t
	}
	if body == "" {
		body = g.expr(out, 1+g.n(2))
	}
	g.vars = saved
	fmt.Fprintf(&m.src, "%spure func %s(%s) -> %s { %s }\n", export, name, strings.Join(params, ", "), out, body)
	f := clashFunc{call: prefix + name, name: name, in: types, out: out}
	if out == m.alias {
		f.out = m.base
	}
	if prefix != "" {
		f.name = ""
	}
	m.funcs = append(m.funcs, f)
	if prefix == "" {
		g.funcs = append(g.funcs, f)
	}
}

func (g *clashGen) library(name, prefix string, other *clashModule) *clashModule {
	m := &clashModule{taken: map[string]bool{}}
	saved := g.funcs
	g.funcs = nil // a library sees nothing of the others
	fields := map[string]bool{}
	m.alias, m.record = g.name(g.upper, g.types), g.name(g.upper, g.types)
	m.base = []string{"int", "float"}[g.n(2)]
	m.a, m.b = g.name(g.lower, fields), g.name(g.lower, fields)
	if other != nil && (g.theme == themeAlias || g.theme == themeRecord) {
		m.base = map[string]string{"int": "float", "float": "int"}[other.base]
		if g.theme == themeAlias {
			m.alias = other.alias
		} else {
			m.record, m.a, m.b = other.record, other.a, other.b
		}
	}
	if g.theme == themeOperator && other != nil {
		g.forced = "div"
	}
	fmt.Fprintf(&m.src, "module %s\nexport type %s = %s\nexport type %s = { %s: %s, %s: int }\n", name, m.alias, m.base, m.record, m.a, m.alias, m.b)
	above, halve := "$ > 2", "$ - 1"
	if m.base == "float" {
		above, halve = "$ > 2.0", "$ / 2.0"
	}
	g.define(m, "", prefix, []string{"int", "int"}, "int", fmt.Sprint(g.n(3)))
	m.funcs = nil // private
	g.define(m, "export ", prefix, nil, "int", fmt.Sprint(g.n(8)))
	g.define(m, "export ", prefix, []string{m.alias}, "bool", above)
	g.define(m, "export ", prefix, []string{m.alias}, m.alias, halve)
	g.define(m, "export ", prefix, []string{m.record}, "bool", above)
	private := strings.Split(m.src.String(), "\n")[3] // pure func NAME(
	helper := strings.TrimPrefix(private[:strings.Index(private, "(")], "pure func ")
	g.define(m, "export ", prefix, []string{"int"}, "int", helper+"($, 1) + $ / 2")
	g.funcs = append(saved, m.funcs...)
	return m
}

// themed is a bool expression around the program's kind of clash, or "".
func (g *clashGen) themed(main *clashModule, libs []*clashModule) string {
	small := func() string { return g.expr("int", 1) }
	switch g.theme {
	case themeOperator:
		last := main.funcs[len(main.funcs)-1]
		return fmt.Sprintf("((%s(%s, %s) + %s(%s)) <= ((10 + %s) / 3))", last.call, small(), small(), main.funcs[1].call, small(), small())
	case themeLocal:
		f := main.funcs[0].name
		return fmt.Sprintf("{ let %s = %s; %s() <= %d }", f, libs[g.n(2)].funcs[0].call, f, g.n(8))
	case themeAlias, themeRecord:
		m := libs[g.n(2)]
		near := []string{"2", "3"}[g.n(2)]
		if m.base == "float" {
			near = "2.5"
		}
		if g.theme == themeAlias {
			return fmt.Sprintf("%s(%s)", m.funcs[1].call, near)
		}
		return fmt.Sprintf("%s({ %s: %s, %s: %s })", m.funcs[3].call, m.a, near, m.b, small())
	case themeBinder:
		n := []string{"_hof_h", "_hof_t", "_hof_acc", "_hof_r"}[g.n(4)]
		return fmt.Sprintf(`{ let %s = %s; L.%s(\zz. zz %s %s, [%s, %s]) }`, n, small(), []string{"any", "all"}[g.n(2)], []string{"<", "==", "<="}[g.n(3)], n, small(), small())
	case themeConstructor:
		c, d := g.ctors[0], g.ctors[3]
		return fmt.Sprintf("(%s(%s(%d, %d)) == %s(%s(%d, %d)))", d, c, g.n(2), g.n(3), d, c, g.n(2), g.n(3))
	}
	return ""
}

// clashClaim is one exported function whose contract the verifier decides.
type clashClaim struct {
	name string
	want string // what the VM must print for the claim to be true
	show []int  // the VM's answers it is about
}

type clashProgram struct {
	files  map[string]string // the libraries
	main   string            // module text without the claims
	prints []string          // expressions the VM shows, one answer each
	claims func(answers []string) (src string, claims []clashClaim)
}

func generateClash(seed int64, i int) clashProgram {
	g := &clashGen{r: rand.New(rand.NewSource(seed + int64(i)*1_000_003)), used: map[string]bool{}, types: map[string]bool{}}
	g.theme = i % themes
	draw := func(from []string, k int) []string {
		var out []string
		for _, j := range g.r.Perm(len(from))[:k] {
			out = append(out, from[j])
		}
		return out
	}
	g.lower, g.upper = draw(clashLower, 11), draw(clashUpper, 10)
	if g.theme == themeBinder {
		g.lower = append(g.lower[:5], "_hof_h", "_hof_t", "_hof_acc", "_hof_r")
	}
	libs := []*clashModule{g.library("lib_a", "A.", nil), nil}
	libs[1] = g.library("lib_b", "B.", libs[0])
	main := &clashModule{taken: map[string]bool{}}
	names := g.types
	for k := range g.ctors {
		from := g.upper
		if (k == 0 || k == 3) && g.n(30) == 0 {
			from = clashCtors
		}
		g.ctors[k] = g.name(from, names)
	}
	if g.theme == themeConstructor {
		g.ctors[3] = g.ctors[0] + "_0"
	}
	fields := map[string]bool{}
	g.field = [2]string{g.name(g.lower, fields), g.name(g.lower, fields)}
	imported := libs[g.n(2)]
	from, param := "lib_a", "int"
	if imported == libs[1] {
		from = "lib_b"
	}
	fmt.Fprintf(&main.src, "import lib_a as A\nimport lib_b as B\nimport std/list as L\n")
	if g.n(4) > 0 {
		param = imported.alias // no type of the main module has this name
		fmt.Fprintf(&main.src, "import %s (%s)\n", from, param)
	}
	fmt.Fprintf(&main.src, "type T = %s(int, int) | %s(int) | %s deriving (Eq)\ntype U = %s(T) | %s deriving (Eq)\ntype Own = { %s: int, %s: int }\n",
		g.ctors[0], g.ctors[1], g.ctors[2], g.ctors[3], g.ctors[4], g.field[0], g.field[1])
	g.define(main, "", "", nil, "int", fmt.Sprint(g.n(8)))
	if g.theme == themeOperator && g.n(2) == 0 {
		g.forced = "abs"
		g.define(main, "", "", []string{"int"}, "int", fmt.Sprint(1+g.n(3)))
	}
	g.define(main, "", "", []string{"int"}, "int", "")
	g.define(main, "", "", []string{"int", "int"}, "int", "")

	p := clashProgram{files: map[string]string{"lib_a.ail": libs[0].src.String(), "lib_b.ail": libs[1].src.String()}, main: main.src.String()}
	type target struct{ kind, typ, param, body, spec string }
	var targets []target
	for k := range 6 {
		t := []string{"int", "bool"}[k%2]
		targets = append(targets, target{kind: "value", typ: t, body: g.expr(t, 3)})
	}
	if body := g.themed(main, libs); body != "" {
		targets = append(targets, target{kind: "value", typ: "bool", body: body})
	}
	for range 2 { // quantified: the VM runs the same thing over a list
		n := g.local()
		body := g.scoped(n, "int", func() string { return g.expr("bool", 1) })
		if c, ok := g.call("int", 1); ok && !g.hidden(n) {
			body = g.scoped(n, "int", func() string {
				if c2, ok := g.call("int", 1); ok {
					c = c2
				}
				return fmt.Sprintf("%s %s %s", n, []string{"<", "==", "<="}[g.n(3)], c)
			})
		}
		targets = append(targets, target{kind: "forall", body: fmt.Sprintf(`L.all(\%s. %s, [0, 1, 2])`, n, body), spec: fmt.Sprintf("(forall %s: 0..3 => %s)", n, body)})
	}
	base := "int"
	if param != "int" {
		base = imported.base
	}
	for k := range 3 { // for every input: the VM looks for one that contradicts a proof
		n := g.local()
		body := g.scoped(n, base, func() string {
			if k == 0 {
				return fmt.Sprintf("%s * %s >= %s", n, n, n)
			}
			return g.expr("bool", 2)
		})
		targets = append(targets, target{kind: "all", param: n + ": " + param, body: body})
	}
	inputs := []string{"0", "1", "0 - 1", "2", "5", "0 - 7", "12"}
	if base == "float" {
		inputs = []string{"0.0", "0.5", "0.0 - 0.5", "1.0", "2.5", "3.0", "0.0 - 7.0"}
	}
	var defs strings.Builder
	for k, t := range targets {
		if t.kind == "all" {
			fmt.Fprintf(&defs, "pure func r%d(%s) -> bool { %s }\n", k, t.param, t.body)
			for _, in := range inputs {
				p.prints = append(p.prints, fmt.Sprintf("r%d(%s)", k, in))
			}
			continue
		}
		typ := t.typ
		if typ == "" {
			typ = "bool"
		}
		fmt.Fprintf(&defs, "pure func r%d() -> %s { %s }\n", k, typ, t.body)
		p.prints = append(p.prints, fmt.Sprintf("r%d()", k))
	}
	base0 := p.main
	p.main += defs.String()
	p.claims = func(answers []string) (string, []clashClaim) {
		var src strings.Builder
		var claims []clashClaim
		src.WriteString(base0)
		at := 0
		for k, t := range targets {
			switch t.kind {
			case "value":
				fmt.Fprintf(&src, "export pure func yes%d() -> %s ensures { result == %s } { %s }\n", k, t.typ, answers[at], t.body)
				fmt.Fprintf(&src, "export pure func not%d() -> %s ensures { result != %s } { %s }\n", k, t.typ, answers[at], t.body)
				at++
			case "forall":
				other := map[string]string{"true": "false", "false": "true"}[answers[at]]
				fmt.Fprintf(&src, "export pure func yes%d() -> bool ensures { result == %s } { %s }\n", k, t.spec, answers[at])
				fmt.Fprintf(&src, "export pure func not%d() -> bool ensures { result == %s } { %s }\n", k, t.spec, other)
				at++
			case "all":
				var show []int
				for range inputs {
					show = append(show, at)
					at++
				}
				for _, want := range []string{"true", "false"} {
					fmt.Fprintf(&src, "export pure func all%d%s(%s) -> bool ensures { result == %s } { %s }\n", k, want, t.param, want, t.body)
					claims = append(claims, clashClaim{fmt.Sprintf("all%d%s", k, want), want, show})
				}
			}
		}
		return src.String(), claims
	}
	return p
}

// clashOutcome is what one program showed.
type clashOutcome struct {
	problems                []string
	proved, refused, failed int
	invalid                 bool
}

func runClash(t *testing.T, p clashProgram) (out clashOutcome) {
	t.Helper()
	for name, src := range p.files {
		if err := os.WriteFile(name, []byte(src), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	shows := make([]string, len(p.prints))
	for i, e := range p.prints {
		shows[i] = "  println(show(" + e + "))"
	}
	code, stdout, stderr := runOnVM(t, "module run\nimport std/io (println)\n"+p.main+"export func main() -> () ! {IO} {\n"+strings.Join(shows, ";\n")+"\n}\n")
	answers := strings.Split(strings.TrimSuffix(stdout, "\n"), "\n")
	if code != 0 || len(answers) != len(p.prints) {
		out.invalid = true
		t.Logf("not a program: %s", strings.Join(strings.Fields(stderr), " "))
		return out
	}
	for i, a := range answers {
		if n, ok := strings.CutPrefix(a, "-"); ok {
			answers[i] = "(0 - " + n + ")"
		}
	}
	src, claims := p.claims(answers)
	src = "module clash\n" + src
	if err := os.WriteFile("clash.ail", []byte(src), 0o600); err != nil {
		t.Fatal(err)
	}
	result, err := pipeline.Run(pipeline.Config{DryLink: true, RelaxModules: true}, pipeline.Source{Code: src, Filename: "clash.ail"})
	if err != nil || len(result.Errors) > 0 {
		out.invalid = true
		t.Logf("the claims do not compile: %v %v", err, result.Errors)
		return out
	}
	text := func(f string) string {
		for _, line := range strings.Split(src, "\n") {
			if strings.Contains(line, "func "+f+"(") {
				return line
			}
		}
		return ""
	}
	about := map[string]clashClaim{}
	for _, c := range claims {
		about[c.name] = c
	}
	for _, r := range verifyCompiled(t, result, smt.VerifyOptions{RecursiveDepth: 2}).Results {
		switch r.Status {
		case "verified":
			out.proved++
		case "skipped", "inconclusive", "unknown":
			out.refused++
			t.Logf("%s: %s: %s", r.Function, r.Status, r.Reason)
		case "error":
			out.failed++
			t.Logf("%s: error: %s", r.Function, strings.Join(strings.Fields(r.Reason), " "))
		}
		problem := ""
		c, isAll := about[r.Function]
		switch {
		case isAll && r.Status == "verified":
			for _, at := range c.show {
				if answers[at] != c.want {
					problem = fmt.Sprintf("FALSE PROOF: the VM gives %s for %s", answers[at], p.prints[at])
				}
			}
		case strings.HasPrefix(r.Function, "not") && r.Status == "verified":
			problem = "FALSE PROOF: the VM contradicts it"
		case strings.HasPrefix(r.Function, "yes") && r.Status == "counterexample":
			problem = "WRONG COUNTEREXAMPLE: the VM agrees with the contract"
		}
		if problem != "" {
			out.problems = append(out.problems, problem+"\n  "+text(r.Function))
		}
	}
	if len(out.problems) > 0 {
		out.problems = append(out.problems, "in:\n"+p.files["lib_a.ail"]+p.files["lib_b.ail"]+src[:strings.Index(src, "export pure func yes")])
	}
	return out
}

// TST-VSI-03: no choice of names makes the verifier contradict the VM.
func TestClashingNamesAgreeWithVM(t *testing.T) {
	if !smt.Z3Available() {
		t.Skip("Z3 unavailable")
	}
	t.Chdir(t.TempDir())
	var sum clashOutcome
	invalid, wrong := 0, 0
	for i := range *clashPrograms {
		out := runClash(t, generateClash(*clashSeed, i))
		if out.invalid {
			invalid++
			continue
		}
		sum.proved, sum.refused, sum.failed = sum.proved+out.proved, sum.refused+out.refused, sum.failed+out.failed
		if len(out.problems) > 0 {
			wrong++
			t.Errorf("seed %d program %d: %s", *clashSeed, i, strings.Join(out.problems, "\n"))
		}
	}
	t.Logf("%d programs: %d invalid, %d wrong; %d proved, %d refused, %d solver errors", *clashPrograms, invalid, wrong, sum.proved, sum.refused, sum.failed)
}
