package runner

import (
	"context"
	"math"
	"math/rand"
	"testing"

	"github.com/sunholo-data/ailang/internal/bytecode"
	"github.com/sunholo-data/ailang/internal/kernel"
	"github.com/sunholo-data/ailang/internal/vm"
)

const kernelSort = `import std/list as L
type M = {id: int, finish: int, w: float, tags: [int]}
pure func num(a: int, b: int) -> int = if a < b then -1 else if a > b then 1 else 0
pure func plain(xs: [int], k: int) -> [int] = L.sortBy(num, xs)
export pure func go_plain(xs: [int], k: int) -> [int] = plain(xs, k)
pure func stable(xs: [int], k: int) -> [(int, int)] = L.sortBy(\(a, _) (b, _). a % 4 - b % 4, L.zip(xs, L.range(0, L.length(xs))))
export pure func go_stable(xs: [int], k: int) -> [(int, int)] = stable(xs, k)
-- no ordering at all: which pairs are asked, and in what order they move, shows
pure func chaos(xs: [int], k: int) -> [int] = L.sortBy(\a b. (a * 7919 + b * 104729 + a * b + k) % 3 - 1, xs)
export pure func go_chaos(xs: [int], k: int) -> [int] = chaos(xs, k)
pure func always(xs: [int], k: int) -> [int] = L.sortBy(\a b. k, xs)
export pure func go_always(xs: [int], k: int) -> [int] = always(xs, k)
pure func fails(xs: [int], k: int) -> [int] = L.sortBy(\a b. a - b + 0 / ((a * 31 + b * 17 + k) % 1009), xs)
export pure func go_fails(xs: [int], k: int) -> [int] = fails(xs, k)
pure func byFinish(a: M, b: M) -> int = if a.finish != b.finish then a.finish - b.finish else L.length(b.tags) - L.length(a.tags)
pure func records(xs: [int], k: int) -> [M] = L.sortBy(byFinish, L.map(\x. {id: x, finish: x % 7, w: 0.5, tags: L.range(0, x % 3)}, xs))
export pure func go_records(xs: [int], k: int) -> [M] = records(xs, k)
-- the comparator makes lists, and the elements are lists
pure func score(r: [int], k: int) -> int = L.foldl(\s x. s + x, 0, L.map(\x. x * k % 11, r))
pure func rows(xs: [int], k: int) -> [[int]] = L.sortBy(\a b. score(k :: a, k) - score(L.reverse(b), k), L.map(\x. L.range(0, x % 9), xs))
export pure func go_rows(xs: [int], k: int) -> [[int]] = rows(xs, k)
-- sorts in a fold, in a comparator, and of a sorted list
pure func again(xs: [int], k: int) -> ([int], [int]) = (L.foldl(\acc i. L.take(50, i :: L.sortBy(\a b. (a - b) * i, acc)), xs, L.range(0, 9)), L.sortBy(\a b. b - a, L.sortBy(num, xs)))
export pure func go_again(xs: [int], k: int) -> ([int], [int]) = again(xs, k)
pure func inner(xs: [int], k: int) -> [int] = L.sortBy(\a b. L.headOr(L.sortBy(num, [a % 5, b % 3, k]), 0) - b % 4, L.take(60, xs))
export pure func go_inner(xs: [int], k: int) -> [int] = inner(xs, k)
pure func texts(names: [string], a: string) -> [string] = L.sortBy(\x y. if x == y then 0 else if x == a then -1 else if y == a then 1 else 0, names)
export pure func go_texts(names: [string], a: string) -> [string] = texts(names, a)
pure func down(n: int) -> int = if n <= 0 then 0 else 1 + down(n - 1)
pure func depth(xs: [int], n: int) -> [int] = L.sortBy(\a b. down(n) + a - b - n, xs)
export pure func go_depth(xs: [int], n: int) -> [int] = depth(xs, n)
pure func under(xs: [int], n: int) -> int = if n <= 0 then L.headOr(depth(xs, 3), 0) else 1 + under(xs, n - 1)
export pure func go_under(xs: [int], n: int) -> int = under(xs, n)
`

