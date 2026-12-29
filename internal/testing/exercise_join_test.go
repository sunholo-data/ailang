package testing_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sunholo-data/ailang/internal/pipeline"
	"github.com/sunholo-data/ailang/internal/smt"
	ailangtesting "github.com/sunholo-data/ailang/internal/testing"
	"github.com/sunholo-data/ailang/internal/types"
	"github.com/sunholo-data/ailang/internal/verification"
)

// TestVerifyExerciseJoin_RealZ3AndVM tests the full M-VERIFY-RUNTIME-AGREEMENT
// M3 pipeline (smt.Verify -> ContractExerciser -> smt.SatisfyingInputs ->
// ExerciseConcrete -> verification.ExitCode) against real Z3 and the real VM.
func TestVerifyExerciseJoin_RealZ3AndVM(t *testing.T) {
	if !smt.Z3Available() {
		t.Skip("Z3 not available")
	}

	src := `module ex_join_real

import std/audio (Pcm16Quantization, RejectOutOfRange, ClipOutOfRange)

export pure func addOne(x: int) -> int
  requires { x >= 0 && x < 1000 }
  ensures { result == x + 1 }
{
  x + 1
}

export pure func narrow(x: int) -> int
  requires { x >= 10000 && x <= 10002 }
  ensures { result >= 10000 }
{
  x
}

export pure func noGen(q: Pcm16Quantization) -> int
  ensures { result >= 0 || result < 0 }
{
  match q { RejectOutOfRange => 0, ClipOutOfRange => 1 }
}

export pure func impossible(x: int) -> int
  requires { x > 0 && x < 0 }
  ensures { result == 999 }
{
  x
}

export pure func tenth() -> float
  ensures { result == 0.3 }
{
  0.1 + 0.2
}
`
	dir := t.TempDir()
	filename := filepath.Join(dir, "ex_join_real.ail")
	if err := os.WriteFile(filename, []byte(src), 0o600); err != nil {
		t.Fatal(err)
	}
	res, err := pipeline.Run(pipeline.Config{DryLink: true, RelaxModules: true}, pipeline.Source{
		Code:     src,
		Filename: filename,
	})
	if err != nil || len(res.Errors) > 0 {
		t.Fatalf("compile failed: err=%v errors=%v", err, res.Errors)
	}

	mods := make(map[string]smt.VerifyModule, len(res.Modules))
	for k, m := range res.Modules {
		if m == nil {
			continue
		}
		coreTI, _ := m.CoreTI.(types.CoreTypeInfo)
		mods[k] = smt.VerifyModule{File: m.File, Core: m.Core, CoreTI: coreTI}
	}

	opts := smt.VerifyOptions{
		CoreTI:  res.Artifacts.CoreTI,
		Timeout: 5 * time.Second,
	}
	report := smt.Verify(res.Artifacts.Core, res.Artifacts.AST, mods, opts)
	if report.Verified != 5 {
		t.Fatalf("expected all 5 functions verified by Z3 before exercising, got verified=%d results=%+v", report.Verified, report.Results)
	}

	ex, err := ailangtesting.NewContractExerciser(filename, res.Artifacts.AST, opts.Timeout)
	if err != nil {
		t.Fatalf("NewContractExerciser: %v", err)
	}

	// 1. addOne: 100 random inputs on VM
	rAdd := ex.ExerciseRandom("addOne")
	if rAdd.Violated || rAdd.Accepted != 100 || rAdd.Engine != "vm" {
		t.Errorf("addOne: got %+v, want Accepted=100 Violated=false Engine=vm", rAdd)
	}

	// 2. narrow: random misses, Z3 synthesizes all 3 values in [10000,10002]
	rNarrow := ex.ExerciseRandom("narrow")
	if rNarrow.Accepted != 0 || rNarrow.SkipKind != ailangtesting.SkipKindOutOfContract {
		t.Fatalf("narrow random: got %+v, want out_of_contract", rNarrow)
	}
	z3Inputs, z3Reason := smt.SatisfyingInputs(res.Artifacts.Core, res.Artifacts.AST, mods, opts, "narrow", 10)
	if len(z3Inputs) != 3 {
		t.Fatalf("narrow Z3 inputs = %d (reason=%q), want 3", len(z3Inputs), z3Reason)
	}
	replayInputs := make([][]ailangtesting.ReplayArg, len(z3Inputs))
	for i, row := range z3Inputs {
		args := make([]ailangtesting.ReplayArg, len(row))
		for j, a := range row {
			args[j] = ailangtesting.ReplayArg{Name: a.Name, Literal: a.Literal}
		}
		replayInputs[i] = args
	}
	rNarrowZ3 := ex.ExerciseConcrete("narrow", replayInputs)
	if rNarrowZ3.Violated || rNarrowZ3.Accepted != 3 {
		t.Errorf("narrow concrete: got %+v, want Accepted=3 Violated=false", rNarrowZ3)
	}

	// 3. noGen: an imported ADT has no random generator
	rNoGen := ex.ExerciseRandom("noGen")
	if rNoGen.Violated || rNoGen.Accepted != 0 || rNoGen.SkipKind != ailangtesting.SkipKindNoGenerator {
		t.Errorf("noGen: got %+v, want no_generator", rNoGen)
	}

	// 4. impossible: Z3 proves requires is unsatisfiable
	z3Imp, impReason := smt.SatisfyingInputs(res.Artifacts.Core, res.Artifacts.AST, mods, opts, "impossible", 10)
	if len(z3Imp) != 0 || !strings.Contains(impReason, "unsatisfiable") {
		t.Errorf("impossible: got %d inputs reason=%q, want 0/unsatisfiable", len(z3Imp), impReason)
	}

	// 5. tenth: Z3 proves 0.1 + 0.2 == 0.3 under mathematical Real, VM returns false
	rTenth := ex.ExerciseRandom("tenth")
	if !rTenth.Violated {
		t.Fatalf("tenth: expected runtime contradiction for 0.1 + 0.2 == 0.3, got %+v", rTenth)
	}
	if rTenth.Input != "()" {
		t.Errorf("tenth: input = %q, want ()", rTenth.Input)
	}

	// Verify tally & exit code on contradiction
	for i := range report.Results {
		if report.Results[i].Function == "tenth" {
			report.Results[i].Status = "contradicted"
			report.Results[i].Exercise = &smt.ExerciseResult{
				Status: "contradicted",
				Inputs: 1,
				Source: "random",
				Engine: rTenth.Engine,
				Input:  rTenth.Input,
				Reason: rTenth.Reason,
			}
			report.Verified--
			report.Contradicted++
		}
	}
	tally := report.Tally()
	if got := verification.Classify(tally); got != verification.OutcomeContradicted {
		t.Errorf("Classify = %q, want %q", got, verification.OutcomeContradicted)
	}
	if code := verification.ExitCode(tally, verification.ExitPolicy{}); code != 1 {
		t.Errorf("ExitCode = %d, want 1", code)
	}
}
