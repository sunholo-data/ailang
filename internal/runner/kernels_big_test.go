package runner

import (
	"context"
	"errors"
	"fmt"
	"math/rand"
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/sunholo-data/ailang/internal/bytecode"
	"github.com/sunholo-data/ailang/internal/kernel"
	"github.com/sunholo-data/ailang/internal/vm"
)

// The programs here use enough memory for compiled code to free some without
// Options.Stress, which the small ones of TestKernelRandomPrograms rarely do.

const kernelBig = `import std/array as A
import std/list as L
type Q = {f: bool, v: [int], g: bool}
type R = {xs: [[int]], ys: [int], n: int}
pure func mk(n: int, k: int) -> [int] = L.map(\x. x * k + n, L.range(0, n % 97))
-- record of lists through a self tail call, one list aliasing the other
pure func e1(r: R, k: int) -> R = if k == 0 then r else e1({xs: r.ys :: L.take(40, r.xs), ys: L.map(\x. x + k, L.headOr(L.reverse(r.xs), [k])), n: r.n + L.length(r.ys)}, k - 1)
export pure func go_e1(n: int) -> R = e1({xs: [], ys: [1, 2, 3], n: n}, n)
-- swap two lists of lists
pure func e2(a: [[int]], b: [[int]], k: int) -> ([[int]], [[int]]) = if k == 0 then (a, b) else e2(b, mk(k, 3) :: L.drop(1, L.take(30, a)), k - 1)
export pure func go_e2(n: int) -> ([[int]], [[int]]) = e2([[1]], [], n)
-- three levels, shared rows
pure func e3(n: int) -> [[[int]]] = L.foldl(\acc i. { let r = mk(i, 7); let rs = [r, r, L.drop(3, r), i :: r]; L.take(25, rs :: L.map(\q. L.take(4, r :: q), acc)) }, [[[0]]], L.range(0, n))
export pure func go_e3(n: int) -> [[[int]]] = e3(n)
-- filter with predicate that allocates, elements are lists, inside fold
pure func e4(n: int) -> [[int]] = L.foldl(\acc i. L.filter(\q. L.length(L.map(\x. x + i, q)) % 7 != 3, L.map(\q. i :: L.take(60, q), mk(i, 2) :: L.take(50, acc))), [[1]], L.range(0, n))
export pure func go_e4(n: int) -> [[int]] = e4(n)
-- flatMap of lists of lists in a tail call
pure func e5(q: [[int]], k: int) -> [[int]] = if k == 0 then q else e5(L.take(30, L.flatMap(\r. [k :: r, L.take(9, r), []], q)), k - 1)
export pure func go_e5(n: int) -> [[int]] = e5([[5, 6], []], n)
-- mapAccum with lists in the state / in elements, records
pure func e6(n: int) -> ([(int, bool)], ([[int]], [int])) = L.mapAccumL(\s i. match s { (a, b) => ((L.length(a), i % 2 == 0), (b :: L.take(20, a), L.take(33, i :: L.headOr(a, [])))) }, ([], []), L.range(0, n))
export pure func go_e6(n: int) -> ([(int, bool)], ([[int]], [int])) = e6(n)
pure func e7(n: int) -> ([([int], int, [int])], int) = L.mapAccumL(\s i. { let r = mk(s, i); ((L.drop(2, r), s, i :: r), (s * 31 + L.length(r)) % 1000) }, 5, L.range(0, n))
export pure func go_e7(n: int) -> ([([int], int, [int])], int) = e7(n)
-- one branch changes nothing for a long time
pure func e8(a: [[int]], b: [int], k: int) -> [[int]] = if k == 0 then b :: a else if k % 500 == 0 then e8(L.take(20, L.map(\x. x * k, b) :: a), b, k - 1) else if L.length(mk(k, 5)) == 200 then e8([], b, k - 1) else e8(a, L.take(10, k :: b), k - 1)
export pure func go_e8(n: int) -> [[int]] = e8([], [9], n)
-- recursion that returns lists of lists, garbage in between
pure func e9(n: int) -> ([[int]], [int]) = if n == 0 then ([], []) else { let (a, b) = e9(n - 1); let g = mk(n * 13, 3); (L.take(3, g) :: a, L.length(g) :: b) }
export pure func go_e9(n: int) -> ([[int]], [int]) = e9(n)
-- arrays of lists and views
pure func e10(n: int) -> [Array[int]] = { let rows = A.fromList(L.map(\i. mk(i, 11), L.range(0, n))); L.map(\i. A.fromList(L.drop(i % 5, A.get(rows, (i * 7) % n))), L.range(0, n)) }
export pure func go_e10(n: int) -> [Array[int]] = e10(n)
-- cons on two views of one block, inside loops
pure func e11(n: int) -> [[int]] = L.foldl(\acc i. { let v = L.take(5, L.headOr(acc, [])); let w = L.drop(1, L.headOr(acc, [])); let p = i :: v; let q = -i :: v; let u = 100 :: w; L.take(40, p :: q :: L.take(200, u) :: acc) }, [], L.range(0, n))
export pure func go_e11(n: int) -> [[int]] = e11(n)
-- sort of merge: queue with nested folds, any and all
pure func e12(n: int) -> [int] = L.foldl(\acc i. if L.any(\x. L.length(x :: acc) > 90, acc) then L.drop(45, acc) else if L.all(\x. L.foldl(\s y. s + y, x, mk(x, 1)) >= 0, acc) then L.foldl(\a j. j * i :: a, acc, L.range(0, 3)) else acc ++ [i], [4], L.range(0, n))
export pure func go_e12(n: int) -> [int] = e12(n)
-- the callee keeps a caller's block and grows it
pure func put2(a: [int], x: int) -> ([int], [int]) = (x :: a, x + 1 :: a)
pure func e13(n: int) -> [([int], [int])] = L.foldl(\acc i. put2(match L.headOr(acc, ([], [])) { (p, q) => if i % 3 == 0 then L.take(30, p) else q }, i) :: L.take(12, acc), [], L.range(0, n))
export pure func go_e13(n: int) -> [([int], [int])] = e13(n)
-- bools and records of lists as elements
pure func e14(n: int) -> [Q] = L.foldl(\acc i. L.map(\r. {f: r.g, v: L.take(12, i :: r.v), g: not r.f}, {f: i % 2 == 0, v: mk(i, 1), g: true} :: L.take(17, acc)), [{f: true, v: [1], g: false}], L.range(0, n))
export pure func go_e14(n: int) -> [Q] = e14(n)
`

