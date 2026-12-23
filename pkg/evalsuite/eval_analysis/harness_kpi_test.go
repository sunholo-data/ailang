package eval_analysis

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sunholo-data/ailang/pkg/evalsuite/eval_harness"
)

func writeKPIRow(t *testing.T, dir, filename string, m eval_harness.RunMetrics) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", dir, err)
	}
	data, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		t.Fatalf("marshal %s: %v", filename, err)
	}
	if err := os.WriteFile(filepath.Join(dir, filename), data, 0o644); err != nil {
		t.Fatalf("write %s: %v", filename, err)
	}
}

func kpiRow(model, exec, family, id string, trial int, ts time.Time, pass bool, errCat string, val *eval_harness.Validity) eval_harness.RunMetrics {
	if pass && errCat == "" {
		errCat = "none"
	}
	return eval_harness.RunMetrics{
		Validity:      val,
		ID:            id,
		Lang:          "ailang",
		Model:         model,
		Executor:      exec,
		ModelFamily:   family,
		EvalMode:      eval_harness.EvalModeAgent,
		Trial:         trial,
		CompileOk:     pass,
		RuntimeOk:     pass,
		StdoutOk:      pass,
		ErrorCategory: errCat,
		Timestamp:     ts,
		Stderr:        "detail for " + id + " " + errCat,
	}
}

