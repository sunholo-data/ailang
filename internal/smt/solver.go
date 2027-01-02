package smt

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	ailangconfig "github.com/sunholo-data/ailang/internal/config"
	"github.com/sunholo-data/ailang/internal/proctree"
	"github.com/sunholo-data/ailang/internal/verification"
)

const (
	solverKillGrace     = 2 * time.Second
	versionProbeTimeout = 5 * time.Second
)

// SolverStatus represents the result of an SMT solver invocation.
type SolverStatus int

const (
	StatusVerified       SolverStatus = iota // unsat — postconditions hold for all inputs
	StatusCounterexample                     // sat — found inputs that violate postconditions
	StatusUnknown                            // unknown — solver could not determine
	StatusError                              // error — solver error or not found
)

func (s SolverStatus) String() string {
	switch s {
	case StatusVerified:
		return "verified"
	case StatusCounterexample:
		return "counterexample"
	case StatusUnknown:
		return "unknown"
	case StatusError:
		return "error"
	default:
		return fmt.Sprintf("status(%d)", int(s))
	}
}

// ModelBinding represents a variable assignment from a counterexample.
type ModelBinding struct {
	Name  string `json:"name"`
	Sort  string `json:"sort"`
	Value string `json:"value"`
	// Term is the parsed value (nil when the model was not parseable); it is
	// what witness replay converts into AILANG literals.
	Term *SExpr `json:"-"`
}

// SolverResult holds the result of running Z3 on an SMT-LIB program.
type SolverResult struct {
	ReasonCode verification.ReasonCode
	Status     SolverStatus
	Model      []ModelBinding // Populated when Status == StatusCounterexample
	Duration   time.Duration
	SMTLib     string // The input SMT-LIB program (for --verbose)
	RawOutput  string // Raw Z3 stdout
	Error      string // Error message if Status == StatusError
	Cached     bool   // True when served from the local verify result cache
}

// SolverConfig holds configuration for the Z3 solver.
type SolverConfig struct {
	Z3Path  string        // Path to z3 binary (auto-discovered if empty)
	Timeout time.Duration // Per-function timeout (default 5s)
}

// DefaultSolverConfig returns a SolverConfig with sensible defaults.
func DefaultSolverConfig() SolverConfig {
	return SolverConfig{
		Timeout: 5 * time.Second,
	}
}

// z3CommonPaths are the fixed locations FindZ3 tries after PATH.
var z3CommonPaths = []string{
	"/opt/homebrew/bin/z3", // macOS Homebrew (Apple Silicon)
	"/usr/local/bin/z3",    // macOS Homebrew (Intel) / Linux
	"/usr/bin/z3",          // Linux package manager
	"/snap/bin/z3",         // Ubuntu snap
}

// Z3Lookup describes where FindZ3 looked, for a "solver not found" message
// that names the actual search instead of assuming one platform's installer.
func Z3Lookup() string {
	if envPath := ailangconfig.Z3Path(); envPath != "" {
		return fmt.Sprintf("%s=%s (no such file)", ailangconfig.EnvZ3Path, envPath)
	}
	return fmt.Sprintf("%s is unset; no z3 on PATH or at %s", ailangconfig.EnvZ3Path, strings.Join(z3CommonPaths, ", "))
}

// FindZ3 discovers the Z3 binary location.
// Search order: AILANG_Z3_PATH env, PATH, common locations.
func FindZ3() (string, error) {
	// 1. Check AILANG_Z3_PATH environment variable
	if envPath := ailangconfig.Z3Path(); envPath != "" {
		if _, err := os.Stat(envPath); err == nil {
			return envPath, nil
		}
		return "", fmt.Errorf("AILANG_Z3_PATH set to %q but file not found", envPath)
	}

	// 2. Check PATH
	if path, err := exec.LookPath("z3"); err == nil {
		return path, nil
	}

	// 3. Check common locations
	for _, p := range z3CommonPaths {
		if _, err := os.Stat(p); err == nil {
			return p, nil
		}
	}

	return "", fmt.Errorf("Z3 solver not found. Install with: brew install z3 (macOS) or apt install z3 (Linux). Or set AILANG_Z3_PATH")
}

