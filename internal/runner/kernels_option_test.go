package runner

import (
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/bytecode"
)

// TestKernelOptions compiles types with parameters: Option from the standard
// library, and one of the program's own, whose arguments come from a field or
// from where the value goes.
func TestKernelOptions(t *testing.T) {
	e := kernelProgram(t, "options", `import std/array as A
import std/list as L
import std/option (Option, Some, None, getOrElse, isSome, isNone)
type P = {i: int, x: float}
type Pair[a, b] = Both(a, b) | One(a) | Neither
pure func search(xs: Array[int], want: int, i: int) -> Option[int] =
  if i >= A.length(xs) then None else if A.get(xs, i) == want then Some(i) else search(xs, want, i + 1)
pure func found(n: int, want: int) -> int = match search(A.fromList(L.range(0, n)), want, 0) { Some(i) => i * 10, None => -1 }
export pure func go_found(n: int, want: int) -> int = found(n, want)
pure func rec(n: int, k: int) -> Option[P] = if n > k then Some({i: n, x: 0.5}) else None
export pure func go_rec(n: int, k: int) -> Option[P] = rec(n, k)
pure func nested(n: int, k: int) -> Option[Option[int]] = if n > k then Some(None) else if n == k then Some(Some(n)) else None
export pure func go_nested(n: int, k: int) -> Option[Option[int]] = nested(n, k)
pure func pair(n: int, k: int) -> Pair[float, P] = if n > k then Both(1.5, {i: k, x: 2.5}) else if n == k then One(3.5) else Neither
export pure func go_pair(n: int, k: int) -> Pair[float, P] = pair(n, k)
pure func many(n: int, k: int) -> [Option[int]] = L.map(\i. if i % 2 == 0 then None else Some(i * k), L.range(0, n))
export pure func go_many(n: int, k: int) -> [Option[int]] = many(n, k)
pure func total(xs: [Option[int]]) -> int = L.foldl(\s x. s + getOrElse(x, 100), 0, xs)
export pure func go_total(n: int, k: int) -> int = total(many(n, k))
pure func ends(n: int, k: int) -> (Option[int], Option[int], Option[int], Option[int]) = {
  let xs = L.range(0, n);
  (L.head(xs), L.last(xs), L.nth(xs, k), A.getOpt(A.fromList(xs), k))
}
export pure func go_ends(n: int, k: int) -> (Option[int], Option[int], Option[int], Option[int]) = ends(n, k)
pure func asks(n: int, k: int) -> (bool, bool, int) = (isSome(rec(n, k)), isNone(rec(n, k)), getOrElse(L.nth(L.range(3, n), k), n / k))
export pure func go_asks(n: int, k: int) -> (bool, bool, int) = asks(n, k)
pure func best(n: int, k: int) -> int = {
  let b = L.foldl(\acc x. match acc { None => Some({i: x, x: 1.5}), Some(p) => if x % 5 > p.i % 5 then Some({i: x, x: p.x}) else acc }, None, L.range(k, n));
  match b { Some(p) => p.i, None => -1 }
}
export pure func go_best(n: int, k: int) -> int = best(n, k)
pure func later(n: int, k: int) -> (Option[P], int, float) = {
  let a = if n > k then None else if n == k then None else Some({i: k, x: 0.25});
  let b = if n > 3 then Neither else if k > 3 then One(n) else Both(k, 2.5);
  let c = match b { Both(i, x) => x + 1.0, One(i) => 0.5, Neither => 0.0 };
  (a, match b { Both(i, _) => i, One(i) => -i, Neither => 0 }, c)
}
export pure func go_later(n: int, k: int) -> (Option[P], int, float) = later(n, k)
pure func lists(n: int) -> Option[[int]] = if n > 0 then Some([n]) else None
export pure func go_lists(n: int, k: int) -> Option[[int]] = lists(n)
`)
	mustCompile(t, e, "search", "found", "rec", "nested", "pair", "many", "total", "ends", "asks", "best", "later")
	on := bothEngines(t, e)
	for _, fn := range []string{"found", "rec", "nested", "pair", "many", "total", "ends", "asks", "best", "later", "lists"} {
		for _, in := range [][2]int64{{0, 0}, {5, 3}, {3, 5}, {4, 4}, {7, -1}, {-2, 1}, {6, 5}, {5, 0}} {
			sameOnBoth(t, on, "go_"+fn, bytecode.NewInt(in[0]), bytecode.NewInt(in[1]))
		}
	}
}

// TestKernelStrings hands strings through compiled code: from arguments, from
// literals, in records, lists and arrays, and into results.
func TestKernelStrings(t *testing.T) {
	e := kernelProgram(t, "strings", `import std/array as A
import std/list as L
type Item = {name: string, n: int}
pure func items(names: [string], k: int) -> [Item] = L.map(\s. {name: s, n: k}, "extra" :: names)
export pure func go_items(a: string, b: string, k: int) -> [Item] = items([a, b, a], k)
pure func bump(xs: Array[Item], who: string) -> Array[Item] = A.fromList(L.map(\x. if x.name == who then {x | n: x.n + 1} else x, A.toList(xs)))
export pure func go_bump(a: string, b: string, k: int) -> Array[Item] = bump(A.fromList([{name: a, n: k}, {name: b, n: k}, {name: "", n: 0}]), b)
pure func kind(s: string, k: int) -> (string, int) = match s { "a" => ("first", 1), "" => (s, 2), _ => (if k > 0 then s else "none", 3) }
export pure func go_kind(a: string, b: string, k: int) -> ((string, int), (string, int)) = (kind(a, k), kind(b, k))
pure func split(xs: [string], a: string) -> ([string], [string]) = L.partition(\x. x != a, xs)
export pure func go_split(a: string, b: string, k: int) -> ([string], [string]) = split([a, b, "a", "", b], a)
`)
	mustCompile(t, e, "items", "bump", "kind", "split")
	on := bothEngines(t, e)
	texts := []string{"", "a", "b", "extra", "none", "naïve \U0001F600", "\x00", strings.Repeat("long", 1000)}
	for _, fn := range []string{"items", "bump", "kind", "split"} {
		for _, a := range texts {
			for _, b := range texts {
				for k := range int64(2) {
					sameOnBoth(t, on, "go_"+fn, bytecode.NewString(a), bytecode.NewString(b), bytecode.NewInt(k))
				}
			}
		}
	}
}
