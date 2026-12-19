package vm_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/sunholo-data/ailang/internal/bytecode"
)

func TestBytecodeListConsPersistenceBranching(t *testing.T) {
	base := bytecode.NewList(nil)
	for i := int64(0); i < 20; i++ {
		base = base.Obj.(*bytecode.ListObj).Cons(bytecode.NewInt(i))
	}
	wantBase := make([]int64, len(base.AsList()))
	for i, e := range base.AsList() {
		wantBase[i] = e.Int
	}

	branchA := base.Obj.(*bytecode.ListObj).Cons(bytecode.NewInt(100))
	branchA = branchA.Obj.(*bytecode.ListObj).Cons(bytecode.NewInt(101))

	branchB := base.Obj.(*bytecode.ListObj).Cons(bytecode.NewInt(200))
	branchB = branchB.Obj.(*bytecode.ListObj).Cons(bytecode.NewInt(201))

	for i, w := range wantBase {
		if got := base.AsList()[i].Int; got != w {
			t.Fatalf("base[%d] = %d, want %d", i, got, w)
		}
	}
	if got := branchA.AsList(); len(got) != 22 || got[0].Int != 101 || got[1].Int != 100 || got[2].Int != 19 {
		t.Fatalf("branchA corrupted: %v", got[:3])
	}
	if got := branchB.AsList(); len(got) != 22 || got[0].Int != 201 || got[1].Int != 200 || got[2].Int != 19 {
		t.Fatalf("branchB corrupted: %v", got[:3])
	}
	if cap(branchA.AsList()) != len(branchA.AsList()) || cap(branchB.AsList()) != len(branchB.AsList()) {
		t.Fatalf("cap != len on consed VM lists")
	}
}

func TestBytecodeListConsConcurrentBranching(t *testing.T) {
	base := bytecode.NewList(nil)
	for i := int64(0); i < 10; i++ {
		base = base.Obj.(*bytecode.ListObj).Cons(bytecode.NewInt(i))
	}
	const workers = 16
	results := make([]bytecode.Value, workers)
	var wg sync.WaitGroup
	wg.Add(workers)
	for w := 0; w < workers; w++ {
		go func(id int64) {
			defer wg.Done()
			cur := base
			for j := int64(0); j < 20; j++ {
				cur = cur.Obj.(*bytecode.ListObj).Cons(bytecode.NewInt(id*1000 + j))
			}
			results[id] = cur
		}(int64(w))
	}
	wg.Wait()

	for id, res := range results {
		elems := res.AsList()
		if len(elems) != 30 {
			t.Fatalf("worker %d len = %d, want 30", id, len(elems))
		}
		if elems[0].Int != int64(id)*1000+19 || elems[20].Int != 9 {
			t.Fatalf("worker %d corrupted: head=%d base0=%d", id, elems[0].Int, elems[20].Int)
		}
	}
}

func TestBytecodeListCons50KPerf(t *testing.T) {
	const n = 50000
	start := time.Now()
	acc := bytecode.NewList(nil)
	for i := int64(0); i < n; i++ {
		acc = acc.Obj.(*bytecode.ListObj).Cons(bytecode.NewInt(i))
	}
	elapsed := time.Since(start)

	elems := acc.AsList()
	if len(elems) != n || elems[0].Int != n-1 || elems[n-1].Int != 0 {
		t.Fatalf("unexpected list result: len=%d", len(elems))
	}
	if elapsed > 500*time.Millisecond {
		t.Fatalf("50k bytecode ListObj.Cons took %v, want < 500ms", elapsed)
	}
	t.Logf("50k bytecode ListObj.Cons: %v", elapsed)
}