// noPrintSuccess turns off the `success` lines of smtlib2_compliant. It is on the
// script's first line, so the line numbers in Z3's errors stay right.
const noPrintSuccess = "(set-option :print-success false) "

// fullModel ends smtlib2_compliant once everything is type-checked and solved: under
// it get-model leaves out the inputs the solver did not need.
const fullModel = "(set-option :smtlib2_compliant false) (get-model)"

// Solve runs Z3 on an SMT-LIB program and parses the result. The solver has a
// hard wall-clock bound of the greater of the configured timeout and effective
// Z3 timeout, plus solverKillGrace. Expiry returns StatusUnknown with a
// "solver timeout" error.
func Solve(smtlib string, config SolverConfig) (*SolverResult, error) {
	start := time.Now()
	result := &SolverResult{
		SMTLib: smtlib,
	}

	// Find Z3
	z3Path := config.Z3Path
	if z3Path == "" {
		var err error
		z3Path, err = FindZ3()
		if err != nil {
			result.ReasonCode = verification.VerifierError
			result.Status = StatusError
			result.Error = err.Error()
			result.Duration = time.Since(start)
			return result, nil
		}
	}

	// Write SMT-LIB to temp file
	tmpFile, err := os.CreateTemp("", "ailang-smt-*.smt2")
	if err != nil {
		return nil, fmt.Errorf("creating temp file: %w", err)
	}
	tmpPath := tmpFile.Name()
	if !ailangconfig.DumpSMT() {
		defer os.Remove(tmpPath)
	}

	if _, err := tmpFile.WriteString(noPrintSuccess + strings.Replace(smtlib, "(get-model)", fullModel, 1)); err != nil {
		tmpFile.Close()
		return nil, fmt.Errorf("writing SMT-LIB: %w", err)
	}
	tmpFile.Close()

	// Build Z3 command with timeout
	timeoutSecs := int(config.Timeout.Seconds())
	if timeoutSecs < 1 {
		timeoutSecs = 5
	}
	args := []string{
		"-smt2",
		fmt.Sprintf("-T:%d", timeoutSecs),
		"model_validate=true",
		// Without it Z3 converts between Int and Real where the sorts disagree.
		// With it Z3 still converts an argument of a define-fun; there only
		// refusedTypes keeps the sorts right.
		"smtlib2_compliant=true",
		tmpPath,
	}

	effectiveTimeout := time.Duration(timeoutSecs) * time.Second
	hardTimeout := max(config.Timeout, effectiveTimeout) + solverKillGrace
	ctx, cancel := context.WithTimeout(context.Background(), hardTimeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, z3Path, args...)
	proctree.Configure(cmd)
	cmd.WaitDelay = solverKillGrace
	output, err := cmd.CombinedOutput()
	result.Duration = time.Since(start)
	result.RawOutput = string(output)

	// Output from a process killed at the deadline is not trustworthy. Classify
	// the result before parsing so a partial prefix can never report verification.
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		result.Status = StatusUnknown
		result.Error = "solver timeout"
		result.ReasonCode = verification.SolverTimeout
		return result, nil
	}

	// Parse result - Z3 exits 0 for sat/unsat, non-zero for errors
	// But also exits non-zero when model is unavailable (unsat + get-model)
	outputStr := trimLeadingSuccess(strings.TrimSpace(string(output)))

	if strings.HasPrefix(outputStr, "unsat") {
		result.Status = StatusVerified
		return result, nil
	}

	// Z3 with model_validate=true prints sat followed by
	// `(error "... an invalid model was generated")` (and exits non-zero) when
	// its own model fails to satisfy the assertions. Never report that as a
	// counterexample — classify it as StatusUnknown + verification.InvalidModel
	// so solverVerifyResult reports inconclusive.
	if isInvalidModelOutput(outputStr) {
		result.Status = StatusUnknown
		result.ReasonCode = verification.InvalidModel
		result.Error = invalidModelError(outputStr)
		result.Model = parseModel(outputStr)
		fillResultSort(result.Model, smtlib)
		return result, nil
	}

	if strings.HasPrefix(outputStr, "sat") {
		result.Status = StatusCounterexample
		result.Model = parseModel(outputStr)
		fillResultSort(result.Model, smtlib)
		return result, nil
	}

	if strings.HasPrefix(outputStr, "unknown") {
		result.ReasonCode = verification.SolverUnknown
		result.Status = StatusUnknown
		return result, nil
	}

	// Check for timeout
	if strings.Contains(outputStr, "timeout") {
		result.Status = StatusUnknown
		result.Error = "solver timeout"
		result.ReasonCode = verification.SolverTimeout
		return result, nil
	}

	// Other error
	if err != nil {
		result.ReasonCode = verification.VerifierError
		result.Status = StatusError
		result.Error = fmt.Sprintf("Z3 error (exit %v): %s", err, outputStr)
		return result, nil
	}

	result.ReasonCode = verification.VerifierError
	result.Status = StatusError
	result.Error = fmt.Sprintf("unexpected Z3 output: %s", outputStr)
	return result, nil
}

