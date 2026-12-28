package runner

import (
	"context"
	"testing"

	"github.com/sunholo-data/ailang/internal/bytecode"
	"github.com/sunholo-data/ailang/internal/kernel"
	"github.com/sunholo-data/ailang/internal/vm"
)

const kernelCtorLists = `import std/array as A
import std/list as L
import std/math (intToFloat)
import std/option (Option, Some, None, getOrElse, isSome)
import std/result (Result, Ok, Err)
type M = {rows: int, data: Array[float]}
type Bad = Shape(string) | Singular(int, float)
type Shape = Dot | Path([int]) | Grid(int, [[int]], Array[bool]) | Both([int], [int])
type Mixed = I(int, float) | F(float, int) | B(bool) | T(string, int, int) deriving (Eq)
type Fit = {curve: Array[M], best: Option[float]}
type P1 = P1(int, int)
type Val = Xs([int]) | X(int) | Ys([int]) deriving (Eq)
pure func build(n: int) -> Result[M, Bad] =
  if n < 0 then Err(Shape("negative")) else if n % 5 == 4 then Err(Singular(n, 0.5)) else Ok({rows: n, data: A.make(n * 2, intToFloat(n))})
export pure func go_build(n: int) -> Result[M, Bad] = build(n)
pure func use(n: int) -> float = match build(n) {
  Ok(m) => A.sum(m.data) + intToFloat(m.rows), Err(Shape(s)) => if s == "negative" then -1.0 else -2.0, Err(Singular(k, x)) => intToFloat(k) + x }
export pure func go_use(n: int) -> float = use(n)
-- constructors inside tuples and each other, each field of its own type
pure func two(a: Result[[int], Bad], b: Option[Result[[int], Bad]]) -> [int] = match (a, b) {
  (Ok(x :: xs), Some(Ok(ys))) => x :: ys, (Ok(xs), None) => 1 :: xs, (Err(Singular(k, _)), Some(Ok([y]))) => [k, y],
  (Err(e), Some(Err(Singular(k, _)))) => [k], (_, Some(Ok(ys))) => ys, _ => [] }
pure func list(n: int) -> Result[[int], Bad] = if n % 4 == 3 then Err(Singular(n, 1.5)) else if n % 7 == 5 then Err(Shape("x")) else Ok(L.range(0, n % 4))
pure func pairs(n: int) -> [[int]] = L.map(\i. two(list(i), if i % 3 == 0 then None else Some(list(i / 3))), L.range(0, n))
export pure func go_pairs(n: int) -> [[int]] = pairs(n)
pure func shape(n: int) -> Shape = if n % 4 == 0 then Dot else if n % 4 == 1 then Path(L.range(0, n)) else if n % 4 == 2 then Grid(n, [[n], [], [1, 2]], A.make(n, true)) else Both(L.range(0, n), n :: [n])
pure func shapes(n: int) -> [Shape] = L.map(shape, L.range(0, n))
export pure func go_shapes(n: int) -> [Shape] = shapes(n)
pure func size(s: Shape) -> int = match s { Dot => 1, Path(xs) => L.length(xs), Grid(n, xs, bs) => n * 100 + L.length(xs) * 10 + A.length(bs), Both(xs, ys) => L.length(xs) - L.length(ys) }
pure func sizes(ss: [Shape]) -> int = L.foldl(\t s. t * 3 + size(s), 0, ss)
export pure func go_sizes(n: int) -> int = sizes(shapes(n))
-- the VM passes such values in, with lists that share memory
pure func again(ss: [Shape], o: Option[[int]], n: int) -> ([Shape], Option[[int]]) = if n <= 0 then (ss, o) else again(L.reverse(ss), Some(n :: getOrElse(o, [7])), n - 1)
export pure func go_again(n: int) -> ([Shape], Option[[int]]) = { let xs = L.range(0, n); again([Path(xs), Both(xs, L.take(2, xs)), Grid(1, [xs, xs], A.fromList([true]))], if n > 3 then Some(xs) else None, n) }
-- long loops that carry them, so that memory is freed around them
pure func carry(s: Shape, n: int) -> Shape = if n <= 0 then s else carry(match s { Dot => Path([n]), Path(xs) => if L.length(xs) > 9 then Dot else Path(n :: xs), Grid(k, _, b) => Grid(k + 1, [[n]], b), Both(a, b) => Both(b, n :: L.take(3, a)) }, n - 1)
export pure func go_carry(n: int) -> [Shape] = L.map(\i. carry(shape(i), n * 400), [0, 1, 2, 3])
pure func folded(n: int) -> Result[[int], int] = L.foldl(\r i. match r { Ok(xs) => if i == 777 then Err(L.length(xs)) else Ok(i :: L.take(5, xs)), Err(k) => Err(k + 1) }, Ok([]), L.range(0, n * 30))
export pure func go_folded(n: int) -> Result[[int], int] = folded(n)
-- [] and None and Ok whose types come later
pure func later(n: int) -> [Option[[int]]] = { let e = Some([]); let r = if n > 2 then e else Some([n]); let q = if n > 4 then None else r; [q, r, None, Some([n, n])] }
export pure func go_later(n: int) -> [Option[[int]]] = later(n)
pure func okLater(n: int) -> Result[[[int]], Bad] = { let a = Ok([]); let b = if n > 2 then a else Ok([[n]]); if n > 5 then Err(Shape("big")) else b }
export pure func go_okLater(n: int) -> Result[[[int]], Bad] = okLater(n)
pure func both(n: int) -> [Result[[int], [int]]] = { let a = Ok([]); let b = if n % 2 == 0 then a else Err([n]); let c = Err([]); [b, a, if n > 3 then c else Ok([n, n]), c] }
export pure func go_both(n: int) -> [Result[[int], [int]]] = both(n)
-- the types of what is missing are never known here
pure func missing(n: int) -> int = {
  let r = Ok([n]); let e = Err(n);
  (match (r, None) { (Ok([x]), Some(y :: _)) => x + y, (Err(z :: _), _) => z, (Ok(x :: _), _) => x * 2, _ => 3 })
    + (match (e, r) { (Ok(P1(a, b)), _) => a + b, (Err(k), Ok(xs)) => k + L.length(xs), _ => 5 }) }
export pure func go_missing(n: int) -> int = missing(n)
pure func mixed(n: int) -> [Mixed] = L.map(\i. if i % 4 == 0 then I(i, 0.5) else if i % 4 == 1 then F(1.5, i) else if i % 4 == 2 then B(i > 4) else T("t", i, n), L.range(0, n))
export pure func go_mixed(n: int) -> [Mixed] = mixed(n)
pure func seen(n: int) -> [bool] = { let ms = mixed(n); [L.contains(ms, I(4, 0.5)), L.contains(ms, F(1.5, 4)), L.contains(ms, T("t", 3, n)), L.contains(ms, B(false)), L.contains([I(n, 0.5)], F(0.5, n)), L.contains([T("t", 1, 2)], T("t", 2, 1))] }
export pure func go_seen(n: int) -> [bool] = seen(n)
pure func alike(n: int) -> [bool] = { let vs = L.map(\i. if i % 3 == 0 then Xs(L.range(0, i)) else if i % 3 == 1 then X(i) else Ys(L.range(0, i)), L.range(0, n)); [L.contains(vs, Xs([0, 1, 2])), L.contains(vs, Ys([0, 1, 2])), L.contains(vs, Xs([])), L.contains([Xs([])], Ys([])), L.contains([Xs([n])], Xs([3]))] }
export pure func go_alike(n: int) -> [bool] = alike(n)
pure func fit(n: int) -> Option[Fit] = if n < 1 then None else Some({curve: A.make(n, {rows: n, data: A.fromList([])}), best: if n > 3 then Some(0.5) else None})
export pure func go_fit(n: int) -> Option[Fit] = fit(n)
pure func rows(n: int) -> Option[[int]] = L.head(L.map(\i. L.range(i, n), L.range(0, n)))
export pure func go_rows(n: int) -> Option[[int]] = rows(n)
pure func failing(n: int) -> Result[Array[int], string] = if n > 3 then Ok(A.fromList([10 / (n - 5)])) else Err("small")
export pure func go_failing(n: int) -> Result[Array[int], string] = failing(n)
`

