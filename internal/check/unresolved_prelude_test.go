package check

import (
	"testing"

	"github.com/sunholo-data/ailang/internal/core"
	"github.com/sunholo-data/ailang/internal/pipeline"
)

// #2587: `check --package` flagged an entry module's auto-imported println as
// "not yet defined", while run and plain check accept it. Every name the
// prelude injects is in scope wherever the type checker let it through.
func TestFindUnresolvedVars_PreludeNamesAreInScope(t *testing.T) {
	surface := pipeline.PreludeSurface()
	if len(surface) == 0 {
		t.Fatal("the prelude surface is empty; this test would prove nothing")
	}
	for _, b := range surface {
		call := &core.App{Func: &core.Var{Name: b.Name}, Args: []core.CoreExpr{&core.Lit{Kind: core.StringLit, Value: "ok"}}}
		if got := FindUnresolvedVars(call, map[string]bool{}); len(got) != 0 {
			t.Errorf("prelude name %q reported unresolved: %v", b.Name, got)
		}
	}
	// A genuinely unknown name is still reported.
	if got := FindUnresolvedVars(&core.Var{Name: "notAPreludeName"}, map[string]bool{}); len(got) != 1 {
		t.Errorf("unknown name not reported: %v", got)
	}
}
