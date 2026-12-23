package eval_analysis

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/sunholo-data/ailang/pkg/evalsuite/eval_harness"
)

func TestExecuteEvalPaired_KPIModeJSONAndWarnings(t *testing.T) {
	dir := t.TempDir()
	preFix := time.Date(2026, 9, 30, 9, 0, 0, 0, time.UTC)
	postFix := time.Date(2026, 9, 30, 12, 0, 0, 0, time.UTC)

	// Pre-fix broken row (before --since 2026-09-30T10:00:00Z).
	writeKPIRow(t, dir, "pi_pre.json", eval_harness.RunMetrics{
		ID: "b1", Lang: "ailang", Model: "pi-qwen3-8-27b", Executor: "pi", ModelFamily: "qwen-3-8",
		EvalMode: eval_harness.EvalModeAgent, Trial: 1, ErrorCategory: "api_error", Timestamp: preFix,
	})

	// Post-fix rows: 2 benchmarks + 1 opencode api_error defect in window.
	for _, b := range []struct {
		id         string
		mOk, pOk   bool
		oOk        bool
		pCat, oCat string
	}{
		{"b1", true, true, true, "none", "none"},
		{"b2", true, false, false, "compile_error", "timeout"},
	} {
		writeKPIRow(t, dir, "m_"+b.id+".json", eval_harness.RunMetrics{
			ID: b.id, Lang: "ailang", Model: "motoko-local-qwen3-8-27b-microrag", Executor: "motoko", ModelFamily: "qwen-3-8",
			EvalMode: eval_harness.EvalModeAgent, Trial: 1, CompileOk: b.mOk, RuntimeOk: b.mOk, StdoutOk: b.mOk,
			ErrorCategory: "none", Timestamp: postFix,
		})
		writeKPIRow(t, dir, "p_"+b.id+".json", eval_harness.RunMetrics{
			ID: b.id, Lang: "ailang", Model: "pi-qwen3-8-27b", Executor: "pi", ModelFamily: "qwen-3-8",
			EvalMode: eval_harness.EvalModeAgent, Trial: 1, CompileOk: b.pOk, RuntimeOk: b.pOk, StdoutOk: b.pOk,
			ErrorCategory: b.pCat, Timestamp: postFix,
		})
		writeKPIRow(t, dir, "o_"+b.id+".json", eval_harness.RunMetrics{
			ID: b.id, Lang: "ailang", Model: "opencode-qwen3-8-27b", Executor: "opencode", ModelFamily: "qwen-3-8",
			EvalMode: eval_harness.EvalModeAgent, Trial: 1, CompileOk: b.oOk, RuntimeOk: b.oOk, StdoutOk: b.oOk,
			ErrorCategory: b.oCat, Timestamp: postFix,
		})
	}
	writeKPIRow(t, dir, "o_defect.json", eval_harness.RunMetrics{
		ID: "b3", Lang: "ailang", Model: "opencode-qwen3-8-27b", Executor: "opencode", ModelFamily: "qwen-3-8",
		EvalMode: eval_harness.EvalModeAgent, Trial: 1, ErrorCategory: "api_error", Timestamp: postFix,
		Stderr: "423 rig gateway lease missing",
	})

	var stdout, stderr bytes.Buffer
	code := ExecuteEvalPaired([]string{
		"--kpi",
		"--pretty",
		"--since", "2026-09-30T10:00:00Z",
		"--motoko", "motoko-local-qwen3-8-27b-microrag",
		"--pi", "pi-qwen3-8-27b",
		"--opencode", "opencode-qwen3-8-27b",
		dir,
	}, &stdout, &stderr, EvalPairedCLIDeps{})
	if code != 0 {
		t.Fatalf("ExecuteEvalPaired exit=%d, stderr=%s", code, stderr.String())
	}

	var got HarnessKPIResult
	if err := json.Unmarshal(stdout.Bytes(), &got); err != nil {
		t.Fatalf("unmarshal stdout JSON: %v\nstdout:\n%s", err, stdout.String())
	}
	if got.Excluded.Total != 1 || got.Excluded.Rows[0].ErrorCategory != "api_error" {
		t.Errorf("expected 1 in-window excluded defect (api_error), got %+v", got.Excluded)
	}
	if got.Pairs.MotokoVsPi == nil || got.Pairs.MotokoVsPi.OnlyOnPassed != 1 {
		t.Errorf("MotokoVsPi = %+v, want OnlyOnPassed=1", got.Pairs.MotokoVsPi)
	}
	if got.Pairs.MotokoVsOpencode == nil || got.Pairs.MotokoVsOpencode.OnlyOnPassed != 1 {
		t.Errorf("MotokoVsOpencode = %+v, want OnlyOnPassed=1", got.Pairs.MotokoVsOpencode)
	}
	if !strings.Contains(stderr.String(), "WARNING:") {
		t.Errorf("expected advisory warning on stderr, got %q", stderr.String())
	}
}

