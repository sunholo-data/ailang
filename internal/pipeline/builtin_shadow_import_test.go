package pipeline

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/core"
)

// Issue #2538: an explicit import of a user function named like a builtin
// (`import lib/s (show)`) must not be clobbered by AddBuiltinsToGlobalEnv.
func TestBuiltinShadow_ImportedFuncNotClobbered(t *testing.T) {
	dir := t.TempDir()
	libDir := filepath.Join(dir, "lib")
	if err := os.MkdirAll(libDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(libDir, "s.ail"), []byte(`module lib/s
export pure func show(x: int) -> string = "mine"
`), 0o644); err != nil {
		t.Fatal(err)
	}
	mainSrc := `module main
import lib/s (show)
export func main() -> string = show(5)
`
	mainPath := filepath.Join(dir, "main.ail")
	if err := os.WriteFile(mainPath, []byte(mainSrc), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)
	res, err := Run(Config{Mode: ModeCheck, NoCache: true}, Source{Code: mainSrc, Filename: "main.ail"})
	if err != nil {
		t.Fatalf("pipeline.Run failed: %v", err)
	}
	if len(res.Errors) > 0 {
		t.Fatalf("unexpected errors: %v", res.Errors)
	}
	var coreStr strings.Builder
	for _, d := range res.Artifacts.Core.Decls {
		coreStr.WriteString(d.String() + "\n")
	}
	if strings.Contains(coreStr.String(), "$builtin.show") {
		t.Errorf("imported show was clobbered by $builtin.show:\n%s", coreStr.String())
	}
	foundLibShow := false
	for _, d := range res.Artifacts.Core.Decls {
		walkCore(d, func(e core.CoreExpr) {
			if vg, ok := e.(*core.VarGlobal); ok && vg.Ref.Module == "lib/s" && vg.Ref.Name == "show" {
				foundLibShow = true
			}
		})
	}
	if !foundLibShow {
		t.Errorf("expected VarGlobal lib/s.show in core:\n%s", coreStr.String())
	}
}
