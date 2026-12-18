package pipeline

import (
	"strings"
	"testing"
)

// #2074: a LOCAL let-rec lambda that is both recursive and effectful — the
// standard read/print loop — failed with "same row variable with different
// extensions" after #1958 M1 (ad9aabc57). Top-level recursive functions, pure
// local recursion and non-recursive effectful lambdas were unaffected.
func TestEffectUnionResolve_LocalRecursiveEffectfulLetRec(t *testing.T) {
	const header = "module union_resolve\nimport std/io (println, readLine)\n"
	for _, tt := range []struct {
		name, src string
		reject    bool
	}{
		{"print loop", `export func main() -> () ! {IO} {
  letrec output = \k. if k > 3 then () else { println(show(k)); output(k + 1) };
  output(1)
}`, false},
		{"print loop over a captured bound", `export func main() -> () ! {IO} {
  let limit = 3;
  letrec output = \k. {
    if k > limit then ()
    else {
      let line = show(k);
      println(line);
      output(k + 1)
    }
  };
  output(1);
  println("done")
}`, false},
		{"read loop with an accumulator", `export func main() -> () ! {IO} {
  letrec go = \n acc. if n == 0 then acc else { let l = readLine(); go(n - 1, acc ++ [l]) };
  let xs = go(2, []);
  println(show(xs))
}`, false},
		{"curried read loop", `func readRows(n: int) -> [string] ! {IO} {
  letrec loop = \i. \acc.
    if i >= n then acc
    else {
      let line = readLine();
      loop(i + 1)(acc ++ [line])
    };
  loop(0)([])
}
export func main() -> () ! {IO} = println(show(readRows(2)))`, false},
		{"curried IO loop inside a pure func is still rejected", `pure func bad(n: int) -> () {
  letrec loop = \i. \acc. if i > n then () else { println(acc); loop(i + 1)(acc) };
  loop(1)("x")
}`, true},
		{"recursive IO loop inside a pure func is still rejected", `pure func bad(n: int) -> () {
  letrec output = \k. if k > n then () else { println(show(k)); output(k + 1) };
  output(1)
}`, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			err := checkModuleSource(t, "union_resolve", header+tt.src+"\n")
			if !tt.reject {
				if err != nil {
					t.Fatal(err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), "IO") {
				t.Fatalf("a pure func must not run IO through a local loop: %v", err)
			}
		})
	}
}

// TestEffectUnionResolve_RecursiveCallbackToPureHOFRejected verifies that an
// effectful function in a recursive or mutually-recursive group cannot be
// smuggled into a pure HOF callback (e.g. std/list.map) via a wrapper lambda.
func TestEffectUnionResolve_RecursiveCallbackToPureHOFRejected(t *testing.T) {
	const header = "module mutrec_cb\nimport std/list (map, mapE)\nimport std/fs (fileExists)\n"
	for _, tt := range []struct {
		name, src string
		reject    bool
	}{
		{
			name: "mutually recursive effectful callee in map callback is rejected",
			src: `func a(ps: [string], depth: int) -> [int] ! {FS} =
  if depth > 1 then [] else map(\p. b(p, depth), ps)
func b(p: string, depth: int) -> int ! {FS} =
  if fileExists(p) then 1 + listSum(a([p], depth + 1)) else 0
pure func listSum(xs: [int]) -> int = match xs { [] => 0, x :: r => x + listSum(r) }
export func main() -> () ! {IO, FS} = println(show(a(["/tmp"], 0)))`,
			reject: true,
		},
		{
			name: "directly recursive effectful callee in map callback is rejected",
			src: `func a(ps: [string], depth: int) -> [int] ! {FS} =
  if depth > 1 then []
  else if fileExists("/tmp") then map(\p. listSum(a([p], depth + 1)), ps)
  else []
pure func listSum(xs: [int]) -> int = match xs { [] => 0, x :: r => x + listSum(r) }
export func main() -> () ! {IO, FS} = println(show(a(["/tmp"], 0)))`,
			reject: true,
		},
		{
			name: "mutually recursive callee called twice in map callback is rejected",
			src: `func a(ps: [string], depth: int) -> [int] ! {FS} =
  if depth > 1 then [] else map(\p. b(p, depth) + b(p, depth), ps)
func b(p: string, depth: int) -> int ! {FS} =
  if fileExists(p) then 1 + listSum(a([p], depth + 1)) else 0
pure func listSum(xs: [int]) -> int = match xs { [] => 0, x :: r => x + listSum(r) }
export func main() -> () ! {IO, FS} = println(show(a(["/tmp"], 0)))`,
			reject: true,
		},
		{
			name: "both mutually recursive callees in map callback are rejected",
			src: `func a(ps: [string], depth: int) -> [int] ! {FS} =
  if depth > 1 then [] else map(\p. b(p, depth) + listSum(a([p], depth + 1)), ps)
func b(p: string, depth: int) -> int ! {FS} =
  if fileExists(p) then 1 + listSum(a([p], depth + 1)) else 0
pure func listSum(xs: [int]) -> int = match xs { [] => 0, x :: r => x + listSum(r) }
export func main() -> () ! {IO, FS} = println(show(a(["/tmp"], 0)))`,
			reject: true,
		},
		{
			name: "local unannotated recursive effectful callee in map callback is rejected",
			src: `export func main() -> () ! {IO, FS} {
  letrec go = \p. if fileExists(p) then 1 else 0;
  println(show(map(\p. go(p), ["/tmp"])))
}`,
			reject: true,
		},
		{
			name: "mutually recursive effectful callee in mapE callback is accepted",
			src: `func a(ps: [string], depth: int) -> [int] ! {FS} =
  if depth > 1 then [] else mapE(\p. b(p, depth), ps)
func b(p: string, depth: int) -> int ! {FS} =
  if fileExists(p) then 1 + listSum(a([p], depth + 1)) else 0
pure func listSum(xs: [int]) -> int = match xs { [] => 0, x :: r => x + listSum(r) }
export func main() -> () ! {IO, FS} = println(show(a(["/tmp"], 0)))`,
			reject: false,
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			err := checkModuleSource(t, "mutrec_cb", header+tt.src+"\n")
			if !tt.reject {
				if err != nil {
					t.Fatalf("expected valid program to pass, got: %v", err)
				}
				return
			}
			if err == nil {
				t.Fatalf("expected effect error for FS callback passed to pure map, got nil")
			}
			if !strings.Contains(err.Error(), "FS") {
				t.Fatalf("expected error mentioning FS effect, got: %v", err)
			}
		})
	}
}
