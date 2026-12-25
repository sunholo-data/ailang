package kernel

import (
	"bytes"
	"reflect"
	"testing"

	"github.com/sunholo-data/ailang/internal/mathx"
)

// TestImports is TST-KERNEL-09: what compiled code can reach. A new name here
// must be a pure function of its arguments.
func TestImports(t *testing.T) {
	allowed := map[string]bool{
		"poll": true, "toInt": true, "round": true, "exp": true, "log": true, "log10": true,
		"tanh": true, "sin": true, "cos": true, "tan": true, "atan": true,
	}
	for _, h := range hostFuncs {
		if !allowed[h.name] {
			t.Errorf("compiled code can call %q", h.name)
		}
	}
	if n := bytes.Count(encode(nil, 1), []byte("\x04host")); n != len(allowed) {
		t.Errorf("a module has %d imports, want %d", n, len(allowed))
	}
}

// TestMathIsTheVMs: Go's own math gives other results than mathx on some
// processors (math.Log(5e-324) on amd64), and the same on others, so comparing
// results is not enough.
func TestMathIsTheVMs(t *testing.T) {
	for name, want := range map[string]func(float64) float64{
		"exp": mathx.Exp, "log": mathx.Log, "log10": mathx.Log10, "tanh": mathx.Tanh,
		"sin": mathx.Sin, "cos": mathx.Cos, "tan": mathx.Tan, "atan": mathx.Atan,
	} {
		if reflect.ValueOf(mathFuncs[name]).Pointer() != reflect.ValueOf(want).Pointer() {
			t.Errorf("%s is not the function of internal/mathx", name)
		}
	}
}