func randomInts(r *rand.Rand, n, below int) bytecode.Value {
	vs := make([]bytecode.Value, n)
	for i := range vs {
		vs[i] = bytecode.NewInt(int64(r.Intn(below)))
	}
	return bytecode.NewList(vs)
}

// TestKernelSortMatchesVM: compiled code has its own copy of the algorithm of
// sort.SliceStable. That chaos agrees says that the two ask for the same pairs.
func TestKernelSortMatchesVM(t *testing.T) {
	e := kernelProgram(t, "sort", kernelSort)
	fns := []string{"plain", "stable", "chaos", "always", "fails", "records", "rows", "again", "inner"}
	mustCompile(t, e, append([]string{"texts", "depth", "under"}, fns...)...)
	r := rand.New(rand.NewSource(1))
	for _, stress := range []bool{false, true} {
		on := enginesWith(t, e, stress)
		failed, calls := 0, 0
		run := func(fn string, n, below int, k int64) {
			calls++
			if sameOnBoth(t, on, "go_"+fn, randomInts(r, n, below), bytecode.NewInt(k)) {
				failed++
			}
		}
		sizes := []int{0, 1, 2, 3, 19, 20, 21, 22, 39, 40, 41, 42, 60, 61, 80, 81, 82, 159, 161, 333}
		for _, fn := range fns {
			for _, n := range sizes {
				for k := range int64(3) {
					run(fn, n, 1000, k-1)
					run(fn, n, 5, k)
				}
			}
		}
		if failed < 5 || failed > calls/4 {
			t.Errorf("%d of %d calls fail: the comparator that fails is not covered well", failed, calls)
		}
		for n := range 400 {
			run("chaos", n, 1+r.Intn(1000), int64(n))
		}
		if !stress {
			for _, n := range []int{5000, 40_000} {
				run("plain", n, 1<<40, 0)
				run("stable", n, 1<<40, 0)
				run("chaos", n, 1<<20, 5)
			}
		}
	}
	on := bothEngines(t, e)
	text := func(s string) bytecode.Value { return bytecode.NewString(s) }
	names := bytecode.NewList([]bytecode.Value{text("b"), text("a"), text("naïve"), text(""), text("a"), text("c")})
	for _, a := range []string{"a", "", "c", "z"} {
		sameOnBoth(t, on, "go_texts", names, text(a))
	}
	// The recursion limit, to the frame: in the comparator, and in the call of sortBy.
	for n := int64(vm.DefaultMaxStack) - 20; n < int64(vm.DefaultMaxStack)+5; n++ {
		for _, fn := range []string{"go_depth", "go_under"} {
			for _, size := range []int{1, 2, 3} {
				on.renew()
				sameOnBoth(t, on, fn, randomInts(r, size, 9), bytecode.NewInt(n))
			}
		}
	}
}

// TestKernelSortIsEntered: the test above would pass if compiled code gave up
// and left each call to the VM. It also bounds the memory of many sorts.
func TestKernelSortIsEntered(t *testing.T) {
	e := kernelProgram(t, "sort", kernelSort+`
pure func many(xs: [int], k: int) -> int = L.foldl(\s i. s + L.headOr(L.sortBy(\a b. (a - b) * (i % 3 - 1), xs), 0), k, L.range(0, 3000))
pure func four(xs: [int], k: int) -> int = L.length(L.sortBy(num, xs)) + L.length(L.sortBy(num, xs)) + L.length(L.sortBy(num, xs)) + L.length(L.sortBy(num, xs))
`)
	mustCompile(t, e, "many", "four")
	m, err := kernel.Compile(e.Source, kernel.Options{MaxPages: 4})
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	xs := randomInts(rand.New(rand.NewSource(2)), 500, 1000)
	for _, fn := range []string{"plain", "stable", "chaos", "records", "rows", "again", "inner", "many"} {
		if _, out, err := m.Funcs["bench/sort."+fn].Call(context.Background(), []bytecode.Value{xs, bytecode.NewInt(1)}, 1, 1000); out != kernel.Done || err != nil {
			t.Errorf("%s: %v, %v", fn, out, err)
		}
	}
	// What a sort works in is freed with it: 192 KB hold the argument and four
	// results of 24 KB, and that once, but not four times.
	tight, err := kernel.Compile(e.Source, kernel.Options{MaxPages: 3, All: true})
	if err != nil {
		t.Fatal(err)
	}
	defer tight.Close()
	if _, out, err := tight.Funcs["bench/sort.four"].Call(context.Background(), []bytecode.Value{randomInts(rand.New(rand.NewSource(3)), 3000, 1000), bytecode.NewInt(1)}, 1, 1000); out != kernel.Done || err != nil {
		t.Errorf("four: %v, %v", out, err)
	}
}

