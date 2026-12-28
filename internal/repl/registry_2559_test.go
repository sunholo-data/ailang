package repl

import (
	"fmt"
	"strings"
	"testing"
)

// Regression tests for #2559:
//  1. Exported module-level lets (both value and non-value lets, in lets-only
//     modules and scripts) carry their real inferred schemes instead of nil or
//     an unconstrained type variable αN.
//  2. Importing a missing or unexported symbol from a loaded module fails with
//     IMP010 instead of "undefined global variable".
//  3. A script whose top-level expression or module binding uses a constructor
//     of its own ADT loads and evaluates cleanly in ModuleRegistry.
func TestModuleRegistry_LetSchemesAndIMP010(t *testing.T) {
	reg := NewModuleRegistry()

	// Header-less lets-only module with value and lambda lets.
	exps, err := reg.LoadModule("u/l", "let k = 5\nlet f = \\x. x + k\n")
	if err != nil {
		t.Fatalf("load u/l: %v", err)
	}
	if len(exps) != 2 {
		t.Fatalf("u/l exports = %v, want 2 entries", exps)
	}
	kExp, err := reg.GetExport("u/l", "k")
	if err != nil {
		t.Fatalf("GetExport u/l.k: %v", err)
	}
	if kExp.Scheme == nil || kExp.Scheme.String() != "int" {
		t.Fatalf("u/l.k scheme = %v, want int", kExp.Scheme)
	}
	fExp, err := reg.GetExport("u/l", "f")
	if err != nil {
		t.Fatalf("GetExport u/l.f: %v", err)
	}
	if fExp.Scheme == nil || fExp.Scheme.String() != "int -> int" {
		t.Fatalf("u/l.f scheme = %v, want int -> int", fExp.Scheme)
	}

	// Non-value (expansive) module-level let must still export its real scheme.
	if _, err := reg.LoadModule("u/expansive", "let k = 1 + 2\nlet g = \\x. x + k\n"); err != nil {
		t.Fatalf("load u/expansive: %v", err)
	}
	ek, err := reg.GetExport("u/expansive", "k")
	if err != nil {
		t.Fatalf("GetExport u/expansive.k: %v", err)
	}
	if ek.Scheme == nil || ek.Scheme.String() != "int" {
		t.Fatalf("u/expansive.k scheme = %v, want int", ek.Scheme)
	}
	if _, err := reg.LoadModule("u/imp_exp", "module u/imp_exp\nimport u/expansive (k)\nexport pure func main() -> int = k\n"); err != nil {
		t.Fatalf("importing expansive let k failed: %v", err)
	}

	// Importing a missing symbol produces IMP010, not "undefined global variable".
	_, err = reg.LoadModule("u/imp_missing", "module u/imp_missing\nimport u/l (j)\nexport pure func main() -> int = j\n")
	if err == nil || !strings.Contains(err.Error(), "IMP010") || !strings.Contains(err.Error(), "j") {
		t.Fatalf("expected IMP010 for missing symbol j from u/l, got: %v", err)
	}

	// Importing an unexported symbol from an explicit-export module produces IMP010.
	if _, err := reg.LoadModule("u/priv", "module u/priv\nlet secret = 7\nexport pure func pub() -> int = secret\n"); err != nil {
		t.Fatalf("load u/priv: %v", err)
	}
	_, err = reg.LoadModule("u/imp_priv", "module u/imp_priv\nimport u/priv (secret)\nexport pure func main() -> int = secret\n")
	if err == nil || !strings.Contains(err.Error(), "IMP010") || !strings.Contains(err.Error(), "secret") {
		t.Fatalf("expected IMP010 for unexported symbol secret from u/priv, got: %v", err)
	}

	// A module-level let in a script must carry its real scheme (not αN) and
	// must not be clobbered by a later block expression shadowing the same name.
	if _, err := reg.LoadModule("u/scr", "type T = A | B\nlet k = 5\nlet one = \\u. 42 in 0\n{ let k = 99; 0 }\n"); err != nil {
		t.Fatalf("load u/scr: %v", err)
	}
	sk, err := reg.GetExport("u/scr", "k")
	if err != nil {
		t.Fatalf("GetExport u/scr.k: %v", err)
	}
	if v, err := reg.ExportValue("u/scr", "k"); fmt.Sprint(v) != "5" {
		t.Fatalf("u/scr.k value = %v (%v), want 5", v, err)
	}
	if sk.Scheme == nil || sk.Scheme.String() != "int" {
		t.Fatalf("u/scr.k scheme = %v, want int", sk.Scheme)
	}
	// Verify a polymorphic lambda that doesn't touch k stays polymorphic.
	if _, err := reg.LoadModule("u/poly", "let k = 5\nlet inc = \\x. x + 1\n"); err != nil {
		t.Fatalf("load u/poly: %v", err)
	}
	incExp, err := reg.GetExport("u/poly", "inc")
	if err != nil {
		t.Fatalf("GetExport u/poly.inc: %v", err)
	}
	if incExp.Scheme == nil || !strings.Contains(incExp.Scheme.String(), "Num") {
		t.Fatalf("u/poly.inc scheme = %v, want Num-constrained polymorphic scheme", incExp.Scheme)
	}
}

func TestModuleRegistry_ScriptOwnADTConstructor(t *testing.T) {
	cases := []struct {
		name string
		mod  string
		src  string
		want map[string]string
	}{
		{
			name: "nullary constructor in top-level expr",
			mod:  "u/scr_nullary",
			src:  "type C = R | S\nR\n",
		},
		{
			name: "payload constructor in top-level expr",
			mod:  "u/scr_payload",
			src:  "type C = R(int) | S\nR(42)\n",
		},
		{
			name: "own constructor bound to module let",
			mod:  "u/scr_let_ctor",
			src:  "type T = A | B\nlet x = 5\nlet y = A\nlet one = \\u. 42 in 0\n",
			want: map[string]string{"x": "int", "y": "T"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			reg := NewModuleRegistry()
			if _, err := reg.LoadModule(tc.mod, tc.src); err != nil {
				t.Fatalf("LoadModule(%s) failed: %v", tc.mod, err)
			}
			for expName, wantScheme := range tc.want {
				exp, err := reg.GetExport(tc.mod, expName)
				if err != nil {
					t.Fatalf("GetExport(%s, %s): %v", tc.mod, expName, err)
				}
				if exp.Scheme == nil || exp.Scheme.String() != wantScheme {
					t.Fatalf("%s.%s scheme = %v, want %s", tc.mod, expName, exp.Scheme, wantScheme)
				}
			}
		})
	}
}
