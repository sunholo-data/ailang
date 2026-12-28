package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"sync"
	"time"
)

// `vm-parity --tests` runs `ailang test` on every tracked file with a test, a row, a
// property or a contract, on both engines (TST-ONEENG-06). The reports must be the
// same: outcomes, error texts, seeds and counterexamples. --strict-bytecode makes a
// test that leaves the VM fail, so a report cannot be the evaluator's twice.

// testedSource finds files that `ailang test` has something to run for. A match in a
// comment costs a run, and no more.
var testedSource = regexp.MustCompile(`(?m)\btests\s*\[|^\s*(test|property)\s+"|\b(requires|ensures)\s*\{`)

// endless are fixtures of the verifier with a function that loops for ever on some
// inputs, in a tail call, which no recursion limit ends. So there is no report.
var endless = map[string]bool{
	"cmd/ailang/testdata/verify_preflight/m0_selected_paths.ail": true,
	"internal/smt/testdata/def_obligations/def_obs.ail":          true,
	"internal/smt/testdata/recursion/induction.ail":              true,
}

func gateTests(bin, only string, parallel int, timeout time.Duration) error {
	bin, err := filepath.Abs(bin)
	if err != nil {
		return err
	}
	r := newRunner(bin, parallel, timeout)
	listed, err := exec.Command("git", "ls-files", "-z", "*.ail").Output()
	if err != nil {
		return fmt.Errorf("git ls-files: %w", err)
	}
	for f := range endless {
		if _, err := os.Stat(f); err != nil {
			return fmt.Errorf("listed as endless: %w", err)
		}
	}
	var files []string
	for _, f := range strings.Split(string(listed), "\x00") {
		if f == "" || endless[f] || !strings.Contains(f, only) {
			continue
		}
		src, err := os.ReadFile(f)
		if err != nil {
			return err
		}
		if testedSource.Match(src) {
			files = append(files, f)
		}
	}
	reports := make([][2]testReport, len(files))
	var wg sync.WaitGroup
	for i, f := range files {
		for j, engine := range []string{evaluator, "--strict-bytecode"} {
			wg.Add(1)
			go func() {
				defer wg.Done()
				reports[i][j] = r.test(f, engine)
			}()
		}
	}
	wg.Wait()
	tests, failed := 0, 0
	for i, f := range files {
		onEval, onVM := reports[i][0], reports[i][1]
		tests += onVM.tests()
		if problem := onEval.unlike(onVM); problem != "" {
			failed++
			fmt.Printf("FAIL %s\n  %s\n", f, problem)
		}
	}
	fmt.Printf("vm-parity: %d files with tests, %d tests and properties, %d files failed\n", len(files), tests, failed)
	switch {
	case failed > 0:
		return fmt.Errorf("the engines differ on the tests of %d file(s)", failed)
	case tests == 0:
		return fmt.Errorf("no test ran, so none was compared")
	}
	return nil
}

// testReport is the JSON report of one run without its times, or why there is none.
type testReport struct {
	exit   int
	report map[string]any
	broken string
}

func (r *runner) test(file, engine string) testReport {
	r.slots <- struct{}{}
	defer func() { <-r.slots }()
	ctx, cancel := context.WithTimeout(context.Background(), r.timeout)
	defer cancel()
	// #nosec G204 -- the binary under test and repository files
	cmd := exec.CommandContext(ctx, r.bin, "test", "--json", engine, file)
	cmd.Env = r.env
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	switch {
	case ctx.Err() != nil:
		return testReport{broken: fmt.Sprintf("%s timed out after %s", engine, r.timeout)}
	case cmd.ProcessState == nil:
		return testReport{broken: fmt.Sprintf("%s: %v", engine, err)}
	}
	return readReport(engine, cmd.ProcessState.ExitCode(), stdout.Bytes(), stderr.String())
}

func readReport(engine string, exit int, stdout []byte, stderr string) testReport {
	out := testReport{exit: exit}
	if err := json.Unmarshal(stdout, &out.report); err != nil {
		out.broken = fmt.Sprintf("%s: exit %d, no JSON report: %v\n%s", engine, exit, err, stderr)
		return out
	}
	withoutTimes(out.report)
	return out
}

// withoutTimes removes durations, the only part of a report that two runs on one
// engine do not share.
func withoutTimes(v any) {
	switch v := v.(type) {
	case map[string]any:
		for k, x := range v {
			if strings.Contains(k, "duration") {
				delete(v, k)
				continue
			}
			withoutTimes(x)
		}
	case []any:
		for _, x := range v {
			withoutTimes(x)
		}
	}
}

func (t testReport) list(kind string) []any {
	l, _ := t.report[kind].([]any)
	return l
}

func (t testReport) tests() int { return len(t.list("tests")) + len(t.list("properties")) }

// unlike says how the report of the VM differs, naming the first test that does.
func (t testReport) unlike(vm testReport) string {
	switch {
	case t.broken != "" || vm.broken != "":
		return strings.TrimSpace(t.broken + "\n  " + vm.broken)
	case t.exit != vm.exit:
		return fmt.Sprintf("exit code: evaluator %d, VM %d", t.exit, vm.exit)
	case reflect.DeepEqual(t.report, vm.report):
		return ""
	}
	for _, kind := range []string{"tests", "properties"} {
		a, b := t.list(kind), vm.list(kind)
		if len(a) != len(b) {
			return fmt.Sprintf("%s: evaluator has %d, VM %d", kind, len(a), len(b))
		}
		for i := range a {
			if !reflect.DeepEqual(a[i], b[i]) {
				x, _ := json.Marshal(a[i])
				y, _ := json.Marshal(b[i])
				return fmt.Sprintf("evaluator: %s\n  VM:        %s", x, y)
			}
		}
	}
	return fmt.Sprintf("the summaries differ\n  evaluator: %v\n  VM:        %v", t.report, vm.report)
}
