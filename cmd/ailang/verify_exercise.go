package main

import (
	"fmt"

	"github.com/sunholo-data/ailang/internal/pipeline"
	"github.com/sunholo-data/ailang/internal/smt"
	ailangtesting "github.com/sunholo-data/ailang/internal/testing"
)

// verify_exercise.go — `ailang verify --exercise` (M-VERIFY-RUNTIME-AGREEMENT M3).
//
// For each VERIFIED function in a verification report, runs its contract at
// runtime on generated inputs (reusing `ailang test`'s generators and derived
// seeds) and, when narrow `requires` clauses reject random inputs, asks Z3 for
// concrete satisfying inputs. Any input where `requires` holds and `ensures`
// returns false promotes the row to CONTRADICTED (exit 1) — a verifier-vs-
// runtime bug in AILANG.

const exerciseZ3MaxInputs = 10

func exerciseVerifiedReport(report *smt.VerifyReport, filename string, result pipeline.Result, opts smt.VerifyOptions) {
	if report == nil || report.Verified == 0 {
		return
	}
	ex, err := ailangtesting.NewContractExerciser(filename, result.Artifacts.AST, opts.Timeout)
	if err != nil {
		for i := range report.Results {
			if report.Results[i].Status == "verified" {
				report.Results[i].Exercise = &smt.ExerciseResult{
					Status: "not_exercised",
					Reason: fmt.Sprintf("exerciser setup failed: %v", err),
				}
			}
		}
		return
	}

	verifyMods := verifyModulesFromPipeline(result)
	for i := range report.Results {
		if report.Results[i].Status != "verified" {
			continue
		}
		r := &report.Results[i]
		er, vacuous := exerciseOneVerified(ex, result, verifyMods, opts, r.Function)
		r.Exercise = er
		if vacuous {
			*r = smt.AddVacuousCaveat(*r)
		}
		if er.Status == "contradicted" {
			r.Status = "contradicted"
			r.Reason = er.Reason
			report.Verified--
			report.Contradicted++
		}
	}
	report.ExerciseEngine = ex.EngineName()
}

func exerciseOneVerified(
	ex *ailangtesting.ContractExerciser,
	result pipeline.Result,
	verifyMods map[string]smt.VerifyModule,
	opts smt.VerifyOptions,
	funcName string,
) (*smt.ExerciseResult, bool) {
	randRun := ex.ExerciseRandom(funcName)
	if randRun.Violated {
		return &smt.ExerciseResult{
			Status: "contradicted",
			Inputs: randRun.Accepted + 1,
			Source: "random",
			Engine: randRun.Engine,
			Input:  randRun.Input,
			Reason: randRun.Reason,
		}, false
	}
	if randRun.TimedOut {
		return stoppedAtLimit(randRun, randRun.Engine)
	}

	// Narrow `requires` clause rejected all (or almost all) random inputs:
	// ask Z3 for concrete satisfying inputs and run them at runtime.
	if randRun.SkipKind == ailangtesting.SkipKindOutOfContract || (randRun.Accepted < exerciseZ3MaxInputs && randRun.Discarded > 0) {
		z3Res := smt.SearchRequiresInputs(
			result.Artifacts.Core,
			result.Artifacts.AST,
			verifyMods,
			opts,
			funcName,
			smt.InputSearchOptions{MaxInputs: exerciseZ3MaxInputs},
		)
		vacuous := z3Res.Status == smt.InputSearchUnsat
		if len(z3Res.Inputs) > 0 {
			replayInputs := make([][]ailangtesting.ReplayArg, len(z3Res.Inputs))
			for i, args := range z3Res.Inputs {
				row := make([]ailangtesting.ReplayArg, len(args))
				for j, a := range args {
					row[j] = ailangtesting.ReplayArg{Name: a.Name, Literal: a.Literal}
				}
				replayInputs[i] = row
			}
			z3Run := ex.ExerciseConcrete(funcName, replayInputs)
			engine := combineEngines(randRun.Engine, z3Run.Engine)
			source := "z3"
			if randRun.Accepted > 0 {
				source = "random+z3"
			}
			if z3Run.Violated {
				return &smt.ExerciseResult{
					Status: "contradicted",
					Inputs: randRun.Accepted + z3Run.Accepted + 1,
					Source: source,
					Engine: engine,
					Input:  z3Run.Input,
					Reason: z3Run.Reason,
				}, vacuous
			}
			if z3Run.TimedOut {
				return stoppedAtLimit(z3Run, engine)
			}
			total := randRun.Accepted + z3Run.Accepted
			if total > 0 {
				return &smt.ExerciseResult{
					Status: "exercised",
					Inputs: total,
					Source: source,
					Engine: engine,
				}, vacuous
			}
			if z3Run.FirstRuntimeErr != "" {
				return &smt.ExerciseResult{
					Status: "not_exercised",
					Engine: engine,
					Reason: fmt.Sprintf("Z3 inputs failed at runtime: %s", z3Run.FirstRuntimeErr),
				}, vacuous
			}
			return &smt.ExerciseResult{
				Status: "not_exercised",
				Engine: engine,
				Reason: "Z3 inputs did not satisfy requires at runtime",
			}, vacuous
		}

		if randRun.Accepted > 0 {
			return &smt.ExerciseResult{
				Status: "exercised",
				Inputs: randRun.Accepted,
				Source: "random",
				Engine: randRun.Engine,
			}, vacuous
		}
		reason := z3Res.Reason
		if reason == "" {
			reason = randRun.Reason
		}
		return &smt.ExerciseResult{
			Status: "not_exercised",
			Engine: randRun.Engine,
			Reason: reason,
		}, vacuous
	}

	if randRun.Accepted > 0 {
		return &smt.ExerciseResult{
			Status: "exercised",
			Inputs: randRun.Accepted,
			Source: "random",
			Engine: randRun.Engine,
		}, false
	}

	return &smt.ExerciseResult{
		Status: "not_exercised",
		Engine: randRun.Engine,
		Reason: randRun.Reason,
	}, false
}

// stoppedAtLimit is the row of a function that was still running at the time
// limit. Inputs that passed before it do not make it exercised: that would hide
// the input on which the function may never return.
func stoppedAtLimit(run ailangtesting.ExerciseRun, engine string) *smt.ExerciseResult {
	return &smt.ExerciseResult{
		Status: "not_exercised",
		Engine: engine,
		Input:  run.Input,
		Reason: run.Reason,
	}
}

func combineEngines(a, b string) string {
	switch {
	case a == "":
		return b
	case b == "", a == b:
		return a
	default:
		return "vm+evaluator"
	}
}
