package runner

import (
	"path/filepath"
	"strings"
	"testing"
)

// TST-MAPWITH-01 and -02: both engines combine as combine(old, new) in list
// order, agree with the lookup/insert fold, and treat keys as fromList does.
func TestMapFromListWithOnBothEngines(t *testing.T) {
	src := `module with_map
import std/io (println)
import std/list as L
import std/map as M
import std/map (Map)
import std/option (Some, None)

type Side = North | South(int)

pure func slow[k](combine: (int, int) -> int, pairs: [(k, int)]) -> Map[k, int] =
  L.foldl(\m p. match p {
    (k, v) => match M.lookup(m, k) {
      Some(old) => M.insert(m, k, combine(old, v)),
      None => M.insert(m, k, v)
    }
  }, M.empty(), pairs)

export func main() -> () ! {IO} {
  println(show(M.toList(M.fromListWith(\a b. "${a}${b}", [("k", "1"), ("j", "x"), ("k", "2"), ("k", "3")]))));
  println(show(M.toList(M.fromListWith(\a b. a ++ b, [(1, [1]), (0, [9]), (1, [2, 3])]))));
  println(show(M.size(M.fromListWith(\a b. a + b, L.map(\i. (i, i), L.range(0, 0))))));
  println(show(M.toList(M.fromListWith(\a b. a + b, [(North, 1), (South(2), 5), (North, 1), (South(3), 7), (South(2), 5)]))));
  println(show(M.toList(M.fromListWith(\a b. a + b, [((1, true), 1), ((1, false), 2), ((1, true), 4)]))));
  let pairs = L.map(\i. ((i * 7919 + 13) % 97, i), L.range(0, 2000));
  let mix = \a b. (a * 31 + b) % 1000003;
  println(show(M.toList(M.fromListWith(mix, pairs)) == M.toList(slow(mix, pairs))));
  println(show(M.toList(M.fromListWith(\_ b. b, pairs)) == M.toList(M.fromList(pairs))))
}
`
	want := `[("j", "x"), ("k", "123")]
[(0, [9]), (1, [1, 2, 3])]
0
[(North, 2), (South(2), 10), (South(3), 7)]
[((1, false), 2), ((1, true), 5)]
true
true
`
	root := t.TempDir()
	t.Chdir(root)
	file := filepath.Join(root, "with_map.ail")
	for _, engine := range []string{"eval", "strict"} {
		if got := runOnEngine(t, file, src, engine); got != want {
			t.Errorf("%s printed\n%s\nwant\n%s", engine, got, want)
		}
	}
}

// A failing combine and a key that cannot be hashed stop both engines, and the
// message names the element.
func TestMapFromListWithErrorsOnBothEngines(t *testing.T) {
	for name, c := range map[string]struct{ expr, want string }{
		"combine fails": {`M.fromListWith(\a b. a / b, [(1, 4), (2, 1), (1, 0)])`, "combine failed at element 2"},
		"list as key":   {`M.fromListWith(\a b. a + b, [([1], 1)])`, "element 0"},
	} {
		src := "module bad_map\nimport std/io (println)\nimport std/map as M\n\nexport func main() -> () ! {IO} = println(show(M.size(" + c.expr + ")))\n"
		root := t.TempDir()
		t.Chdir(root)
		file := filepath.Join(root, "bad_map.ail")
		for _, engine := range []string{"eval", "strict"} {
			_, err := tryOnEngine(t, file, src, engine)
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Errorf("%s on %s: error %v, want one containing %q", name, engine, err, c.want)
			}
		}
	}
}
