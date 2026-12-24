package vm_test

import (
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/bytecode"
	"github.com/sunholo-data/ailang/internal/vm"
)

const mapOrderSource = `module map_order
import std/map as M
import std/map (Map)
import std/set as S

func words(n: int) -> [(string, int)] =
  if n == 0 then [] else ("w${show((n * 7919) % 50)}", n) :: words(n - 1)

export func main() -> string {
  let s = M.fromList(words(60));
  let grown = M.insert(M.remove(M.insert(s, "zz", 1), "w3"), "a", 2);
  let t = M.fromListWith(\a b. a + b, [((1, 2.0), 1), ((1, 0.0), 2), ((1, 2.0), 3)]);
  let u = M.insert(t, (1, -0.0), 9);
  "${show(M.keys(s))} ${show(M.toList(grown))} ${show(s)} ${show(t)} ${show(u)} ${show(M.values(u))} ${show(S.toList(S.fromList([10, 2, -1, -10, 0])))}"
}
`

const orderHelper = "AILANG_TEST_MAP_ORDER_HELPER"

// TST-FASTMAP-03: the hash seed differs in each process and never shows.
func TestMapOrderInManyProcesses(t *testing.T) {
	if os.Getenv(orderHelper) == "1" {
		out, err := runMapModule(t, os.Getenv(orderHelper+"_FILE"), mapOrderSource, true)
		if err != nil {
			t.Fatal(err)
		}
		fmt.Printf("\nORDER %s\n", strings.TrimSpace(out))
		return
	}
	want, evalErr, got, vmErr := runBothEngines(t, "map_order", mapOrderSource)
	if evalErr != nil || vmErr != nil {
		t.Fatal(evalErr, vmErr)
	}
	if got != want {
		t.Fatalf("engines differ:\n  vm        %s\n  evaluator %s", got, want)
	}
	file := t.TempDir() + "/map_order.ail"
	if err := os.WriteFile(file, []byte(mapOrderSource), 0o600); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 20; i++ {
		cmd := exec.Command(os.Args[0], "-test.run=^TestMapOrderInManyProcesses$")
		cmd.Env = append(os.Environ(), orderHelper+"=1", orderHelper+"_FILE="+file)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("process %d: %v\n%s", i, err, out)
		}
		if !strings.Contains(string(out), "\nORDER "+want+"\n") {
			t.Fatalf("process %d printed\n%s\nwant %s", i, out, want)
		}
	}
}

