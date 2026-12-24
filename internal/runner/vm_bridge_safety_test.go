package runner

import (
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
