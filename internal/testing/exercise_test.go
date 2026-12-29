package testing

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sunholo-data/ailang/internal/ast"
	"github.com/sunholo-data/ailang/internal/lexer"
	"github.com/sunholo-data/ailang/internal/parser"
)

func parseTempModule(t *testing.T, code string) (string, *ast.File) {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "ex_mod.ail")
	if err := os.WriteFile(path, []byte(code), 0o600); err != nil {
		t.Fatal(err)
	}
	l := lexer.New(code, path)
	p := parser.New(l)
	file := p.ParseFile()
	if len(p.Errors()) > 0 {
		t.Fatalf("parse errors: %v", p.Errors())
	}
	return path, file
}

func TestContractExerciser_RandomAndConcrete(t *testing.T) {
	src := `module ex_mod

import std/option (Option, Some, None)
import std/audio (Pcm16Quantization, RejectOutOfRange, ClipOutOfRange)

export pure func double(x: int) -> int
  requires { x >= 0 }
  ensures { result == x + x }
{
  x * 2
}

export pure func constTwo() -> int
  ensures { result == 2 }
{
  1 + 1
}

export pure func onlyBig(x: int) -> int
  requires { x >= 10000 }
  ensures { result >= 10000 }
{
  x
}

export pure func optUnwrap(o: Option[int]) -> int
  ensures { result >= 0 || result < 0 }
{
  match o { Some(v) => v, None => 0 }
}

export pure func importedAdt(q: Pcm16Quantization) -> int
  ensures { result >= 0 }
{
  match q { RejectOutOfRange => 0, ClipOutOfRange => 1 }
}

export pure func brokenEnsures(x: int) -> int
  ensures { result > 0 }
{
  0 - 1
}
`
	path, file := parseTempModule(t, src)
	ex, err := NewContractExerciser(path, file, 5*time.Second)
	if err != nil {
		t.Fatalf("NewContractExerciser: %v", err)
	}

	t.Run("random_passes_100", func(t *testing.T) {
		r := ex.ExerciseRandom("double")
		if r.Violated {
			t.Fatalf("unexpected violation: %+v", r)
		}
		if r.Accepted != 100 {
			t.Fatalf("accepted = %d, want 100 (reason=%q)", r.Accepted, r.Reason)
		}
		if r.Engine == "" {
			t.Errorf("expected Engine to be named, got empty")
		}
	})

	t.Run("zero_arg_runs_once", func(t *testing.T) {
		r := ex.ExerciseRandom("constTwo")
		if r.Violated || r.Accepted != 1 {
			t.Fatalf("constTwo: got %+v, want Accepted=1 Violated=false", r)
		}
	})

	t.Run("narrow_requires_skips_out_of_contract", func(t *testing.T) {
		r := ex.ExerciseRandom("onlyBig")
		if r.Violated || r.Accepted != 0 || r.SkipKind != SkipKindOutOfContract {
			t.Fatalf("onlyBig: got %+v, want Accepted=0 SkipKind=%q", r, SkipKindOutOfContract)
		}
	})

	t.Run("imported_type_no_generator", func(t *testing.T) {
		r := ex.ExerciseRandom("importedAdt")
		if r.Violated || r.Accepted != 0 || r.SkipKind != SkipKindNoGenerator {
			t.Fatalf("importedAdt: got %+v, want Accepted=0 SkipKind=%q", r, SkipKindNoGenerator)
		}
	})

	t.Run("option_is_generated", func(t *testing.T) {
		if r := ex.ExerciseRandom("optUnwrap"); r.Violated || r.Accepted != 100 {
			t.Fatalf("optUnwrap: got %+v, want Accepted=100", r)
		}
	})

	t.Run("concrete_input_passes", func(t *testing.T) {
		r := ex.ExerciseConcrete("onlyBig", [][]ReplayArg{
			{{Name: "x", Literal: &ast.Literal{Kind: ast.IntLit, Value: 10001}}},
			{{Name: "x", Literal: &ast.Literal{Kind: ast.IntLit, Value: 10002}}},
		})
		if r.Violated || r.Accepted != 2 {
			t.Fatalf("concrete onlyBig: got %+v, want Accepted=2 Violated=false", r)
		}
	})

	t.Run("broken_ensures_contradicted", func(t *testing.T) {
		r := ex.ExerciseRandom("brokenEnsures")
		if !r.Violated {
			t.Fatalf("expected violation, got %+v", r)
		}
		if r.Input == "" || !strings.Contains(r.Input, "x=") {
			t.Errorf("expected failing input with parameter x, got %q", r.Input)
		}
	})
}