func TestComputeHarnessKPI_ExcludesAndListsHarnessDefects(t *testing.T) {
	dir := t.TempDir()
	t1 := time.Date(2026, 10, 1, 12, 0, 0, 0, time.UTC)

	const (
		motokoModel   = "motoko-local-qwen3-8-27b-microrag"
		piModel       = "pi-qwen3-8-27b"
		opencodeModel = "opencode-qwen3-8-27b"
		family        = "qwen-3-8"
	)

	// Valid measurements across 3 benchmarks (b1, b2, b3):
	// - motoko:   b1 PASS, b2 PASS, b3 FAIL(timeout — P5/P6: real capability/budget outcome, NOT excluded) -> 2/3
	// - pi:       b1 PASS, b2 FAIL(compile_error), b3 FAIL(step_exhausted) -> 1/3
	// - opencode: b1 FAIL(logic_error), b2 PASS, b3 FAIL(timeout) -> 1/3
	writeKPIRow(t, dir, "m_b1.json", kpiRow(motokoModel, "motoko", family, "b1", 1, t1, true, "none", nil))
	writeKPIRow(t, dir, "m_b2.json", kpiRow(motokoModel, "motoko", family, "b2", 1, t1, true, "none", nil))
	writeKPIRow(t, dir, "m_b3.json", kpiRow(motokoModel, "motoko", family, "b3", 1, t1, false, "timeout", nil))

	writeKPIRow(t, dir, "p_b1.json", kpiRow(piModel, "pi", family, "b1", 1, t1, true, "none", nil))
	writeKPIRow(t, dir, "p_b2.json", kpiRow(piModel, "pi", family, "b2", 1, t1, false, "compile_error", nil))
	writeKPIRow(t, dir, "p_b3.json", kpiRow(piModel, "pi", family, "b3", 1, t1, false, "step_exhausted", nil))

	writeKPIRow(t, dir, "o_b1.json", kpiRow(opencodeModel, "opencode", family, "b1", 1, t1, false, "logic_error", nil))
	writeKPIRow(t, dir, "o_b2.json", kpiRow(opencodeModel, "opencode", family, "b2", 1, t1, true, "none", nil))
	writeKPIRow(t, dir, "o_b3.json", kpiRow(opencodeModel, "opencode", family, "b3", 1, t1, false, "timeout", nil))

	// Harness defects that MUST be excluded first and listed with error_category:
	// 1. Validity-marked config_mismatch on motoko
	badCfg := eval_harness.MarkInvalid(eval_harness.ReasonConfigMismatch)
	badCfg.Detail = "claimed ollama_microrag, resolved dogfood"
	writeKPIRow(t, dir, "m_bad_cfg.json", kpiRow(motokoModel, "motoko", family, "b4", 1, t1, false, "compile_error", badCfg))
	// 2. Legacy/unmarked api_error (cause unknown / crash / rig gateway 423) on pi
	writeKPIRow(t, dir, "p_api_err.json", kpiRow(piModel, "pi", family, "b4", 1, t1, false, "api_error", nil))
	// 3. external_kill on opencode
	writeKPIRow(t, dir, "o_ext_kill.json", kpiRow(opencodeModel, "opencode", family, "b4", 1, t1, false, "external_kill", nil))
	// 4. wire_drift on pi
	writeKPIRow(t, dir, "p_wire.json", kpiRow(piModel, "pi", family, "b5", 1, t1, false, "wire_drift", nil))

	res, err := ComputeHarnessKPI(HarnessKPIOptions{
		Dirs: []string{dir},
		Lang: "ailang",
	})
	if err != nil {
		t.Fatalf("ComputeHarnessKPI: %v", err)
	}

	if res.Excluded.Total != 4 {
		t.Fatalf("Excluded.Total = %d, want 4; rows=%+v", res.Excluded.Total, res.Excluded.Rows)
	}
	if res.Excluded.ByHarness["motoko"] != 1 || res.Excluded.ByHarness["pi"] != 2 || res.Excluded.ByHarness["opencode"] != 1 {
		t.Errorf("Excluded.ByHarness = %+v, want motoko=1 pi=2 opencode=1", res.Excluded.ByHarness)
	}
	if res.Excluded.ByErrorCategory["compile_error"] != 1 ||
		res.Excluded.ByErrorCategory["api_error"] != 1 ||
		res.Excluded.ByErrorCategory["external_kill"] != 1 ||
		res.Excluded.ByErrorCategory["wire_drift"] != 1 {
		t.Errorf("Excluded.ByErrorCategory = %+v", res.Excluded.ByErrorCategory)
	}

	// Verify per-harness pass rates exclude the 4 defects and include timeouts/step_exhausted.
	byH := map[string]HarnessArmSummary{}
	for _, h := range res.Harnesses {
		byH[h.Harness] = h
	}
	if got := byH["motoko"]; got.PassedRuns != 2 || got.ValidRuns != 3 {
		t.Errorf("motoko pass/valid = %d/%d, want 2/3", got.PassedRuns, got.ValidRuns)
	}
	if got := byH["pi"]; got.PassedRuns != 1 || got.ValidRuns != 3 {
		t.Errorf("pi pass/valid = %d/%d, want 1/3", got.PassedRuns, got.ValidRuns)
	}
	if got := byH["opencode"]; got.PassedRuns != 1 || got.ValidRuns != 3 {
		t.Errorf("opencode pass/valid = %d/%d, want 1/3", got.PassedRuns, got.ValidRuns)
	}

	// Verify discordant-pair counts:
	// motoko vs pi: b1 both pass, b2 only motoko passed (b=1), b3 both fail -> OnlyOnPassed=1, OnlyOffPassed=0
	if res.Pairs.MotokoVsPi == nil {
		t.Fatal("MotokoVsPi is nil")
	}
	if res.Pairs.MotokoVsPi.OnlyOnPassed != 1 || res.Pairs.MotokoVsPi.OnlyOffPassed != 0 || res.Pairs.MotokoVsPi.Unpaired != 0 {
		t.Errorf("MotokoVsPi discordant = +%d/-%d unpaired=%d, want +1/-0 unpaired=0",
			res.Pairs.MotokoVsPi.OnlyOnPassed, res.Pairs.MotokoVsPi.OnlyOffPassed, res.Pairs.MotokoVsPi.Unpaired)
	}
	// motoko vs opencode: b1 only motoko passed (b=1), b2 both pass, b3 both fail -> OnlyOnPassed=1, OnlyOffPassed=0
	if res.Pairs.MotokoVsOpencode == nil {
		t.Fatal("MotokoVsOpencode is nil")
	}
	if res.Pairs.MotokoVsOpencode.OnlyOnPassed != 1 || res.Pairs.MotokoVsOpencode.OnlyOffPassed != 0 || res.Pairs.MotokoVsOpencode.Unpaired != 0 {
		t.Errorf("MotokoVsOpencode discordant = +%d/-%d unpaired=%d, want +1/-0 unpaired=0",
			res.Pairs.MotokoVsOpencode.OnlyOnPassed, res.Pairs.MotokoVsOpencode.OnlyOffPassed, res.Pairs.MotokoVsOpencode.Unpaired)
	}

	// With pass rates 66.7% / 33.3% / 33.3%, headroom warning must NOT fire.
	if res.Headroom.Warn {
		t.Errorf("Headroom.Warn = true on non-saturated cohort: %s", res.Headroom.Message)
	}

	// Motoko solved more of the same benchmarks than pi/opencode, so its fitted ELO must exceed both.
	if byH["motoko"].ELO == nil || byH["pi"].ELO == nil || byH["opencode"].ELO == nil {
		t.Fatalf("expected non-nil ELO ratings, got %+v", res.Harnesses)
	}
	if !(*byH["motoko"].ELO > *byH["pi"].ELO && *byH["motoko"].ELO > *byH["opencode"].ELO) {
		t.Errorf("expected motoko ELO (%.1f) > pi (%.1f) and opencode (%.1f)",
			*byH["motoko"].ELO, *byH["pi"].ELO, *byH["opencode"].ELO)
	}
}

