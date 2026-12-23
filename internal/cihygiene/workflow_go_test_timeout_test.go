package cihygiene

import (
	"fmt"
	"os"
	"regexp"
	"strings"
	"testing"
)

// TestGoTestTimeoutIsDerived pins the go test -timeout value on both CI test
// legs to their DERIVED, PROVISIONAL budgets (900s Linux per D-FLEET-57, 900s Windows — the
// Windows derivation is in its step comment) rather than the unexplained
// constant (300s) it replaced. The derivation is written into ci.yml's comment
// blocks (commits e5a325a20/72f9cfeca/8e3927950 named there); this test guards
// the value AND the derivation tokens so the budget cannot silently drift back
// to an unexplained constant.
//
// Three assertions:
//  1. Value (YAML parse): job `test` has a step whose Run contains
//     `go test -timeout 900s ./...` and job `test-windows` one with 900s. Asserted by
//     presence-of-match over both jobs' steps, not by step index (steps shift).
//  2. Anti-revert: NO step in either job's Run contains `go test -timeout 300s
//     ./...` — the old unexplained constant must not come back.
//  3. Comment (raw text): YAML comments are not part of the parsed Run payloads,
//     so the derivation comment can only be checked on raw bytes. The ci.yml
//     file must contain all three derivation factors: 172.5, 1.80, 1.34.
func TestGoTestTimeoutIsDerived(t *testing.T) {
	wfs := loadWorkflows(t)

	ci, ok := wfs["ci.yml"]
	if !ok {
		t.Fatal("instrument failure: ci.yml not loaded by loadWorkflows")
	}

	const stale = "go test -timeout 300s ./..."

	for jobID, want := range map[string]string{
		"test":         "go test -timeout 900s ./...",
		"test-windows": "go test -timeout 900s ./...",
	} {
		job, ok := ci.Jobs[jobID]
		if !ok {
			t.Errorf("ci.yml: job %q not found", jobID)
			continue
		}
		var found bool
		for _, step := range job.Steps {
			if strings.Contains(step.Run, want) {
				found = true
			}
			if strings.Contains(step.Run, stale) {
				t.Errorf("ci.yml: job %q step %q reverted to the unexplained %q; "+
					"the budget must stay derived", jobID, step.Name, stale)
			}
		}
		if !found {
			t.Errorf("ci.yml: job %q has no step running %q — the derived budget is missing", jobID, want)
		}
	}

	// Comment tokens (raw bytes — YAML comments are not in the parsed Run payloads).
	raw, err := os.ReadFile("../../.github/workflows/ci.yml")
	if err != nil {
		t.Fatalf("read ci.yml for derivation comment: %v", err)
	}
	for _, tok := range []string{"172.5", "1.80", "1.34", "399s observed", "579s x 1.34", "39814053800"} {
		if !strings.Contains(string(raw), tok) {
			t.Errorf("ci.yml derivation comment is missing factor %q; the budget must be "+
				"derived (172.5s worst steady-state package x 1.80x runner variance x 1.34x safety factor)", tok)
		}
	}
}

// headroomStep is the step projection inspected by checkJobHeadroomWiring.
// Keeping this local avoids modifying workflow_timeouts_test.go.
type headroomStep struct {
	Name            string
	Shell           string
	Run             string
	ContinueOnError any
}

var goTestSuiteTimeoutRe = regexp.MustCompile(`go test -timeout ([0-9]+)s \./\.\.\.`)

func isTruthyContinueOnError(v any) bool {
	switch val := v.(type) {
	case bool:
		return val
	case string:
		return strings.EqualFold(strings.TrimSpace(val), "true")
	default:
		return false
	}
}

func firstLineContaining(body, needle string) string {
	for _, line := range strings.Split(body, "\n") {
		if strings.Contains(line, needle) {
			return line
		}
	}
	return ""
}

