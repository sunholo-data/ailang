// agent_validation.go - Solution validation + grading for agent-mode benchmarks.
// Split from agent_runner_multi.go (check-file-sizes: >800 lines) during
// M-EVAL-MEM-GUARD. All model-code execution here goes through the guarded
// helpers in memlimit.go.

package eval_harness

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/sunholo-data/ailang/internal/config"
	"github.com/sunholo-data/ailang/pkg/executor"
)

// validateSolution checks if the solution is correct
// seedInputFiles writes spec.InputFiles into the agent workspace root, mirroring
// the layout the standard runners use (runner.go:138/320). Without this, an agent
// working on a benchmark that reads a data file (e.g. cli_args reads numbers.txt)
// cannot test its own solution — the file does not exist in its workspace — so it
// submits blind and the task looks far harder in agent mode than in standard mode.
// Files land at the workspace root, which is the agent's cwd AND the cwd the
// AILANG/Python validators run from, so relative reads resolve identically during
// the agent's iteration and during grading.
func seedInputFiles(workspace string, spec *BenchmarkSpec) error {
	if spec == nil {
		return nil
	}
	for name, content := range spec.InputFiles {
		fpath := filepath.Join(workspace, name)
		if err := os.MkdirAll(filepath.Dir(fpath), 0755); err != nil {
			return fmt.Errorf("failed to create dir for input file %s: %w", name, err)
		}
		if err := os.WriteFile(fpath, []byte(content), 0644); err != nil {
			return fmt.Errorf("failed to write input file %s: %w", name, err)
		}
	}
	return nil
}

// validateSolution grades the agent's solution against the visible test and then,
// when the spec declares them, against every hidden test (M-EVAL-HIDDEN-TESTS).
// Each hidden test re-runs the same lane under a spec copy, so every language's
// runner is reused unchanged.
func validateSolution(result *executor.Result, spec *BenchmarkSpec, workspace, language, solutionPath string) ValidationResult {
	v := validateOnce(result, spec, workspace, language, solutionPath)
	if len(spec.HiddenTests) == 0 {
		return v
	}
	v.Hidden = HiddenResult{Total: len(spec.HiddenTests)}
	if !(v.CompileOk && v.RuntimeOk && v.StdoutOk) {
		return v
	}
	hidden, err := GradeHidden(spec, func(cp *BenchmarkSpec) (HiddenRun, error) {
		h := validateOnce(result, cp, workspace, language, solutionPath)
		return HiddenRun{Stdout: h.Stdout, RuntimeOk: h.CompileOk && h.RuntimeOk, TimedOut: h.TimedOut}, nil
	})
	if err != nil {
		v.Stderr += fmt.Sprintf("\n[harness] %v", err)
		v.StdoutOk = false
		return v
	}
	// Only the verdict is kept: the hidden run's stdout/stderr are discarded so
	// nothing about a held-out test reaches the banked row's free-text fields.
	v.Hidden = hidden
	if !hidden.AllPassed() {
		v.StdoutOk = false
		v.RuntimeOk = hiddenFailureCategory(hidden.FirstFail) != ErrorCategoryRuntime
	}
	return v
}

// validateOnce runs the solution once against spec's (visible) stdin/expected output.
func validateOnce(result *executor.Result, spec *BenchmarkSpec, workspace, language, solutionPath string) ValidationResult {
	if !result.Success {
		return ValidationResult{
			CompileOk: false,
			RuntimeOk: false,
			StdoutOk:  false,
			Stderr:    result.Error,
		}
	}

	// M-EVAL-RELIABLE-GRADING: multi-file reimplement benchmarks grade a harness-owned probe
	// against the agent's PRESERVED workspace (with the modules it implemented), instead of
	// re-stubbing a fresh workspace and running solution.ail in isolation — which discards the
	// agent's implementation and only passes if it ignored the task and inlined everything.
	if len(spec.GradeCmd) > 0 {
		return gradeWithCmd(spec, workspace, language)
	}
	if language == "ailang" && spec.GradeEntrypoint != "" {
		return gradeInWorkspace(spec, workspace)
	}

	// Check if solution file exists
	solutionContent, err := os.ReadFile(solutionPath)
	if err != nil || len(solutionContent) == 0 {
		return ValidationResult{
			CompileOk: false,
			RuntimeOk: false,
			StdoutOk:  false,
			Stderr:    fmt.Sprintf("Solution file not found or empty: %v", err),
		}
	}

	// Run solution based on language via the runner registry.
	if language == "python" {
		return runPythonSolution(solutionPath, spec)
	}
	if language == "ailang" {
		return runAILANGSolution(string(solutionContent), spec)
	}

	// JS, Go, and future languages: use GetRunnerWithContext.
	r, runErr := GetRunnerWithContext(context.Background(), language, spec, "")
	if runErr != nil {
		return ValidationResult{Stderr: fmt.Sprintf("no runner for %q: %v", language, runErr)}
	}
	runResult, runRunErr := r.Run(string(solutionContent), spec.ExecTimeoutOr(30*time.Second))
	if runRunErr != nil {
		return ValidationResult{Stderr: fmt.Sprintf("validation runner error: %v", runRunErr)}
	}
	stdoutOk := runResult.RuntimeOk && GradeStdout(spec, runResult.Stdout, string(solutionContent))
	return ValidationResult{
		CompileOk: runResult.CompileOk,
		RuntimeOk: runResult.RuntimeOk,
		StdoutOk:  stdoutOk,
		Stdout:    runResult.Stdout,
		Stderr:    runResult.Stderr,
		TimedOut:  runResult.TimedOut,
		Engine:    runResult.Engine,
	}
}