func TestComputeHarnessKPI_TimeWindowExcludesPreFixSpanAndPostUntilRows(t *testing.T) {
	dir := t.TempDir()
	// P8: broken ollama-rig span before 2026-09-30T10:00:00Z
	preFix := time.Date(2026, 9, 30, 8, 0, 0, 0, time.UTC)
	since := time.Date(2026, 9, 30, 10, 0, 0, 0, time.UTC)
	inWin := time.Date(2026, 9, 30, 14, 0, 0, 0, time.UTC)
	until := time.Date(2026, 10, 2, 0, 0, 0, 0, time.UTC)
	afterWin := time.Date(2026, 10, 3, 0, 0, 0, 0, time.UTC)

	const (
		m = "motoko-local-qwen3-8-27b-microrag"
		p = "pi-qwen3-8-27b"
		o = "opencode-qwen3-8-27b"
		f = "qwen-3-8"
	)

	// Pre-fix broken rows (must NOT enter pass rates OR even the window's Excluded list).
	writeKPIRow(t, dir, "p_pre.json", kpiRow(p, "pi", f, "b1", 1, preFix, false, "api_error", nil))
	writeKPIRow(t, dir, "o_pre.json", kpiRow(o, "opencode", f, "b1", 1, preFix, false, "compile_error", nil))
	// Undated row (zero timestamp) must also be excluded when Since/Until is set.
	writeKPIRow(t, dir, "p_zero_ts.json", kpiRow(p, "pi", f, "b2", 1, time.Time{}, false, "compile_error", nil))

	// In-window rows: b1 passes on motoko & pi, fails on opencode.
	writeKPIRow(t, dir, "m_in.json", kpiRow(m, "motoko", f, "b1", 1, inWin, true, "none", nil))
	writeKPIRow(t, dir, "p_in.json", kpiRow(p, "pi", f, "b1", 1, inWin, true, "none", nil))
	writeKPIRow(t, dir, "o_in.json", kpiRow(o, "opencode", f, "b1", 1, inWin, false, "logic_error", nil))

	// Post-until row for the SAME slot (o, b1, trial 1) that passed later: must NOT evict the in-window failure!
	writeKPIRow(t, dir, "o_after.json", kpiRow(o, "opencode", f, "b1", 1, afterWin, true, "none", nil))

	res, err := ComputeHarnessKPI(HarnessKPIOptions{
		Dirs:  []string{dir},
		Since: &since,
		Until: &until,
		Lang:  "ailang",
	})
	if err != nil {
		t.Fatalf("ComputeHarnessKPI: %v", err)
	}
	if res.Excluded.Total != 0 {
		t.Errorf("Excluded.Total = %d, want 0 (pre-fix defect was outside window)", res.Excluded.Total)
	}
	for _, h := range res.Harnesses {
		if h.ValidRuns != 1 {
			t.Errorf("%s ValidRuns = %d, want 1", h.Harness, h.ValidRuns)
		}
		if h.Harness == "opencode" && h.PassedRuns != 0 {
			t.Errorf("opencode PassedRuns = %d, want 0 (post-until pass must not overwrite in-window row)", h.PassedRuns)
		}
	}

	// Inverted window [until, since] must fail loudly.
	if _, err := ComputeHarnessKPI(HarnessKPIOptions{
		Dirs:  []string{dir},
		Since: &until,
		Until: &since,
	}); err == nil {
		t.Fatal("expected error when Since > Until, got nil")
	}
}