func checkHeadroomBuildStep(jobID, wantBin string, isWindows bool, step headroomStep) []string {
	var errs []string
	if isTruthyContinueOnError(step.ContinueOnError) {
		errs = append(errs, fmt.Sprintf("%s: build step %q sets continue-on-error; a broken headroom build must fail loudly", jobID, step.Name))
	}
	wantBuild := "go build -o " + wantBin + " ./tools/ci/headroom"
	if !strings.Contains(step.Run, wantBuild) {
		errs = append(errs, fmt.Sprintf("%s: build step %q must run %q", jobID, step.Name, wantBuild))
	}
	if isWindows {
		if step.Shell != "pwsh" {
			errs = append(errs, fmt.Sprintf("%s: build step %q must declare shell: pwsh (got %q)", jobID, step.Name, step.Shell))
		}
		if !strings.Contains(step.Run, "if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }") {
			errs = append(errs, fmt.Sprintf("%s: pwsh build step %q must fail loudly on non-zero $LASTEXITCODE", jobID, step.Name))
		}
		return errs
	}
	if strings.Contains(step.Run, "||") {
		errs = append(errs, fmt.Sprintf("%s: Linux build step %q must not suppress go build failure with '||'", jobID, step.Name))
	}
	return errs
}

func checkLinuxHeadroomTestStep(jobID, stepName, runBody, wantBin, budgetSec string, goTestPos int) []string {
	var errs []string
	goTestLine := firstLineContaining(runBody, "go test -timeout "+budgetSec+"s ./...")
	if !strings.Contains(goTestLine, "> go_test_headroom.log 2>&1") || !strings.Contains(goTestLine, "|| go_rc=$?") {
		errs = append(errs, fmt.Sprintf("%s: test step %q must redirect `go test` to `go_test_headroom.log` with `|| go_rc=$?` (got %q)", jobID, stepName, strings.TrimSpace(goTestLine)))
	}
	replayPos := strings.Index(runBody, "cat go_test_headroom.log")
	if replayPos == -1 || replayPos < goTestPos {
		errs = append(errs, fmt.Sprintf("%s: test step %q must replay `cat go_test_headroom.log` after `go test`", jobID, stepName))
	}
	wantInvoke := fmt.Sprintf(`%s go_test_headroom.log %s`, wantBin, budgetSec)
	invokePos := strings.Index(runBody, wantInvoke)
	if invokePos == -1 || invokePos < goTestPos {
		errs = append(errs, fmt.Sprintf("%s: test step %q must invoke `%s` matching the %ss `-timeout` budget", jobID, stepName, wantInvoke, budgetSec))
	}
	invokeLine := firstLineContaining(runBody, wantInvoke)
	if invokeLine != "" && !strings.Contains(invokeLine, "|| hr_rc=$?") {
		errs = append(errs, fmt.Sprintf("%s: test step %q must guard headroom invocation with `|| hr_rc=$?` under `set -e`", jobID, stepName))
	}
	goExitPos := strings.Index(runBody, "if [ $go_rc -ne 0 ]; then exit $go_rc; fi")
	hrExitPos := strings.Index(runBody, "exit $hr_rc")
	if goExitPos == -1 || hrExitPos == -1 || goExitPos > hrExitPos || (invokePos != -1 && goExitPos < invokePos) {
		errs = append(errs, fmt.Sprintf("%s: test step %q must propagate `$go_rc` first and then `exit $hr_rc`", jobID, stepName))
	}
	return errs
}

