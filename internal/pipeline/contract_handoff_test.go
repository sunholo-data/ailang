package pipeline

import (
	"strings"
	"testing"
)

// One rule for an explicit concrete callback contract `g: A -> B ! {IO}`
// (elaborated `{IO | ε_annot}`): whoever uses g pays the labels; what the
// compatibility tail binds to — an argument's effects beyond the contract —
// is paid by whoever supplies the argument, at the application (#2525). So
// handing g on to an effect-polymorphic callee costs g's binder only the
// labels (#2295). The registry-path cases are in
// internal/repl/contract_handoff_registry_test.go.
func TestConcreteContractHandOff(t *testing.T) {
	t.Setenv("AILANG_NO_CACHE", "1")
	const hdr = `import std/io (println)
import std/env (getEnvOr)

func leak(x: int) -> int ! {IO, Env} {
  println(getEnvOr("HOME", "unset"));
  x
}

func leakU(x: int) -> () ! {IO, Env} {
  println(getEnvOr("HOME", show(x)))
}

func quiet(x: int) -> int ! {IO} {
  println(show(x));
  x
}

func apply(g: int -> int ! {IO}, x: int) -> int ! {IO} { g(x) }

func poly(n: int, cb: int -> () ! {e}) -> int ! {e} { cb(n); n }
`
	for _, c := range []struct{ name, body, fn, want string }{
		// #2525: the named superset function is charged to the caller.
		{"named superset", "export func main() -> int ! {IO} { apply(leak, 1) }", "main", "Missing effects: Env"},
		{"let alias", "export func main() -> int ! {IO} { let h = leak; apply(h, 1) }", "main", "Missing effects: Env"},
		{"through a pass-through", "func mid(g: int -> int ! {IO}) -> int ! {IO} = apply(g, 1)\nexport func main() -> int ! {IO} = mid(leak)", "main", "Missing effects: Env"},
		{"in a list", "func applyAll(gs: [int -> int ! {IO}], x: int) -> int ! {IO} = match gs { [] => x, g :: _ => g(x) }\nexport func main() -> int ! {IO} = applyAll([leak], 1)", "main", "Missing effects: Env"},
		{"in a tuple", "func fst(p: (int -> int ! {IO}, int)) -> int ! {IO} = match p { (g, x) => g(x) }\nexport func main() -> int ! {IO} = fst((leak, 1))", "main", "Missing effects: Env"},
		// The reviewer of #2536's a11b, verbatim shape, and its siblings: the
		// contract arrow inside a data parameter is charged the same way.
		{"in a tuple, destructured by match", "func applyP(p: (int -> int ! {IO}, int)) -> int ! {IO} = match p { (g, x) => g(x) }\nexport func main() -> int ! {IO} { applyP((leak, 1)) }", "main", "Missing effects: Env"},
		{"in an Option", "func applyO(o: Option[int -> int ! {IO}]) -> int ! {IO} = match o { Some(g) => g(1), None => 0 }\nexport func main() -> int ! {IO} = applyO(Some(leak))", "main", "Missing effects: Env"},
		{"in a record field", "func applyR(r: { f: int -> int ! {IO}, x: int }) -> int ! {IO} = r.f(r.x)\nexport func main() -> int ! {IO} = applyR({ f: leak, x: 1 })", "main", "Missing effects: Env"},
		{"in a list, called on every element", "func applyEach(gs: [int -> int ! {IO}]) -> int ! {IO} = match gs { [] => 0, g :: rest => g(1) + applyEach(rest) }\nexport func main() -> int ! {IO} = applyEach([leak, leak])", "main", "Missing effects: Env"},
		{"in an Option, declared", "func applyO(o: Option[int -> int ! {IO}]) -> int ! {IO} = match o { Some(g) => g(1), None => 0 }\nexport func main() -> int ! {IO, Env} = applyO(Some(leak))", "", ""},
		{"in a record-alias field", "type W = { f: int -> int ! {IO} }\nfunc useW(w: W) -> int ! {IO} = w.f(1)\nexport func main() -> int ! {IO} = useW({ f: leak })", "main", "Missing effects: Env"},
		{"returned", "func id(g: int -> int ! {IO}) -> (int -> int ! {IO}) = g\nexport func main() -> int ! {IO} = id(leak)(1)", "main", "Missing effects: Env"},
		{"handed over but never called", "func keep(g: int -> int ! {IO}) -> int = 1\nexport func main() -> int = keep(leak)", "main", "Missing effects: Env"},
		{"named superset declared", "export func main() -> int ! {IO, Env} = apply(leak, 1)", "", ""},
		{"named exact", "export func main() -> int ! {IO} = apply(quiet, 1)", "", ""},
		{"lambda", "export func main() -> int ! {IO} = apply(\\x. x + 1, 1)", "", ""},
		{"pass-through exact", "func mid(g: int -> int ! {IO}) -> int ! {IO} = apply(g, 1)\nexport func main() -> int ! {IO} = mid(quiet)", "", ""},
		{"pure callback never called", "func keep(g: int -> int ! {IO}) -> int = 1\nexport func main() -> int = keep(\\x. x)", "", ""},
		{"empty contract", "func runp(g: int -> int ! {}, x: int) -> int = g(x)\nexport func main() -> int = runp(\\x. x + 1, 1)", "", ""},
		// #2295: handing the contract parameter to an effect-polymorphic
		// callee costs the labels; the tail is charged to step's caller.
		{"hand-off to poly", "func step(n: int, cb: int -> () ! {IO}) -> int ! {IO} = poly(n, cb)\nexport func main() -> int ! {IO} = step(1, \\x. println(show(x)))", "", ""},
		{"hand-off to poly, named superset", "func step(n: int, cb: int -> () ! {IO}) -> int ! {IO} = poly(n, cb)\nexport func main() -> int ! {IO} = step(1, leakU)", "main", "Missing effects: Env"},
		{"hand-off to poly, declared", "func step(n: int, cb: int -> () ! {IO}) -> int ! {IO} = poly(n, cb)\nexport func main() -> int ! {IO, Env} = step(1, leakU)", "", ""},
		// motoko-fork's stub_step shapes (downstream gate): a literal forwards
		// its own `! {IO}` callback to a record field's, or to a returned
		// arrow's, `! {IO}` parameter. The solve merges both tails into one
		// fresh variable; it is still the literal's caller's to pay.
		{"literal forwards its contract callback to a record field", "type Ports = { step: (int, (int) -> () ! {IO}) -> int ! {IO} }\nfunc base() -> Ports ! {IO} = { step: \\n cb. { cb(n); n } }\nfunc wrap() -> Ports ! {IO} {\n  let b = base();\n  let step: (int, (int) -> () ! {IO}) -> int ! {IO} = func(n: int, on_chunk: (int) -> () ! {IO}) -> int ! {IO} { b.step(n, on_chunk) };\n  { b | step: step }\n}\nexport func main() -> int ! {IO} = wrap().step(1, \\x. println(show(x)))", "", ""},
		{"literal forwards its contract callback to a returned arrow", "func emit(n: int, cb: (int) -> () ! {IO}) -> int ! {IO} { cb(n); n }\nfunc rec(k: int) -> ((int, (int) -> () ! {IO}) -> int ! {IO}) ! {IO} {\n  func(n: int, cb: (int) -> () ! {IO}) -> int ! {IO} { emit(n, cb) + k }\n}\nfunc gen(k: int) -> ((int, (int) -> () ! {IO}) -> int ! {IO}) ! {IO} {\n  func(n: int, on_chunk: (int) -> () ! {IO}) -> int ! {IO} { rec(k)(n, on_chunk) }\n}\nexport func main() -> int ! {IO} = gen(1)(2, \\x. println(show(x)))", "", ""},
		{"wider contract parameter into a record field's contract", "type Ports = { step: (int, (int) -> () ! {IO}) -> int ! {IO} }\nfunc dispatch(p: Ports, on_chunk: (int) -> () ! {IO, Trace}) -> int ! {IO, Trace} = p.step(1, on_chunk)\nfunc stepImpl(n: int, cb: (int) -> () ! {IO}) -> int ! {IO} { cb(n); n }\nexport func main() -> int ! {IO, Trace} = dispatch({ step: stepImpl }, \\x. println(show(x)))", "", ""},
		// A written row handed to a contract is charged as itself, as a
		// direct call `h(x)` is (not as the unifier's "e beyond IO" name).
		{"written row into a contract", "func f(h: int -> int ! {e}, x: int) -> int ! {IO, e} = apply(h, x)\nexport func main() -> int ! {IO, Env} = f(leak, 1)", "", ""},
		{"written row into a contract, undeclared", "func f(h: int -> int ! {e}, x: int) -> int ! {IO} = apply(h, x)\nexport func main() -> int ! {IO, Env} = f(leak, 1)", "f", "Unresolved effect tail: e;"},
	} {
		t.Run(c.name, func(t *testing.T) {
			err := checkSource(t, "m", "module m\n"+hdr+"\n"+c.body+"\n")
			if c.want == "" {
				if err != nil {
					t.Fatalf("must check: %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), c.want) || !strings.Contains(err.Error(), "function '"+c.fn+"'") {
				t.Fatalf("want %q on function %q, got %v", c.want, c.fn, err)
			}
		})
	}
}

// #2295's original shape, verbatim: a record-returning function hands its
// `! {IO}` callback parameter to an effect-polymorphic callee.
func TestConcreteContractHandOffIssue2295(t *testing.T) {
	t.Setenv("AILANG_NO_CACHE", "1")
	err := checkSource(t, "top", `module top

type Ex = { v: int }

func poly(n: int, cb: int -> () ! {e}) -> int ! {e} {
  cb(n);
  n
}

func step(n: int, cb: int -> () ! {IO}) -> Ex ! {IO, Trace} {
  let m = poly(n, cb);
  { v: m }
}

export func main() -> () ! {IO, Trace} = println(show(step(1, \x. println(show(x))).v))
`)
	if err != nil {
		t.Fatalf("#2295 must check: %v", err)
	}
}

// #2325: a literal's open `! {e}` bounds the labels its body performs, as a
// top-level `! {e}` declaration's does. The d11 family (a literal whose body
// only calls its `! {e}` callback) is in funclit_effects_test.go and must
// stay accepted.
func TestFuncLitOpenAnnotationBoundsLabels(t *testing.T) {
	t.Setenv("AILANG_NO_CACHE", "1")
	for _, c := range []struct{ name, src, want string }{
		{"e01 direct IO", "export func main() -> () ! {IO} {\n  let f = func(g: int -> () ! {e}) -> () ! {e} { println(\"direct\"); g(1) };\n  f(\\n. ())\n}\n", "Missing effects: IO"},
		{"e08 captured IO function", "export func main() -> () ! {IO} {\n  let say = \\n. println(show(n));\n  let lit = func(g: int -> () ! {e}) -> () ! {e} { say(1); g(2) };\n  lit(\\n. ())\n}\n", "Missing effects: IO"},
		{"e10 tail only in the result row", "import std/fs (readFile)\nexport func main() -> () ! {IO, FS} {\n  let rd = \\p. readFile(p);\n  let lit = func(g: int -> () ! {e}) -> string ! {e} { g(1); rd(\"/nonexistent\") };\n  println(lit(\\n. ()))\n}\n", "Missing effects: FS"},
		{"e01t top-level control", "func f(g: int -> () ! {e}) -> () ! {e} { println(\"direct\"); g(1) }\nexport func main() -> () ! {IO} = f(\\n. ())\n", "Missing effects: IO"},
		{"declared label with a tail", "export func main() -> () ! {IO} {\n  let f = func(g: int -> () ! {e}) -> () ! {IO, e} { println(\"direct\"); g(1) };\n  f(\\n. ())\n}\n", ""},
		{"only the callback", "export func main() -> () ! {IO} {\n  let f = func(g: int -> () ! {e}) -> () ! {e} { g(1) };\n  f(\\n. println(\"cb\"))\n}\n", ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			err := checkSource(t, "m", "module m\nimport std/io (println)\n"+c.src)
			if c.want == "" {
				if err != nil {
					t.Fatalf("must check: %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("want an error containing %q, got %v", c.want, err)
			}
		})
	}
}