const badKeysSource = `module bad_keys
import std/map as M
import std/map (Map)
import std/set as S

func fs(n: int) -> Map[int -> int, int] = M.empty()
func ls(n: int) -> Map[[int], int] = M.empty()
func ns(n: int) -> Map[(int, float), int] = M.insert(M.empty(), (1, 2.0), 1)
func f(n: int) -> int -> int = \x. x + n
func bad(n: int) -> int = 10 / n
func nan(n: int) -> (int, float) = let z = intToFloat(n) in (1, z / z)

export func fnInsert(n: int) -> string = show(M.size(M.insert(fs(n), f(n), 1)))
export func fnLookup(n: int) -> string = show(M.getOrElse(fs(n), f(n), 1))
export func fnMember(n: int) -> string = show(M.member(fs(n), f(n)))
export func fnRemove(n: int) -> string = show(M.size(M.remove(fs(n), f(n))))
export func fnUpdate(n: int) -> string = show(M.size(M.update(fs(n), f(n), 1, \x. x)))

export func listInsert(n: int) -> string = show(M.size(M.insert(ls(n), [n], 1)))
export func listLookup(n: int) -> string = show(M.getOrElse(ls(n), [n], 1))
export func listMember(n: int) -> string = show(M.member(ls(n), [n]))
export func listRemove(n: int) -> string = show(M.size(M.remove(ls(n), [n])))
export func listUpdate(n: int) -> string = show(M.size(M.update(ls(n), [n], 1, \x. x)))

export func nanInsert(n: int) -> string = show(M.size(M.insert(ns(n), nan(n), 1)))
export func nanLookup(n: int) -> string = show(M.getOrElse(ns(n), nan(n), 1))
export func nanMember(n: int) -> string = show(M.member(ns(n), nan(n)))
export func nanRemove(n: int) -> string = show(M.size(M.remove(ns(n), nan(n))))
export func nanUpdate(n: int) -> string = show(M.size(M.update(ns(n), nan(n), 1, \x. x)))

export func fnFromList(n: int) -> string = show(M.size(M.fromList([(f(n), 1)])))
export func fnFromListWith(n: int) -> string = show(M.size(M.fromListWith(\a b. a + b, [(f(n), 1)])))
export func fnSet(n: int) -> string = show(S.size(S.fromList([f(n)])))

export func listFromList(n: int) -> string = show(M.size(M.fromList([([n], 1)])))
export func listFromListWith(n: int) -> string = show(M.size(M.fromListWith(\a b. a + b, [([n], 1)])))
export func listSet(n: int) -> string = show(S.size(S.fromList([[n]])))

export func nanFromList(n: int) -> string = show(M.size(M.fromList([((1, 2.0), 1), (nan(n), 1)])))
export func nanFromListWith(n: int) -> string = show(M.size(M.fromListWith(\a b. a + b, [((1, 2.0), 1), (nan(n), 1)])))
export func nanSet(n: int) -> string = show(S.size(S.fromList([(1, 2.0), nan(n)])))

export func combineFails(n: int) -> string = show(M.size(M.fromListWith(\a b. bad(a - b), [("a", 1), ("b", 2), ("a", 1)])))
export func updateFails(n: int) -> string = show(M.size(M.update(M.fromList([("a", 0)]), "a", 1, \v. bad(v))))
export func mapValuesFails(n: int) -> string = show(M.size(M.mapValues(\v. bad(v), M.fromList([("a", 1), ("b", 0)]))))
export func filterFails(n: int) -> string = show(M.size(M.filter(\k v. bad(v) > 0, M.fromList([("a", 0)]))))
`

// TST-FASTMAP-10 and -11: a bad key is refused by every operation, and an error
// has the text and the place of v1.6.2, taken from that release.
func TestMapErrorsKeepTheirText(t *testing.T) {
	const kinds = " (supported: int, string, bool, float, unit, and tuples, records and constructors of those)"
	const nan = "unsupported map key: NaN (NaN is not equal to itself, so it could never be looked up)"
	e := loadEngines(t, "bad_keys", badKeysSource)
	onVM := func(fn string) string {
		t.Helper()
		e.same(t, fn, 0)
		_, err := vm.NewVM(e.img).Run(e.proto(t, fn), vmArgs([]any{0}))
		if err == nil {
			t.Fatalf("%s: no error", fn)
		}
		return err.Error()
	}
	for kind, text := range map[string]string{
		"fn":   "unsupported map key type: function" + kinds,
		"list": "unsupported map key type: list" + kinds,
		"nan":  nan,
	} {
		element := "element 0: "
		if kind == "nan" {
			element = "element 1: " // a good key comes first there
		}
		for _, op := range []struct{ name, before, place string }{
			{"Insert", "map_insert: ", "insert"},
			{"Lookup", "map_lookup: ", "getOrElse"},
			{"Member", "map_member: ", "member"},
			{"Remove", "map_remove: ", "remove"},
			{"Update", "map_lookup: ", "update"},
			{"FromList", "map_from_list: " + element, "fromList"},
			{"FromListWith", "map_from_list_with: " + element, "fromListWith"},
		} {
			want := op.before + text + " (in std/map." + op.place + " at "
			if got := onVM(kind + op.name); !strings.HasPrefix(got, want) {
				t.Errorf("%s%s:\n got %s\nwant %s...", kind, op.name, got, want)
			}
		}
		if got := onVM(kind + "Set"); !strings.Contains(got, "map_from_list: "+element+text) {
			t.Errorf("%sSet: %s", kind, got)
		}
	}
	for fn, before := range map[string]string{
		"combineFails":   "map_from_list_with: combine failed at element 2: ",
		"updateFails":    "",
		"mapValuesFails": "_list_map: callback error at index 1: ",
		"filterFails":    "_list_filter: callback error at index 0: ",
	} {
		got := onVM(fn)
		if !strings.HasPrefix(got, before+"RT001: integer division by zero at ") || !strings.HasSuffix(got, "bad_keys.ail:10:30") {
			t.Errorf("%s: %s", fn, got)
		}
	}
}