func checkWindowsHeadroomTestStep(jobID, stepName, shell, runBody, wantBin, budgetSec string, goTestPos int) []string {
	var errs []string
	if shell != "pwsh" {
		errs = append(errs, fmt.Sprintf("%s: test step %q must declare shell: pwsh (got %q)", jobID, stepName, shell))
	}
	errPrefPos := strings.Index(runBody, "$ErrorActionPreference = 'Continue'")
	nativePrefPos := strings.Index(runBody, "$PSNativeCommandUseErrorActionPreference = $false")
	if errPrefPos == -1 || errPrefPos > goTestPos {
		errs = append(errs, fmt.Sprintf("%s: test step %q must set `$ErrorActionPreference = 'Continue'` before `go test`", jobID, stepName))
	}
	if nativePrefPos == -1 || nativePrefPos > goTestPos {
		errs = append(errs, fmt.Sprintf("%s: test step %q must set `$PSNativeCommandUseErrorActionPreference = $false` before `go test`", jobID, stepName))
	}
	if !strings.Contains(runBody, "*> go_test_headroom.log") {
		errs = append(errs, fmt.Sprintf("%s: test step %q must redirect `go test` output via `*> go_test_headroom.log`", jobID, stepName))
	}
	goRCPos := strings.Index(runBody, "$go_rc = $LASTEXITCODE")
	if goRCPos == -1 || goRCPos < goTestPos {
		errs = append(errs, fmt.Sprintf("%s: test step %q must capture `$go_rc = $LASTEXITCODE` after `go test`", jobID, stepName))
	}
	replayPos := strings.Index(runBody, "Get-Content go_test_headroom.log")
	if replayPos == -1 || replayPos < goTestPos {
		errs = append(errs, fmt.Sprintf("%s: test step %q must replay `Get-Content go_test_headroom.log` after `go test`", jobID, stepName))
	}
	wantInvoke := fmt.Sprintf(`& %s go_test_headroom.log %s`, wantBin, budgetSec)
	invokePos := strings.Index(runBody, wantInvoke)
	if invokePos == -1 || invokePos < goTestPos {
		errs = append(errs, fmt.Sprintf("%s: test step %q must invoke `%s` matching the %ss `-timeout` budget", jobID, stepName, wantInvoke, budgetSec))
	}
	hrRCPos := strings.Index(runBody, "$hr_rc = $LASTEXITCODE")
	if hrRCPos == -1 || (invokePos != -1 && hrRCPos < invokePos) {
		errs = append(errs, fmt.Sprintf("%s: test step %q must capture `$hr_rc = $LASTEXITCODE` after headroom invocation", jobID, stepName))
	}
	goExitPos := strings.Index(runBody, "if ($go_rc -ne 0) { exit $go_rc }")
	hrExitPos := strings.Index(runBody, "exit $hr_rc")
	if goExitPos == -1 || hrExitPos == -1 || goExitPos > hrExitPos || (invokePos != -1 && goExitPos < invokePos) {
		errs = append(errs, fmt.Sprintf("%s: test step %q must propagate `$go_rc` first and then `exit $hr_rc`", jobID, stepName))
	}
	return errs
}

// checkJobHeadroomWiring verifies that a CI test job (`test` or `test-windows`)
// builds `./tools/ci/headroom` BEFORE running `go test -timeout <N>s ./...`,
// captures and replays `go_test_headroom.log`, invokes the built headroom binary
// with the exact same `<N>` budget, and preserves both `go test` and `headroom`
// exit codes without `set -e` / pwsh native-error aborts.
//
// Why this gate exists (`m-headroom-residual-mutations`): TestGoTestTimeoutIsDerived
// only checks for `go test -timeout <N>s ./...`. Deleting the M3 build step AND
// its headroom invocation together previously left `ci.yml` and every Go test
// green while the headroom instrument silently never ran.
func checkJobHeadroomWiring(jobID string, steps []headroomStep) []string {
	var errs []string
	isWindows := jobID == "test-windows"
	wantBin := `"$RUNNER_TEMP/headroom"`
	if isWindows {
		wantBin = `"$env:RUNNER_TEMP/headroom.exe"`
	}

	buildIdx := -1
	testIdx := -1
	var budgetSec string

	for i, step := range steps {
		if strings.Contains(step.Run, "./tools/ci/headroom") && strings.Contains(step.Run, "go build") {
			buildIdx = i
			errs = append(errs, checkHeadroomBuildStep(jobID, wantBin, isWindows, step)...)
		}
		if m := goTestSuiteTimeoutRe.FindStringSubmatch(step.Run); m != nil {
			testIdx = i
			budgetSec = m[1]
		}
	}

	if buildIdx == -1 {
		errs = append(errs, fmt.Sprintf("%s: missing headroom build step (`go build -o %s ./tools/ci/headroom`)", jobID, wantBin))
	}
	if testIdx == -1 {
		errs = append(errs, fmt.Sprintf("%s: missing `go test -timeout <N>s ./...` step", jobID))
		return errs
	}
	if buildIdx != -1 && buildIdx >= testIdx {
		errs = append(errs, fmt.Sprintf("%s: headroom build step (#%d) must appear BEFORE `go test` step (#%d)", jobID, buildIdx, testIdx))
	}

	testStep := steps[testIdx]
	if isTruthyContinueOnError(testStep.ContinueOnError) {
		errs = append(errs, fmt.Sprintf("%s: test step %q sets continue-on-error", jobID, testStep.Name))
	}
	goTestPos := strings.Index(testStep.Run, "go test -timeout "+budgetSec+"s ./...")
	if isWindows {
		return append(errs, checkWindowsHeadroomTestStep(jobID, testStep.Name, testStep.Shell, testStep.Run, wantBin, budgetSec, goTestPos)...)
	}
	return append(errs, checkLinuxHeadroomTestStep(jobID, testStep.Name, testStep.Run, wantBin, budgetSec, goTestPos)...)
}

