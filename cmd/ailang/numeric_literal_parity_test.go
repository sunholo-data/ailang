package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// M-SOUND-NUMERIC-LITERALS: an integer literal resolved at Float must be a
// float on BOTH engines. Every entry below passed `ailang check` before the
// fix and then failed at runtime ("expected float arguments", "missing
// dictionary method: prelude::Fractional::Int::add", the VM's "type mismatch
// Int vs Float", "scatterAdd: arg 0 element 0 must be float") or returned an
// Int where the type said float (retZero printed 0, tuple printed (1, 1.5)).
// Strict bytecode proves the VM ran it rather than bridging to the evaluator.
const numericLiteralSource = `module numeric_literal
import std/array (make, scatterAdd)
import std/map (empty, insert, lookup, member)

export pure func cmpGe(f: float) -> bool = f >= 0
export pure func litLeft(f: float) -> bool = 0 < f
export pure func addOne(f: float) -> float = f + 1
export pure func mulTwo(f: float) -> float = 2 * f
export pure func retZero(f: float) -> float = 0
export pure func tuple(f: float) -> (float, float) = (1, f)
export pure func list(f: float) -> [float] = [1, f, 3]
export pure func letLit(h: float) -> float { let w = 70; w / (h * h) }
export pure func letInc(f: float) -> float { let inc = \x. x + 1; inc(f) }
export pure func scatter(f: float) -> Array[float] = scatterAdd(make(3, 0), [0, 0, 2], [1, 2, 5])
export pure func intsStayInts(f: float) -> int { let n = 7; n / 2 }
export pure func floatMapKey(f: float) -> string { let m: Map[float, string] = insert(empty(), 1, "x"); show(lookup(m, 1.0)) }
export pure func tupleMapKey(f: float) -> bool { let m: Map[(float, int), string] = insert(empty(), (2, 3), "y"); member(m, (f, 3)) }
`

func TestNumericLiteralParityVMvsInterpreter(t *testing.T) {
	bin := buildAilang(t)
	file := filepath.Join(t.TempDir(), "numeric_literal.ail")
	if err := os.WriteFile(file, []byte(numericLiteralSource), 0o644); err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		"cmpGe":        "true",
		"litLeft":      "true",
		"addOne":       "3.0",
		"mulTwo":       "4.0",
		"retZero":      "0.0",
		"tuple":        "(1.0, 2.0)",
		"list":         "[1.0, 2.0, 3.0]",
		"letLit":       "17.5",
		"letInc":       "3.0",
		"scatter":      "#[3.0, 0.0, 5.0]",
		"intsStayInts": "3",
		// The int literal key is the float 1.0 / 2.0, so the map-key encoder
		// (internal/pcoll) files it where a float lookup finds it.
		"floatMapKey": `Some("x")`,
		"tupleMapKey": "true",
	}
	for entry, w := range want {
		interp, ierr, icode := runAilangBin(t, bin, "run", "--evaluator", "--quiet", "--entry", entry, "--args-json", "2.0", file)
		vm, verr, vcode := runAilangBin(t, bin, "run", "--quiet", "--bytecode", "--strict-bytecode", "--entry", entry, "--args-json", "2.0", file)
		if icode != 0 || vcode != 0 {
			t.Errorf("%s: exit interp=%d vm=%d\ninterp stderr: %s\nvm stderr: %s", entry, icode, vcode, ierr, verr)
			continue
		}
		if got := strings.TrimSpace(interp); got != w {
			t.Errorf("%s: interpreter %q, want %q", entry, got, w)
		}
		if got := strings.TrimSpace(vm); got != w {
			t.Errorf("%s: VM %q, want %q", entry, got, w)
		}
	}
}

// An integer literal inside a generic TOP-LEVEL function instantiated at
// float, which the literal restriction does not reach (a module declaration
// is exempt). When the function's generality is inferred it runs, through the
// function's float variant (#2378; it was a run-time error, "received an int
// and a float"). When a signature declares it generic (`incG[a](x: a) -> a`),
// the literal at the rigid `a` is TC_RIGID_001 at check time (#2273).
func TestNumericLiteralInGenericTopLevelFunction(t *testing.T) {
	bin := buildAilang(t)
	for _, c := range []struct{ name, decl, want string }{
		{"inferred generic: runs at float", "func incG(x) { x + 1 }", ""},
		{"declared generic: check-time TC_RIGID_001", "func incG[a](x: a) -> a { x + 1 }", "TC_RIGID_001"},
	} {
		t.Run(c.name, func(t *testing.T) {
			file := filepath.Join(t.TempDir(), "numeric_residue.ail")
			src := "module numeric_residue\n" + c.decl + "\nexport pure func run(f: float) -> float = incG(f)\n"
			if err := os.WriteFile(file, []byte(src), 0o644); err != nil {
				t.Fatal(err)
			}
			out, stderr, code := runAilangBin(t, bin, "run", "--quiet", "--entry", "run", "--args-json", "2.5", file)
			if c.want == "" {
				if code != 0 || strings.TrimSpace(out) != "3.5" {
					t.Fatalf("incG(2.5): want 3.5, got exit %d, stdout %q, stderr %s", code, out, stderr)
				}
				return
			}
			if code == 0 {
				t.Fatalf("expected an error for an int literal at a generic float instantiation")
			}
			if !strings.Contains(stderr, c.want) {
				t.Errorf("error should contain %q, got: %s", c.want, stderr)
			}
		})
	}
}