const freshMapsSource = `module fresh_maps
import std/map as M
import std/map (Map)
import std/set as S
import std/set (Set)

export func theSame(m: Map[int, int]) -> Map[int, int] = m
export func changed(m: Map[int, int]) -> Map[int, int] = M.insert(M.remove(M.update(m, 1, 0, \x. x + 1), 2), 2, 2)
export func again(m: Map[int, int]) -> Map[int, int] = M.fromList(M.toList(m))
export func filtered(m: Map[int, int]) -> Map[int, int] = M.filter(\k v. true, m)
export func mapped(m: Map[int, int]) -> Map[int, int] = M.mapValues(\v. v, m)

func under(s: Set[int]) -> Map[int, ()] = match s { Set(m) => m }
export func united(m: Map[int, int]) -> Map[int, ()] =
  let s = S.fromList(M.keys(m)) in under(S.union(s, s))
export func common(m: Map[int, int]) -> Map[int, ()] =
  let s = S.fromList(M.keys(m)) in under(S.intersect(s, s))
export func apart(m: Map[int, int]) -> Map[int, ()] =
  let s = S.fromList(M.keys(m)) in under(S.difference(s, S.empty()))
`

// TST-FASTMAP-14: a map made from a tree by insert, remove or update is a tree
// for good. One made by fromList, filter, mapValues or a set operation starts
// again with a table. The two are told apart by what an insert allocates.
func TestWhatStartsAgainWithATable(t *testing.T) {
	const n = 5000
	e := loadEngines(t, "fresh_maps", freshMapsSource)
	insert := func(m bytecode.Value, k int) bytecode.Value {
		t.Helper()
		next, err := m.AsMap().Insert(bytecode.NewInt(int64(k)), bytecode.NewInt(int64(k)))
		if err != nil {
			t.Fatal(err)
		}
		return next
	}
	each := func(m bytecode.Value) uint64 {
		const k = 2000
		var before, after runtime.MemStats
		runtime.ReadMemStats(&before)
		for i := 0; i < k; i++ {
			m = insert(m, i)
		}
		runtime.ReadMemStats(&after)
		return (after.TotalAlloc - before.TotalAlloc) / k
	}
	tree := bytecode.NewMap(nil)
	for i := 0; i < n; i++ {
		tree = insert(tree, i)
	}
	for i := 0; i < 3; i++ {
		insert(tree, i) // an old version, changed more than once
	}
	for fn, wantTable := range map[string]bool{
		"theSame": false, "changed": false,
		"again": true, "filtered": true, "mapped": true,
		"united": true, "common": true, "apart": true,
	} {
		m, err := vm.NewVM(e.img).Run(e.proto(t, fn), []bytecode.Value{tree})
		if err != nil {
			t.Fatalf("%s: %v", fn, err)
		}
		if got := m.AsMap().Len(); got != n {
			t.Fatalf("%s: %d entries, want %d", fn, got, n)
		}
		if got := each(m); (got < 400) != wantTable {
			t.Errorf("%s: %d bytes for each insert, want a table: %v", fn, got, wantTable)
		}
	}
}