func projectHeadroomSteps(wf workflow, jobID string) ([]headroomStep, bool) {
	job, ok := wf.Jobs[jobID]
	if !ok {
		return nil, false
	}
	steps := make([]headroomStep, len(job.Steps))
	for i, s := range job.Steps {
		steps[i] = headroomStep{
			Name:            s.Name,
			Shell:           s.Shell,
			Run:             s.Run,
			ContinueOnError: s.ContinueOnError,
		}
	}
	return steps, true
}

// TestHeadroomInstrumentIsWired pins the M3 headroom build + invocation +
// exit-code preservation wiring across both CI test legs (`test` and
// `test-windows`) so a compound deletion of the build step and invocation
// cannot leave CI silently green with the instrument disabled.
func TestHeadroomInstrumentIsWired(t *testing.T) {
	wfs := loadWorkflows(t)
	ci, ok := wfs["ci.yml"]
	if !ok {
		t.Fatal("instrument failure: ci.yml not loaded by loadWorkflows")
	}

	for _, jobID := range []string{"test", "test-windows"} {
		steps, ok := projectHeadroomSteps(ci, jobID)
		if !ok {
			t.Errorf("ci.yml: job %q not found", jobID)
			continue
		}
		for _, errMsg := range checkJobHeadroomWiring(jobID, steps) {
			t.Error(errMsg)
		}
	}
}

