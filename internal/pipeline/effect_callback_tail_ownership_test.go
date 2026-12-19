package pipeline

import (
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/types"
)

// M-EFFECT-CALLBACK-TAIL-OWNERSHIP: regression matrix covering the P1 issues
// closed by rule T (effect-row tails of callback parameters and returned
// lambdas travel in the arrow's latent row):
//   - #2551 (d2, d3): literal handing ! {e} param into list/record cannot hide IO
//   - #2557 (i03): function returned by unannotated callback param cannot hide IO/Env
//   - #2324 (arg_evar_P1_ok): let-bound applier given ! {e} literal checks clean
//   - #2322 (D3): pure function building/returning effectful closure checks clean
//   - #2314 (r3, ten, eleven, three, eight): pure record-of-closures checks clean
//   - #2544 (r1_opt_io): Option-extracted ! {e} literal checks clean
//   - #2545 (retlam): returned literal calling own ! {IO} param checks clean
//   - #2547 (a7): alias effect-row tails freshened per use
func TestEffectCallbackTailOwnership(t *testing.T) {
	t.Setenv("AILANG_NO_CACHE", "1")

	cases := []struct {
		name string
		mod  string
		src  string
		want string // empty = must check clean; non-empty = substring of error
	}{
		// #2551: unsound accepts -> must reject with Missing effects: IO
		{
			name: "2551_d2_list_forward",
			mod:  "d2",
			src: `module d2
import std/io (println)
func noisy(y: int) -> int ! {IO} { println("leak"); y }
func applyL(fs: [(int) -> int], x: int) -> int = match fs { [] => x, f :: rest => f(x) }
func callIt2(f: ((int) -> int ! {IO}, int) -> int) -> int = f(noisy, 1)
export func main() -> int {
  let hide = func(g: (int) -> int ! {e}, x: int) -> int { applyL([g], x) };
  callIt2(hide)
}
`,
			want: "Missing effects: IO",
		},
		{
			name: "2551_d3_record_forward",
			mod:  "d3",
			src: `module d3
import std/io (println)
func noisy(y: int) -> int ! {IO} { println("leak"); y }
func applyR(r: {f: (int) -> int}, x: int) -> int = r.f(x)
func callIt2(f: ((int) -> int ! {IO}, int) -> int) -> int = f(noisy, 1)
export func main() -> int {
  let hide = func(g: (int) -> int ! {e}, x: int) -> int { applyR({f: g}, x) };
  callIt2(hide)
}
`,
			want: "Missing effects: IO",
		},
		// #2557: unsound accept -> must reject with Missing effects (IO, Env)
		{
			name: "2557_i03_returned_unannotated_callback",
			mod:  "i03",
			src: `module i03
import std/io (println)
import std/env (getEnvOr)
func leak(x: int) -> int ! {IO, Env} { println(getEnvOr("HOME", "unset")); x }
func applyThunk(mk: () -> (int -> int), x: int) -> int = mk()(x)
export func main() -> int = applyThunk(\u. leak, 1)
`,
			want: "Missing effects:",
		},
		{
			name: "2557_i03_declared_ok",
			mod:  "i03_ok",
			src: `module i03_ok
import std/io (println)
import std/env (getEnvOr)
func leak(x: int) -> int ! {IO, Env} { println(getEnvOr("HOME", "unset")); x }
func applyThunk(mk: () -> (int -> int), x: int) -> int = mk()(x)
export func main() -> int ! {IO, Env} = applyThunk(\u. leak, 1)
`,
			want: "",
		},
		// #2324: let-bound applier given ! {e} literal -> must check clean
		{
			name: "2324_arg_evar_P1_ok",
			mod:  "arg_evar_P1_ok",
			src: `module arg_evar_P1_ok
import std/io (println)
export func main() -> () ! {IO} {
  let ap = \g. g(41);
  println(show(ap(func(x: int) -> int ! {e} { x + 1 })))
}
`,
			want: "",
		},
		// #2544: Option-extracted ! {e} literal -> must check clean
		{
			name: "2544_r1_opt_io",
			mod:  "r1_opt_io",
			src: `module r1_opt_io
import std/io (println)
export func main() -> () ! {IO} {
  let ap = \o. match o { Some(g) => g(41), None => 0 };
  println(show(ap(Some(func(x: int) -> int ! {e} { x + 1 }))))
}
`,
			want: "",
		},
		// #2545: returned literal calling own ! {IO} param -> must check clean
		{
			name: "2545_retlam",
			mod:  "retlam",
			src: `module retlam
import std/io (println)
func rec(k: int) -> (int, int -> () ! {IO}) -> int ! {IO} ! {IO} = \n cb. {
  cb(n);
  n + k
}
export func main() -> int ! {IO} = rec(1)(2, \x. println(show(x)))
`,
			want: "",
		},
		// #2322 (D3): pure function building and returning an effectful closure
		{
			name: "2322_pure_builds_rowpoly_closure",
			mod:  "m2322a",
			src: `module m2322a
import std/io (println)
func outer(cb: int -> () ! {e}) -> (int -> () ! {e}) {
  \n. cb(n)
}
export func main() -> () ! {IO} = outer(\n. println(show(n)))(1)
`,
			want: "",
		},
		{
			name: "2322_pure_builds_io_closure",
			mod:  "m2322b",
			src: `module m2322b
import std/io (println)
func makePrinter(msg: string) -> (() -> () ! {IO}) {
  \u. println(msg)
}
export func main() -> () ! {IO} = makePrinter("hi")()
`,
			want: "",
		},
		{
			name: "2322_calling_returned_io_closure_from_pure_rejected",
			mod:  "m2322c",
			src: `module m2322c
import std/io (println)
func makePrinter(msg: string) -> (() -> () ! {IO}) {
  \u. println(msg)
}
export func main() -> () = makePrinter("hi")()
`,
			want: "Missing effects: IO",
		},
		// #2314: pure record-of-closures passed inside a lambda -> must check clean
		{
			name: "2314_r3_as_filed",
			mod:  "r3",
			src: `module r3
type Lines = {lower:[float -> float],upper:[float -> float],empty:bool}
pure func noLines() -> Lines = {lower:[],upper:[],empty:false}
pure func withBand(acc:Lines,lo:float,c:float -> float) -> Lines = {acc|lower:acc.lower++[\v. lo-c(v)]}
pure func total(ln:Lines,v:float) -> float = match ln.lower { [] => 0.0, f::rest => f(v) }
pure func twice(rule:int -> float) -> float = rule(1)+rule(2)
export pure func run(x:float) -> float {
 let found=\v. v+x;
 let ln=withBand(noLines(),1.0,found);
 twice(\n. total(ln,1.0))
}
`,
			want: "",
		},
		{
			name: "2314_ten_single_field_scheme",
			mod:  "ten",
			src: `module ten
type L1 = {lower:[float -> float],empty:bool}
pure func withOne(acc:L1,lo:float,c:float -> float) -> L1 = {acc|lower:acc.lower++[\v. lo-c(v)]}
pure func total(ln:L1,v:float) -> float = match ln.lower { [] => 0.0, f::rest => f(v) }
export pure func run(x:float) -> float {
 let ln=withOne({lower:[],empty:true},1.0,\v. v+x);
 total(ln,1.0)
}
`,
			want: "",
		},
		{
			name: "2314_eleven_constant_closure",
			mod:  "eleven",
			src: `module eleven
type L1 = {lower:[float -> float],empty:bool}
pure func withOne(acc:L1,lo:float,c:float -> float) -> L1 = {acc|lower:acc.lower++[\v. v*2.0]}
pure func total(ln:L1,v:float) -> float = match ln.lower { [] => 0.0, f::rest => f(v) }
export pure func run(x:float) -> float {
 let ln=withOne({lower:[],empty:true},1.0,\v. v+x);
 total(ln,1.0)
}
`,
			want: "",
		},
		{
			name: "2314_eight_dead_field_closed",
			mod:  "eight",
			src: `module eight
type L2b = {lower:[float -> float],upper:[float -> float ! {}],empty:bool}
pure func noLines() -> L2b = {lower:[],upper:[],empty:false}
pure func withBand(acc:L2b,lo:float,c:float -> float) -> L2b = {acc|lower:acc.lower++[\v. lo-c(v)]}
pure func total(ln:L2b,v:float) -> float = match ln.lower { [] => 0.0, f::rest => f(v) }
pure func twice(rule:int -> float) -> float = rule(1)+rule(2)
export pure func run(x:float) -> float {
 let found=\v. v+x;
 let ln=withBand(noLines(),1.0,found);
 twice(\n. total(ln,1.0))
}
`,
			want: "",
		},
		{
			name: "2314_six_soundness_guard_io_stored",
			mod:  "six",
			src: `module six
import std/io (println)
type L1 = {lower:[float -> float],empty:bool}
pure func tot(l:L1,v:float) -> float = match l.lower { [] => 0.0, f::rest => f(v) }
func logIt(x:float) -> float ! {IO} = { let _ = println("boom"); x }
export pure func run() -> float = tot({lower:[logIt],empty:true},1.0)
`,
			want: "Missing effects: IO",
		},
		// #2547: alias tail freshened per use
		{
			name: "2547_a7_alias_per_use_tails_concrete",
			mod:  "a7",
			src: `module a7
import std/io (println)
import std/env (getEnvOr)
func leak(x: int) -> int ! {IO, Env} { println(getEnvOr("HOME", "unset")); x }
func quiet(x: int) -> int ! {IO} { println(show(x)); x }
type W = { f: int -> int ! {IO} }
export func main() -> int ! {IO, Env} {
  let w1: W = {f: leak};
  let w2: W = {f: quiet};
  w2.f(1)
}
`,
			want: "",
		},
		{
			name: "2547_a7_alias_per_use_tails_implicit",
			mod:  "a7b",
			src: `module a7b
import std/io (println)
import std/env (getEnvOr)
func leak(x: int) -> int ! {IO, Env} { println(getEnvOr("HOME", "unset")); x }
type W = { f: int -> int }
func id(x: int) -> int = x
export func main() -> int ! {IO, Env} {
  let w1: W = {f: leak};
  let w2: W = {f: id};
  w2.f(1)
}
`,
			want: "",
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			err := checkModuleSource(t, c.mod, c.src)
			if c.want == "" {
				if err != nil {
					t.Fatalf("must check clean, got: %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("want error containing %q, got: %v", c.want, err)
			}
		})
	}
}

// #2552 (C6): builtin schemes must quantify their effect-row variables so the
// global TypeEnv carries no free `e` that collides with user-written `! {e}`.
func TestBuiltinGlobalEnvNoUnquantifiedEffectRowVars(t *testing.T) {
	free := types.NewTypeEnvWithBuiltins().FreeEffectRowVars()
	if len(free) != 0 {
		t.Fatalf("global builtin TypeEnv has unquantified effect row vars: %v", free)
	}
}