// parseModel extracts variable bindings from Z3 sat output.
// Z3 model format:
//
//	sat
//	(
//	  (define-fun x () Int
//	    0)
//	  (define-fun result () Int
//	    5)
//	)
func parseModel(output string) []ModelBinding {
	if bindings, ok := parseModelSExpr(output); ok {
		return bindings
	}
	return parseModelLines(output)
}

// parseModelSExpr reads the model as S-expressions, so multi-line values and
// compound sorts such as (Seq Int) come through whole (the line reader cut
// `(define-fun xs () (Seq Int)` at the first space and printed "(Seq = Int").
func parseModelSExpr(output string) ([]ModelBinding, bool) {
	exprs, err := ParseSExprs(output)
	if err != nil {
		return nil, false
	}
	var bindings []ModelBinding
	var resultValue *SExpr
	found := false
	for _, top := range exprs {
		if !top.IsList {
			continue // "sat"
		}
		if v := getValueResult(top); v != nil {
			resultValue = v
			continue
		}
		for _, def := range top.List {
			if def.Head() != "define-fun" || len(def.List) != 5 {
				continue
			}
			found = true
			params := def.List[2]
			if !params.IsList || len(params.List) != 0 {
				continue // a function, not a counterexample input/result
			}
			bindings = append(bindings, ModelBinding{
				Name:  modelSymbol(def.List[1].String()),
				Sort:  def.List[3].String(),
				Value: def.List[4].String(),
				Term:  def.List[4],
			})
		}
	}
	if resultValue != nil {
		replaced := false
		for i := range bindings {
			if bindings[i].Name == "result" {
				bindings[i].Value, bindings[i].Term = resultValue.String(), resultValue
				replaced = true
			}
		}
		if !replaced {
			// The model may omit the define-const; the get-value answer stands
			// alone, and Solve fills its sort from the script (resultSortOf).
			bindings = append(bindings, ModelBinding{Name: "result", Value: resultValue.String(), Term: resultValue})
		}
	}
	return bindings, found || len(exprs) > 0
}

// fillResultSort gives a result binding that came only from get-value the
// sort the script declared for result.
func fillResultSort(model []ModelBinding, smtlib string) {
	for i := range model {
		if model[i].Name == "result" && model[i].Sort == "" {
			model[i].Sort = resultSortOf(smtlib)
		}
	}
}

// resultSortOf returns the sort of the script's `(define-const result S ...)`.
func resultSortOf(smtlib string) string {
	i := strings.Index(smtlib, "(define-const result ")
	if i < 0 {
		return ""
	}
	exprs, err := ParseSExprs(smtlib[i:])
	if err != nil || len(exprs) == 0 || len(exprs[0].List) < 3 {
		return ""
	}
	return exprs[0].List[2].String()
}