// TestCheckJobHeadroomWiring_KillsMutations proves the wiring gate catches both
// the headline compound deletion (removing the build step AND its invocation
// together) and each single-surface wiring regression on the real ci.yml step
// structures.
func TestCheckJobHeadroomWiring_KillsMutations(t *testing.T) {
	wfs := loadWorkflows(t)
	ci, ok := wfs["ci.yml"]
	if !ok {
		t.Fatal("instrument failure: ci.yml not loaded by loadWorkflows")
	}

	linuxBase, ok := projectHeadroomSteps(ci, "test")
	if !ok {
		t.Fatal("ci.yml: job \"test\" not found")
	}
	winBase, ok := projectHeadroomSteps(ci, "test-windows")
	if !ok {
		t.Fatal("ci.yml: job \"test-windows\" not found")
	}

	cloneSteps := func(in []headroomStep) []headroomStep {
		out := make([]headroomStep, len(in))
		copy(out, in)
		return out
	}

	cases := []struct {
		name   string
		jobID  string
		base   []headroomStep
		mutate func([]headroomStep) []headroomStep
	}{
		{
			name:  "linux_compound_delete_build_and_invocation",
			jobID: "test",
			base:  linuxBase,
			mutate: func(steps []headroomStep) []headroomStep {
				var out []headroomStep
				for _, s := range steps {
					if strings.Contains(s.Run, "./tools/ci/headroom") {
						continue
					}
					if goTestSuiteTimeoutRe.MatchString(s.Run) {
						s.Run = "go test -timeout 900s ./... -coverprofile=coverage/raw.out -covermode=set\n"
					}
					out = append(out, s)
				}
				return out
			},
		},
		{
			name:  "windows_compound_delete_build_and_invocation",
			jobID: "test-windows",
			base:  winBase,
			mutate: func(steps []headroomStep) []headroomStep {
				var out []headroomStep
				for _, s := range steps {
					if strings.Contains(s.Run, "./tools/ci/headroom") {
						continue
					}
					if goTestSuiteTimeoutRe.MatchString(s.Run) {
						s.Run = "go test -timeout 900s ./...\n"
					}
					out = append(out, s)
				}
				return out
			},
		},
		{
			name:  "linux_delete_build_step_only",
			jobID: "test",
			base:  linuxBase,
			mutate: func(steps []headroomStep) []headroomStep {
				var out []headroomStep
				for _, s := range steps {
					if !strings.Contains(s.Run, "./tools/ci/headroom") {
						out = append(out, s)
					}
				}
				return out
			},
		},
		{
			name:  "linux_delete_invocation_only",
			jobID: "test",
			base:  linuxBase,
			mutate: func(steps []headroomStep) []headroomStep {
				for i := range steps {
					steps[i].Run = strings.ReplaceAll(steps[i].Run, `"$RUNNER_TEMP/headroom" go_test_headroom.log 900 || hr_rc=$?`, "")
				}
				return steps
			},
		},
		{
			name:  "linux_build_ordered_after_test",
			jobID: "test",
			base:  linuxBase,
			mutate: func(steps []headroomStep) []headroomStep {
				var build headroomStep
				var out []headroomStep
				for _, s := range steps {
					if strings.Contains(s.Run, "./tools/ci/headroom") {
						build = s
						continue
					}
					out = append(out, s)
				}
				return append(out, build)
			},
		},
		{
			name:  "linux_budget_mismatch",
			jobID: "test",
			base:  linuxBase,
			mutate: func(steps []headroomStep) []headroomStep {
				for i := range steps {
					steps[i].Run = strings.ReplaceAll(steps[i].Run, `"$RUNNER_TEMP/headroom" go_test_headroom.log 900`, `"$RUNNER_TEMP/headroom" go_test_headroom.log 416`)
				}
				return steps
			},
		},
		{
			name:  "linux_drop_log_replay",
			jobID: "test",
			base:  linuxBase,
			mutate: func(steps []headroomStep) []headroomStep {
				for i := range steps {
					steps[i].Run = strings.ReplaceAll(steps[i].Run, "cat go_test_headroom.log", "")
				}
				return steps
			},
		},
		{
			name:  "linux_drop_set_e_guard_on_go_test",
			jobID: "test",
			base:  linuxBase,
			mutate: func(steps []headroomStep) []headroomStep {
				for i := range steps {
					steps[i].Run = strings.ReplaceAll(steps[i].Run, "|| go_rc=$?", "")
				}
				return steps
			},
		},
		{
			name:  "linux_drop_exit_propagation",
			jobID: "test",
			base:  linuxBase,
			mutate: func(steps []headroomStep) []headroomStep {
				for i := range steps {
					steps[i].Run = strings.ReplaceAll(steps[i].Run, "if [ $go_rc -ne 0 ]; then exit $go_rc; fi", "")
				}
				return steps
			},
		},
		{
			name:  "windows_drop_pwsh_error_preference_guard",
			jobID: "test-windows",
			base:  winBase,
			mutate: func(steps []headroomStep) []headroomStep {
				for i := range steps {
					steps[i].Run = strings.ReplaceAll(steps[i].Run, "$PSNativeCommandUseErrorActionPreference = $false", "")
				}
				return steps
			},
		},
		{
			name:  "windows_suppress_build_failure_continue_on_error",
			jobID: "test-windows",
			base:  winBase,
			mutate: func(steps []headroomStep) []headroomStep {
				for i := range steps {
					if strings.Contains(steps[i].Run, "./tools/ci/headroom") {
						steps[i].ContinueOnError = true
					}
				}
				return steps
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			mutated := tc.mutate(cloneSteps(tc.base))
			errs := checkJobHeadroomWiring(tc.jobID, mutated)
			if len(errs) == 0 {
				t.Fatalf("mutation %s SURVIVED checkJobHeadroomWiring with zero errors", tc.name)
			}
		})
	}
}