func TestExecuteEvalPaired_KPIModeMarkdownAndValidationErrors(t *testing.T) {
	dir := t.TempDir()
	ts := time.Date(2026, 10, 1, 12, 0, 0, 0, time.UTC)
	for _, h := range []string{"motoko", "pi", "opencode"} {
		writeKPIRow(t, dir, h+".json", eval_harness.RunMetrics{
			ID: "b1", Lang: "ailang", Model: h + "-qwen3-8-27b", Executor: h, ModelFamily: "qwen-3-8",
			EvalMode: eval_harness.EvalModeAgent, Trial: 1, CompileOk: true, RuntimeOk: true, StdoutOk: true,
			ErrorCategory: "none", Timestamp: ts,
		})
	}

	var stdout, stderr bytes.Buffer
	code := ExecuteEvalPaired([]string{"--kpi", "--markdown", dir}, &stdout, &stderr, EvalPairedCLIDeps{})
	if code != 0 {
		t.Fatalf("markdown mode failed (%d): %s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "## Motoko Harness KPI") {
		t.Errorf("expected markdown heading, got:\n%s", stdout.String())
	}

	for _, badArgs := range [][]string{
		{"--kpi"},
		{"--kpi", "--since", "not-a-timestamp", dir},
		{"--kpi", "--require-wire-parity", dir},
		{dir},
	} {
		stdout.Reset()
		stderr.Reset()
		if code := ExecuteEvalPaired(badArgs, &stdout, &stderr, EvalPairedCLIDeps{}); code == 0 {
			t.Errorf("expected non-zero exit for args %v", badArgs)
		}
	}
}

func TestExecuteEvalPaired_ClassicTwoArmModePreserved(t *testing.T) {
	onDir := t.TempDir()
	offDir := t.TempDir()
	ts := time.Date(2026, 10, 1, 12, 0, 0, 0, time.UTC)
	writeKPIRow(t, onDir, "b1.json", kpiRow("motoko-local-qwen3-8-27b-microrag", "motoko", "qwen-3-8", "b1", 1, ts, true, "none", nil))
	writeKPIRow(t, offDir, "b1.json", kpiRow("pi-qwen3-8-27b", "pi", "qwen-3-8", "b1", 1, ts, false, "compile_error", nil))

	var stdout, stderr bytes.Buffer
	code := ExecuteEvalPaired([]string{"--wire=false", "--with-pairs=false", onDir, offDir}, &stdout, &stderr, EvalPairedCLIDeps{})
	if code != 0 {
		t.Fatalf("classic 2-arm mode failed (%d): %s", code, stderr.String())
	}
	var got PairedResult
	if err := json.Unmarshal(stdout.Bytes(), &got); err != nil {
		t.Fatalf("unmarshal 2-arm JSON: %v", err)
	}
	if got.OnlyOnPassed != 1 || got.OnlyOffPassed != 0 || len(got.Pairs) != 0 {
		t.Errorf("unexpected 2-arm PairedResult: %+v", got)
	}
}
