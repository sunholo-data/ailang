package runner

import (
	"fmt"
	"math/rand"
	"slices"
	"strings"
)

// programGen writes random well-typed programs over the values that compiled
// code handles.
type programGen struct {
	r     *rand.Rand
	funcs []genFunc
	names int
}

type genFunc struct {
	name   string
	params []genVar
	res    string
}

type genVar struct{ name, typ string }

var genTypes = []string{"int", "float", "bool", "P", "(int, float)", "G", "S", "[int]", "[P]", "Array[int]", "Array[float]", "Array[P]", "Array[[int]]", "[[int]]", "([int], [[int]])", "O.Option[int]", "O.Option[P]", "R[float, int]", "string", "[string]", "O.Option[string]", "(string, P)", "W", "[W]", "O.Option[[int]]", "E.Result[Array[int], string]", "E.Result[[[int]], P]"}

func (g *programGen) pick(xs ...string) string { return xs[g.r.Intn(len(xs))] }

func (g *programGen) smallInt() int64 {
	if g.r.Intn(8) == 0 {
		return g.r.Int63() - g.r.Int63()
	}
	return int64(g.r.Intn(12) - 3)
}

func (g *programGen) name() string { g.names++; return fmt.Sprint("v", g.names) }

func (g *programGen) program() string {
	var b strings.Builder
	b.WriteString("import std/array as A\nimport std/list as L\nimport std/option as O\nimport std/option (Some, None)\nimport std/result as E\nimport std/result (Ok, Err)\nimport std/math (intToFloat, floatToInt, absInt, sqrt)\n")
	b.WriteString("type P = {b: bool, i: int, x: float} deriving (Eq)\ntype G = GA | GB | GC deriving (Eq)\ntype S = SN | SA(int) | SB(int, float) deriving (Eq)\ntype R[a, b] = RA(a, b) | RB(a) | RC\ntype W = WN | WL([int]) | WS(string, [[int]]) | WA(int, Array[float], [int]) | WP(float, P)\n")
	b.WriteString("pure func hasP(xs: [P], x: P) -> bool = L.contains(xs, x)\npure func hasO(xs: [O.Option[P]], x: O.Option[P]) -> bool = L.contains(xs, x)\npure func hasT(xs: [(string, P)], x: (string, P)) -> bool = L.contains(xs, x)\n")
	for i := range 6 {
		f := genFunc{name: fmt.Sprint("f", i), res: g.pick(genTypes...)}
		for j := range g.r.Intn(4) { // or none
			f.params = append(f.params, genVar{fmt.Sprint("p", j), g.pick(append(genTypes, "()", "()")...)})
		}
		var ps []string
		for _, p := range f.params {
			ps = append(ps, p.name+": "+p.typ)
		}
		if len(ps) > 0 && g.r.Intn(2) == 0 { // a loop as a self tail call
			loop := genVar{"n", "int"}
			f.params = append(f.params, loop)
			var next []string
			for _, p := range f.params[:len(f.params)-1] {
				next = append(next, g.expr(p.typ, f.params, 2))
			}
			fmt.Fprintf(&b, "pure func %s(%s, n: int) -> %s =\n  if n <= 0 || n > 9 then %s\n  else %s(%s, n - 1)\n",
				f.name, strings.Join(ps, ", "), f.res, g.expr(f.res, f.params, 3), f.name, strings.Join(next, ", "))
		} else {
			fmt.Fprintf(&b, "pure func %s(%s) -> %s = %s\n", f.name, strings.Join(ps, ", "), f.res, g.expr(f.res, f.params, 4))
		}
		args := []string{}
		for _, p := range f.params {
			args = append(args, g.expr(p.typ, []genVar{{"a", "int"}, {"b", "int"}}, 1))
		}
		fmt.Fprintf(&b, "export pure func go_%s(a: int, b: int) -> %s = %s(%s)\n", f.name, f.res, f.name, strings.Join(args, ", "))
		g.funcs = append(g.funcs, f)
	}
	return b.String()
}

