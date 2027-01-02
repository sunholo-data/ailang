package main

// verify_print.go — output formatting for `ailang verify`.
//
// Extracted from verify.go in the M-SMT-CROSS-MODULE-TYPES follow-up to keep
// verify.go under the 800-line organisation budget. Contains only formatting
// helpers — no verification logic.

import (
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strings"

	"github.com/sunholo-data/ailang/internal/smt"
	"github.com/sunholo-data/ailang/internal/verification"
)

// printVerifyHuman prints human-readable verification results.
func printVerifyHuman(report *smt.VerifyReport, filename string, verbose bool) {
	results := report.Results
	verified, counterexample, contradicted, inconclusive := report.Verified, report.Counterexample, report.Contradicted, report.Inconclusive
	skipped, errCount, uncontracted := report.Skipped, report.Errors, report.Uncontracted
	total := verified + counterexample + contradicted + inconclusive + skipped + errCount + uncontracted

	fmt.Printf("\n%s Verifying contracts in %s\n", cyan("→"), filename)
	if z3ver := smt.Z3Version(); z3ver != "" {
		fmt.Printf("  Solver: %s\n", z3ver)
	}
	fmt.Printf("  Scope: verifier reported verified under the encoded model; %s\n", reportEvidence(report).Summary())
	if report.ExerciseEngine != "" {
		fmt.Printf("  Exercise engine: %s\n", report.ExerciseEngine)
	}
	fmt.Println()

	hasBounded := false
	for _, r := range results {
		switch r.Status {
		case "verified":
			label := verifiedRowLabel(r)
			if r.BoundedDepth > 0 && r.Induction == "" {
				hasBounded = true
			}
			fmt.Printf("  %s %s  %s\n", green(label), bold(r.Function), dim(r.Duration.String()))
			if r.Exercise != nil && r.Exercise.Input != "" {
				fmt.Printf("    Stopped on input: %s\n", r.Exercise.Input)
			}
			printCaveats(r.Caveats)
		case "contradicted":
			fmt.Printf("  %s %s\n", red("✗ CONTRADICTED"), bold(r.Function))
			engine := report.ExerciseEngine
			if r.Exercise != nil && r.Exercise.Engine != "" {
				engine = r.Exercise.Engine
			}
			if engine != "" {
				fmt.Printf("    This is a bug in AILANG: the verifier proved this contract, but it was false at runtime (%s).\n", engine)
			} else {
				fmt.Printf("    This is a bug in AILANG: the verifier proved this contract, but it was false at runtime.\n")
			}
			if r.Exercise != nil && r.Exercise.Input != "" {
				fmt.Printf("    Input: %s\n", r.Exercise.Input)
			}
			if r.Exercise != nil && r.Exercise.Reason != "" {
				fmt.Printf("    Detail: %s\n", r.Exercise.Reason)
			}
			fmt.Printf("    Please report this at https://github.com/sunholo-data/ailang/issues\n")
		case "counterexample":
			label := "✗ VIOLATION"
			if r.Cached {
				label += " (cached)"
			}
			fmt.Printf("  %s %s\n", red(label), bold(r.Function))
			if r.Reason != "" {
				// Say how this one was decided: by running the function (the
				// bounded model alone was inconclusive), or at a call whose
				// callee's requires the inputs break.
				fmt.Printf("    %s\n", dim(r.Reason))
			}
			if len(r.Model) > 0 {
				fmt.Printf("    Counterexample:\n")
				for _, b := range r.Model {
					fmt.Printf("      %s: %s = %s\n", b.Name, b.Sort, b.Value)
				}
			}
		case "inconclusive":
			// A sat under bounded unrolling: not a violation, not a proof. The
			// model is withheld by default (it is usually a let-expression over
			// the frontier stub, not an input); --verbose keeps it.
			label := "? INCONCLUSIVE"
			if r.BoundedDepth > 0 {
				label = fmt.Sprintf("? INCONCLUSIVE (bounded: depth %d)", r.BoundedDepth)
			}
			if r.Cached {
				label += " (cached)"
			}
			fmt.Printf("  %s %s\n", yellow(label), bold(r.Function))
			if r.Reason != "" {
				fmt.Printf("    %s\n", r.Reason)
			}
			if verbose && len(r.Model) > 0 {
				header := "Candidate model (may depend on the unrolling frontier):"
				if r.ReasonCode == verification.InvalidModel {
					header = "Candidate model (rejected by model validation):"
				}
				fmt.Printf("    %s\n", header)
				for _, b := range r.Model {
					fmt.Printf("      %s: %s = %s\n", b.Name, b.Sort, b.Value)
				}
			}
		case "skipped":
			fmt.Printf("  %s %s\n", yellow("⚠ SKIPPED"), bold(r.Function))
			if r.Reason != "" {
				fmt.Printf("    Reason: %s", r.Reason)
				if r.ReasonCode != "" {
					fmt.Printf(" [%s]", r.ReasonCode)
				}
				fmt.Println()
			}
			if len(r.Rejections) > 0 {
				for _, rej := range r.Rejections {
					if rej.Hint != "" {
						fmt.Printf("    Hint: %s\n", rej.Hint)
					}
				}
			}
			printCaveats(r.Caveats) // a requires-only function's call-site requires findings
		case "uncontracted":
			// Rendered as one grouped line after the loop — a module with 14 of
			// these would otherwise bury the results that carry information.
		case "error", "unknown":
			label := "! ERROR"
			if r.Cached {
				label += " (cached)"
			}
			fmt.Printf("  %s %s\n", red(label), bold(r.Function))
			if r.Reason != "" {
				fmt.Printf("    %s\n", r.Reason)
			}
		}

		if verbose && r.SMTLib != "" {
			fmt.Printf("    SMT-LIB:\n")
			for _, line := range strings.Split(r.SMTLib, "\n") {
				if line != "" {
					fmt.Printf("      %s\n", line)
				}
			}
			fmt.Println()
		}
	}

	// Uncontracted exports, grouped. Names are listed so a function that was
	// meant to carry a contract and silently lost one is auditable without
	// diffing the source by hand.
	if uncontracted > 0 {
		var names []string
		for _, r := range results {
			if r.Status == "uncontracted" {
				names = append(names, r.Function)
			}
		}
		sort.Strings(names)
		fmt.Printf("  %s %s\n", yellow("○ NO CONTRACTS"), dim(strings.Join(names, ", ")))
		// An uncontracted export whose call may break a callee's requires, or
		// whose calls could not be checked at all (advisory: smt
		// verify_caller_requires.go), is named on its own line.
		for _, r := range results {
			if r.Status != "uncontracted" {
				continue
			}
			if hasCaveat(r, smt.CaveatRequiresViolation) {
				fmt.Printf("  %s %s\n", yellow("⚠ CALL MAY BREAK REQUIRES"), bold(r.Function))
			} else if hasCaveat(r, smt.CaveatRequiresUnchecked) {
				fmt.Printf("  %s %s\n", yellow("◌ CALLS NOT CHECKED"), bold(r.Function))
			} else {
				continue
			}
			printCaveats(r.Caveats)
		}
	}

	// Summary line
	fmt.Println()
	summary := fmt.Sprintf("  %d exported functions: ", total)
	parts := []string{}
	if verified > 0 {
		parts = append(parts, green(fmt.Sprintf("%d verified", verified)))
	}
	if contradicted > 0 {
		parts = append(parts, red(fmt.Sprintf("%d contradicted", contradicted)))
	}
	if counterexample > 0 {
		parts = append(parts, red(fmt.Sprintf("%d violations", counterexample)))
	}
	if inconclusive > 0 {
		parts = append(parts, yellow(fmt.Sprintf("%d inconclusive", inconclusive)))
	}
	if skipped > 0 {
		parts = append(parts, yellow(fmt.Sprintf("%d skipped", skipped)))
	}
	if errCount > 0 {
		parts = append(parts, red(fmt.Sprintf("%d errors", errCount)))
	}
	if uncontracted > 0 {
		parts = append(parts, yellow(fmt.Sprintf("%d without contracts", uncontracted)))
	}
	if len(parts) == 0 {
		parts = append(parts, "no functions with contracts")
	}
	fmt.Printf("%s%s\n", summary, strings.Join(parts, ", "))

	if hasBounded {
		fmt.Printf("\n  %s \"bounded: depth N\" means the property was verified assuming at most N\n", dim("Note:"))
		fmt.Printf("  %s levels of recursion under the encoded model; this is not an inductive proof.\n", dim("      "))
	}
	fmt.Println()
}

