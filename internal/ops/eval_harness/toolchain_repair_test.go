package eval_harness

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/sunholo-data/ailang/internal/ai"
)

// sequenceRunner returns its canned results in order, then repeats the last,
// so a test can drive a failed first attempt followed by a repaired one.
type sequenceRunner struct {
	results []RunResult
	calls   int
}

func (r *sequenceRunner) Run(string, time.Duration) (*RunResult, error) {
	i := r.calls
	if i >= len(r.results) {
		i = len(r.results) - 1
	}
	r.calls++
	out := r.results[i]
	return &out, nil
}
func (r *sequenceRunner) Language() string { return "ailang" }

// A real rc.4 diagnostic that matches none of the Rules regexes (V18).
const unmatchedCompileError = "Error: type error in benchmark/solution (decl 6): undefined variable: length at benchmark/solution.ail:52:10 — `length` is exported by std/array, std/bytes, std/list, std/string; add the matching import"

func TestToolchainErrorHint(t *testing.T) {
	cases := []struct {
		name             string
		compileOk, runOk bool
		stderr           string
		wantCode         ErrCode
	}{
		{"compile error with message", false, false, unmatchedCompileError, TOOLCHAIN_ERROR},
		{"runtime error with traceback", true, false, "Traceback (most recent call last):\nKeyError: 'x'", TOOLCHAIN_ERROR},
		{"clean run, wrong output, stderr noise", true, true, "warning: unused binding", ""},
		{"failure with empty stderr", false, false, "  \n", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			code, hint, msg := ToolchainErrorHint(tc.compileOk, tc.runOk, tc.stderr)
			if code != tc.wantCode {
				t.Fatalf("code = %q, want %q", code, tc.wantCode)
			}
			if (hint != nil) != (tc.wantCode != "") {
				t.Fatalf("hint presence = %v, want %v", hint != nil, tc.wantCode != "")
			}
			if tc.wantCode != "" && msg != strings.TrimSpace(tc.stderr) {
				t.Fatalf("quoted message = %q, want the stderr verbatim", msg)
			}
		})
	}
}

func TestToolchainErrorHint_TruncatesKeepingHeadAndTail(t *testing.T) {
	long := "FIRST-ERROR " + strings.Repeat("x", 10000) + " FINAL-LINE"
	_, _, msg := ToolchainErrorHint(false, false, long)
	if len(msg) > toolchainErrorStderrCap+64 {
		t.Fatalf("quoted message is %d bytes, cap is %d", len(msg), toolchainErrorStderrCap)
	}
	if !strings.HasPrefix(msg, "FIRST-ERROR") || !strings.HasSuffix(msg, "FINAL-LINE") {
		t.Fatalf("truncation lost the head or tail: %q…%q", msg[:20], msg[len(msg)-20:])
	}
}

// The repair turn now fires on a compile error no rule recognises, quotes the
// toolchain's own message, and banks the repaired result.
func TestRepairRunner_RepairsUnmatchedCompileError(t *testing.T) {
	spec := &BenchmarkSpec{ID: "toolchain-repair", ExpectedOut: "42\n", Languages: []string{"ailang"}}
	p := &recordingProvider{}
	agent, _ := newTestAgent(p, ai.ProviderOpenAI)
	runner := &sequenceRunner{results: []RunResult{
		{CompileOk: false, RuntimeOk: false, ExitCode: 1, Stderr: unmatchedCompileError},
		{CompileOk: true, RuntimeOk: true, Stdout: "42\n"},
	}}
	rr := NewRepairRunner(agent, runner, spec, time.Second, true)

	m, err := rr.Run(context.Background(), "task")
	if err != nil {
		t.Fatal(err)
	}
	if !m.RepairUsed || m.ErrCode != string(TOOLCHAIN_ERROR) {
		t.Fatalf("repair_used=%v err_code=%q, want true/%q", m.RepairUsed, m.ErrCode, TOOLCHAIN_ERROR)
	}
	if !m.RepairOk || !m.Passed() {
		t.Fatalf("repaired run not banked as a pass: repair_ok=%v passed=%v", m.RepairOk, m.Passed())
	}
	if runner.calls != 2 {
		t.Fatalf("runner called %d times, want 2 (first attempt + repair)", runner.calls)
	}
	sent := p.last.SystemPrompt + p.last.UserPrompt
	if !strings.Contains(sent, "add the matching import") {
		t.Fatal("the repair prompt did not quote the compiler's message")
	}
}

// A program that compiled and ran but printed the wrong answer is not repaired.
func TestRepairRunner_NoRepairForCleanRunWithWrongOutput(t *testing.T) {
	spec := &BenchmarkSpec{ID: "toolchain-repair", ExpectedOut: "42\n", Languages: []string{"ailang"}}
	agent, _ := newTestAgent(&recordingProvider{}, ai.ProviderOpenAI)
	runner := &sequenceRunner{results: []RunResult{{CompileOk: true, RuntimeOk: true, Stdout: "41\n", Stderr: "note: something"}}}
	rr := NewRepairRunner(agent, runner, spec, time.Second, true)

	m, err := rr.Run(context.Background(), "task")
	if err != nil {
		t.Fatal(err)
	}
	if m.RepairUsed || runner.calls != 1 {
		t.Fatalf("repair_used=%v calls=%d, want false/1", m.RepairUsed, runner.calls)
	}
}

// A rule-matched error keeps its specific code and hint; the fallback is only
// for what no rule recognises.
func TestRepairRunner_RuleMatchStillWins(t *testing.T) {
	spec := &BenchmarkSpec{ID: "toolchain-repair", ExpectedOut: "42\n", Languages: []string{"ailang"}}
	agent, _ := newTestAgent(&recordingProvider{}, ai.ProviderOpenAI)
	runner := &sequenceRunner{results: []RunResult{
		{CompileOk: false, RuntimeOk: false, ExitCode: 1, Stderr: "PAR_UNEXPECTED_TOKEN at x.ail:1:1: unexpected token"},
		{CompileOk: true, RuntimeOk: true, Stdout: "42\n"},
	}}
	rr := NewRepairRunner(agent, runner, spec, time.Second, true)

	m, err := rr.Run(context.Background(), "task")
	if err != nil {
		t.Fatal(err)
	}
	if !m.RepairUsed || m.ErrCode == string(TOOLCHAIN_ERROR) || m.ErrCode == "" {
		t.Fatalf("err_code = %q, want the matching rule's code", m.ErrCode)
	}
}
