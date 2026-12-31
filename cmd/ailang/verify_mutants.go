package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/sunholo-data/ailang/internal/ast"
	"github.com/sunholo-data/ailang/internal/lexer"
	"github.com/sunholo-data/ailang/internal/loader"
	"github.com/sunholo-data/ailang/internal/parser"
	"github.com/sunholo-data/ailang/internal/pipeline"
	"github.com/sunholo-data/ailang/internal/pkg"
	"github.com/sunholo-data/ailang/internal/smt"
	ailangTesting "github.com/sunholo-data/ailang/internal/testing"
)

// M-VERIFY-MUTATION-GATE: `ailang verify --mutants <manifest> [--json]`.
//
// Tests contract strength by applying targeted mutations to function bodies
// (never contract text) in a scratch copy and checking whether Z3 proof or
// `ailang test` kills each mutant.

const verifyMutantsSchema = "ailang.verify.mutants/v1"

// MutantManifest is the per-module JSON manifest consumed by `--mutants`.
type MutantManifest struct {
	Source  string        `json:"source"`
	Tests   []string      `json:"tests,omitempty"`
	Expect  string        `json:"expect,omitempty"` // "pass" (default) or "fail" (self-test)
	Mutants []MutantEntry `json:"mutants"`
}

// MutantEntry describes one mutation inside a single function's body.
type MutantEntry struct {
	ID         string `json:"id"`
	Function   string `json:"function"`
	Find       string `json:"find"`
	Replace    string `json:"replace"`
	Bug        string `json:"bug"`
	Equivalent bool   `json:"equivalent,omitempty"`
	Reason     string `json:"reason,omitempty"`
}

type verifyMutantsOptions struct {
	Timeout        time.Duration
	RecursiveDepth int
	Verbose        bool
	IntModel       string
	Strict         bool
	RelaxModules   bool
}

// MutantResult is the evaluation outcome of one mutant.
type MutantResult struct {
	ID             string   `json:"id"`
	Function       string   `json:"function"`
	Bug            string   `json:"bug,omitempty"`
	Equivalent     bool     `json:"equivalent,omitempty"`
	Status         string   `json:"status"` // KILLED, SURVIVED, INVALID
	KilledBy       string   `json:"killed_by,omitempty"`
	VerifyStatus   string   `json:"verify_status,omitempty"`
	Counterexample []string `json:"counterexample,omitempty"`
	FailedTests    []string `json:"failed_tests,omitempty"`
	Detail         string   `json:"detail,omitempty"`
}

// MutantSummary aggregates counts for one manifest.
type MutantSummary struct {
	Total              int `json:"total"`
	KilledByProof      int `json:"killed_by_proof"`
	KilledByTest       int `json:"killed_by_test"`
	Survived           int `json:"survived"`
	EquivalentSurvived int `json:"equivalent_survived"`
	EquivalentKilled   int `json:"equivalent_killed"`
	Invalid            int `json:"invalid"`
}

// ManifestMutantReport is the report for one manifest file.
type ManifestMutantReport struct {
	Manifest                   string         `json:"manifest"`
	Source                     string         `json:"source"`
	Expect                     string         `json:"expect"`
	RawPassed                  bool           `json:"raw_passed"`
	Passed                     bool           `json:"passed"`
	Error                      string         `json:"error,omitempty"`
	BaselineVerified           []string       `json:"baseline_verified"`
	UncoveredVerifiedFunctions []string       `json:"uncovered_verified_functions"`
	Summary                    MutantSummary  `json:"summary"`
	Mutants                    []MutantResult `json:"mutants"`
}

// MutantsGateReport is the top-level JSON report across all manifests.
type MutantsGateReport struct {
	Schema    string                 `json:"schema"`
	Passed    bool                   `json:"passed"`
	Manifests []ManifestMutantReport `json:"manifests"`
}

func verifyMutantsCommand(manifestPaths []string, opts verifyMutantsOptions, jsonOut bool) {
	if !smt.Z3Available() {
		writeZ3NotFound(os.Stderr, "mutation gate could not run (verify.outcome: unavailable)")
		os.Exit(1)
	}
	if jsonOut {
		os.Setenv("AILANG_QUIET_WARNINGS", "1")
	}

	report := runMutantsGate(manifestPaths, opts)
	if jsonOut {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		_ = enc.Encode(report)
	} else {
		printMutantsGateHuman(report)
	}
	if !report.Passed {
		os.Exit(1)
	}
}