func TestComputeHarnessKPI_HeadroomWarningFiresAtCeiling(t *testing.T) {
	dir := t.TempDir()
	ts := time.Date(2026, 10, 1, 12, 0, 0, 0, time.UTC)

	// Reproduces P9: all three arms at 10/10 (100%) on deepseek-v4-flash -> ceiling warning MUST fire.
	for i := 1; i <= 10; i++ {
		id := filepath.Base(filepath.Join("bench", string(rune('a'+i-1))))
		writeKPIRow(t, dir, "m_"+id+".json", kpiRow("motoko-or-deepseek-v4-flash", "motoko", "deepseek-v4-flash", id, 1, ts, true, "none", nil))
		writeKPIRow(t, dir, "p_"+id+".json", kpiRow("pi-or-deepseek-v4-flash", "pi", "deepseek-v4-flash", id, 1, ts, true, "none", nil))
		writeKPIRow(t, dir, "o_"+id+".json", kpiRow("opencode-or-deepseek-v4-flash", "opencode", "deepseek-v4-flash", id, 1, ts, true, "none", nil))
	}

	res, err := ComputeHarnessKPI(HarnessKPIOptions{
		Dirs:      []string{dir},
		Lang:      "ailang",
		WithPairs: false,
	})
	if err != nil {
		t.Fatalf("ComputeHarnessKPI: %v", err)
	}
	if !res.Headroom.Warn {
		t.Fatal("expected top-level Headroom.Warn = true when arms are at 100% ceiling")
	}
	if !strings.Contains(res.Headroom.Message, "pi") || !strings.Contains(res.Headroom.Message, "opencode") {
		t.Errorf("Headroom.Message should name saturated arms, got %q", res.Headroom.Message)
	}
	if len(res.Pairs.MotokoVsPi.Pairs) != 0 || len(res.Pairs.MotokoVsOpencode.Pairs) != 0 {
		t.Errorf("WithPairs=false should omit pair arrays")
	}
}

func TestComputeHarnessKPI_DefectFollowedByValidRetryKeepsBothRecords(t *testing.T) {
	dir := t.TempDir()
	tCrash := time.Date(2026, 10, 1, 11, 0, 0, 0, time.UTC)
	tRetry := time.Date(2026, 10, 1, 12, 0, 0, 0, time.UTC)

	// pi crashed first with api_error on b1 trial 1, then --skip-existing retried and passed.
	writeKPIRow(t, dir, "p_crash.json", kpiRow("pi-qwen3-8-27b", "pi", "qwen-3-8", "b1", 1, tCrash, false, "api_error", eval_harness.MarkInvalid(eval_harness.ReasonHarnessError)))
	writeKPIRow(t, dir, "p_retry.json", kpiRow("pi-qwen3-8-27b", "pi", "qwen-3-8", "b1", 1, tRetry, true, "none", nil))
	writeKPIRow(t, dir, "m_ok.json", kpiRow("motoko-local-qwen3-8-27b-microrag", "motoko", "qwen-3-8", "b1", 1, tRetry, true, "none", nil))
	writeKPIRow(t, dir, "o_ok.json", kpiRow("opencode-qwen3-8-27b", "opencode", "qwen-3-8", "b1", 1, tRetry, true, "none", nil))

	res, err := ComputeHarnessKPI(HarnessKPIOptions{Dirs: []string{dir}, Lang: "ailang"})
	if err != nil {
		t.Fatalf("ComputeHarnessKPI: %v", err)
	}
	if res.Excluded.Total != 1 || res.Excluded.Rows[0].Harness != "pi" || res.Excluded.Rows[0].ErrorCategory != "api_error" {
		t.Fatalf("expected 1 disclosed pi api_error defect, got %+v", res.Excluded)
	}
	for _, h := range res.Harnesses {
		if h.Harness == "pi" && (h.PassedRuns != 1 || h.ValidRuns != 1) {
			t.Errorf("pi retry should count as 1/1 valid pass, got %d/%d", h.PassedRuns, h.ValidRuns)
		}
	}
}