func TestKernelBigLists(t *testing.T) {
	e := kernelProgram(t, "big", kernelBig)
	for _, stress := range []bool{false, true} {
		on, sizes := enginesWith(t, e, stress), []int64{1, 2, 9, 60, 700}
		if stress {
			sizes = sizes[:4]
		}
		for i := 1; i <= 14; i++ {
			for _, n := range sizes {
				sameOnBoth(t, on, fmt.Sprint("go_e", i), bytecode.NewInt(n))
			}
		}
	}
}

// TestKernelBigRandomPrograms is TestKernelRandomPrograms with lists of hundreds
// of elements. Some programs then run for ever: those do not count.
func TestKernelBigRandomPrograms(t *testing.T) {
	first, _ := strconv.Atoi(os.Getenv("KERNEL_SEED"))
	programs := 15
	if n, err := strconv.Atoi(os.Getenv("KERNEL_PROGRAMS")); err == nil {
		programs = n
	}
	ranges := regexp.MustCompile(`L\.range\(0, (\d)\)`)
	calls, slow := 0, 0
	for seed := first; seed < first+programs; seed++ {
		g := &programGen{r: rand.New(rand.NewSource(int64(seed)))}
		src := ranges.ReplaceAllString(g.program(), "L.range(0, ${1}0 * 9)")
		src = strings.ReplaceAll(src, "L.take(40,", "L.take(1500,")
		src = strings.ReplaceAll(src, "n > 9 then", "n > 60 then")
		e := kernelProgram(t, "random", src)
		run := func(fn string, a, b int64, limit time.Duration, o *kernel.Options) (bytecode.Value, error) {
			ctx, cancel := context.WithTimeout(context.Background(), limit)
			defer cancel()
			return kernelCall(t, e, o, ctx, fn, bytecode.NewInt(a), bytecode.NewInt(b))
		}
		for _, f := range g.funcs {
			for _, in := range [][2]int64{{3, 7}, {50, 2}, {-1, 60}} {
				want, errV := run("go_"+f.name, in[0], in[1], 300*time.Millisecond, nil)
				if errors.Is(errV, context.DeadlineExceeded) || errV != nil && strings.Contains(errV.Error(), "deadline") {
					slow++
					continue
				}
				calls++
				got, errK := run("go_"+f.name, in[0], in[1], 20*time.Second, &kernel.Options{MaxPages: 8000})
				if fmt.Sprint(errV) != fmt.Sprint(errK) || errV == nil && vm.Show(want) != vm.Show(got) {
					t.Fatalf("seed %d: %s%v differs: %v, %v\n%s", seed, f.name, in, errV, errK, src)
				}
			}
		}
	}
	t.Logf("%d calls, %d too slow on the VM", calls, slow)
	if calls < programs*6 {
		t.Error("too few programs finish")
	}
}