// runPythonSolution executes and validates a Python solution using the
// uv-managed pinned Python runtime.
//
// Wires spec.CliArgs into the subprocess invocation and spec.Stdin onto
// the subprocess's stdin. Without these, every benchmark whose Python
// solution reads sys.argv[1] or sys.stdin will fail at runtime even
// though the generated code is correct — see
// design_docs/planned/v0_21_0/m-eval-agent-python-stdio-wiring.md for the
// full context (v0.20.0 cli_args + pipeline benchmarks exposed this).
func runPythonSolution(solutionPath string, spec *BenchmarkSpec) ValidationResult {
	// Run from the solution's directory and seed input files there so relative
	// cli_args / input_files (e.g. cli_args reads numbers.txt) resolve the same
	// way they do for the agent and the standard runner. newPythonCommand sets no
	// cwd, so without cmd.Dir the args would resolve against the harness process
	// cwd (the repo root) and a correct solution would fail validation.
	workDir := filepath.Dir(solutionPath)
	if err := seedInputFiles(workDir, spec); err != nil {
		return ValidationResult{Stderr: err.Error()}
	}

	// newPythonCommand is variadic — pass solution path + spec's CLI args
	// in the same slice so they all land after `uv run --python 3.14 --`.
	args := append([]string{solutionPath}, spec.CliArgs...)
	cmd, uvErr := newPythonCommand(args...)
	if uvErr != nil {
		return ValidationResult{
			CompileOk: false,
			RuntimeOk: false,
			StdoutOk:  false,
			Stderr:    uvErr.Error(),
		}
	}
	cmd.Dir = workDir
	if spec.Stdin != "" {
		cmd.Stdin = strings.NewReader(spec.Stdin)
	}
	// Run under the shared guards. This lane previously used CombinedOutput()
	// with NO timeout, NO process group, and NO memory cap — an unbounded
	// execution of model code (the class of hole behind the 2026-07-20 rig
	// kernel panic). 30s matches the JS/Go validation lane above.
	res := runGuarded(cmd, spec.ExecTimeoutOr(30*time.Second), "Python validation timed out")
	if res.ExitCode != 0 {
		return ValidationResult{
			CompileOk: true,
			RuntimeOk: false,
			StdoutOk:  false,
			Stdout:    res.Stdout,
			Stderr:    res.Stderr,
			TimedOut:  res.TimedOut,
		}
	}
	// Source not needed here: quine grading is AILANG standard-mode only; other
	// modes (default, prefix_line) ignore the submitted source.
	stdoutOk := GradeStdout(spec, res.Stdout, "")
	return ValidationResult{
		CompileOk: true,
		RuntimeOk: true,
		StdoutOk:  stdoutOk,
		Stdout:    res.Stdout,
	}
}

