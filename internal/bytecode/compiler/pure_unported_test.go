package compiler

import (
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/gen/stmt"
)

// TestCompile_PureUnportedBuiltinSaysPure is #1447: a pure registry builtin the
// VM cannot run must be reported as pure, with the reason — never as an
// "effectful builtin … Phase 2E". Every pure builtin runs on the VM today, so
// the test takes one out of the compiler's table.
func TestCompile_PureUnportedBuiltinSaysPure(t *testing.T) {
	idx, ok := builtinIndex["__xml_getAttrMap"]
	if !ok {
		t.Fatal("__xml_getAttrMap is not a native builtin")
	}
	delete(builtinIndex, "__xml_getAttrMap")
	t.Cleanup(func() { builtinIndex["__xml_getAttrMap"] = idx })
	reason := evalReasonOf(t, "__xml_getAttrMap")
	if !strings.Contains(reason, `pure builtin "__xml_getAttrMap" has no VM implementation (opaque-type`) {
		t.Errorf("EvalReason = %q, want the pure-unported message with its opaque-type reason", reason)
	}
	if strings.Contains(reason, "effectful") {
		t.Errorf("EvalReason calls a pure builtin effectful: %q", reason)
	}
}

// TestCompile_EffectfulBuiltinStillPhase2E pins the other side: effectful
// builtins keep the Phase 2E message.
func TestCompile_EffectfulBuiltinStillPhase2E(t *testing.T) {
	unwireEffect(t, "__uuid4")
	reason := evalReasonOf(t, "__uuid4")
	if !strings.Contains(reason, `effectful builtin "__uuid4" not yet wired (Phase 2E)`) {
		t.Errorf("EvalReason = %q, want the Phase 2E effectful message", reason)
	}
}

// unwireEffect takes an effect builtin out of the compiler's table for a test.
func unwireEffect(t *testing.T, ir string) {
	t.Helper()
	idx, ok := effectBuiltinIndex[ir]
	if !ok {
		t.Fatalf("%s is not an effect builtin", ir)
	}
	delete(effectBuiltinIndex, ir)
	t.Cleanup(func() { effectBuiltinIndex[ir] = idx })
}

func evalReasonOf(t *testing.T, builtin string) string {
	t.Helper()
	img, err := Compile(&stmt.Program{FuncDecls: []stmt.FuncDecl{{
		Name:     "f",
		Exported: true,
		Return:   stmt.BuiltinCall{Name: builtin, Args: []stmt.Expr{stmt.LitInt{Value: 1}}},
	}}})
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	for _, p := range img.Prototypes {
		if p.Name == "f" {
			if !p.EvalOnly {
				t.Fatalf("f compiled natively; expected EvalOnly")
			}
			return p.EvalReason
		}
	}
	t.Fatalf("prototype f missing")
	return ""
}
