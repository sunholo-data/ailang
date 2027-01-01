package testing

import (
	"os"
	"path/filepath"
	"runtime"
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

const hangModuleSrc = `module hang

pure func spin(n: int) -> int ! {} = if n == 0 - 1 then 0 else spin(n + 0)

export pure func f(x: int) -> bool ! {}
  ensures { result || !result }
{
  spin(x) >= 0
}

export pure func fast(x: int) -> int ! {}
  ensures { result == x + 1 }
{
  x + 1
}

export pure func hangRequires(x: int) -> int ! {}
  requires { spin(x) >= 0 }
  ensures { result == x }
{
  x
}

export pure func narrowHang(x: int) -> bool ! {}
  requires { x >= 10000 }
  ensures { result || !result }
{
  spin(x) >= 0
}
`

func TestContractExerciser_TimeLimitStopsEvaluation(t *testing.T) {
	for _, useEval := range []bool{false, true} {
		name := "vm"
		if useEval {
			name = "evaluator"
		}
		t.Run(name, func(t *testing.T) {
			path, file := parseTempModule(t, hangModuleSrc)
			limit := 150 * time.Millisecond
			ex, err := NewContractExerciser(path, file, limit)
			if err != nil {
				t.Fatalf("NewContractExerciser: %v", err)
			}
			ex.runner.executor.evaluator = useEval

			start := time.Now()
			r := ex.ExerciseRandom("f")
			elapsed := time.Since(start)
			if !r.TimedOut {
				t.Fatalf("ExerciseRandom(f): TimedOut=false (run=%+v), want true", r)
			}
			if r.SkipKind != SkipKindTimeout {
				t.Fatalf("ExerciseRandom(f): SkipKind=%q, want %q", r.SkipKind, SkipKindTimeout)
			}
			if !strings.Contains(r.Reason, "timed out") {
				t.Fatalf("ExerciseRandom(f): Reason=%q, want mention of timed out", r.Reason)
			}
			if elapsed > 3*time.Second {
				t.Fatalf("ExerciseRandom(f) took %v with limit %v", elapsed, limit)
			}

			rFast := ex.ExerciseRandom("fast")
			if rFast.TimedOut || rFast.Violated || rFast.Accepted != 100 {
				t.Fatalf("ExerciseRandom(fast) after timeout: got %+v, want Accepted=100", rFast)
			}

			rReq := ex.ExerciseRandom("hangRequires")
			if !rReq.TimedOut || rReq.SkipKind != SkipKindTimeout {
				t.Fatalf("ExerciseRandom(hangRequires): got %+v, want TimedOut/timeout", rReq)
			}

			rConc := ex.ExerciseConcrete("narrowHang", [][]ReplayArg{
				{{Name: "x", Literal: &ast.Literal{Kind: ast.IntLit, Value: 10000}}},
			})
			if !rConc.TimedOut || rConc.SkipKind != SkipKindTimeout {
				t.Fatalf("ExerciseConcrete(narrowHang): got %+v, want TimedOut/timeout", rConc)
			}
		})
	}
}

func TestContractExerciser_TimeLimitLeavesNoGoroutinesRunning(t *testing.T) {
	path, file := parseTempModule(t, hangModuleSrc)
	ex, err := NewContractExerciser(path, file, 60*time.Millisecond)
	if err != nil {
		t.Fatalf("NewContractExerciser: %v", err)
	}
	if r := ex.ExerciseRandom("fast"); r.Accepted != 100 {
		t.Fatalf("warmup fast: %+v", r)
	}
	runtime.GC()
	before := runtime.NumGoroutine()

	const rounds = 6
	for range rounds {
		r := ex.ExerciseRandom("f")
		if !r.TimedOut {
			t.Fatalf("expected timeout, got %+v", r)
		}
	}
	runtime.GC()
	time.Sleep(50 * time.Millisecond)
	after := runtime.NumGoroutine()
	if after > before+2 {
		t.Fatalf("goroutine count grew after %d timeouts: before=%d after=%d (leaked evaluations)", rounds, before, after)
	}
}

func TestWitnessReplayer_TimeLimitStopsEvaluation(t *testing.T) {
	path, file := parseTempModule(t, hangModuleSrc)
	w := NewWitnessReplayer(path, file, 80*time.Millisecond)

	_, held, detail := w.ReplayStatus("fast", []ReplayArg{{Name: "x", Literal: &ast.Literal{Kind: ast.IntLit, Value: 1}}})
	if !held {
		t.Fatalf("warmup fast failed: %s", detail)
	}
	runtime.GC()
	before := runtime.NumGoroutine()

	for range 5 {
		violated, held, detail := w.ReplayStatus("f", []ReplayArg{{Name: "x", Literal: &ast.Literal{Kind: ast.IntLit, Value: 5}}})
		if violated || held || !strings.Contains(detail, "did not finish within") {
			t.Fatalf("ReplayStatus(f) = (%v, %v, %q), want undecided timeout", violated, held, detail)
		}
	}
	runtime.GC()
	time.Sleep(50 * time.Millisecond)
	after := runtime.NumGoroutine()
	if after > before+2 {
		t.Fatalf("WitnessReplayer leaked goroutines across 5 timeouts: before=%d after=%d", before, after)
	}
}