var ctorListFuncs = []string{"build", "use", "pairs", "shapes", "sizes", "again", "carry", "folded", "later", "okLater", "both", "missing", "mixed", "seen", "alike", "rows", "fit", "failing"}

// TestKernelConstructorsWithLists: constructors that hold lists and arrays, and
// whose fields have different types, go in and out of compiled code unchanged.
func TestKernelConstructorsWithLists(t *testing.T) {
	e := kernelProgram(t, "ctors", kernelCtorLists)
	mustCompile(t, e, append([]string{"two", "list", "shape", "size"}, ctorListFuncs...)...)
	for _, stress := range []bool{false, true} {
		on := enginesWith(t, e, stress)
		for _, fn := range ctorListFuncs {
			failed := false
			for _, n := range []int64{-1, 0, 1, 2, 3, 4, 5, 6, 7, 9, 23, 40} {
				failed = sameOnBoth(t, on, "go_"+fn, bytecode.NewInt(n)) || failed
			}
			if failed != (fn == "failing") {
				t.Errorf("%s fails: %v", fn, failed)
			}
		}
	}
}

func TestKernelConstructorsWithListsAreDone(t *testing.T) {
	e := kernelProgram(t, "ctors", kernelCtorLists)
	m, err := kernel.Compile(e.Source, kernel.Options{All: true, MaxPages: 100, Types: e.Image.ADTTypes})
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	for _, fn := range ctorListFuncs {
		ns := []int64{4}
		if fn == "carry" || fn == "folded" { // far more memory than MaxPages, if it were not freed
			ns = append(ns, 20_000)
		}
		for _, n := range ns {
			if _, out, err := m.Funcs["bench/ctors.go_"+fn].Call(context.Background(), []bytecode.Value{bytecode.NewInt(n)}, 1, vm.DefaultMaxStack); out != kernel.Done || err != nil {
				t.Errorf("%s(%d) ends with %v, %v", fn, n, out, err)
			}
		}
	}
}