// expr writes an expression of type typ from the variables in env.
func (g *programGen) expr(typ string, env []genVar, depth int) string {
	var vars []string
	for _, v := range env {
		if v.typ == typ {
			vars = append(vars, v.name)
		}
	}
	if len(vars) > 0 && (depth <= 0 || g.r.Intn(4) == 0) {
		return g.pick(vars...)
	}
	if typ == "()" {
		return g.pick(append(vars, "()")...)
	}
	sub := func(t string) string { return g.expr(t, env, depth-1) }
	if depth > 0 {
		switch g.r.Intn(17) {
		case 7:
			o, x := g.pick("int", "P"), g.name()
			return fmt.Sprintf("(match %s { Some(%s) => %s, None => %s })", sub("O.Option["+o+"]"), x, g.expr(typ, append(env[:len(env):len(env)], genVar{x, o}), depth-1), sub(typ))
		case 8:
			i, x := g.name(), g.name()
			both := append(env[:len(env):len(env)], genVar{x, "float"}, genVar{i, "int"})
			return fmt.Sprintf("(match %s { RA(%s, %s) => %s, RB(%s) => %s, RC => %s })", sub("R[float, int]"), x, i, g.expr(typ, both, depth-1), x, g.expr(typ, both[:len(both)-1], depth-1), sub(typ))
		case 9:
			i, f, r, x, y, z := g.name(), g.name(), g.name(), g.name(), g.name(), g.name()
			arm := func(vs ...genVar) string { return g.expr(typ, append(env[:len(env):len(env)], vs...), depth-1) }
			return fmt.Sprintf("(match %s { WL(%s) => %s, WS(%s, %s) => %s, WA(%s, %s, %s) => %s, WP(_, %s) => %s, WN => %s })", sub("W"),
				x, arm(genVar{x, "[int]"}), y, z, arm(genVar{y, "string"}, genVar{z, "[[int]]"}),
				i, f, r, arm(genVar{i, "int"}, genVar{f, "Array[float]"}, genVar{r, "[int]"}), x, arm(genVar{x, "P"}), sub(typ))
		case 10:
			x, y := g.name(), g.name()
			arm := func(v genVar) string { return g.expr(typ, append(env[:len(env):len(env)], v), depth-1) }
			return fmt.Sprintf("(match %s { Ok(%s) => %s, Err(%s) => %s })", sub("E.Result[Array[int], string]"), x, arm(genVar{x, "Array[int]"}), y, arm(genVar{y, "string"}))
		case 11: // nested, where the arms are tests and not a switch
			x, y, z := g.name(), g.name(), g.name()
			arm := func(vs ...genVar) string { return g.expr(typ, append(env[:len(env):len(env)], vs...), depth-1) }
			return fmt.Sprintf("(match (%s, %s) { (Ok(%s), Some(%s)) => %s, (Err(%s), _) => %s, (Ok([%s]), None) => %s, _ => %s })", sub("E.Result[[[int]], P]"), sub("O.Option[[int]]"),
				x, y, arm(genVar{x, "[[int]]"}, genVar{y, "[int]"}), z, arm(genVar{z, "P"}), y, arm(genVar{y, "[int]"}), sub(typ))
		case 5:
			return fmt.Sprintf("(match %s { GB => %s, _ => %s })", sub("G"), sub(typ), sub(typ))
		case 6:
			i, j, x := g.name(), g.name(), g.name()
			one := append(env[:len(env):len(env)], genVar{i, "int"})
			two := append(env[:len(env):len(env)], genVar{j, "int"}, genVar{x, "float"})
			return fmt.Sprintf("(match %s { SA(%s) => %s, SB(%s, %s) if %s => %s, _ => %s })", sub("S"), i, g.expr(typ, one, depth-1), j, x, g.expr("bool", two, 1), g.expr(typ, two, depth-1), sub(typ))
		case 0:
			return fmt.Sprintf("(if %s then %s else %s)", sub("bool"), sub(typ), sub(typ))
		case 1:
			t, v := g.pick(genTypes...), g.name()
			return fmt.Sprintf("{ let %s = %s; %s }", v, sub(t), g.expr(typ, append(env[:len(env):len(env)], genVar{v, t}), depth-1))
		case 2:
			if len(g.funcs) > 0 {
				f := g.funcs[g.r.Intn(len(g.funcs))]
				if f.res == typ {
					var args []string
					for _, p := range f.params {
						args = append(args, sub(p.typ))
					}
					return f.name + "(" + strings.Join(args, ", ") + ")"
				}
			}
		case 3:
			// A fold with an accumulator of any type.
			s, x, t := g.name(), g.name(), g.pick("int", "P")
			inner := append(env[:len(env):len(env)], genVar{s, typ}, genVar{x, t})
			return fmt.Sprintf("L.foldl(\\%s %s. %s, %s, %s)", s, x, g.expr(typ, inner, depth-1), sub(typ), sub("["+t+"]"))
		case 4:
			p, q := g.name(), g.name()
			inner := append(env[:len(env):len(env)], genVar{p, "int"}, genVar{q, "float"})
			return fmt.Sprintf("(match %s { (%s, %s) => %s })", sub("(int, float)"), p, q, g.expr(typ, inner, depth-1))
		}
	}
	mapped := func(elem string) string {
		x, t := g.name(), g.pick("int", "P")
		return fmt.Sprintf("L.map(\\%s. %s, %s)", x, g.expr(elem, append(env[:len(env):len(env)], genVar{x, t}), depth-1), sub("["+t+"]"))
	}
	leaf := depth <= 0
	if elem, ok := strings.CutPrefix(typ, "["); ok && !leaf && g.r.Intn(5) == 0 {
		// Mostly not an ordering: compiled code must ask for the VM's pairs.
		x, y, elem := g.name(), g.name(), strings.TrimSuffix(elem, "]")
		return fmt.Sprintf("L.sortBy(\\%s %s. %s, %s)", x, y, g.expr("int", append(env[:len(env):len(env)], genVar{x, elem}, genVar{y, elem}), depth-1), sub(typ))
	}
	if elem, ok := strings.CutPrefix(typ, "Array["); ok && !leaf && g.r.Intn(2) == 0 {
		elem = strings.TrimSuffix(elem, "]")
		switch g.r.Intn(4) {
		case 0:
			return fmt.Sprintf("A.make(%s %% 9, %s)", g.pick("4", "6", sub("int")), sub(elem))
		case 1:
			return fmt.Sprintf("A.set(%s, %s, %s)", sub(typ), g.pick("0", "1", sub("int")), sub(elem))
		default: // most writes hit, in no order
			x, t, a := g.name(), g.pick("int", "P"), g.name()
			inner := append(env[:len(env):len(env)], genVar{x, t})
			return fmt.Sprintf("{ let %s = %s; A.updateMany(%s, L.map(\\%s. (absInt(%s) %% (A.length(%s) + %s), %s), %s)) }",
				a, sub(typ), a, x, g.expr("int", inner, depth-1), a, g.pick("0", "0", "1"), g.expr(elem, inner, depth-1), sub("["+t+"]"))
		}
	}
	switch typ {
	case "int":
		if leaf {
			return fmt.Sprint(g.r.Intn(9))
		}
		switch g.r.Intn(10) {
		case 5:
			return "O.getOrElse(" + sub("O.Option[int]") + ", " + sub("int") + ")"
		case 0:
			return "floatToInt(" + sub("float") + ")"
		case 1:
			return "A.get(" + sub("Array[int]") + ", " + sub("int") + ")"
		case 2:
			return "L.length(" + sub("[P]") + ")"
		case 3:
			return sub("P") + ".i"
		case 4:
			return "absInt(" + sub("int") + ")"
		}
		return "(" + sub("int") + " " + g.pick("+", "-", "*", "/", "%", "<<", ">>", "&", "^") + " " + sub("int") + ")"
	case "float":
		if leaf {
			return g.pick("0.0", "1.5", "2.0", "0.1")
		}
		switch g.r.Intn(5) {
		case 0:
			return "intToFloat(" + sub("int") + ")"
		case 1:
			return "sqrt(" + sub("float") + ")"
		case 2:
			return sub("P") + ".x"
		}
		return "(" + sub("float") + " " + g.pick("+", "-", "*", "/") + " " + sub("float") + ")"
	case "bool":
		if leaf {
			return g.pick("true", "false")
		}
		switch g.r.Intn(10) {
		case 7, 8:
			t := g.pick("int", "P", "string", "[int]", "float", "S", "(int, float)", "O.Option[P]", "(string, P)")
			xs := mapped(t)
			if slices.Contains(genTypes, "["+t+"]") {
				xs = sub("[" + t + "]")
			}
			// A record has == only by its type's name, so those go through a function.
			has := map[string]string{"P": "hasP", "O.Option[P]": "hasO", "(string, P)": "hasT"}[t]
			if has == "" {
				has = "L.contains"
			}
			return has + "(" + xs + ", " + sub(t) + ")"
		case 5:
			return "(" + sub("string") + g.pick(" == ", " != ") + sub("string") + ")"
		case 6:
			x := g.name()
			p, xs := g.expr("bool", append(env[:len(env):len(env)], genVar{x, "int"}), depth-1), sub("[int]")
			return fmt.Sprintf("(match L.partition(\\%s. %s, %s) { (y, n) => L.length(y) < L.length(n) })", x, p, xs)
		case 4:
			return "O." + g.pick("isSome", "isNone") + "(" + sub(g.pick("O.Option[int]", "O.Option[P]")) + ")"
		case 3:
			return "(" + sub("G") + g.pick(" == ", " != ") + sub("G") + ")"
		case 0:
			return "(not " + sub("bool") + ")"
		case 1:
			return "(" + sub("bool") + " " + g.pick("&&", "||") + " " + sub("bool") + ")"
		case 2:
			return "(" + sub("float") + " " + g.pick("<", ">", "==", "<=") + " " + sub("float") + ")"
		}
		return "(" + sub("int") + " " + g.pick("<", "<=", ">", "==", "!=", ">=") + " " + sub("int") + ")"
	case "P":
		if !leaf && g.r.Intn(3) == 0 {
			v := g.name()
			return fmt.Sprintf("{ let %s = %s; {%s | i: %s} }", v, sub("P"), v, sub("int"))
		}
		return fmt.Sprintf("{b: %s, i: %s, x: %s}", sub("bool"), sub("int"), sub("float"))
	case "G":
		return g.pick("GA", "GB", "GC")
	case "W":
		if leaf {
			return g.pick("WN", "WL([1, 2])", `WS("a", [[], [3]])`)
		}
		switch g.r.Intn(4) {
		case 0:
			return "WL(" + sub("[int]") + ")"
		case 1:
			return "WS(" + sub("string") + ", " + sub("[[int]]") + ")"
		case 2:
			return "WA(" + sub("int") + ", " + sub("Array[float]") + ", " + sub("[int]") + ")"
		}
		return "WP(" + sub("float") + ", " + sub("P") + ")"
	case "[W]":
		if leaf {
			return g.pick("[]", "[WN, WL([4])]")
		}
		return mapped("W")
	case "E.Result[Array[int], string]":
		return g.pick("Ok("+sub("Array[int]")+")", "Ok("+sub("Array[int]")+")", "Err("+sub("string")+")")
	case "E.Result[[[int]], P]":
		return g.pick("Ok("+sub("[[int]]")+")", "Ok("+sub("[[int]]")+")", "Err("+sub("P")+")")
	case "O.Option[int]", "O.Option[P]", "O.Option[string]", "O.Option[[int]]":
		elem := strings.TrimSuffix(strings.TrimPrefix(typ, "O.Option["), "]")
		if !leaf {
			switch g.r.Intn(5) {
			case 0:
				return "L.nth(" + sub("["+elem+"]") + ", " + sub("int") + ")"
			case 1:
				return "L." + g.pick("head", "last") + "(" + sub("["+elem+"]") + ")"
			case 2:
				return "A.getOpt(A.fromList(" + sub("["+elem+"]") + "), " + sub("int") + ")"
			}
		}
		return g.pick("None", "Some("+sub(elem)+")", "Some("+sub(elem)+")")
	case "string":
		if !leaf {
			switch g.r.Intn(4) {
			case 0:
				return "O.getOrElse(" + sub("O.Option[string]") + ", " + sub("string") + ")"
			case 1:
				x, y := g.name(), g.name()
				return fmt.Sprintf("(match %s { (%s, %s) => %s })", sub("(string, P)"), x, y, x)
			}
		}
		return g.pick(`""`, `"a"`, `"b"`, `"naïve"`, `"a"`)
	case "[string]":
		if leaf {
			return g.pick("[]", `["a", "", "b"]`)
		}
		return mapped("string")
	case "(string, P)":
		return "(" + sub("string") + ", " + sub("P") + ")"
	case "R[float, int]":
		return g.pick("RC", "RB("+sub("float")+")", "RA("+sub("float")+", "+sub("int")+")")
	case "S":
		return g.pick("SN", "SA("+sub("int")+")", "SB("+sub("int")+", "+sub("float")+")")
	case "(int, float)":
		return "(" + sub("int") + ", " + sub("float") + ")"
	case "([int], [[int]])":
		return "(" + sub("[int]") + ", " + sub("[[int]]") + ")"
	case "[[int]]":
		if leaf {
			return g.pick("[]", "[[1, 2], []]", "[[3]]")
		}
		switch g.r.Intn(4) {
		case 0:
			return "(" + sub("[int]") + " :: " + sub("[[int]]") + ")"
		case 1:
			return "(match " + sub("([int], [[int]])") + " { (_, r) => r })"
		case 2:
			return "L.reverse(" + sub("[[int]]") + ")"
		}
		return mapped("[int]")
	case "[int]":
		if leaf {
			if g.r.Intn(12) == 0 {
				return "[]"
			}
			return fmt.Sprintf("L.range(0, %d)", g.r.Intn(5))
		}
		switch g.r.Intn(12) {
		case 0:
			return "(" + sub("int") + " :: " + sub("[int]") + ")"
		case 1:
			return "L.take(40, " + sub("[int]") + " ++ " + sub("[int]") + ")" // or a loop doubles it each turn
		case 2:
			return "L.headOr(" + sub("[[int]]") + ", [])"
		case 3:
			return "L." + g.pick("take", "drop") + "(" + sub("int") + ", " + sub("[int]") + ")"
		case 4:
			return "L.reverse(" + sub("[int]") + ")"
		case 5:
			x := g.name()
			return fmt.Sprintf("L.filter(\\%s. %s, %s)", x, g.expr("bool", append(env[:len(env):len(env)], genVar{x, "int"}), depth-1), sub("[int]"))
		case 6:
			x := g.name()
			return fmt.Sprintf("L.take(40, L.flatMap(\\%s. %s, %s))", x, g.expr("[int]", append(env[:len(env):len(env)], genVar{x, "int"}), depth-1), sub("[int]"))
		}
		if g.r.Intn(3) == 0 {
			return "A.toList(" + sub("Array[int]") + ")"
		}
		return mapped("int")
	case "[P]":
		if leaf {
			return fmt.Sprintf("[%s]", sub("P"))
		}
		return mapped("P")
	case "Array[int]", "Array[P]", "Array[[int]]":
		return "A.fromList(" + sub(strings.TrimPrefix(typ, "Array")) + ")"
	default: // Array[float]
		if leaf {
			return "A.fromList([" + sub("float") + "])"
		}
		return "A.fromList(" + mapped("float") + ")"
	}
}