func TestBytecodeMapInsertPersistenceBranching(t *testing.T) {
	base := bytecode.NewMap(nil)
	for i := int64(0); i < 100; i++ {
		var err error
		base, err = base.AsMap().Insert(bytecode.NewInt(i), bytecode.NewInt(i))
		if err != nil {
			t.Fatal(err)
		}
	}
	branchA, err := base.AsMap().Insert(bytecode.NewInt(50), bytecode.NewInt(5000))
	if err != nil {
		t.Fatal(err)
	}
	branchB, err := base.AsMap().Insert(bytecode.NewInt(50), bytecode.NewInt(-50))
	if err != nil {
		t.Fatal(err)
	}
	branchB, err = branchB.AsMap().Remove(bytecode.NewInt(10))
	if err != nil {
		t.Fatal(err)
	}

	if v, ok, _ := base.AsMap().Lookup(bytecode.NewInt(50)); !ok || v.Int != 50 {
		t.Fatalf("base[50] mutated: (%v, %v)", v, ok)
	}
	if v, ok, _ := branchA.AsMap().Lookup(bytecode.NewInt(50)); !ok || v.Int != 5000 {
		t.Fatalf("branchA[50]: (%v, %v)", v, ok)
	}
	if v, ok, _ := branchB.AsMap().Lookup(bytecode.NewInt(50)); !ok || v.Int != -50 {
		t.Fatalf("branchB[50]: (%v, %v)", v, ok)
	}
	if _, ok, _ := branchB.AsMap().Lookup(bytecode.NewInt(10)); ok {
		t.Fatalf("branchB still has removed key 10")
	}
	if base.AsMap().Len() != 100 || branchA.AsMap().Len() != 100 || branchB.AsMap().Len() != 99 {
		t.Fatalf("unexpected lens: base=%d A=%d B=%d", base.AsMap().Len(), branchA.AsMap().Len(), branchB.AsMap().Len())
	}
}

func TestBytecodeMapInsert20KPerf(t *testing.T) {
	const n = 20000
	start := time.Now()
	m := bytecode.NewMap(nil)
	for i := int64(0); i < n; i++ {
		var err error
		k := bytecode.NewInt(i)
		m, err = m.AsMap().Insert(k, k)
		if err != nil {
			t.Fatal(err)
		}
	}
	elapsed := time.Since(start)
	if m.AsMap().Len() != n {
		t.Fatalf("len = %d, want %d", m.AsMap().Len(), n)
	}
	if v, ok, err := m.AsMap().Lookup(bytecode.NewInt(12345)); err != nil || !ok || v.Int != 12345 {
		t.Fatalf("Lookup(12345) = (%v, %v, %v)", v, ok, err)
	}
	if elapsed > 500*time.Millisecond {
		t.Fatalf("20k bytecode MapObj.Insert took %v, want < 500ms", elapsed)
	}
	t.Logf("20k bytecode MapObj.Insert: %v", elapsed)
}

func TestFoldlConsAndMapInsertEndToEndParityAndPerf(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(root)

	consSrc := `module fold_cons_perf
import std/list (foldl, range, length, head)
export func main() -> (int, int) {
  let xs = foldl(\acc i. i :: acc, [], range(0, 50000));
  let h = match head(xs) { Some(v) => v, None => -1 };
  (length(xs), h)
}
`
	mapSrc := `module fold_map_perf
import std/list (foldl, range)
import std/map (fromList, insert, size, lookup)
export func main() -> (int, int) {
  let m = foldl(\acc i. insert(acc, i, i), fromList([]), range(0, 20000));
  let v = match lookup(m, 12345) { Some(x) => x, None => -1 };
  (size(m), v)
}
`
	branchSrc := `module persist_branch
import std/map (empty, insert, lookup, remove, size)
export func main() -> bool {
  let base = 2 :: 1 :: [];
  let a = 10 :: base;
  let b = 20 :: base;
  let m0 = insert(insert(empty(), "x", 1), "y", 2);
  let mA = insert(m0, "x", 10);
  let mB = remove(insert(m0, "x", 20), "y");
  base == [2, 1] && a == [10, 2, 1] && b == [20, 2, 1] &&
    size(m0) == 2 && size(mA) == 2 && size(mB) == 1 &&
    lookup(m0, "x") == Some(1) && lookup(mA, "x") == Some(10) && lookup(mB, "x") == Some(20) &&
    lookup(m0, "y") == Some(2) && lookup(mB, "y") == None
}
`

	cases := []struct {
		name string
		src  string
		want string
	}{
		{"foldl_cons_50k", consSrc, "(50000, 49999)"},
		{"foldl_map_insert_20k", mapSrc, "(20000, 12345)"},
		{"persist_branch", branchSrc, "true"},
	}

	for _, tc := range cases {
		for _, strict := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/strict=%v", tc.name, strict), func(t *testing.T) {
				filename := filepath.Join(t.TempDir(), tc.name+".ail")
				if err := os.WriteFile(filename, []byte(tc.src), 0600); err != nil {
					t.Fatal(err)
				}
				start := time.Now()
				got, err := runMapModule(t, filename, tc.src, strict)
				elapsed := time.Since(start)
				if err != nil {
					t.Fatalf("run failed: %v", err)
				}
				if strings.TrimSpace(got) != tc.want {
					t.Fatalf("got %q, want %q", strings.TrimSpace(got), tc.want)
				}
				t.Logf("%s (strict=%v): %v", tc.name, strict, elapsed)
			})
		}
	}
}
