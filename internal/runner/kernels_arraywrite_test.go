package runner

import (
	"context"
	"testing"

	"github.com/sunholo-data/ailang/internal/bytecode"
	"github.com/sunholo-data/ailang/internal/kernel"
	"github.com/sunholo-data/ailang/internal/vm"
)

const kernelArrayWrites = `import std/array as A
import std/list as L
import std/math (intToFloat)
import std/option (Option, Some, None)
type P = {x: float, n: int, ok: bool}
pure func ints(n: int) -> Array[int] = A.make(n, n * 3)
export pure func go_ints(n: int) -> Array[int] = ints(n)
pure func recs(n: int) -> (Array[P], Array[bool], Array[string], Array[Option[int]]) =
  (A.make(n, {x: 0.5, n: n, ok: true}), A.make(n, n > 2), A.make(3, "naïve"), A.make(n, None))
export pure func go_recs(n: int) -> (Array[P], Array[bool], Array[string], Array[Option[int]]) = recs(n)
-- all elements are one list, and :: on one must leave the others alone
pure func shared(n: int) -> (Array[[int]], [int]) = { let a = A.make(4, L.range(0, n)); (A.set(a, 1, 9 :: A.get(a, 2)), 8 :: A.get(a, 3)) }
export pure func go_shared(n: int) -> (Array[[int]], [int]) = shared(n)
pure func empties(n: int) -> Array[[int]] = A.set(A.make(3, []), n, [n])
export pure func go_empties(n: int) -> Array[[int]] = empties(n)
-- the array that was changed is still what it was
pure func old(n: int) -> (Array[int], Array[int], Array[int]) = {
  let a = A.fromList(L.range(0, 6)); let b = A.set(a, n, 100); (a, b, A.updateMany(b, [(n, 7), (5 - n, 8), (n, 9)]))
}
export pure func go_old(n: int) -> (Array[int], Array[int], Array[int]) = old(n)
pure func none(n: int) -> (Array[int], Array[float]) = (A.updateMany(ints(n), []), A.updateMany(A.fromList([]), L.map(\i. (i, 0.5), L.range(0, n - 3))))
export pure func go_none(n: int) -> (Array[int], Array[float]) = none(n)
-- writes that are not built, and each makes lists
pure func rows(n: int) -> Array[[int]] =
  A.updateMany(A.make(n, [n]), L.map(\i. (i * 7 % n, L.map(\j. j * i, L.filter(\k. k % 3 != 1, L.range(0, i)))), L.range(0, n * 2)))
export pure func go_rows(n: int) -> Array[[int]] = rows(n)
-- the same with writes that cannot fail, so they are computed one at a time
pure func lazy(n: int) -> Array[[int]] = A.updateMany(A.make(5, [n]), L.map(\i. (i % 5, i :: [i, n]), L.range(0, n)))
export pure func go_lazy(n: int) -> Array[[int]] = lazy(n)
pure func waste(n: int) -> Array[int] = A.updateMany(A.make(5, 0), L.map(\i. (i % 5, L.length([i, i, i, n])), L.range(0, n)))
export pure func go_waste(n: int) -> Array[int] = waste(n)
pure func past(n: int) -> int = { let a = A.updateMany(A.make(5, 1), L.map(\i. (i, i), L.range(0, n))); L.length(A.toList(a)) }
export pure func go_past(n: int) -> int = past(n)
pure func failing(n: int) -> int = A.get(A.updateMany(A.make(9, 1), L.map(\i. (i, 10 / (i - 5)), L.range(0, n))), 0)
export pure func go_failing(n: int) -> int = failing(n)
-- a loop that replaces its arrays, one of them of lists that share memory
pure func sieve(a: Array[bool], i: int, n: int) -> Array[bool] =
  if i * i >= n then a else if A.get(a, i) then sieve(A.updateMany(a, L.map(\k. (i * (i + k), false), L.range(0, (n - 1) / i - i + 1))), i + 1, n) else sieve(a, i + 1, n)
export pure func go_sieve(n: int) -> Array[bool] = sieve(A.make(n * 9, true), 2, n * 9)
pure func push(a: Array[[int]], i: int) -> Array[[int]] = if i <= 0 then a else push(A.set(a, i * 5 % 7, i :: A.get(a, i % 7)), i - 1)
export pure func go_push(n: int) -> Array[[int]] = push(A.make(7, []), n * 11)
pure func folded(n: int) -> Array[int] = L.foldl(\a i. A.set(a, i % 5, A.get(a, (i + 1) % 5) + i), A.make(5, 1), L.range(0, n * 40))
export pure func go_folded(n: int) -> Array[int] = folded(n)
pure func huge(n: int) -> int = A.length(A.make(n * 1000003, (0.5, n)))
export pure func go_huge(n: int) -> int = huge(n)
`

var arrayWriteFuncs = []string{"ints", "recs", "shared", "empties", "old", "none", "rows", "lazy", "waste", "past", "failing", "sieve", "push", "folded", "huge"}

func TestKernelArrayWrites(t *testing.T) {
	e := kernelProgram(t, "writes", kernelArrayWrites)
	mustCompile(t, e, arrayWriteFuncs...)
	fails := map[string]bool{"ints": true, "recs": true, "empties": true, "old": true, "none": true, "rows": true, "past": true, "failing": true, "sieve": true, "huge": true}
	for _, stress := range []bool{false, true} {
		on := enginesWith(t, e, stress)
		for _, fn := range arrayWriteFuncs {
			failed := false
			for _, n := range []int64{-1, 0, 1, 2, 3, 4, 5, 6, 7, 9, 40} {
				if fn == "huge" && n > 1 {
					continue
				}
				failed = sameOnBoth(t, on, "go_"+fn, bytecode.NewInt(n)) || failed
			}
			if failed != fails[fn] {
				t.Errorf("%s fails: %v", fn, failed)
			}
		}
	}
}

// TestKernelArrayWritesAreDone: compiled code answers these calls itself, and
// needs no more memory for a long loop than for a short one.
func TestKernelArrayWritesAreDone(t *testing.T) {
	e := kernelProgram(t, "writes", kernelArrayWrites)
	m, err := kernel.Compile(e.Source, kernel.Options{All: true, MaxPages: 500, Types: e.Image.ADTTypes})
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	for _, fn := range arrayWriteFuncs {
		n := int64(2)
		if fn == "huge" {
			n = 1
		}
		if _, out, err := m.Funcs["bench/writes.go_"+fn].Call(context.Background(), []bytecode.Value{bytecode.NewInt(n)}, 1, vm.DefaultMaxStack); out != kernel.Done || err != nil {
			t.Errorf("%s ends with %v, %v", fn, out, err)
		}
	}
	// 224 and 192 MB of lists and arrays, in the 32 MB that MaxPages allows.
	for fn, n := range map[string]int64{"folded": 100_000, "waste": 4_000_000} {
		if _, out, err := m.Funcs["bench/writes.go_"+fn].Call(context.Background(), []bytecode.Value{bytecode.NewInt(n)}, 1, vm.DefaultMaxStack); out != kernel.Done || err != nil {
			t.Errorf("%s in a long loop ends with %v, %v", fn, out, err)
		}
	}
}
