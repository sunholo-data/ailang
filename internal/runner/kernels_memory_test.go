package runner

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/bytecode"
	"github.com/sunholo-data/ailang/internal/kernel"
	"github.com/sunholo-data/ailang/internal/vm"
)

// Every function takes the number of turns to make. What lives on at the end of
// a turn is small, and what a turn takes is not.
const kernelMemory = `import std/array as A
import std/list as L
type Two = {xs: [int], rows: Rows}
type Rows = [Row]
type Row = [int]

pure func board(n: int) -> Rows = L.map(\r. L.map(\c. (r * 7 + c * 3 + n) % 5, L.range(0, 12)), L.range(0, 12))
pure func life(b: [[int]], n: int) -> [[int]] =
  if n == 0 then b else life(L.map(\r. L.map(\c. (c * 3 + n) % 1009, r), b), n - 1)
export pure func go_life(n: int) -> [[int]] = life(board(n), n)

-- All parameters change, each in its own turns.
pure func turns(a: [int], b: [[int]], t: Two, n: int) -> ([int], Two, [[int]]) =
  if n == 0 then (a, t, b)
  else if n % 3 == 0 then turns(L.map(\x. (x + n) % 1009, a), b, t, n - 1)
  else if n % 3 == 1 then turns(a, L.map(\r. L.map(\x. (x * 2 + n) % 1009, r), b), t, n - 1)
  else turns(a, b, {t | rows: L.map(\r. L.map(\x. (x + L.length(a)) % 1009, r), t.rows)}, n - 1)
export pure func go_turns(n: int) -> ([int], Two, [[int]]) = turns(L.range(0, 50), board(n), {xs: L.range(0, 9), rows: board(3)}, n)

pure func folded(n: int) -> Two =
  L.foldl(\t i. {xs: L.map(\x. (x + i) % 1009, t.xs), rows: L.map(\r. L.map(\x. (x * 3 + i) % 1009, r), t.rows)}, {xs: L.range(0, 40), rows: board(n)}, L.range(0, n))
export pure func go_folded(n: int) -> Two = folded(n)

-- The rows are kept, and what it takes to make one is not.
pure func built(n: int) -> int =
  L.foldl(\s r. s + L.foldl(\a b. a + b, 0, r), 0, L.map(\i. { let t = board(i); [L.length(t), i % 9 / (1 + i - i)] }, L.range(0, n)))
export pure func go_built(n: int) -> int = built(n)

pure func state(n: int) -> int =
  match L.mapAccumL(\s i. (L.foldl(\a b. a + b, i, s), L.map(\x. (x * 3 + i) % 1009, s)), L.range(0, 100), L.range(0, n)) { (xs, s) => L.length(xs) + L.length(s) }
export pure func go_state(n: int) -> int = state(n)

-- One row of 500, in 100 places. Written out, that is 400 KB.
pure func shared(rows: [[int]], n: int) -> [[int]] =
  if n == 0 then rows else { let r = L.map(\x. (x + n) % 1009, A.get(A.fromList(rows), n % 100)); shared(L.map(\i. r, L.range(0, 100)), n - 1) }
export pure func go_shared(n: int) -> [[int]] = shared([L.range(0, 500), L.range(0, 500), L.range(0, 500), L.range(0, 500), L.range(0, 500)], n % 5)
pure func share500(n: int) -> int = { let r = L.range(0, 500); L.foldl(\s x. s + L.length(x), 0, shared(L.map(\i. r, L.range(0, 100)), n)) }
export pure func go_share500(n: int) -> int = share500(n)

-- The tails of one list, which are views of it.
pure func views(xs: [int], n: int) -> int = match xs { [] => n, x :: rest => match rest { [] => x, y :: more => y + L.length(more) + n } }
pure func tails(rows: [[int]], n: int) -> [[int]] =
  if n == 0 then rows else tails(L.map(\r. match r { [] => r, x :: rest => if x % 3 == n % 3 then rest else r }, rows), n - 1)
export pure func go_tails(n: int) -> [[int]] = tails({ let r = L.range(0, 60); L.map(\i. r, L.range(0, 40)) }, n)

-- Every library function, on lists of rows, some of which are used again.
pure func used(rows: [[int]], n: int) -> [[int]] =
  if n == 0 then rows
  else {
    let some = L.filter(\r. L.any(\x. x % 5 == n % 5, r) || L.all(\x. x > n, r), rows ++ L.take(3, L.reverse(rows)));
    let more = L.flatMap(\r. [L.drop(n % 4, r), L.headOr(rows, []), L.map(\x. (x * 7 + n) % 1009, r)], L.drop(1, some));
    used(L.take(9, L.nthOr(some, n % 7, [n, 4]) :: L.lastOr(more, [1]) :: more), n - 1)
  }
export pure func go_used(n: int) -> [[int]] = used(board(n), n)

-- Each return leaves its waste to the caller, up to a point.
pure func waste(n: int) -> [[int]] = { let b = board(n); if n % 2 == 0 then b else L.map(\r. r, board(n + 1)) }
pure func returns(n: int) -> int = L.length(calls(waste(1), n))
pure func calls(b: [[int]], n: int) -> [[int]] = if n == 0 then b else calls(waste(n), n - 1)
export pure func go_returns(n: int) -> int = returns(n)

-- Lists that grow at the front, and are then read once.
pure func foldInts(xs: [int]) -> int = L.foldl(\s x. (s * 31 + x) % 1000003, 7, xs)
pure func up(n: int, acc: [int], odd: [int]) -> (int, int) =
  if n == 0 then (foldInts(acc), foldInts(odd)) else if n % 2 == 0 then up(n - 1, n :: acc, odd) else up(n - 1, acc, n :: odd)
export pure func go_up(n: int) -> (int, int) = up(n, [], [])
pure func turned(xs: [int], acc: [int]) -> [int] = match xs { [] => acc, x :: rest => turned(rest, x :: acc) }
pure func twice(n: int) -> int = foldInts(turned(turned(L.range(0, n), []), []))
export pure func go_twice(n: int) -> int = twice(n)
pure func rowSum(rows: [[int]]) -> int = L.foldl(\s r. (s * 7 + foldInts(r)) % 1000003, 1, rows)
-- The list is older than the loop, or the call, that puts something in front.
pure func turnedBack(n: int) -> int = foldInts(L.reverse(L.foldl(\x i. if i % 3 == 0 then x else i :: x, [], L.range(0, n))))
export pure func go_turnedBack(n: int) -> int = turnedBack(n)
pure func inner(n: int) -> int = rowSum(L.foldl(\acc i. L.foldl(\a j. [i, j] :: a, acc, L.range(0, 4)), [], L.range(0, n / 4)))
export pure func go_inner(n: int) -> int = inner(n)
pure func add(x: int, acc: [[int]]) -> [[int]] = [x, x + 1] :: acc
pure func helped(n: int) -> int = rowSum(L.foldl(\acc i. add(i, acc), [], L.range(0, n)))
export pure func go_helped(n: int) -> int = helped(n)
-- Two branches from one list: only one of them can use the room in front.
pure func branch(xs: [[int]], n: int) -> [[int]] =
  if n == 0 then xs else { let a = [n] :: xs; let b = [n, n] :: xs; let c = [0] :: a; if n % 3 == 0 then branch(take5(c), n - 1) else if n % 3 == 1 then branch(take5(b), n - 1) else branch(take5(a), n - 1) }
pure func take5(xs: [[int]]) -> [[int]] = match xs { [a, b, c, d, e, ...rest] => [a, b, c, d, e], _ => xs }
export pure func go_branch(n: int) -> [[int]] = branch([], n)
pure func deal(xs: [int]) -> ([int], [int]) = match xs { [] => ([], []), [x] => ([x], []), [x, y, ...rest] => { let (a, b) = deal(rest); (x :: a, y :: b) } }
pure func dealt(n: int) -> (int, int) = match deal(L.range(0, n % 9000)) { (a, b) => (foldInts(a), foldInts(b)) }
export pure func go_dealt(n: int) -> (int, int) = dealt(n)
`

