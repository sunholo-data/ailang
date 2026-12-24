package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sunholo-data/ailang/pkg/evalsuite"
)

func writeResultFixture(t *testing.T, dir, filename string, m evalsuite.RunMetrics) {
	t.Helper()
	raw, err := json.Marshal(m)
	if err != nil {
		t.Fatalf("marshal fixture: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, filename), raw, 0o644); err != nil {
		t.Fatalf("write fixture: %v", err)
	}
}

func TestRunHarnessKPI_PresetJSONAndMarkdown(t *testing.T) {
	dir := t.TempDir()
	ts := time.Date(2026, 10, 4, 12, 0, 0, 0, time.UTC)
	preFix := time.Date(2026, 9, 30, 8, 0, 0, 0, time.UTC)

	// Pre-fix broken row (excluded by --since 2026-09-30T10:00:00Z).
	writeResultFixture(t, dir, "pre_pi.json", evalsuite.RunMetrics{
		ID: "fizzbuzz", Lang: "ailang", Model: evalsuite.DefaultLocalPiModel,
		Trial: 1, Timestamp: preFix, ErrorCategory: "api_error",
	})
	// In-window valid rows + 1 opencode defect.
	writeResultFixture(t, dir, "mk_fizz.json", evalsuite.RunMetrics{
		ID: "fizzbuzz", Lang: "ailang", Model: evalsuite.DefaultLocalMotokoModel,
		Trial: 1, Timestamp: ts, CompileOk: true, RuntimeOk: true, StdoutOk: true, ErrorCategory: "none",
	})
	writeResultFixture(t, dir, "pi_fizz.json", evalsuite.RunMetrics{
		ID: "fizzbuzz", Lang: "ailang", Model: evalsuite.DefaultLocalPiModel,
		Trial: 1, Timestamp: ts, CompileOk: false, RuntimeOk: false, StdoutOk: false, ErrorCategory: "compile_error",
	})
	writeResultFixture(t, dir, "oc_fizz_defect.json", evalsuite.RunMetrics{
		ID: "fizzbuzz", Lang: "ailang", Model: evalsuite.DefaultLocalOpenCodeModel,
		Trial: 1, Timestamp: ts, CompileOk: false, RuntimeOk: false, StdoutOk: false, ErrorCategory: "api_error",
	})

	var stdout, stderr bytes.Buffer
	err := runHarnessKPI([]string{
		"--preset", "local-qwen3.8",
		"--since", "2026-09-30T10:00:00Z",
		"--json",
		dir,
	}, &stdout, &stderr)
	if err != nil {
		t.Fatalf("runHarnessKPI(--json) failed: %v\nstderr: %s", err, stderr.String())
	}

	var rep evalsuite.HarnessKPIReport
	if err := json.Unmarshal(stdout.Bytes(), &rep); err != nil {
		t.Fatalf("decode JSON output: %v\nraw:\n%s", err, stdout.String())
	}
	if rep.OutOfWindowExcluded != 1 {
		t.Errorf("OutOfWindowExcluded = %d, want 1", rep.OutOfWindowExcluded)
	}
	if rep.MotokoVsPi == nil || rep.MotokoVsPi.OnlyOnPassed != 1 {
		t.Errorf("MotokoVsPi = %+v, want OnlyOnPassed=1", rep.MotokoVsPi)
	}
	if len(rep.ExcludedDefects) != 1 || rep.ExcludedDefects[0].ErrorCategory != "api_error" {
		t.Errorf("ExcludedDefects = %+v, want 1 api_error defect", rep.ExcludedDefects)
	}

	// Markdown mode (default without --json).
	stdout.Reset()
	stderr.Reset()
	err = runHarnessKPI([]string{
		"--preset", "local-qwen3.8",
		"--since", "2026-09-30T10:00:00Z",
		dir,
	}, &stdout, &stderr)
	if err != nil {
		t.Fatalf("runHarnessKPI(markdown) failed: %v", err)
	}
	for _, tok := range []string{"motoko vs pi", "motoko vs opencode", "api_error", "Excluded harness defects"} {
		if !strings.Contains(stdout.String(), tok) {
			t.Errorf("markdown output missing %q:\n%s", tok, stdout.String())
		}
	}
}

func TestRunHarnessKPI_CloudExplicitModelsAndMissingFlagRefusal(t *testing.T) {
	dir := t.TempDir()
	ts := time.Date(2026, 10, 5, 12, 0, 0, 0, time.UTC)
	for _, m := range []string{"motoko-cloud-x", "pi-cloud-x", "opencode-cloud-x"} {
		writeResultFixture(t, dir, m+".json", evalsuite.RunMetrics{
			ID: "merge_sort", Lang: "ailang", Model: m,
			Trial: 1, Timestamp: ts, CompileOk: true, RuntimeOk: true, StdoutOk: true, ErrorCategory: "none",
		})
	}

	var stdout, stderr bytes.Buffer
	if err := runHarnessKPI([]string{dir}, &stdout, &stderr); err == nil {
		t.Fatal("expected error when neither --preset nor explicit --motoko/--pi/--opencode flags are supplied")
	}

	stdout.Reset()
	stderr.Reset()
	err := runHarnessKPI([]string{
		"--label", "cloud-x",
		"--motoko", "motoko-cloud-x",
		"--pi", "pi-cloud-x",
		"--opencode", "opencode-cloud-x",
		"--json",
		dir,
	}, &stdout, &stderr)
	if err != nil {
		t.Fatalf("runHarnessKPI cloud failed: %v", err)
	}
	var rep evalsuite.HarnessKPIReport
	if err := json.Unmarshal(stdout.Bytes(), &rep); err != nil {
		t.Fatalf("decode cloud JSON: %v", err)
	}
	if !rep.HeadroomWarning {
		t.Error("expected HeadroomWarning=true when all three cloud arms pass 1/1 (100% >= 90%)")
	}
	if !strings.Contains(stderr.String(), "WARNING:") {
		t.Errorf("expected headroom warning on stderr in --json mode, got %q", stderr.String())
	}
}

func TestRunPaired_TwoArmDirs(t *testing.T) {
	onDir := t.TempDir()
	offDir := t.TempDir()
	ts := time.Date(2026, 10, 5, 12, 0, 0, 0, time.UTC)

	writeResultFixture(t, onDir, "b1.json", evalsuite.RunMetrics{
		ID: "b1", Lang: "ailang", Model: "m-on", Trial: 1, Timestamp: ts,
		CompileOk: true, RuntimeOk: true, StdoutOk: true, ErrorCategory: "none",
	})
	writeResultFixture(t, offDir, "b1.json", evalsuite.RunMetrics{
		ID: "b1", Lang: "ailang", Model: "m-off", Trial: 1, Timestamp: ts,
		CompileOk: false, RuntimeOk: false, StdoutOk: false, ErrorCategory: "logic_error",
	})

	var stdout, stderr bytes.Buffer
	if err := runPaired([]string{onDir, offDir}, &stdout, &stderr); err != nil {
		t.Fatalf("runPaired failed: %v", err)
	}
	var res evalsuite.PairedResult
	if err := json.Unmarshal(stdout.Bytes(), &res); err != nil {
		t.Fatalf("decode paired JSON: %v", err)
	}
	if res.OnlyOnPassed != 1 || res.OnlyOffPassed != 0 {
		t.Errorf("PairedResult = %+v, want OnlyOnPassed=1 OnlyOffPassed=0", res)
	}
}