func runMutantsGate(manifestPaths []string, opts verifyMutantsOptions) MutantsGateReport {
	out := MutantsGateReport{
		Schema:    verifyMutantsSchema,
		Passed:    true,
		Manifests: make([]ManifestMutantReport, 0, len(manifestPaths)),
	}
	for _, mp := range manifestPaths {
		mr := runOneMutantManifest(mp, opts)
		if !mr.Passed {
			out.Passed = false
		}
		out.Manifests = append(out.Manifests, mr)
	}
	return out
}

func runOneMutantManifest(manifestPath string, opts verifyMutantsOptions) ManifestMutantReport {
	mr := ManifestMutantReport{
		Manifest:                   manifestPath,
		Expect:                     "pass",
		BaselineVerified:           []string{},
		UncoveredVerifiedFunctions: []string{},
		Mutants:                    []MutantResult{},
	}

	raw, err := os.ReadFile(manifestPath)
	if err != nil {
		mr.Error = fmt.Sprintf("cannot read manifest: %v", err)
		return mr
	}
	var m MutantManifest
	if err := json.Unmarshal(raw, &m); err != nil {
		mr.Error = fmt.Sprintf("invalid manifest JSON: %v", err)
		return mr
	}
	if m.Expect != "" && m.Expect != "pass" && m.Expect != "fail" {
		mr.Error = fmt.Sprintf("manifest expect must be \"pass\" or \"fail\", got %q", m.Expect)
		return mr
	}
	if m.Expect != "" {
		mr.Expect = m.Expect
	}
	if m.Source == "" {
		mr.Error = "manifest missing required 'source' field"
		return mr
	}

	manifestDir := filepath.Dir(manifestPath)
	sourcePath := resolveManifestPath(manifestDir, m.Source)
	mr.Source = sourcePath

	srcBytes, err := os.ReadFile(sourcePath)
	if err != nil {
		mr.Error = fmt.Sprintf("cannot read source %q: %v", sourcePath, err)
		return mr
	}
	srcCode := string(srcBytes)

	// Parse source once for body span extraction.
	lex := lexer.New(srcCode, sourcePath)
	p := parser.New(lex)
	parsedFile := p.ParseFile()
	if len(p.Errors()) > 0 {
		mr.Error = fmt.Sprintf("source parse failed: %v", p.Errors()[0])
		return mr
	}

	// Resolve and validate manifest test inputs before baseline verify or mutant work.
	testPaths := make([]string, 0, len(m.Tests))
	for _, tp := range m.Tests {
		resolved := resolveManifestPath(manifestDir, tp)
		testBytes, err := os.ReadFile(resolved)
		if err != nil {
			mr.Error = fmt.Sprintf("cannot read test %q: %v", resolved, err)
			return mr
		}
		tLex := lexer.New(string(testBytes), resolved)
		tParser := parser.New(tLex)
		tParser.ParseFile()
		if len(tParser.Errors()) > 0 {
			mr.Error = fmt.Sprintf("test file %q has syntax errors: %v", resolved, tParser.Errors()[0])
			return mr
		}
		testPaths = append(testPaths, resolved)
	}

	// Baseline verify of unmutated source.
	baseReport, baseErr := verifySourceCode(sourcePath, srcCode, opts, pipeline.Config{})
	if baseErr != nil {
		mr.Error = fmt.Sprintf("baseline compilation failed: %v", baseErr)
		return mr
	}
	verifiedSet := make(map[string]bool)
	for _, r := range baseReport.Results {
		if r.Status == "verified" {
			verifiedSet[r.Function] = true
			mr.BaselineVerified = append(mr.BaselineVerified, r.Function)
		}
	}
	sort.Strings(mr.BaselineVerified)

	coveredFuncs := make(map[string]bool)
	for _, entry := range m.Mutants {
		res := evaluateOneMutant(sourcePath, srcCode, parsedFile, entry, testPaths, opts)
		mr.Mutants = append(mr.Mutants, res)
		mr.Summary.Total++
		switch res.Status {
		case "INVALID":
			mr.Summary.Invalid++
		case "KILLED":
			if entry.Equivalent {
				mr.Summary.EquivalentKilled++
			} else {
				coveredFuncs[entry.Function] = true
				if res.KilledBy == "proof" {
					mr.Summary.KilledByProof++
				} else {
					mr.Summary.KilledByTest++
				}
			}
		case "SURVIVED":
			if entry.Equivalent {
				mr.Summary.EquivalentSurvived++
			} else {
				coveredFuncs[entry.Function] = true
				mr.Summary.Survived++
			}
		}
	}

	for _, fn := range mr.BaselineVerified {
		if !coveredFuncs[fn] {
			mr.UncoveredVerifiedFunctions = append(mr.UncoveredVerifiedFunctions, fn)
		}
	}

	mr.RawPassed = mr.Summary.Invalid == 0 &&
		mr.Summary.Survived == 0 &&
		mr.Summary.EquivalentKilled == 0 &&
		len(mr.UncoveredVerifiedFunctions) == 0

	if mr.Expect == "fail" {
		mr.Passed = !mr.RawPassed
	} else {
		mr.Passed = mr.RawPassed
	}
	return mr
}

