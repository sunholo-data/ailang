package runner

import (
	"context"
	"fmt"
	"github.com/sunholo-data/ailang/internal/kernel"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/sunholo-data/ailang/internal/bytecode"
)

// TestKernelRegisterPressure divides while more values are live than the CPU has
// registers. wazero 1.12.0 on arm64 then loses the quotient of a remainder
// (wazero issue 2588, fixed after that release in 2508).
func TestKernelRegisterPressure(t *testing.T) {
	for _, op := range []string{"i % m", "i / m", "(i * 7) % (m + 1) + i / m", "floatToInt(intToFloat(i) / 2.0) % m", "if i % 2 == 0 then i % m else i / m", "i % 7"} {
		for _, live := range []int{4, 12, 20, 24, 28, 34, 40} {
			var params, args, lets, sum strings.Builder
			for k := range live {
				fmt.Fprintf(&params, ", v%d: int", k)
				fmt.Fprintf(&args, ", n + %d", k)
				fmt.Fprintf(&lets, "let w%d = v%d * %d; ", k, k, k+3)
				fmt.Fprintf(&sum, " + w%d", k)
			}
			e := kernelProgram(t, "pressure", fmt.Sprintf(`import std/list as L
import std/math (floatToInt, intToFloat)
pure func f(n: int, m: int%s) -> int = { %slet s = L.foldl(\s i. if s > 1000000 then s - i else s * 2 + (%s), 1, L.range(0, n)); s%s }
export pure func go_f(n: int, m: int) -> int = f(n, m%s)
`, &params, &lets, op, &sum, &args))
			mustCompile(t, e, "f")
			on := bothEngines(t, e)
			for _, in := range [][2]int64{{1, 13}, {4, 13}, {5, 13}, {40, 7}, {40, 7}, {9, -4}, {3, 0}} {
				sameOnBoth(t, on, "go_f", bytecode.NewInt(in[0]), bytecode.NewInt(in[1]))
			}
		}
	}
}

const kernelShared = `import std/array as A
import std/list as L
pure func e1(n: int, k: int) -> ([int], [int]) = {
  let e = L.foldl(\acc i. { let t = L.range(0, 50); if L.length(t) > 3 then acc ++ [] else acc }, [], L.range(0, n));
  (e, L.map(\x. x * k, L.range(0, 20000)))
}
export pure func go_e1(n: int) -> ([int], [int]) = e1(n, 1000003000000007)
pure func e2(w: int) -> ([int], [int]) = {
  let e = L.foldl(\acc i. L.flatMap(\j. acc, L.range(0, 50)), [], L.range(0, 1));
  let ks = L.map(\x. if x % 2 == 0 then w else 0, L.range(0, 1000));
  let z = 77 :: e;
  (z, L.filter(\x. x != 0 && x != w, ks))
}
export pure func go_e2(n: int) -> ([int], [int]) = e2(1248)
pure func e3(n: int) -> [int] = L.foldl(\acc i. L.flatMap(\j. acc, [i, i]), [], L.range(0, n))
export pure func go_e3(n: int) -> [int] = e3(n)
pure func e4(n: int) -> ([int], [int]) = L.foldl(\s i. match s { (a, b) => (i :: a, b ++ []) }, ([], []), L.range(0, n))
export pure func go_e4(n: int) -> ([int], [int]) = e4(n)
pure func e5(n: int) -> [[int]] = L.map(\i. [] ++ [], L.range(0, n))
export pure func go_e5(n: int) -> [[int]] = e5(n)
pure func add(x: [int], acc: [[int]]) -> [[int]] = x :: acc
pure func viaCall(n: int) -> [[int]] = L.foldl(\acc i. add([i], acc), [], L.range(0, n))
export pure func go_viaCall(n: int) -> [[int]] = viaCall(n)
pure func viaLoop(n: int) -> [[int]] = L.foldl(\acc i. L.foldl(\a j. [i, j] :: a, acc, L.range(0, 3)), [], L.range(0, n))
export pure func go_viaLoop(n: int) -> [[int]] = viaLoop(n)
pure func waste(n: int, acc: [[int]]) -> [[int]] = L.foldl(\a i. { let t = L.map(\x. x + i, L.range(0, 300)); [i, L.length(t)] :: a }, acc, L.range(0, n))
pure func wasteTwice(n: int) -> [[int]] = { let a = waste(n, []); waste(n, add([n], waste(n, a))) }
export pure func go_wasteTwice(n: int) -> [[int]] = wasteTwice(n)
pure func deep(n: int, acc: [[int]]) -> [[int]] = if n <= 0 then acc else { let r = deep(n - 1, [n] :: acc); if n % 3 == 0 then [n, n] :: r else r }
export pure func go_deep(n: int) -> [[int]] = deep(n, [])
pure func branch(n: int, acc: [[int]]) -> ([[int]], [[int]]) = { let a = add([1, n], acc); let b = add([2, n], acc); (add([3], a), L.foldl(\s i. add([i], s), b, L.range(0, n))) }
export pure func go_branch(n: int) -> ([[int]], [[int]]) = branch(n, viaCall(n))
pure func tails(xs: [int], acc: [[int]]) -> [[int]] = match xs { [] => acc, x :: rest => tails(rest, xs :: acc) }
pure func suffixes(n: int) -> [[int]] = tails(L.range(0, n), [])
export pure func go_suffixes(n: int) -> [[int]] = suffixes(n)
pure func cuts(xs: [int]) -> [[int]] = L.flatMap(\i. [L.take(i, xs), L.drop(i, xs), L.take(3, L.drop(i, xs))], L.range(0, L.length(xs)))
export pure func go_cuts(n: int) -> [[int]] = cuts(L.range(0, n))
pure func sums(xss: [[int]], rows: [[[int]]], xs: [int], ys: Array[int]) -> [int] =
  [A.length(ys), L.length(xs)] ++ L.map(\x. L.foldl(\s y. s * 3 + y, 7, x), xss) ++ L.map(\r. L.length(r) + L.length(L.headOr(r, [])), rows)
export func go_sums(n: int) -> [int] = {
  let xs = L.map(\i. i * i, L.range(0, n));
  let ts = L.flatMap(\i. [L.drop(n - i, xs), L.take(i, xs), L.take(2, L.drop(i, xs)), i :: xs], L.range(0, n));
  sums(ts, L.map(\i. L.drop(i, ts), L.range(0, n)), L.drop(2, xs), A.fromList(xs))
}
`

