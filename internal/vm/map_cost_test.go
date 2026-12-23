package vm

import (
	"math/rand"
	"runtime"
	"testing"

	"github.com/sunholo-data/ailang/internal/bytecode"
	"github.com/sunholo-data/ailang/internal/eval"
)

// TST-MAPCOST-02: an insert copies the path to the root, not the keys and
// values along it. With 32-byte values held in the nodes this was 2,900 bytes.
func TestMapInsertDoesNotCopyEntries(t *testing.T) {
	pairs := make([]bytecode.Value, 100_000)
	for i := range pairs {
		pairs[i] = bytecode.NewTuple([]bytecode.Value{bytecode.NewInt(int64(2 * i)), bytecode.NewInt(1)})
	}
	base, err := builtinMapFromList([]bytecode.Value{bytecode.NewList(pairs)})
	if err != nil {
		t.Fatal(err)
	}
	const inserts = 1000
	best := ^uint64(0)
	for round := 0; round < 3; round++ {
		var m0, m1 runtime.MemStats
		runtime.ReadMemStats(&m0)
		for i := int64(0); i < inserts; i++ {
			if _, err := base.AsMap().Insert(bytecode.NewInt(199*i+1), bytecode.NewInt(0)); err != nil {
				t.Fatal(err)
			}
		}
		runtime.ReadMemStats(&m1)
		best = min(best, (m1.TotalAlloc-m0.TotalAlloc)/inserts)
	}
	t.Logf("%d bytes per insert", best)
	if best > 1400 {
		t.Errorf("an insert into 100,000 entries allocated %d bytes, want at most 1400", best)
	}
}

// TST-MAPCOST-04: every version of a map stays as it was, on both engines.
func TestMapVersionsStayApart(t *testing.T) {
	r := rand.New(rand.NewSource(1))
	vmMap, evMap := bytecode.NewMap(nil).AsMap(), eval.NewMap()
	var vms []*bytecode.MapObj
	var evs []*eval.MapValue
	var texts []string
	for i := 0; i < 600; i++ {
		k, v := int64(r.Intn(60)), int64(i)
		var next bytecode.Value
		var err, evErr error
		if r.Intn(4) == 0 {
			next, err = vmMap.Remove(bytecode.NewInt(k))
			evMap, evErr = evMap.Remove(&eval.IntValue{Value: int(k)})
		} else {
			next, err = vmMap.Insert(bytecode.NewInt(k), bytecode.NewInt(v))
			evMap, evErr = evMap.Insert(&eval.IntValue{Value: int(k)}, &eval.IntValue{Value: int(v)})
		}
		if err != nil || evErr != nil {
			t.Fatal(err, evErr)
		}
		vmMap = next.AsMap()
		vms, evs, texts = append(vms, vmMap), append(evs, evMap), append(texts, vmMap.String())
	}
	for i := range vms {
		if got := vms[i].String(); got != texts[i] {
			t.Fatalf("version %d changed from %s to %s", i, texts[i], got)
		}
		back, err := EvalToBytecode(evs[i])
		if err != nil {
			t.Fatal(err)
		}
		if got := back.String(); got != texts[i] {
			t.Fatalf("version %d: evaluator %s, VM %s", i, got, texts[i])
		}
	}
}
