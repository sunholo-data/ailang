package pipeline

import (
	"testing"

	"github.com/sunholo-data/ailang/internal/iface"
	"github.com/sunholo-data/ailang/internal/types"
)

// An interface must encode identically every time: the bytes are what an
// importer's cache key hashes. Map iteration order is randomized per range, so
// an unsorted record print gave every module whose closure holds a record alias
// (std/process.ProcessOutput, most packages) a new cache key per run: `ailang
// run` recompiled every time (Daneel, 2026-09-28).
func TestInterfaceDigest_RecordAliasIsStable(t *testing.T) {
	fields := map[string]types.Type{}
	for _, n := range []string{"stdout", "stderr", "exitCode", "truncated", "resolvedPath", "a", "b", "c"} {
		fields[n] = &types.TCon{Name: "int"}
	}
	ifc := iface.NewIface("m")
	ifc.TypeAliases = map[string]types.Type{
		"Closed": &types.TRecord{Fields: fields},
		"Open":   &types.TRecordOpen{Fields: fields, Row: &types.TVar2{Name: "r"}},
	}
	want := interfaceDigest(t, ifc)
	for i := 0; i < 200; i++ {
		if got := interfaceDigest(t, ifc); got != want {
			t.Fatalf("interface digest changed on call %d: %s vs %s", i, got, want)
		}
	}
}

// interfaceDigest is what an importer's cache key holds for ifc.
func interfaceDigest(t *testing.T, ifc *iface.Iface) string {
	t.Helper()
	digest, err := (&CompileUnit{ID: ifc.Module, Iface: ifc}).dependencyDigest()
	if err != nil {
		t.Fatal(err)
	}
	return digest
}