// memoryGrowing are the functions that make a list of n elements, one by one.
var memoryGrowing = strings.Fields("up twice turnedBack inner helped dealt")

var memoryFuncs = strings.Fields("life turns folded built state shared share500 tails returns branch used")

// TestKernelMemoryPrograms compares these functions with the VM.
func TestKernelMemoryPrograms(t *testing.T) {
	e := kernelProgram(t, "memory", kernelMemory)
	fns := slices.Concat(memoryFuncs, memoryGrowing)
	mustCompile(t, e, fns...)
	for _, stress := range []bool{false, true} {
		on := enginesWith(t, e, stress)
		for _, fn := range fns {
			for _, n := range []int64{0, 1, 2, 3, 4, 7, 40, 99, 400} {
				sameOnBoth(t, on, "go_"+fn, bytecode.NewInt(n))
			}
		}
	}
}

// TestKernelGivesMemoryBack runs each function with far more waste than the
// 256 KB there is. It must finish in compiled code, not on the VM after giving up.
func TestKernelGivesMemoryBack(t *testing.T) {
	defer orExit(t)()
	runMemory(t, 4, memoryFuncs, 3000)
}

// TestKernelGrowsInFront: putting n elements in front of a list one by one takes
// time and memory for n of them, not for n × n. Copying the list for each, these
// would move more than 100 GB.
func TestKernelGrowsInFront(t *testing.T) {
	defer orExit(t)()
	runMemory(t, 2048, memoryGrowing, 400_000)
}

func runMemory(t *testing.T, pages int, fns []string, n int64) {
	t.Helper()
	e := kernelProgram(t, "memory", kernelMemory)
	m, err := kernel.Compile(e.Source, kernel.Options{All: true, MaxPages: pages})
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	for _, fn := range fns {
		if _, out, err := m.Funcs["bench/memory.go_"+fn].Call(context.Background(), []bytecode.Value{bytecode.NewInt(n)}, 1, vm.DefaultMaxStack); out != kernel.Done || err != nil {
			t.Errorf("%s: %v, %v", fn, out, err)
		}
	}
}