// printVerifyJSONNotRun is the `verify --json` report for a file that did not
// compile: the same keys as printVerifyJSON with outcome not_run and every
// counter zero, plus compile_errors. It used to print nothing at all.
func printVerifyJSONNotRun(filename string, compileErrors []string) {
	printVerifyJSONWith(&smt.VerifyReport{}, filename, verification.Tally{SolverAvailable: smt.Z3Available()}, compileErrors, nil)
}

// printVerifyJSON outputs verification results as JSON. t is the run's tally
// under the shared exit contract; outcome, obligations and available are
// additive fields (M-V1-VERIFICATION-HONESTY M1) with the same meaning as in
// the `check --verify` report. imported names imported modules whose
// contracts this run did not verify (importedContractModules).
func printVerifyJSON(report *smt.VerifyReport, filename string, t verification.Tally, imported []string) {
	printVerifyJSONWith(report, filename, t, nil, imported)
}

func printVerifyJSONWith(report *smt.VerifyReport, filename string, t verification.Tally, compileErrors, imported []string) {
	results := report.Results
	if results == nil {
		results = []smt.VerifyResult{}
	}
	verified, counterexample, contradicted, inconclusive := report.Verified, report.Counterexample, report.Contradicted, report.Inconclusive
	skipped, errCount, uncontracted := report.Skipped, report.Errors, report.Uncontracted
	output := struct {
		verification.Evidence
		File           string               `json:"file"`
		Outcome        verification.Outcome `json:"outcome"`
		Obligations    int                  `json:"obligations"`
		Available      bool                 `json:"available"`
		Verified       int                  `json:"verified"`
		Counterexample int                  `json:"counterexample"`
		Contradicted   int                  `json:"contradicted,omitempty"`
		Inconclusive   int                  `json:"inconclusive"`
		Skipped        int                  `json:"skipped"`
		Errors         int                  `json:"errors"`
		Uncontracted   int                  `json:"uncontracted"`
		Cached         int                  `json:"cached,omitempty"`
		TotalExported  int                  `json:"total_exported"`
		ExerciseEngine string               `json:"exercise_engine,omitempty"`
		Results        []smt.VerifyResult   `json:"results"`
		CompileErrors  []string             `json:"compile_errors,omitempty"`
		Imported       []string             `json:"imported_contracts_unverified,omitempty"`
	}{
		CompileErrors:  compileErrors,
		Imported:       imported,
		Evidence:       reportEvidence(report),
		File:           filename,
		Outcome:        verification.Classify(t),
		Obligations:    t.Obligations,
		Available:      t.SolverAvailable,
		Verified:       verified,
		Counterexample: counterexample,
		Contradicted:   contradicted,
		Inconclusive:   inconclusive,
		Skipped:        skipped,
		Errors:         errCount,
		Uncontracted:   uncontracted,
		Cached:         report.Cached,
		TotalExported:  verified + counterexample + contradicted + inconclusive + skipped + errCount + uncontracted,
		ExerciseEngine: report.ExerciseEngine,
		Results:        results,
	}

	data, err := json.MarshalIndent(output, "", "  ")
	if err != nil {
		fmt.Fprintf(os.Stderr, "%s: JSON encoding error: %v\n", red("Error"), err)
		os.Exit(1)
	}
	fmt.Println(string(data))
}