const kernelContains = `import std/list as L
import std/option (Option, Some, None)
type S = SN | SA(int) | SB(int, float) deriving (Eq)
type P = {x: float, n: int, s: string} deriving (Eq)
type R = {rows: [[int]], a: [float], g: S} deriving (Eq)
pure func shape(x: float, n: int) -> S = if n % 3 == 0 then SN else if n % 3 == 1 then SA(n) else SB(n, x)
pure func ints(xs: [float], x: float, n: int) -> [bool] = [L.contains(L.range(0, 5), n), L.contains([], n), L.contains([n], n + 1), L.contains(L.map(\i. i * n, L.range(0, 9)), 8)]
export pure func go_ints(xs: [float], x: float, n: int) -> [bool] = ints(xs, x, n)
pure func floats(xs: [float], x: float, n: int) -> [bool] = [L.contains(xs, x), L.contains(xs, 0.0), L.contains(xs, -0.0), L.contains(L.drop(n, xs), x)]
export pure func go_floats(xs: [float], x: float, n: int) -> [bool] = floats(xs, x, n)
pure func bools(xs: [float], x: float, n: int) -> [bool] = [L.contains(L.map(\y. y < x, xs), n > 1), L.contains(L.map(\y. y == y, xs), false)]
export pure func go_bools(xs: [float], x: float, n: int) -> [bool] = bools(xs, x, n)
pure func pairs(xs: [float], x: float, n: int) -> [bool] = [L.contains(L.zip(L.range(0, 9), xs), (n, x)), L.contains(L.map(\y. (y, "a"), xs), (x, if n > 1 then "a" else "b"))]
export pure func go_pairs(xs: [float], x: float, n: int) -> [bool] = pairs(xs, x, n)
pure func recs(xs: [float], x: float, n: int) -> [bool] = { let ps: [P] = L.map(\y. {x: y, n: n, s: if y > 1.0 then "big" else "small"}, xs); [L.contains(ps, {x: x, n: n, s: "small"}), L.contains(ps, {x: x, n: 2, s: "big"})] }
export pure func go_recs(xs: [float], x: float, n: int) -> [bool] = recs(xs, x, n)
pure func shapes(xs: [float], x: float, n: int) -> [bool] = { let ss = L.map(\y. shape(y, n), xs) ++ [shape(x, n + 1)]; [L.contains(ss, SN), L.contains(ss, SA(n)), L.contains(ss, SB(n, x)), L.contains(ss, SB(n + 1, x)), L.contains(ss, SB(2, 0.0))] }
export pure func go_shapes(xs: [float], x: float, n: int) -> [bool] = shapes(xs, x, n)
pure func options(xs: [float], x: float, n: int) -> [bool] = { let os = L.map(\y. if y > 1.0 then Some(y) else None, xs); [L.contains(os, None), L.contains(os, Some(x)), L.contains(os, Some(0.0)), L.contains([L.head(xs)], None), L.contains([None, Some(n)], L.nth([1, 2], n))] }
export pure func go_options(xs: [float], x: float, n: int) -> [bool] = options(xs, x, n)
pure func lists(xs: [float], x: float, n: int) -> [bool] = {
  let rs = L.map(\i. L.range(0, i), L.range(0, 4));
  [L.contains(rs, L.range(0, n)), L.contains(rs, []), L.contains(L.drop(1, rs), []), L.contains(rs, [0, 2]), L.contains([xs], xs), L.contains([[xs], []], [L.take(n, xs)]), L.contains([[]], rs), L.contains([xs], x :: L.drop(1, xs))]
}
export pure func go_lists(xs: [float], x: float, n: int) -> [bool] = lists(xs, x, n)
pure func deep(xs: [float], x: float, n: int) -> [bool] = {
  let rs: [R] = L.map(\y. {rows: [[n], [], [1]], a: [y, x], g: shape(y, n)}, xs);
  [L.contains(rs, {rows: [[n], [], [1]], a: [x, x], g: shape(x, n)}), L.contains(rs, {rows: [[n], [1]], a: [x, x], g: shape(x, n)}), L.contains(rs, {rows: [[n], [], [2]], a: [x, x], g: SN})]
}
export pure func go_deep(xs: [float], x: float, n: int) -> [bool] = deep(xs, x, n)
-- the error of an element that comes after the one that is found
pure func early(xs: [float], x: float, n: int) -> bool = L.contains(L.map(\i. 6 / (i - 3), L.range(0, n)), -2)
export pure func go_early(xs: [float], x: float, n: int) -> bool = early(xs, x, n)
pure func used(xs: [float], x: float, n: int) -> [int] = L.filter(\d. not L.contains(L.map(\i. i * i % 7, L.range(0, n)), d), L.range(0, 9))
export pure func go_used(xs: [float], x: float, n: int) -> [int] = used(xs, x, n)
pure func unique(xs: [float], x: float, n: int) -> ([int], [int]) = (L.foldl(\seen i. if L.contains(seen, i * i % 7) then seen else i * i % 7 :: seen, [], L.range(0, n * 3)), L.foldl(\best i. L.take(3, i * 5 % 7 :: L.sortBy(\a b. b - a, best)), [], L.range(0, n * 3)))
export pure func go_unique(xs: [float], x: float, n: int) -> ([int], [int]) = unique(xs, x, n)
pure func texts(xs: [string], x: string) -> (bool, bool, bool, bool) = (L.contains(xs, x), L.contains(L.drop(2, xs), x), L.contains(L.map(\s. if s == x then "hit" else s, xs), "hit"), L.contains("lit" :: xs, "lit"))
export pure func go_texts(xs: [string], x: string) -> (bool, bool, bool, bool) = texts(xs, x)
`