// getValueResult returns v from a `((result v))` get-value response, or nil.
func getValueResult(top *SExpr) *SExpr {
	if len(top.List) != 1 {
		return nil
	}
	pair := top.List[0]
	if !pair.IsList || len(pair.List) != 2 || pair.List[0].IsList || pair.List[0].Atom != "result" {
		return nil
	}
	return pair.List[1]
}

// parseModelLines is the line-oriented reader, kept for output that is not a
// well-formed S-expression (it only feeds display).
func parseModelLines(output string) []ModelBinding {
	var bindings []ModelBinding
	scanner := bufio.NewScanner(strings.NewReader(output))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		// Look for (define-fun name () Type
		if strings.HasPrefix(line, "(define-fun ") {
			binding := parseDefineFun(line, scanner)
			if binding != nil {
				bindings = append(bindings, *binding)
			}
		}
	}
	return bindings
}

// parseDefineFun parses a single define-fun from the model.
// Format: (define-fun name () Type\n    value)
func parseDefineFun(firstLine string, scanner *bufio.Scanner) *ModelBinding {
	// Remove "(define-fun " prefix
	rest := strings.TrimPrefix(firstLine, "(define-fun ")

	// Parse: name () Type
	parts := strings.Fields(rest)
	if len(parts) < 3 {
		return nil
	}

	name := modelSymbol(parts[0])
	// Only nullary values describe counterexample inputs/results.
	if parts[1] != "()" {
		return nil
	}
	sort := parts[2]

	// Check if value is on the same line
	remaining := strings.Join(parts[3:], " ")
	remaining = strings.TrimSuffix(remaining, ")")

	if remaining != "" {
		return &ModelBinding{
			Name:  name,
			Sort:  sort,
			Value: strings.TrimSpace(remaining),
		}
	}

	// Value is on the next line
	if scanner.Scan() {
		valueLine := strings.TrimSpace(scanner.Text())
		valueLine = strings.TrimSuffix(valueLine, ")")
		return &ModelBinding{
			Name:  name,
			Sort:  sort,
			Value: strings.TrimSpace(valueLine),
		}
	}

	return nil
}

// Z3Available returns true if Z3 is installed and accessible.
func Z3Available() bool {
	_, err := FindZ3()
	return err == nil
}

// Z3Version returns the installed Z3 version string, or empty if not found.
// Retaining an empty string on timeout is an intentional display-path default;
// it does not hide a verification result or alter verification semantics.
func Z3Version() string {
	z3Path, err := FindZ3()
	if err != nil {
		return ""
	}

	ctx, cancel := context.WithTimeout(context.Background(), versionProbeTimeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, z3Path, "--version")
	proctree.Configure(cmd)
	cmd.WaitDelay = solverKillGrace
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

// isInvalidModelOutput reports whether Z3 rejected its own sat model under
// model_validate=true.
func isInvalidModelOutput(output string) bool {
	return strings.Contains(output, "an invalid model was generated")
}

// invalidModelError extracts Z3's model-validation diagnostic line if present.
func invalidModelError(output string) string {
	for _, line := range strings.Split(output, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.Contains(trimmed, "an invalid model was generated") {
			return trimmed
		}
	}
	return "an invalid model was generated"
}

// trimLeadingSuccess strips exact leading "success" response lines emitted by
// Z3 under smtlib2_compliant=true when a script uses (set-option :rlimit ...).
// Error lines and solver verdicts (sat/unsat/unknown/timeout) are never stripped.
func trimLeadingSuccess(output string) string {
	for {
		switch {
		case strings.HasPrefix(output, "success\r\n"):
			output = strings.TrimSpace(output[len("success\r\n"):])
		case strings.HasPrefix(output, "success\n"):
			output = strings.TrimSpace(output[len("success\n"):])
		default:
			return output
		}
	}
}

// SolveFile runs Z3 on an SMT-LIB file.
func SolveFile(path string, config SolverConfig) (*SolverResult, error) {
	data, err := os.ReadFile(filepath.Clean(path))
	if err != nil {
		return nil, fmt.Errorf("reading SMT-LIB file: %w", err)
	}
	return Solve(string(data), config)
}