// reportEvidence is the report's evidence, or the default model's when absent.
func reportEvidence(report *smt.VerifyReport) verification.Evidence {
	if report != nil && report.Evidence.NumericModel != nil {
		return report.Evidence
	}
	return verification.EncodedEvidence()
}

// printCaveats prints a result's notes: a verified result's int64-overflow
// notes, and the advisory requires_violation notes of a function with no
// ensures. The float inputs note is on the Scope line; it is in --json per result.
func printCaveats(cs []smt.Caveat) {
	for _, c := range cs {
		if c.Kind == smt.CaveatFloatInputs {
			continue
		}
		fmt.Printf("    %s %s\n", yellow("note:"), dim(c.Detail))
		for _, b := range c.Model {
			fmt.Printf("      %s: %s = %s\n", b.Name, b.Sort, b.Value)
		}
	}
}

// verifiedRowLabel formats the ✓ VERIFIED prefix, combining inductive/bounded
// annotations with `--exercise` status when present.
func verifiedRowLabel(r smt.VerifyResult) string {
	var quals []string
	if r.Induction != "" {
		quals = append(quals, fmt.Sprintf("inductive: %s", r.Induction))
	} else if r.BoundedDepth > 0 {
		quals = append(quals, fmt.Sprintf("bounded: depth %d", r.BoundedDepth))
	}
	if r.Exercise != nil {
		switch r.Exercise.Status {
		case "exercised":
			unit := "inputs"
			if r.Exercise.Inputs == 1 {
				unit = "input"
			}
			quals = append(quals, fmt.Sprintf("exercised: %d %s", r.Exercise.Inputs, unit))
		case "not_exercised":
			reason := r.Exercise.Reason
			if reason == "" {
				reason = "no inputs executed"
			}
			quals = append(quals, fmt.Sprintf("not exercised: %s", reason))
		}
	}
	base := "✓ VERIFIED"
	if len(quals) > 0 {
		base = fmt.Sprintf("✓ VERIFIED (%s)", strings.Join(quals, "; "))
	}
	if r.Cached {
		return base + " (cached)"
	}
	return base
}