func resolveManifestPath(manifestDir, p string) string {
	if filepath.IsAbs(p) {
		return p
	}
	cand := filepath.Join(manifestDir, p)
	if _, err := os.Stat(cand); err == nil {
		return cand
	}
	return p
}

func evaluateOneMutant(
	sourcePath, srcCode string,
	parsedFile *ast.File,
	entry MutantEntry,
	testPaths []string,
	opts verifyMutantsOptions,
) MutantResult {
	res := MutantResult{
		ID:         entry.ID,
		Function:   entry.Function,
		Bug:        entry.Bug,
		Equivalent: entry.Equivalent,
	}

	if entry.Function == "" {
		res.Status = "INVALID"
		res.Detail = "mutant missing 'function'"
		return res
	}
	if entry.Find == "" {
		res.Status = "INVALID"
		res.Detail = "mutant missing 'find'"
		return res
	}
	if entry.Equivalent && strings.TrimSpace(entry.Reason) == "" && strings.TrimSpace(entry.Bug) == "" {
		res.Status = "INVALID"
		res.Detail = "equivalent mutant must provide 'reason' (or 'bug')"
		return res
	}

	bodyStart, bodyEnd, err := funcBodyByteSpan(srcCode, sourcePath, parsedFile, entry.Function)
	if err != nil {
		res.Status = "INVALID"
		res.Detail = err.Error()
		return res
	}

	bodySlice := srcCode[bodyStart:bodyEnd]
	count := strings.Count(bodySlice, entry.Find)
	if count != 1 {
		res.Status = "INVALID"
		res.Detail = fmt.Sprintf("find %q occurred %d time(s) in body of %s (must occur exactly once; contract text is excluded)", entry.Find, count, entry.Function)
		return res
	}

	mutatedBody := strings.Replace(bodySlice, entry.Find, entry.Replace, 1)
	mutatedCode := srcCode[:bodyStart] + mutatedBody + srcCode[bodyEnd:]

	scratchDir, err := os.MkdirTemp("", "ailang-mutant-*")
	if err != nil {
		res.Status = "INVALID"
		res.Detail = fmt.Sprintf("cannot create scratch dir: %v", err)
		return res
	}
	defer os.RemoveAll(scratchDir)

	scratchSource := filepath.Join(scratchDir, filepath.Base(sourcePath))
	if err := os.WriteFile(scratchSource, []byte(mutatedCode), 0644); err != nil {
		res.Status = "INVALID"
		res.Detail = fmt.Sprintf("cannot write scratch source: %v", err)
		return res
	}

	// 1. Try to kill by proof (smt.Verify).
	verifyOpts := opts
	verifyOpts.RelaxModules = true // scratch copy path won't match declared module path
	// Resolve the same lock and relative dependencies as the baseline (#2876).
	report, compileErr := verifySourceCode(scratchSource, mutatedCode, verifyOpts, pipeline.Config{
		PackageDir:    pkg.FindManifest(filepath.Dir(sourcePath)),
		TransientRoot: true,
	})
	if compileErr != nil {
		res.Status = "INVALID"
		res.Detail = fmt.Sprintf("mutated source failed to compile: %v", compileErr)
		return res
	}

	for _, r := range report.Results {
		if r.Function != entry.Function {
			continue
		}
		res.VerifyStatus = r.Status
		if r.Status == "counterexample" {
			res.Status = "KILLED"
			res.KilledBy = "proof"
			res.Counterexample = formatCounterexampleBindings(r.Model)
			res.Detail = r.Reason
			return res
		}
	}

	// 2. Try to kill by tests (inline/named tests in mutated file + manifest tests).
	outcome := runMutantTests(scratchDir, sourcePath, scratchSource, testPaths)
	if len(outcome.inputErrors) > 0 {
		res.Status = "INVALID"
		res.Detail = fmt.Sprintf("test input error: %s", strings.Join(outcome.inputErrors, "; "))
		return res
	}
	if len(outcome.failedTests) > 0 {
		res.Status = "KILLED"
		res.KilledBy = "test"
		res.FailedTests = outcome.failedTests
		return res
	}

	res.Status = "SURVIVED"
	if entry.Equivalent {
		res.Detail = entry.Reason
	} else if res.VerifyStatus != "" {
		res.Detail = fmt.Sprintf("verifier status: %s; no test failed", res.VerifyStatus)
	}
	return res
}