func TestComputeHarnessKPI_RefusesAmbiguousOrMismatchedModels(t *testing.T) {
	ts := time.Date(2026, 10, 1, 12, 0, 0, 0, time.UTC)

	t.Run("ambiguous motoko models without explicit flag", func(t *testing.T) {
		dir := t.TempDir()
		writeKPIRow(t, dir, "m1.json", kpiRow("motoko-local-qwen3-8-27b", "motoko", "qwen-3-8", "b1", 1, ts, true, "none", nil))
		writeKPIRow(t, dir, "m2.json", kpiRow("motoko-local-qwen3-8-27b-microrag", "motoko", "qwen-3-8", "b1", 1, ts, true, "none", nil))
		writeKPIRow(t, dir, "p.json", kpiRow("pi-qwen3-8-27b", "pi", "qwen-3-8", "b1", 1, ts, true, "none", nil))
		writeKPIRow(t, dir, "o.json", kpiRow("opencode-qwen3-8-27b", "opencode", "qwen-3-8", "b1", 1, ts, true, "none", nil))

		_, err := ComputeHarnessKPI(HarnessKPIOptions{Dirs: []string{dir}, Lang: "ailang"})
		if err == nil || !strings.Contains(err.Error(), "motoko") {
			t.Fatalf("expected ambiguity error naming motoko candidates, got %v", err)
		}

		// Explicitly selecting one motoko model resolves the ambiguity.
		res, err := ComputeHarnessKPI(HarnessKPIOptions{
			Dirs:   []string{dir},
			Lang:   "ailang",
			Models: map[string]string{"motoko": "motoko-local-qwen3-8-27b-microrag"},
		})
		if err != nil {
			t.Fatalf("explicit model selection should succeed: %v", err)
		}
		if res.Harnesses[0].Model != "motoko-local-qwen3-8-27b-microrag" {
			t.Errorf("selected model = %q", res.Harnesses[0].Model)
		}
	})

	t.Run("cross-model mismatch refused by default", func(t *testing.T) {
		dir := t.TempDir()
		writeKPIRow(t, dir, "m.json", kpiRow("motoko-glm-5", "motoko", "glm-5", "b1", 1, ts, true, "none", nil))
		writeKPIRow(t, dir, "p.json", kpiRow("pi-qwen3-8-27b", "pi", "qwen-3-8", "b1", 1, ts, true, "none", nil))
		writeKPIRow(t, dir, "o.json", kpiRow("opencode-qwen3-8-27b", "opencode", "qwen-3-8", "b1", 1, ts, true, "none", nil))

		_, err := ComputeHarnessKPI(HarnessKPIOptions{Dirs: []string{dir}, Lang: "ailang"})
		if err == nil || !strings.Contains(err.Error(), "model_family") {
			t.Fatalf("expected model_family mismatch error, got %v", err)
		}
	})
}

func TestFormatHarnessKPIMarkdown_IncludesRequiredSections(t *testing.T) {
	dir := t.TempDir()
	ts := time.Date(2026, 10, 1, 12, 0, 0, 0, time.UTC)
	writeKPIRow(t, dir, "m.json", kpiRow("motoko-local-qwen3-8-27b-microrag", "motoko", "qwen-3-8", "b1", 1, ts, true, "none", nil))
	writeKPIRow(t, dir, "p.json", kpiRow("pi-qwen3-8-27b", "pi", "qwen-3-8", "b1", 1, ts, false, "compile_error", nil))
	writeKPIRow(t, dir, "o.json", kpiRow("opencode-qwen3-8-27b", "opencode", "qwen-3-8", "b1", 1, ts, true, "none", nil))
	writeKPIRow(t, dir, "o_err.json", kpiRow("opencode-qwen3-8-27b", "opencode", "qwen-3-8", "b2", 1, ts, false, "api_error", nil))

	res, err := ComputeHarnessKPI(HarnessKPIOptions{Dirs: []string{dir}, Lang: "ailang"})
	if err != nil {
		t.Fatalf("ComputeHarnessKPI: %v", err)
	}
	md := FormatHarnessKPIMarkdown(res)
	for _, token := range []string{
		"motoko-local-qwen3-8-27b-microrag",
		"motoko vs pi",
		"motoko vs opencode",
		"api_error",
		"Headroom",
		"ELO",
	} {
		if !strings.Contains(md, token) {
			t.Errorf("markdown report missing %q:\n%s", token, md)
		}
	}
}
