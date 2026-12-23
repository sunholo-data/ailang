package runner

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"
)

// M-VM-COVERAGE G3: a module-level value binding read on the VM is its
// value. The VM used to read it as a closure and fail mid-run with
// `arith ADD: type mismatch Closure vs Int`, after "start" was printed.
// `scale` is the shape the soundness agent reported: a float constant read
// inside a non-main function (`arith MUL: type mismatch Float vs Closure`).
func TestModuleLevelValueOnVM(t *testing.T) {
	source := `module caf_values
import std/io (println)

let base = 40 + 1
let derived = base * 2
let names = ["a", "b"]
let quad = \y. y * 4
let halfF = 2.0

func scale(x: float) -> float = x * halfF

export func main() -> () ! {IO} = {
  println("start");
  println(show(base + 1));
  println(show(derived));
  println(show(names));
  println(show(quad(base)));
  println(show(scale(3.0)))
}
`
	file := filepath.Join(t.TempDir(), "caf_values.ail")
	const want = "start\n42\n82\n[\"a\", \"b\"]\n164\n6.0\n"
	for _, engine := range allEngines {
		t.Run(engine, func(t *testing.T) {
			if got := runOnEngine(t, file, source, engine); got != want {
				t.Fatalf("stdout = %q, want %q", got, want)
			}
		})
	}
}

// The VM keeps a module-level value after its first read, so everything derived
// from it must leave it as it was, including on a second read.
func TestModuleLevelValueIsShared(t *testing.T) {
	source := `module shared_values
import std/io (println)
import std/array as A
import std/map as M

type Box = { n: int, xs: [int] }

let arr = A.make(3, 7)
let table = M.fromList([(1, "a")])
let xs = [1, 2]
let box = { n: 1, xs: xs }

func round(k: int) -> () ! {IO} = {
  println(show((A.set(arr, 0, k), arr)));
  println(show((M.size(M.insert(table, k, "b")), M.size(table))));
  println(show((k :: xs, xs ++ [k], xs)));
  println(show(({ box | n: k }, box)))
}

export func main() -> () ! {IO} = { round(8); round(9) }
`
	file := filepath.Join(t.TempDir(), "shared_values.ail")
	want := runOnEngine(t, file, source, "eval")
	if !strings.Contains(want, "([9, 1, 2], [1, 2, 9], [1, 2])") {
		t.Fatalf("evaluator output is not what this test is about:\n%s", want)
	}
	for _, engine := range allEngines {
		if got := runOnEngine(t, file, source, engine); got != want {
			t.Errorf("%s:\n%s\nwant:\n%s", engine, got, want)
		}
	}
}

// M-VM-COVERAGE G4 safety net (design doc V14): native `main` prints, then
// passes a user ADT to an evaluator-only function. The bridge cannot carry
// the ADT, and the failure used to arrive after "start" had been printed, so
// the run could not be replayed and exited 1. Now the compiler sees the edge:
// --bytecode runs the whole program on the evaluator, and --strict-bytecode
// refuses before any effect.
func TestUnbridgeableEdgeFallsBackBeforeEffects(t *testing.T) {
	source := `module adt_bridge
import std/io (println)
import std/list (takeFlatMap)

type Dir = U | D

func step(d: Dir, n: int) -> int {
  let one = takeFlatMap(1, \x. [x], [n]);
  match d {
    U => n,
    D => 0 - n
  }
}

export func main() -> () ! {IO} {
  println("start");
  println(show(step(U, 5)))
}
`
	file := filepath.Join(t.TempDir(), "adt_bridge.ail")
	const want = "start\n5\n"
	for _, engine := range []string{"eval", "bytecode"} {
		if got := runOnEngine(t, file, source, engine); got != want {
			t.Errorf("%s: stdout = %q, want %q", engine, got, want)
		}
	}

	var out bytes.Buffer
	rt, res := terminalFixtureRuntime(t, file, source, strings.NewReader(""), &out)
	err := ExecuteModuleEntrypoint(rt, ModuleExecParams{
		Filename: file, Iface: res.Interface, Modules: res.Modules, Entry: "main", ArgsJSON: "null",
		NoPrint: true, Quiet: true, PipelineResult: &res, BytecodeMode: true, StrictBytecode: true,
	})
	if err == nil || !strings.Contains(err.Error(), "cannot cross the VM/evaluator bridge") {
		t.Fatalf("strict: err = %v, want a refusal naming the bridge", err)
	}
	if out.Len() != 0 {
		t.Fatalf("strict: %q was printed before the refusal; it must refuse before any effect", out.String())
	}
}

// A user type inside an Option or Result from an evaluator-only function
// cannot cross either. The check used to look at "Option" alone, so the
// program printed "start" and then failed on the VM only.
func TestUserTypeInsideOptionFallsBackBeforeEffects(t *testing.T) {
	const decls = `
import std/io (println)
import std/option (Option, Some, None)
import std/result (Result, Ok, Err)
import std/list (takeFlatMap)

type Color = Red | Green(int)
type Pixel = { c: Color, n: int }

func n1(n: int) -> int = match takeFlatMap(1, \x. [x], [n]) { x :: _ => x, [] => 0 }
`
	cases := map[string]struct{ body, want string }{
		"option": {`func pick(n: int) -> Option[Color] { let _ = takeFlatMap(1, \x. [x], [n]); Some(Green(n)) }
export func main() -> () ! {IO} = { println("start"); println(match pick(5) { Some(Green(k)) => show(k), _ => "none" }) }`, "start\n5\n"},
		"result": {`func pick(n: int) -> Result[Color, string] { let _ = takeFlatMap(1, \x. [x], [n]); Ok(Red) }
export func main() -> () ! {IO} = { println("start"); println(match pick(5) { Ok(Red) => "red", _ => "other" }) }`, "start\nred\n"},
		"record": {`func pick(n: int) -> Option[Pixel] { let _ = takeFlatMap(1, \x. [x], [n]); Some({ c: Red, n: n }) }
export func main() -> () ! {IO} = { println("start"); println(match pick(5) { Some(p) => show(p.n), None => "none" }) }`, "start\n5\n"},
		"plain option": {`func pick(n: int) -> Option[int] { let _ = takeFlatMap(1, \x. [x], [n]); Some(n) }
export func main() -> () ! {IO} = { println("start"); println(match pick(5) { Some(k) => show(k), None => "none" }) }`, "start\n5\n"},
	}
	for name, tc := range cases {
		mod := "opt_" + strings.ReplaceAll(name, " ", "_")
		file := filepath.Join(t.TempDir(), mod+".ail")
		for _, engine := range []string{"eval", "bytecode"} {
			if got := runOnEngine(t, file, "module "+mod+"\n"+decls+tc.body+"\n", engine); got != tc.want {
				t.Errorf("%s on %s: stdout = %q, want %q", name, engine, got, tc.want)
			}
		}
	}
}