// TestKernelSharedLists covers what a review of M-KERNEL-LIST-MEMORY found:
// empty lists of unknown type, :: on a list made before a call or loop, and
// lists that are parts of one another.
func TestKernelSharedLists(t *testing.T) {
	fns := []string{"e1", "e2", "e3", "e4", "e5", "viaCall", "viaLoop", "wasteTwice", "deep", "branch", "suffixes", "cuts", "sums"}
	e := kernelProgram(t, "shared", kernelShared)
	mustCompile(t, e, fns...)
	for _, stress := range []bool{false, true} {
		on := enginesWith(t, e, stress)
		for _, fn := range fns {
			for _, n := range []int64{0, 1, 2, 3, 7, 30, 120} {
				sameOnBoth(t, on, "go_"+fn, bytecode.NewInt(n))
			}
		}
	}
}

// TestKernelSharedListsAreLinear bounds the work and memory, not the time: 64 MB
// for lists that took hundreds when each view or call copied them.
func TestKernelSharedListsAreLinear(t *testing.T) {
	e := kernelProgram(t, "shared", kernelShared)
	m, err := kernel.Compile(e.Source, kernel.Options{All: true, MaxPages: 1024})
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	call := func(fn string, n int, args ...bytecode.Value) bytecode.Value {
		t.Helper()
		if args == nil {
			args = []bytecode.Value{bytecode.NewInt(int64(n))}
		}
		var before, after runtime.MemStats
		runtime.ReadMemStats(&before)
		start := time.Now()
		v, out, err := m.Funcs["bench/shared."+fn].Call(context.Background(), args, 1, 100_000)
		runtime.ReadMemStats(&after)
		mb := (after.TotalAlloc - before.TotalAlloc) >> 20
		t.Logf("%s(%d): %v, %d MB on the Go heap", fn, n, time.Since(start), mb)
		if out != kernel.Done || err != nil || mb > 64 {
			t.Errorf("%s(%d): %v, %v, %d MB", fn, n, out, err, mb)
		}
		return v
	}
	call("viaCall", 50_000)
	call("viaLoop", 20_000)
	call("waste", 0, bytecode.NewInt(50_000), call("viaCall", 20_000))
	views := call("suffixes", 20_000)
	none := bytecode.NewList(nil)
	call("sums", 0, views, none, none, bytecode.NewIntArray(nil))
}

// TestKernelFirstElement: wazero 1.12.0 on amd64 gets 0 >= (x & mask) wrong for
// unsigned numbers (wazero issue 2620), and the check of an index is such a
// comparison. Here the index is 0 and the length comes from a mask.
func TestKernelFirstElement(t *testing.T) {
	e := kernelProgram(t, "first", `import std/array as A
import std/list as L
pure func made(n: int) -> int = { let a = A.fromList(L.range(7, 7 + (n & 255))); L.foldl(\s i. s + A.get(a, 0), 0, L.range(0, 3)) }
export pure func go_made(n: int) -> int = made(n)
pure func given(a: Array[int], n: int) -> int = L.foldl(\s i. s * 3 + A.get(a, 0) + A.get(A.set(a, 0, i), 0), 0, L.range(0, n))
export pure func go_given(a: Array[int], n: int) -> int = given(a, n)
`)
	mustCompile(t, e, "made", "given")
	on := bothEngines(t, e)
	for _, n := range []int64{5, 1, 255, 256, 0, 261, -1} {
		sameOnBoth(t, on, "go_made", bytecode.NewInt(n))
	}
	for _, a := range []bytecode.Value{intArray(4), intArray(4, 5, 6, 7, 8), intArray()} {
		sameOnBoth(t, on, "go_given", a, bytecode.NewInt(4))
	}
}
