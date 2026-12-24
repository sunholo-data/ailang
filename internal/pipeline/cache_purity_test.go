package pipeline

import (
	"testing"

	"github.com/sunholo-data/ailang/internal/core"
	"github.com/sunholo-data/ailang/internal/types"
)

func TestCachePurity_DerivedValuesSurviveArtifacts(t *testing.T) {
	ifc := buildIface(t, map[string]string{"purity.ail": `module purity
export func quiet(x: int) -> int ! {} = x
export func effectful(x: int) -> int ! {IO} = x
export func declared[e](f: int -> int ! {e}, x: int) -> int ! {e} = f(x)
export pure func latent(f: int -> int, x: int) -> int = f(x)
`}, "purity.ail")
	cs := newArtifactTestStore(t)
	key := ModuleCacheKey("same-build", "purity source", nil)
	cm := &CachedModule{Core: &core.Program{}, CoreTI: types.NewCoreTypeInfo(), Iface: ifc}
	if err := cs.StoreArtifacts("purity", key, cm); err != nil {
		t.Fatal(err)
	}
	loaded, err := cs.LoadArtifacts("purity", key)
	if err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]bool{"quiet": true, "effectful": false, "declared": false, "latent": true} {
		if ifc.Exports[name].Purity != want || loaded.Iface.Exports[name].Purity != want {
			t.Errorf("%s cold=%v cached=%v want=%v", name, ifc.Exports[name].Purity, loaded.Iface.Exports[name].Purity, want)
		}
	}
}
