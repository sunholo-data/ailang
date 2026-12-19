package repl

import (
	"testing"

	"github.com/sunholo-data/ailang/internal/eval"
)

// Issue #2538: ModuleRegistry must also let a module's top-level declaration
// shadow a builtin of the same name (`show`, `intToFloat`).
func TestModuleRegistry_BuiltinShadow(t *testing.T) {
	reg := NewModuleRegistry()

	showCode := `module shadow_show_reg
export pure func show(x: int) -> string = "mine"
export func main() -> string = show(5)
`
	if _, err := reg.LoadModule("shadow_show_reg", showCode); err != nil {
		t.Fatalf("LoadModule shadow_show_reg failed: %v", err)
	}
	gotShow, err := reg.InvokeExport("shadow_show_reg", "main", []eval.Value{})
	if err != nil {
		t.Fatalf("InvokeExport shadow_show_reg.main failed: %v", err)
	}
	if sv, ok := gotShow.(*eval.StringValue); !ok || sv.Value != "mine" {
		t.Errorf("shadow_show_reg.main() = %#v, want \"mine\"", gotShow)
	}

	floatCode := `module shadow_float_reg
export pure func intToFloat(x: int) -> float = 99.0
export func main() -> float = intToFloat(5)
`
	if _, err := reg.LoadModule("shadow_float_reg", floatCode); err != nil {
		t.Fatalf("LoadModule shadow_float_reg failed: %v", err)
	}
	gotFloat, err := reg.InvokeExport("shadow_float_reg", "main", []eval.Value{})
	if err != nil {
		t.Fatalf("InvokeExport shadow_float_reg.main failed: %v", err)
	}
	if fv, ok := gotFloat.(*eval.FloatValue); !ok || fv.Value != 99.0 {
		t.Errorf("shadow_float_reg.main() = %#v, want 99.0", gotFloat)
	}

	keepCode := `module keep_show_reg
export func main() -> string = show(5)
`
	if _, err := reg.LoadModule("keep_show_reg", keepCode); err != nil {
		t.Fatalf("LoadModule keep_show_reg failed: %v", err)
	}
	gotKeep, err := reg.InvokeExport("keep_show_reg", "main", []eval.Value{})
	if err != nil {
		t.Fatalf("InvokeExport keep_show_reg.main failed: %v", err)
	}
	if sv, ok := gotKeep.(*eval.StringValue); !ok || sv.Value != "5" {
		t.Errorf("keep_show_reg.main() = %#v, want \"5\"", gotKeep)
	}
}
