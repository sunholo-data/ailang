package elaborate_test

import (
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/core"
	"github.com/sunholo-data/ailang/internal/elaborate"
	"github.com/sunholo-data/ailang/internal/lexer"
	"github.com/sunholo-data/ailang/internal/parser"
)

// Issue #2538: a top-level func (or module-level let) named like a builtin
// (`show`, `intToFloat`) silently lost to `$builtin.<name>`.
func TestBuiltinShadow_ModuleFuncWinsInEvalAndStrictBytecode(t *testing.T) {
	dir := t.TempDir()

	t.Run("show", func(t *testing.T) {
		src := `module shadow_show

pure func show(x: int) -> string = "mine"

export func main() -> string = show(5)
`
		evalOut, vmOut := evalAndStrictBytecode(t, dir, "shadow_show", src)
		if evalOut != "mine" {
			t.Errorf("evaluator: got %q, want %q", evalOut, "mine")
		}
		if vmOut != "mine" {
			t.Errorf("strict bytecode VM: got %q, want %q", vmOut, "mine")
		}
	})

	t.Run("intToFloat", func(t *testing.T) {
		src := `module shadow_int_to_float

pure func intToFloat(x: int) -> float = 99.0

export func main() -> float = intToFloat(5)
`
		evalOut, vmOut := evalAndStrictBytecode(t, dir, "shadow_int_to_float", src)
		if evalOut != "99" && evalOut != "99.0" {
			t.Errorf("evaluator: got %q, want 99/99.0", evalOut)
		}
		if vmOut != "99" && vmOut != "99.0" {
			t.Errorf("strict bytecode VM: got %q, want 99/99.0", vmOut)
		}
	})

	t.Run("no_shadow_keeps_builtin_show", func(t *testing.T) {
		src := `module keep_builtin_show

export func main() -> string = show(5)
`
		evalOut, vmOut := evalAndStrictBytecode(t, dir, "keep_builtin_show", src)
		if evalOut != "5" {
			t.Errorf("evaluator: got %q, want %q", evalOut, "5")
		}
		if vmOut != "5" {
			t.Errorf("strict bytecode VM: got %q, want %q", vmOut, "5")
		}
	})

	t.Run("interpolation_keeps_builtin_show", func(t *testing.T) {
		src := `module shadow_show_interp

pure func show(x: int) -> string = "mine"

export func main() -> string = "${show(5)}:${5}"
`
		evalOut, vmOut := evalAndStrictBytecode(t, dir, "shadow_show_interp", src)
		if evalOut != "mine:5" {
			t.Errorf("evaluator: got %q, want %q", evalOut, "mine:5")
		}
		if vmOut != "mine:5" {
			t.Errorf("strict bytecode VM: got %q, want %q", vmOut, "mine:5")
		}
	})
}

func TestBuiltinShadow_ElaboratorRestoresGlobalEnv(t *testing.T) {
	src1 := `module m1
pure func show(x: int) -> string = "mine"
export func f() -> string = show(5)
`
	src2 := `module m2
export func f() -> string = show(5)
`
	e := elaborate.NewElaborator()
	e.AddBuiltinsToGlobalEnv()

	parse := func(src, name string) *core.Program {
		p := parser.New(lexer.New(src, name))
		file := p.ParseFile()
		if len(p.Errors()) > 0 {
			t.Fatalf("parse %s: %v", name, p.Errors())
		}
		prog, err := e.ElaborateFile(file)
		if err != nil {
			t.Fatalf("elaborate %s: %v", name, err)
		}
		return prog
	}

	dump := func(prog *core.Program) string {
		var b strings.Builder
		for _, d := range prog.Decls {
			b.WriteString(d.String() + "\n")
		}
		return b.String()
	}

	if got := dump(parse(src1, "m1.ail")); strings.Contains(got, "$builtin.show") {
		t.Errorf("m1 should shadow builtin show, got core:\n%s", got)
	}
	if got := dump(parse(src2, "m2.ail")); !strings.Contains(got, "$builtin.show") {
		t.Errorf("m2 should still resolve show to $builtin.show after reusing elaborator, got core:\n%s", got)
	}
}