// runAILANGSolution executes and validates an AILANG solution
func runAILANGSolution(solutionCode string, spec *BenchmarkSpec) ValidationResult {
	// Pass spec to runner so input_files, cli_args, and stdin are available
	// in the validation workspace (not just in the agent workspace).
	runner := NewAILANGRunnerWithTask(context.Background(), "", spec.Caps, "", spec)
	runResult, err := runner.Run(solutionCode, spec.ExecTimeoutOr(10*time.Second))
	if err != nil {
		return ValidationResult{
			CompileOk: false,
			RuntimeOk: false,
			StdoutOk:  false,
			Stderr:    fmt.Sprintf("validation runner error: %v", err),
		}
	}

	stdoutOk := runResult.RuntimeOk && GradeStdout(spec, runResult.Stdout, solutionCode)
	return ValidationResult{
		CompileOk: runResult.CompileOk,
		RuntimeOk: runResult.RuntimeOk,
		StdoutOk:  stdoutOk,
		Stdout:    runResult.Stdout,
		Stderr:    runResult.Stderr,
		TimedOut:  runResult.TimedOut,
		Engine:    runResult.Engine,
	}
}

// EnvAILANGBin names the ailang binary the grade probe runs. Unset, the probe
// used to run whatever `ailang` PATH resolved — the stale-binary trap: a
// developer's `/Users/mark/go/bin/ailang` from last week grading this week's
// benchmarks, indistinguishable from the build under test.
const EnvAILANGBin = config.EnvAILANGBin

// resolveAILANGBin returns the binary the grade probe executes. AILANG_BIN
// wins; otherwise the PATH `ailang` is looked up and its RESOLVED path is
// served through config.DeprecatedDefault, so the one-per-process warning
// names the binary actually grading and AILANG_STRICT_CONFIG=1 refuses to
// grade with an unpinned one (M-V1-SIMPLIFY-S4 M1). No `ailang` on PATH is an
// error either way.
func resolveAILANGBin() (string, error) {
	if bin := config.AILANGBin(); bin != "" {
		return bin, nil
	}
	resolved, err := exec.LookPath("ailang")
	if err != nil {
		return "", fmt.Errorf("%s is unset and no `ailang` on PATH: %w", EnvAILANGBin, err)
	}
	return config.DeprecatedDefault(EnvAILANGBin, resolved)
}

// gradeInWorkspace (M-EVAL-RELIABLE-GRADING) grades a multi-file benchmark by running the
// harness-owned probe (spec.GradeEntrypoint) against the modules the agent implemented in its
// PRESERVED workspace. Every input_file EXCEPT spec.SolutionFiles is re-seeded to its canonical
// form first, so the probe and fixed dependencies are tamper-proof while the agent's target
// implementation is the thing actually measured. This replaces the legacy path that re-stubbed a
// fresh workspace and ran solution.ail in isolation — discarding the agent's implementation.
func gradeInWorkspace(spec *BenchmarkSpec, workspace string) ValidationResult {
	keep := make(map[string]bool, len(spec.SolutionFiles))
	for _, f := range spec.SolutionFiles {
		keep[f] = true
	}
	// Restore canonical probe + fixed deps; preserve the agent's solution_files.
	for name, content := range spec.InputFiles {
		if keep[name] {
			continue
		}
		fpath := filepath.Join(workspace, name)
		if err := os.MkdirAll(filepath.Dir(fpath), 0755); err != nil {
			return ValidationResult{Stderr: fmt.Sprintf("[harness_setup] grade: mkdir %s: %v", name, err)}
		}
		if err := os.WriteFile(fpath, []byte(content), 0644); err != nil {
			return ValidationResult{Stderr: fmt.Sprintf("[harness_setup] grade: seed %s: %v", name, err)}
		}
	}

	// Run the probe from the agent's workspace, mirroring the legacy runner's flags.
	ailangBin, err := resolveAILANGBin()
	if err != nil {
		return ValidationResult{Stderr: fmt.Sprintf("[harness_setup] grade: %v", err)}
	}
	cwd, _ := os.Getwd()
	args := append([]string{"run", "--entry", "main", "--quiet", "--relax-modules"},
		stdlibPathArgs(cwd)...)
	if len(spec.Caps) > 0 {
		args = append(args, "--caps", strings.Join(spec.Caps, ","))
	}
	args = append(args, aiHandlerArgs(spec.Caps)...)
	args = append(args, spec.GradeEntrypoint)

	// Run under the shared guards (process group, output limits, timeout,
	// memory watchdog) — the probe executes the MODEL's modules, so it is a
	// generated-code execution path like any other.
	cmd := exec.Command(ailangBin, args...)
	cmd.Dir = workspace
	res := runReportingEngine(cmd, spec.ExecTimeoutOr(30*time.Second), "grade probe timed out")
	stdout, stderr := res.Stdout, res.Stderr

	// Classify. The probe is harness-owned and always valid, so a failure here is attributable to
	// the model (a compile error in its module, or wrong output) — never a missing-entrypoint
	// artifact, which was the legacy path's flaw.
	runtimeOk := res.ExitCode == 0
	combined := stdout + "\n" + stderr
	compileOk := !IsCompileFailure(combined) &&
		!strings.Contains(combined, "entrypoint 'main' not found")
	// Multi-file workspace grading: no single submitted source (quine N/A here).
	stdoutOk := runtimeOk && GradeStdout(spec, stdout, "")
	return ValidationResult{
		CompileOk: compileOk,
		RuntimeOk: runtimeOk,
		StdoutOk:  stdoutOk,
		Stdout:    stdout,
		Stderr:    stderr,
		Engine:    res.Engine,
	}
}

