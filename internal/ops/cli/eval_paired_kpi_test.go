package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sunholo-data/ailang/pkg/evalsuite/eval_analysis"
	"github.com/sunholo-data/ailang/pkg/evalsuite/eval_harness"
)

func writeCLIPairedKPIRow(t *testing.T, dir, name string, m eval_harness.RunMetrics) {
	t.Helper()
	b, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, name), b, 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestExecuteEvalPaired_KPIModeJSONAndWarnings(t *testing.T) {
	dir := t.TempDir()
	preFix := time.Date(2026, 9, 30, 9, 0, 0, 0, time.UTC)
	postFix := time.Date(2026, 9, 30, 12, 0, 0, 0, time.UTC)

	// Pre-fix broken row (before --since 2026-09-30T10:00:00Z).
	writeCLIPairedKPIRow(t, dir, "pi_pre.json", eval_harness.RunMetrics{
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
		writeCLIPairedKPIRow(t, dir, "m_"+b.id+".json", eval_harness.RunMetrics{
			ID: b.id, Lang: "ailang", Model: "motoko-local-qwen3-8-27b-microrag", Executor: "motoko", ModelFamily: "qwen-3-8",
			EvalMode: eval_harness.EvalModeAgent, Trial: 1, CompileOk: b.mOk, RuntimeOk: b.mOk, StdoutOk: b.mOk,
			ErrorCategory: "none", Timestamp: postFix,
		})
		writeCLIPairedKPIRow(t, dir, "p_"+b.id+".json", eval_harness.RunMetrics{
			ID: b.id, Lang: "ailang", Model: "pi-qwen3-8-27b", Executor: "pi", ModelFamily: "qwen-3-8",
			EvalMode: eval_harness.EvalModeAgent, Trial: 1, CompileOk: b.pOk, RuntimeOk: b.pOk, StdoutOk: b.pOk,
			ErrorCategory: b.pCat, Timestamp: postFix,
		})
		writeCLIPairedKPIRow(t, dir, "o_"+b.id+".json", eval_harness.RunMetrics{
			ID: b.id, Lang: "ailang", Model: "opencode-qwen3-8-27b", Executor: "opencode", ModelFamily: "qwen-3-8",
			EvalMode: eval_harness.EvalModeAgent, Trial: 1, CompileOk: b.oOk, RuntimeOk: b.oOk, StdoutOk: b.oOk,
			ErrorCategory: b.oCat, Timestamp: postFix,
		})
	}
	writeCLIPairedKPIRow(t, dir, "o_defect.json", eval_harness.RunMetrics{
		ID: "b3", Lang: "ailang", Model: "opencode-qwen3-8-27b", Executor: "opencode", ModelFamily: "qwen-3-8",
		EvalMode: eval_harness.EvalModeAgent, Trial: 1, ErrorCategory: "api_error", Timestamp: postFix,
		Stderr: "423 rig gateway lease missing",
	})

	var stdout, stderr bytes.Buffer
	code := executeEvalPaired([]string{
		"--kpi",
		"--pretty",
		"--since", "2026-09-30T10:00:00Z",
		"--motoko", "motoko-local-qwen3-8-27b-microrag",
		"--pi", "pi-qwen3-8-27b",
		"--opencode", "opencode-qwen3-8-27b",
		dir,
	}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("executeEvalPaired exit=%d, stderr=%s", code, stderr.String())
	}

	var got eval_analysis.HarnessKPIResult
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
	// motoko is 2/2 (100%) -> headroom warning on stderr.
	if !strings.Contains(stderr.String(), "WARNING:") {
		t.Errorf("expected advisory warning on stderr, got %q", stderr.String())
	}
}

func TestExecuteEvalPaired_KPIModeMarkdownAndBadSince(t *testing.T) {
	dir := t.TempDir()
	ts := time.Date(2026, 10, 1, 12, 0, 0, 0, time.UTC)
	for _, h := range []string{"motoko", "pi", "opencode"} {
		writeCLIPairedKPIRow(t, dir, h+".json", eval_harness.RunMetrics{
			ID: "b1", Lang: "ailang", Model: h + "-qwen3-8-27b", Executor: h, ModelFamily: "qwen-3-8",
			EvalMode: eval_harness.EvalModeAgent, Trial: 1, CompileOk: true, RuntimeOk: true, StdoutOk: true,
			ErrorCategory: "none", Timestamp: ts,
		})
	}

	var stdout, stderr bytes.Buffer
	code := executeEvalPaired([]string{"--kpi", "--markdown", dir}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("markdown mode failed (%d): %s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "## Motoko Harness KPI") {
		t.Errorf("expected markdown heading, got:\n%s", stdout.String())
	}

	// Bad RFC3339 --since must fail with exit code 1.
	stdout.Reset()
	stderr.Reset()
	if code := executeEvalPaired([]string{"--kpi", "--since", "not-a-timestamp", dir}, &stdout, &stderr); code == 0 {
		t.Fatal("expected non-zero exit for invalid --since timestamp")
	}
}