func verifySourceCode(filename, code string, opts verifyMutantsOptions, cfg pipeline.Config) (*smt.VerifyReport, error) {
	cfg.DryLink = true
	cfg.RelaxModules = opts.RelaxModules
	result, err := pipeline.Run(cfg, pipeline.Source{Code: code, Filename: filename})
	if err != nil {
		return nil, err
	}
	if len(result.Errors) > 0 {
		return nil, result.Errors[0]
	}
	if result.Artifacts.Core == nil || result.Artifacts.Core.Meta == nil {
		return &smt.VerifyReport{}, nil
	}
	report := smt.Verify(result.Artifacts.Core, result.Artifacts.AST, verifyModulesFromPipeline(result), smt.VerifyOptions{
		CoreTI:                result.Artifacts.CoreTI,
		Timeout:               opts.Timeout,
		RecursiveDepth:        opts.RecursiveDepth,
		Verbose:               opts.Verbose,
		Replay:                witnessReplayer(filename, result.Artifacts.AST, opts.Timeout),
		IntModel:              opts.IntModel,
		EnforceCallerRequires: opts.Strict,
	})
	return report, nil
}

type mutantTestOutcome struct {
	failedTests []string // real failing assertions — the ONLY input that may credit a kill
	inputErrors []string // unreadable/unwritable test inputs — must NEVER credit a kill
}

func runMutantTests(scratchDir, origSourcePath, scratchSource string, testPaths []string) mutantTestOutcome {
	cfg := ailangTesting.TestConfig{
		WorkspaceRoot: scratchDir,
		PackageDir:    pkg.FindManifest(filepath.Dir(origSourcePath)),
		SeedMode:      ailangTesting.SeedModeDerived,
	}
	var outcome mutantTestOutcome

	runFile := func(path string) {
		res, err := runTestFile(path, cfg)
		if err != nil {
			outcome.inputErrors = append(outcome.inputErrors, err.Error())
		} else if res != nil {
			outcome.failedTests = append(outcome.failedTests, collectFailedTestNames(res)...)
		}
	}
	runFile(scratchSource)

	if len(testPaths) == 0 {
		return outcome
	}

	if cfg.PackageDir != "" {
		// A self-import may resolve by canonical name or module prefix. Keep
		// the original resolver, substituting only the file being tested.
		cfg.SourceOverride = &loader.SourceOverride{Original: origSourcePath, Scratch: scratchSource}
		for _, path := range testPaths {
			runFile(path)
		}
		return outcome
	}

	// Standalone modules use a flat scratch directory for sibling imports.
	origDir := filepath.Dir(origSourcePath)
	entries, err := os.ReadDir(origDir)
	if err != nil {
		outcome.inputErrors = append(outcome.inputErrors, err.Error())
		return outcome
	}
	for _, e := range entries {
		if e.IsDir() || e.Name() == filepath.Base(origSourcePath) || !strings.HasSuffix(e.Name(), ".ail") {
			continue
		}
		data, err := os.ReadFile(filepath.Join(origDir, e.Name()))
		if err == nil {
			err = os.WriteFile(filepath.Join(scratchDir, e.Name()), data, 0600)
		}
		if err != nil {
			outcome.inputErrors = append(outcome.inputErrors, err.Error())
			return outcome
		}
	}

	for _, tp := range testPaths {
		target := filepath.Join(scratchDir, filepath.Base(tp))
		if _, err := os.Stat(target); err != nil {
			data, err := os.ReadFile(tp)
			if err != nil {
				outcome.inputErrors = append(outcome.inputErrors, fmt.Sprintf("read %s: %v", tp, err))
				continue
			}
			if err := os.WriteFile(target, data, 0644); err != nil {
				outcome.inputErrors = append(outcome.inputErrors, fmt.Sprintf("write %s: %v", target, err))
				continue
			}
		}
		runFile(target)
	}
	return outcome
}