// gradeWithCmd grades an agent-mode workspace using an external grader command
// (spec.GradeCmd) after re-seeding every input_file except spec.SolutionFiles.
// Supports ${WORKSPACE} and ${LANG} placeholders in command arguments.
func gradeWithCmd(spec *BenchmarkSpec, workspace, language string) ValidationResult {
	keep := make(map[string]bool, len(spec.SolutionFiles))
	for _, f := range spec.SolutionFiles {
		keep[f] = true
	}
	for name, content := range spec.InputFiles {
		if keep[name] {
			continue
		}
		fpath := filepath.Join(workspace, name)
		if err := os.MkdirAll(filepath.Dir(fpath), 0755); err != nil {
			return ValidationResult{Stderr: fmt.Sprintf("[harness_setup] grade_cmd: mkdir %s: %v", name, err)}
		}
		if err := os.WriteFile(fpath, []byte(content), 0644); err != nil {
			return ValidationResult{Stderr: fmt.Sprintf("[harness_setup] grade_cmd: seed %s: %v", name, err)}
		}
	}

	expanded := make([]string, len(spec.GradeCmd))
	for i, arg := range spec.GradeCmd {
		arg = strings.ReplaceAll(arg, "${WORKSPACE}", workspace)
		arg = strings.ReplaceAll(arg, "${LANG}", language)
		expanded[i] = arg
	}
	cmd := exec.Command(expanded[0], expanded[1:]...)
	cmd.Dir = workspace
	if ailangBin, err := resolveAILANGBin(); err == nil {
		cmd.Env = append(os.Environ(), "AILANG_BIN="+ailangBin)
	}
	res := runGuarded(cmd, spec.ExecTimeoutOr(60*time.Second), "grade_cmd timed out")
	stdout, stderr := res.Stdout, res.Stderr

	runtimeOk := res.ExitCode == 0
	combined := stdout + "\n" + stderr
	compileOk := !IsCompileFailure(combined)
	stdoutOk := runtimeOk
	if spec.ExpectedOut != "" {
		stdoutOk = runtimeOk && GradeStdout(spec, stdout, "")
	}
	return ValidationResult{
		CompileOk: compileOk,
		RuntimeOk: runtimeOk,
		StdoutOk:  stdoutOk,
		Stdout:    stdout,
		Stderr:    stderr,
		Hidden:    parseGradeHiddenLine(stdout),
	}
}

// parseGradeHiddenLine extracts optional granular pass/total telemetry from a
// grade_cmd stdout line of the form:
//
//	GRADE_HIDDEN: passed=<int> total=<int> first_fail=<label>
//
// Returns the zero HiddenResult when no such line is present.
func parseGradeHiddenLine(stdout string) HiddenResult {
	for _, line := range strings.Split(stdout, "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "GRADE_HIDDEN:") {
			continue
		}
		rest := strings.TrimSpace(strings.TrimPrefix(line, "GRADE_HIDDEN:"))
		var passed, total int
		var firstFail string
		var gotPassed, gotTotal bool
		for _, tok := range strings.Fields(rest) {
			if v, ok := strings.CutPrefix(tok, "passed="); ok {
				if n, err := fmt.Sscanf(v, "%d", &passed); err == nil && n == 1 {
					gotPassed = true
				}
			} else if v, ok := strings.CutPrefix(tok, "total="); ok {
				if n, err := fmt.Sscanf(v, "%d", &total); err == nil && n == 1 {
					gotTotal = true
				}
			} else if v, ok := strings.CutPrefix(tok, "first_fail="); ok {
				firstFail = v
			}
		}
		if gotPassed && gotTotal && total > 0 {
			return HiddenResult{
				Total:     total,
				Passed:    passed,
				FirstFail: firstFail,
			}
		}
	}
	return HiddenResult{}
}