// TestKernelContains compares contains with the VM's equality for every kind of
// value that compiled code has.
func TestKernelContains(t *testing.T) {
	e := kernelProgram(t, "contains", kernelContains)
	fns := []string{"floats", "bools", "pairs", "recs", "shapes", "options", "lists", "deep", "early", "used", "unique"}
	mustCompile(t, e, append([]string{"texts", "ints"}, fns...)...)
	fns = append(fns, "ints")
	floats := []float64{0, math.Copysign(0, -1), 1.5, 2, math.NaN(), math.Inf(1)}
	var all []bytecode.Value
	for _, x := range floats {
		all = append(all, bytecode.NewFloat(x))
	}
	for _, stress := range []bool{false, true} {
		on := enginesWith(t, e, stress)
		for _, fn := range fns {
			for i := range all {
				for _, xs := range [][]bytecode.Value{nil, all, all[i:], all[:i], {all[i]}, all[2:4]} {
					for n := range int64(6) {
						sameOnBoth(t, on, "go_"+fn, bytecode.NewList(xs), all[i], bytecode.NewInt(n))
					}
				}
			}
		}
		texts := []bytecode.Value{bytecode.NewString("a"), bytecode.NewString(""), bytecode.NewString("naïve"), bytecode.NewString("hit"), bytecode.NewString("b")}
		for i, x := range texts {
			sameOnBoth(t, on, "go_texts", bytecode.NewList(texts), x)
			sameOnBoth(t, on, "go_texts", bytecode.NewList(texts[i+1:]), x)
			sameOnBoth(t, on, "go_texts", bytecode.NewList(nil), x)
		}
	}
	m, err := kernel.Compile(e.Source, kernel.Options{All: true})
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	for _, fn := range fns {
		if _, out, err := m.Funcs["bench/contains."+fn].Call(context.Background(), []bytecode.Value{bytecode.NewList(all), all[2], bytecode.NewInt(2)}, 1, 1000); out != kernel.Done || err != nil {
			t.Errorf("%s was not run to its end: %v, %v", fn, out, err)
		}
	}
}