func collectFailedTestNames(res *ailangTesting.SuiteResult) []string {
	var names []string
	for _, t := range res.Tests {
		if t.Status == ailangTesting.StatusFail {
			names = append(names, t.Name)
		}
	}
	for _, p := range res.Properties {
		if p.Status == ailangTesting.StatusFail {
			names = append(names, p.Name)
		}
	}
	if len(names) == 0 && res.FailedTests > 0 {
		names = append(names, filepath.Base(res.ModulePath))
	}
	return names
}

func formatCounterexampleBindings(model []smt.ModelBinding) []string {
	if len(model) == 0 {
		return nil
	}
	out := make([]string, 0, len(model))
	for _, b := range model {
		out = append(out, fmt.Sprintf("%s = %s", b.Name, b.Value))
	}
	return out
}

// funcBodyByteSpan returns the [start, end) byte offsets in src covering ONLY
// funcName's body (strictly excluding requires/ensures contract clauses).
func funcBodyByteSpan(src, filename string, file *ast.File, funcName string) (int, int, error) {
	var target *ast.FuncDecl
	for _, fd := range file.Funcs {
		if fd != nil && fd.Name == funcName {
			target = fd
			break
		}
	}
	if target == nil || target.Body == nil {
		return 0, 0, fmt.Errorf("function %q not found or has no body", funcName)
	}

	funcStart := lineColToOffset(src, target.Pos.Line, target.Pos.Column)
	bodyPos := target.Body.Position()
	bodyStart := lineColToOffset(src, bodyPos.Line, bodyPos.Column)
	if bodyStart < funcStart || bodyStart >= len(src) {
		return 0, 0, fmt.Errorf("cannot locate body span for function %q", funcName)
	}

	// Scan tokens from the start of the function declaration to find whether the
	// body is enclosed in `{ ... }` (either starting at bodyPos or opened right
	// before bodyPos when the parser unwrapped a single-expression block).
	// Any `requires { ... }` or `ensures { ... }` blocks are balanced before
	// bodyPos, so an unclosed `{` at bodyPos is guaranteed to be the body brace.
	lex := lexer.New(src[funcStart:], filename)
	var openBraces []int
	lastAssignEnd := -1
	for {
		tok := lex.NextToken()
		if tok.Type == lexer.EOF {
			break
		}
		tokOff := funcStart + lineColToOffset(src[funcStart:], tok.Line, tok.Column)
		if tokOff >= bodyStart {
			if tok.Type == lexer.LBRACE && tokOff == bodyStart {
				openBraces = append(openBraces, tokOff)
			}
			break
		}
		switch tok.Type {
		case lexer.LBRACE:
			openBraces = append(openBraces, tokOff)
		case lexer.RBRACE:
			if len(openBraces) > 0 {
				openBraces = openBraces[:len(openBraces)-1]
			}
		case lexer.ASSIGN:
			if len(openBraces) == 0 {
				lastAssignEnd = tokOff + len(tok.Literal)
			}
		}
	}

	if len(openBraces) > 0 {
		braceStart := openBraces[len(openBraces)-1]
		lex2 := lexer.New(src[braceStart:], filename)
		depth := 0
		for {
			tok := lex2.NextToken()
			if tok.Type == lexer.EOF {
				return bodyStart, len(src), nil
			}
			switch tok.Type {
			case lexer.LBRACE:
				depth++
			case lexer.RBRACE:
				depth--
				if depth == 0 {
					endOff := braceStart + lineColToOffset(src[braceStart:], tok.Line, tok.Column) + len(tok.Literal)
					if endOff > len(src) {
						endOff = len(src)
					}
					return braceStart, endOff, nil
				}
			}
		}
	}

	// Expression body (`= expr`): starts right after `=` (so infix BinaryOp
	// bodies include their left operand) and ends before the next top-level declaration.
	if lastAssignEnd >= 0 && lastAssignEnd <= bodyStart {
		bodyStart = lastAssignEnd
	}
	endOff := len(src)
	for _, fd := range file.Funcs {
		if fd == nil || fd == target {
			continue
		}
		off := lineColToOffset(src, fd.Pos.Line, fd.Pos.Column)
		if off > bodyStart && off < endOff {
			endOff = off
		}
	}
	for _, n := range file.Decls {
		if n == nil {
			continue
		}
		pos := n.Position()
		off := lineColToOffset(src, pos.Line, pos.Column)
		if off > bodyStart && off < endOff {
			endOff = off
		}
	}
	for _, n := range file.Statements {
		if n == nil {
			continue
		}
		pos := n.Position()
		off := lineColToOffset(src, pos.Line, pos.Column)
		if off > bodyStart && off < endOff {
			endOff = off
		}
	}
	return bodyStart, endOff, nil
}

// lineColToOffset converts 1-based (line, col) into a byte offset in src.
func lineColToOffset(src string, line, col int) int {
	if line <= 1 {
		off := col - 1
		if off < 0 {
			return 0
		}
		if off > len(src) {
			return len(src)
		}
		return off
	}
	curLine := 1
	for i := 0; i < len(src); i++ {
		if src[i] == '\n' {
			curLine++
			if curLine == line {
				off := i + 1 + max(0, col-1)
				if off > len(src) {
					return len(src)
				}
				return off
			}
		}
	}
	return len(src)
}

func printMutantsGateHuman(report MutantsGateReport) {
	for _, mr := range report.Manifests {
		fmt.Printf("Mutation gate: %s (%s)\n", bold(mr.Manifest), mr.Source)
		if mr.Error != "" {
			fmt.Printf("  %s %s\n", red("ERROR"), mr.Error)
			continue
		}
		for _, m := range mr.Mutants {
			tag := m.Status
			switch m.Status {
			case "KILLED":
				if m.Equivalent {
					tag = red("EQUIVALENT_KILLED")
				} else {
					tag = green(fmt.Sprintf("KILLED (%s)", m.KilledBy))
				}
			case "SURVIVED":
				if m.Equivalent {
					tag = cyan("EQUIVALENT_SURVIVED")
				} else {
					tag = red("SURVIVED")
				}
			case "INVALID":
				tag = yellow("INVALID")
			}
			fmt.Printf("  [%s] %s (%s): %s\n", tag, m.ID, m.Function, m.Bug)
			if len(m.Counterexample) > 0 {
				fmt.Printf("      counterexample: %s\n", strings.Join(m.Counterexample, ", "))
			}
			if len(m.FailedTests) > 0 {
				fmt.Printf("      failed tests: %s\n", strings.Join(m.FailedTests, ", "))
			}
			if m.Detail != "" && m.Status != "KILLED" {
				fmt.Printf("      detail: %s\n", m.Detail)
			}
		}
		if len(mr.UncoveredVerifiedFunctions) > 0 {
			fmt.Printf("  %s uncovered verified functions: %s\n", red("MISSING"), strings.Join(mr.UncoveredVerifiedFunctions, ", "))
		}
		verdict := green("PASS")
		if !mr.Passed {
			verdict = red("FAIL")
		}
		extra := ""
		if mr.Expect == "fail" {
			extra = fmt.Sprintf(" (expect=fail, raw_passed=%v)", mr.RawPassed)
		}
		fmt.Printf("  Summary: %d total, %d proof-killed, %d test-killed, %d survived, %d invalid — %s%s\n",
			mr.Summary.Total, mr.Summary.KilledByProof, mr.Summary.KilledByTest,
			mr.Summary.Survived, mr.Summary.Invalid, verdict, extra)
	}
}
