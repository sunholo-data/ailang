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

func mustRFC3339(t *testing.T, s string) time.Time {
	t.Helper()
	ts, err := time.Parse(time.RFC3339, s)
	if err != nil {
		t.Fatalf("parse time %q: %v", s, err)
	}
	return ts
}

func makeKPIRow(id, model string, trial int, ts time.Time, passed bool, errCat string, validity *eval_harness.Validity) *BenchmarkResult {
	cat := errCat
	if passed && cat == "" {
		cat = eval_harness.ErrorCategoryNone
	}
	return &BenchmarkResult{
		RunMetrics: eval_harness.RunMetrics{
			ID:            id,
			Lang:          "ailang",
			Model:         model,
			EvalMode:      eval_harness.EvalModeAgent,
			Trial:         trial,
			Timestamp:     ts,
			CompileOk:     passed,
			RuntimeOk:     passed,
			StdoutOk:      passed,
			ErrorCategory: cat,
			Validity:      validity,
		},
	}
}

// TestAnalyzeHarnessKPI_ExcludesAndListsDefectsBeforePairing verifies Motoko
// Mission Queue Row 23:
//   - broken pre-window rows (e.g. P8 2026-09-29 17:07 -> 2026-09-30 10:00) are
//     excluded by Since BEFORE slot deduplication and BEFORE defect/pass-rate
//     tallies;
//   - in-window harness defects (Validity.Valid=false, api_error, external_kill,
//     quota_exhausted, rate_limit, wire_drift) are excluded from pass rates and
//     pairing, AND explicitly listed with their error_category and invalid_reason;
//   - real capability/budget failures (timeout — P5/P6 thinking timeouts,
//     compile_error, step_exhausted, non_agentic) stay IN the KPI denominator;
//   - motoko-vs-pi and motoko-vs-opencode discordant pairs match PairArms.
func TestAnalyzeHarnessKPI_ExcludesAndListsDefectsBeforePairing(t *testing.T) {
	windowStart := mustRFC3339(t, "2026-09-30T10:00:00Z")
	preWindow := mustRFC3339(t, "2026-09-30T08:30:00Z") // inside P8 broken span
	inWindow1 := mustRFC3339(t, "2026-10-01T12:00:00Z")
	inWindow2 := mustRFC3339(t, "2026-10-01T13:00:00Z")

	motoko := DefaultLocalMotokoModel
	pi := DefaultLocalPiModel
	opencode := DefaultLocalOpenCodeModel

	invalidCfg := eval_harness.MarkInvalid(eval_harness.ReasonConfigMismatch)
	invalidCfg.Detail = "models.yml claimed cloud, resolved dogfood"

	rows := []*BenchmarkResult{
		// Pre-window P8 broken rows for pi and opencode — must be filtered by Since,
		// NOT listed as in-window defects and NOT counted against pass rates.
		makeKPIRow("fizzbuzz", pi, 1, preWindow, false, eval_harness.ErrorCategoryAPI, eval_harness.MarkInvalid(eval_harness.ReasonHarnessError)),
		makeKPIRow("fizzbuzz", opencode, 1, preWindow, false, eval_harness.ErrorCategoryAPI, eval_harness.MarkInvalid(eval_harness.ReasonHarnessError)),

		// Benchmark 1 (fizzbuzz): all three pass (concordant pass).
		// Note: motoko has Trial=0 (legacy omitted trial), peers have Trial=1 -> must pair cleanly as trial 1.
		makeKPIRow("fizzbuzz", motoko, 0, inWindow1, true, "", nil),
		makeKPIRow("fizzbuzz", pi, 1, inWindow1, true, "", nil),
		makeKPIRow("fizzbuzz", opencode, 1, inWindow1, true, "", nil),

		// Benchmark 2 (json_parse): motoko passes, pi fails compile_error, opencode fails non_agentic.
		// Discordant: motoko beats both pi and opencode.
		makeKPIRow("json_parse", motoko, 1, inWindow1, true, "", nil),
		makeKPIRow("json_parse", pi, 1, inWindow1, false, eval_harness.ErrorCategoryCompile, nil),
		makeKPIRow("json_parse", opencode, 1, inWindow1, false, eval_harness.ErrorCategoryNonAgentic, nil),

		// Benchmark 3 (quine): motoko fails 1h thinking timeout (P5/P6 — MUST stay in KPI!),
		// pi passes, opencode fails step_exhausted.
		// Discordant vs pi (only_off_passed=1), concordant fail vs opencode.
		makeKPIRow("quine", motoko, 1, inWindow1, false, eval_harness.ErrorCategoryTimeout, nil),
		makeKPIRow("quine", pi, 1, inWindow1, true, "", nil),
		makeKPIRow("quine", opencode, 1, inWindow1, false, eval_harness.ErrorCategoryStepExhausted, nil),

		// Benchmark 4 (bst_insert): motoko passes, pi hits an un-backstopped api_error
		// (harness defect -> excluded & listed!), opencode fails wire_drift (harness defect -> excluded & listed!).
		makeKPIRow("bst_insert", motoko, 1, inWindow1, true, "", nil),
		makeKPIRow("bst_insert", pi, 1, inWindow1, false, eval_harness.ErrorCategoryAPI, nil),
		makeKPIRow("bst_insert", opencode, 1, inWindow1, false, eval_harness.ErrorCategoryWireDrift, nil),

		// Benchmark 5 (graph_bfs): motoko had an earlier config_mismatch defect at 12:00
		// AND a valid retry pass at 13:00; pi and opencode both pass.
		// The 12:00 defect must be listed in ExcludedDefects, while the 13:00 retry
		// survives as a valid measurement and pairs cleanly!
		makeKPIRow("graph_bfs", motoko, 1, inWindow1, true, eval_harness.ErrorCategoryNone, invalidCfg),
		makeKPIRow("graph_bfs", motoko, 1, inWindow2, true, "", nil),
		makeKPIRow("graph_bfs", pi, 1, inWindow1, true, "", nil),
		makeKPIRow("graph_bfs", opencode, 1, inWindow1, true, "", nil),

		// Missing-timestamp row under an active Since window: must be excluded fail-closed,
		// never silently assumed to fall inside the post-fix window.
		makeKPIRow("orphan_zero_ts", pi, 1, time.Time{}, false, eval_harness.ErrorCategoryLogic, nil),
	}

	report, err := AnalyzeHarnessKPI(rows, HarnessKPIConfig{
		Label:            "local-qwen4",
		MotokoModel:      motoko,
		PiModel:          pi,
		OpenCodeModel:    opencode,
		Since:            windowStart,
		IncludePairItems: true,
	})
	if err != nil {
		t.Fatalf("AnalyzeHarnessKPI failed: %v", err)
	}

	if report.OutOfWindowExcluded != 2 {
		t.Errorf("OutOfWindowExcluded = %d, want 2 (the two pre-10:00 P8 broken rows)", report.OutOfWindowExcluded)
	}
	if report.MissingTimestampExcluded != 1 {
		t.Errorf("MissingTimestampExcluded = %d, want 1", report.MissingTimestampExcluded)
	}

	// Excluded in-window defects:
	//   1) motoko graph_bfs (config_mismatch, error_category=none)
	//   2) pi bst_insert (api_error)
	//   3) opencode bst_insert (wire_drift)
	if len(report.ExcludedDefects) != 3 {
		t.Fatalf("len(ExcludedDefects) = %d, want 3; got %+v", len(report.ExcludedDefects), report.ExcludedDefects)
	}
	for _, d := range report.ExcludedDefects {
		if d.ErrorCategory == "" {
			t.Errorf("excluded defect %+v has empty ErrorCategory", d)
		}
	}
	if report.ExcludedByCategory[eval_harness.ErrorCategoryAPI] != 1 {
		t.Errorf("ExcludedByCategory[api_error] = %d, want 1", report.ExcludedByCategory[eval_harness.ErrorCategoryAPI])
	}
	if report.ExcludedByCategory[eval_harness.ErrorCategoryWireDrift] != 1 {
		t.Errorf("ExcludedByCategory[wire_drift] = %d, want 1", report.ExcludedByCategory[eval_harness.ErrorCategoryWireDrift])
	}

	// Per-harness valid measurements:
	//   motoko: fizzbuzz(P), json_parse(P), quine(F:timeout), bst_insert(P), graph_bfs(P) -> 4/5 = 0.80
	//   pi: fizzbuzz(P), json_parse(F:compile), quine(P), graph_bfs(P) -> 3/4 = 0.75
	//   opencode: fizzbuzz(P), json_parse(F:non_agentic), quine(F:step_exhausted), graph_bfs(P) -> 2/4 = 0.50
	mSum := report.Harnesses[HarnessMotoko]
	if mSum.ValidRuns != 5 || mSum.Passed != 4 || mSum.ExcludedDefects != 1 {
		t.Errorf("motoko summary = %+v, want ValidRuns=5 Passed=4 ExcludedDefects=1", mSum)
	}
	if mSum.FailureCounts[eval_harness.ErrorCategoryTimeout] != 1 {
		t.Errorf("motoko timeout failure must stay in FailureCounts, got %+v", mSum.FailureCounts)
	}

	piSum := report.Harnesses[HarnessPi]
	if piSum.ValidRuns != 4 || piSum.Passed != 3 || piSum.ExcludedDefects != 1 {
		t.Errorf("pi summary = %+v, want ValidRuns=4 Passed=3 ExcludedDefects=1", piSum)
	}

	ocSum := report.Harnesses[HarnessOpenCode]
	if ocSum.ValidRuns != 4 || ocSum.Passed != 2 || ocSum.ExcludedDefects != 1 {
		t.Errorf("opencode summary = %+v, want ValidRuns=4 Passed=2 ExcludedDefects=1", ocSum)
	}

	// Shared 3-way benchmarks (valid across all 3): fizzbuzz, json_parse, quine, graph_bfs = 4.
	if report.SharedBenchmarks != 4 {
		t.Errorf("SharedBenchmarks = %d, want 4", report.SharedBenchmarks)
	}

	// Paired motoko vs pi (4 matched pairs: fizzbuzz P/P, json_parse P/F, quine F/P, graph_bfs P/P; bst_insert unpaired):
	//   OnlyOnPassed (motoko-only) = 1 (json_parse)
	//   OnlyOffPassed (pi-only)    = 1 (quine)
	//   Unpaired                   = 1 (bst_insert on motoko)
	if report.MotokoVsPi.OnlyOnPassed != 1 || report.MotokoVsPi.OnlyOffPassed != 1 || report.MotokoVsPi.Unpaired != 1 {
		t.Errorf("MotokoVsPi = %+v, want OnlyOnPassed=1 OnlyOffPassed=1 Unpaired=1", report.MotokoVsPi)
	}

	// Paired motoko vs opencode (4 matched pairs: fizzbuzz P/P, json_parse P/F, quine F/F, graph_bfs P/P; bst_insert unpaired):
	//   OnlyOnPassed (motoko-only)   = 1 (json_parse)
	//   OnlyOffPassed (opencode-only)= 0
	//   Unpaired                     = 1 (bst_insert on motoko)
	if report.MotokoVsOpenCode.OnlyOnPassed != 1 || report.MotokoVsOpenCode.OnlyOffPassed != 0 || report.MotokoVsOpenCode.Unpaired != 1 {
		t.Errorf("MotokoVsOpenCode = %+v, want OnlyOnPassed=1 OnlyOffPassed=0 Unpaired=1", report.MotokoVsOpenCode)
	}

	// Pass rates are 80%, 75%, 50% (< 90% ceiling) -> no headroom warning.
	if report.HeadroomWarning {
		t.Errorf("HeadroomWarning = true, want false; messages=%v", report.HeadroomMessages)
	}
}

// TestAnalyzeHarnessKPI_PostWindowExcludedBeforeDedup ensures a post-Until run
// does NOT shadow an in-window run during per-slot deduplication.
func TestAnalyzeHarnessKPI_PostWindowExcludedBeforeDedup(t *testing.T) {
	since := mustRFC3339(t, "2026-10-01T00:00:00Z")
	until := mustRFC3339(t, "2026-10-02T00:00:00Z")
	inWin := mustRFC3339(t, "2026-10-01T12:00:00Z")
	afterWin := mustRFC3339(t, "2026-10-05T12:00:00Z")

	rows := []*BenchmarkResult{
		makeKPIRow("b1", "motoko-m", 1, inWin, false, eval_harness.ErrorCategoryLogic, nil),
		// Newer row outside Until that passed — must NOT overwrite the in-window failure!
		makeKPIRow("b1", "motoko-m", 1, afterWin, true, "", nil),
		makeKPIRow("b1", "pi-m", 1, inWin, true, "", nil),
		makeKPIRow("b1", "oc-m", 1, inWin, true, "", nil),
	}

	rep, err := AnalyzeHarnessKPI(rows, HarnessKPIConfig{
		MotokoModel:   "motoko-m",
		PiModel:       "pi-m",
		OpenCodeModel: "oc-m",
		Since:         since,
		Until:         until,
	})
	if err != nil {
		t.Fatalf("AnalyzeHarnessKPI: %v", err)
	}
	if got := rep.Harnesses[HarnessMotoko]; got.ValidRuns != 1 || got.Passed != 0 {
		t.Fatalf("motoko in-window summary = %+v, want ValidRuns=1 Passed=0 (post-Until row must not overwrite in-window row)", got)
	}
}

// TestAnalyzeHarnessKPI_CloudCeilingHeadroomWarning verifies the cloud-cohort
// ceiling warning (P9: e.g. deepseek-v4-flash / glm-5.3-flash at >=90% pass rate).
func TestAnalyzeHarnessKPI_CloudCeilingHeadroomWarning(t *testing.T) {
	ts := mustRFC3339(t, "2026-10-02T15:00:00Z")
	var rows []*BenchmarkResult
	for i := 0; i < 10; i++ {
		id := filepath.Base(strings.Repeat("b", 1)) + string(rune('a'+i))
		rows = append(rows,
			makeKPIRow(id, "motoko-or-glm-5-3-flash", 1, ts, true, "", nil),
			makeKPIRow(id, "pi-or-glm-5-3-flash", 1, ts, i < 9, eval_harness.ErrorCategoryLogic, nil),       // 9/10 = 90% -> at ceiling
			makeKPIRow(id, "opencode-or-glm-5-3-flash", 1, ts, i < 8, eval_harness.ErrorCategoryLogic, nil), // 8/10 = 80%
		)
	}

	rep, err := AnalyzeHarnessKPI(rows, HarnessKPIConfig{
		Label:         "cloud-glm-5.3-flash",
		MotokoModel:   "motoko-or-glm-5-3-flash",
		PiModel:       "pi-or-glm-5-3-flash",
		OpenCodeModel: "opencode-or-glm-5-3-flash",
	})
	if err != nil {
		t.Fatalf("AnalyzeHarnessKPI: %v", err)
	}
	if !rep.HeadroomWarning {
		t.Fatal("expected HeadroomWarning=true when control arm (pi) is at 90% ceiling")
	}
	if !rep.MotokoVsPi.Headroom.Warn {
		t.Error("expected MotokoVsPi.Headroom.Warn=true at 9/10 (90%)")
	}
	if len(rep.HeadroomMessages) == 0 {
		t.Error("expected non-empty HeadroomMessages")
	}

	formatted := FormatHarnessKPI(rep)
	for _, want := range []string{"cloud-glm-5.3-flash", "motoko-or-glm-5-3-flash", "pi-or-glm-5-3-flash", "opencode-or-glm-5-3-flash", "HEADROOM"} {
		if !strings.Contains(formatted, want) {
			t.Errorf("FormatHarnessKPI output missing %q:\n%s", want, formatted)
		}
	}
}

// TestAnalyzeHarnessKPI_ValidationFailsLoudly verifies NO SILENT FALLBACKS on
// missing or duplicate harness model IDs or inverted windows.
func TestAnalyzeHarnessKPI_ValidationFailsLoudly(t *testing.T) {
	t1 := mustRFC3339(t, "2026-10-02T00:00:00Z")
	t2 := mustRFC3339(t, "2026-10-01T00:00:00Z")

	cases := []struct {
		name string
		cfg  HarnessKPIConfig
	}{
		{"missing motoko", HarnessKPIConfig{PiModel: "pi", OpenCodeModel: "oc"}},
		{"missing pi", HarnessKPIConfig{MotokoModel: "mk", OpenCodeModel: "oc"}},
		{"missing opencode", HarnessKPIConfig{MotokoModel: "mk", PiModel: "pi"}},
		{"duplicate models", HarnessKPIConfig{MotokoModel: "same", PiModel: "same", OpenCodeModel: "oc"}},
		{"until before since", HarnessKPIConfig{MotokoModel: "mk", PiModel: "pi", OpenCodeModel: "oc", Since: t1, Until: t2}},
		{"ceiling > 1", HarnessKPIConfig{MotokoModel: "mk", PiModel: "pi", OpenCodeModel: "oc", HeadroomCeiling: 1.5}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := AnalyzeHarnessKPI(nil, tc.cfg); err == nil {
				t.Fatalf("expected validation error for %+v, got nil", tc.cfg)
			}
		})
	}
}

// TestLoadAndAnalyzeHarnessKPI_EndToEndFromDisk verifies loading raw banked JSON
// files (including invalid rows that LoadResults would normally drop silently)
// and attaching the resulting report to DashboardJSON.HeadlineKpis.
func TestLoadAndAnalyzeHarnessKPI_EndToEndFromDisk(t *testing.T) {
	dir := t.TempDir()
	agentDir := filepath.Join(dir, "v1.6.0", "agent")
	if err := os.MkdirAll(agentDir, 0o755); err != nil {
		t.Fatal(err)
	}

	ts := mustRFC3339(t, "2026-10-03T11:00:00Z")
	fixtures := []*eval_harness.RunMetrics{
		{
			ID: "adt_option", Lang: "ailang", Model: DefaultLocalMotokoModel,
			EvalMode: eval_harness.EvalModeAgent, Trial: 1, Timestamp: ts,
			CompileOk: true, RuntimeOk: true, StdoutOk: true, ErrorCategory: eval_harness.ErrorCategoryNone,
		},
		{
			ID: "adt_option", Lang: "ailang", Model: DefaultLocalPiModel,
			EvalMode: eval_harness.EvalModeAgent, Trial: 1, Timestamp: ts,
			CompileOk: false, RuntimeOk: false, StdoutOk: false, ErrorCategory: eval_harness.ErrorCategoryCompile,
		},
		{
			ID: "adt_option", Lang: "ailang", Model: DefaultLocalOpenCodeModel,
			EvalMode: eval_harness.EvalModeAgent, Trial: 1, Timestamp: ts,
			CompileOk: false, RuntimeOk: false, StdoutOk: false,
			ErrorCategory: eval_harness.ErrorCategoryAPI,
			Validity:      eval_harness.MarkInvalid(eval_harness.ReasonHarnessError),
		},
	}

	for i, m := range fixtures {
		raw, err := json.Marshal(m)
		if err != nil {
			t.Fatal(err)
		}
		p := filepath.Join(agentDir, filepath.Base(m.Model)+"_"+string(rune('0'+i))+".json")
		if err := os.WriteFile(p, raw, 0o644); err != nil {
			t.Fatal(err)
		}
	}

	rep, err := LoadAndAnalyzeHarnessKPI([]string{dir}, LocalQwen4HarnessKPIConfig(mustRFC3339(t, "2026-09-30T10:00:00Z")))
	if err != nil {
		t.Fatalf("LoadAndAnalyzeHarnessKPI: %v", err)
	}
	if rep.Harnesses[HarnessMotoko].Passed != 1 || rep.MotokoVsPi.OnlyOnPassed != 1 {
		t.Fatalf("unexpected KPI report: %+v", rep)
	}
	if len(rep.ExcludedDefects) != 1 || rep.ExcludedDefects[0].Harness != HarnessOpenCode || rep.ExcludedDefects[0].ErrorCategory != eval_harness.ErrorCategoryAPI {
		t.Fatalf("expected opencode api_error row in ExcludedDefects, got %+v", rep.ExcludedDefects)
	}

	dash := &DashboardJSON{Version: "v1.6.0"}
	if err := AttachMotokoHarnessKpi(dash, rep); err != nil {
		t.Fatalf("AttachMotokoHarnessKpi: %v", err)
	}
	if _, ok := dash.HeadlineKpis[HeadlineKpiMotokoHarnessComparison]; !ok {
		t.Fatalf("HeadlineKpis missing %q", HeadlineKpiMotokoHarnessComparison)
	}
}

func TestLoadAndAnalyzeHarnessKPIReportsSkippedFiles(t *testing.T) {
	dir := t.TempDir()
	write := func(name, data string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	cfg := LocalQwen4HarnessKPIConfig(time.Time{})
	write("broken.json", "{")
	write("missing-model.json", `{"id":"test","lang":"ailang"}`)
	write("summary.json", "{}")
	if _, err := LoadAndAnalyzeHarnessKPI([]string{dir}, cfg); err == nil {
		t.Fatal("expected an error when no files could be decoded")
	}

	row := makeKPIRow("test", cfg.MotokoModel, 1, time.Time{}, true, "", nil)
	data, err := json.Marshal(row.RunMetrics)
	if err != nil {
		t.Fatal(err)
	}
	write("valid.json", string(data))
	rep, err := LoadAndAnalyzeHarnessKPI([]string{dir}, cfg)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Harnesses[HarnessMotoko].Passed != 1 || len(rep.ExcludedDefects) != 0 {
		t.Fatalf("skipped files changed scoring or defect counts: %+v", rep)
	}
	dash := &DashboardJSON{}
	if err := AttachMotokoHarnessKpi(dash, rep); err != nil {
		t.Fatal(err)
	}
	data, err = json.Marshal(dash.HeadlineKpis[HeadlineKpiMotokoHarnessComparison])
	if err != nil {
		t.Fatal(err)
	}
	var snapshot struct {
		ParseErrors []string `json:"parse_errors"`
	}
	if err := json.Unmarshal(data, &snapshot); err != nil {
		t.Fatal(err)
	}
	if len(snapshot.ParseErrors) != 2 {
		t.Errorf("expected two dashboard diagnostics, got %v", snapshot.ParseErrors)
	}
	md := FormatHarnessKPI(rep)
	for _, name := range []string{"broken.json", "missing-model.json"} {
		if !strings.Contains(md, name) || !strings.Contains(strings.Join(snapshot.ParseErrors, "\n"), name) {
			t.Errorf("missing skipped file %q in Markdown or dashboard", name)
		}
	}
}

func TestAnalyzeHarnessKPI_PairsOnlyMatchingSeedsAndModes(t *testing.T) {
	cfg := LocalQwen4HarnessKPIConfig(time.Time{})
	cfg.IncludePairItems = true
	row := func(model string, seed int64, pass bool) *BenchmarkResult {
		r := makeKPIRow("sort", model, 1, time.Time{}, pass, "", nil)
		r.Seed = seed
		return r
	}
	standard := row(cfg.OpenCodeModel, 1, false)
	standard.EvalMode = eval_harness.EvalModeStandard
	rows := []*BenchmarkResult{
		row(cfg.MotokoModel, 1, true), row(cfg.MotokoModel, 2, false),
		row(cfg.PiModel, 2, true), row(cfg.PiModel, 1, false),
		standard, row(cfg.OpenCodeModel, 2, false),
	}
	rep, err := AnalyzeHarnessKPI(rows, cfg)
	if err != nil {
		t.Fatal(err)
	}
	pi := rep.MotokoVsPi
	if len(pi.Pairs) != 2 || pi.OnlyOnPassed != 1 || pi.OnlyOffPassed != 1 || pi.Unpaired != 0 {
		t.Errorf("want one win per seed in opposite directions, got %+v", pi)
	}
	oc := rep.MotokoVsOpenCode
	if len(oc.Pairs) != 1 || oc.OnlyOnPassed != 0 || oc.OnlyOffPassed != 0 || oc.Unpaired != 2 {
		t.Errorf("only seed 2 matches in agent mode, got %+v", oc)
	}
	if oc.OnTotal != 2 || oc.OffTotal != 2 {
		t.Errorf("unmatched runs must still count in arm totals, got %+v", oc)
	}
}

func TestFormatHarnessKPIMatchedDelta(t *testing.T) {
	cfg := LocalQwen4HarnessKPIConfig(time.Time{})
	rows := []*BenchmarkResult{
		makeKPIRow("win", cfg.MotokoModel, 1, time.Time{}, true, "", nil),
		makeKPIRow("win", cfg.PiModel, 1, time.Time{}, false, "timeout", nil),
		makeKPIRow("tie", cfg.MotokoModel, 1, time.Time{}, true, "", nil),
		makeKPIRow("tie", cfg.PiModel, 1, time.Time{}, true, "", nil),
		makeKPIRow("pi-only", cfg.PiModel, 1, time.Time{}, true, "", nil),
		makeKPIRow("oc-only", cfg.OpenCodeModel, 1, time.Time{}, false, "timeout", nil),
	}
	rep, err := AnalyzeHarnessKPI(rows, cfg)
	if err != nil {
		t.Fatal(err)
	}
	// The aggregate deltas include unmatched runs. Neither is the paired effect.
	md := FormatHarnessKPI(rep)
	for _, want := range []string{
		"| Matched delta (pp) |",
		"| motoko vs pi | 2 | 1 | 0 | 1 | +50.0 |",
		"| motoko vs opencode | 0 | 0 | 0 | 3 | — |",
	} {
		if !strings.Contains(md, want) {
			t.Errorf("missing %q in report:\n%s", want, md)
		}
	}
	if rep.MotokoVsOpenCode.DeltaPP != 100 {
		t.Errorf("aggregate delta changed to %v, want 100", rep.MotokoVsOpenCode.DeltaPP)
	}
}

func TestHarnessKPIHeadroomUsesMatchedControls(t *testing.T) {
	cfg := LocalQwen4HarnessKPIConfig(time.Time{})
	cfg.HeadroomCeiling = 0.5
	rows := []*BenchmarkResult{
		makeKPIRow("shared", cfg.MotokoModel, 1, time.Time{}, false, "timeout", nil),
		makeKPIRow("shared", cfg.PiModel, 1, time.Time{}, false, "timeout", nil),
		makeKPIRow("extra", cfg.PiModel, 1, time.Time{}, true, "", nil),
		makeKPIRow("other", cfg.OpenCodeModel, 1, time.Time{}, true, "", nil),
	}
	rep, err := AnalyzeHarnessKPI(rows, cfg)
	if err != nil {
		t.Fatal(err)
	}
	if rep.HeadroomWarning || rep.MotokoVsPi.Headroom.Rate != 0 {
		t.Errorf("unmatched successes affected headroom: %v", rep.HeadroomMessages)
	}
	if !strings.Contains(FormatHarnessKPI(rep), "| motoko vs opencode | 0 | 0 | 0 | 2 | — | unreportable (<10 discordant) | — |") {
		t.Error("expected unavailable headroom without matched controls")
	}

	cfg.HeadroomCeiling = 0.9
	rows = append(rows, makeKPIRow("other", cfg.MotokoModel, 1, time.Time{}, false, "timeout", nil),
		makeKPIRow("extra", cfg.OpenCodeModel, 1, time.Time{}, false, "timeout", nil))
	rep, err = AnalyzeHarnessKPI(rows, cfg)
	if err != nil {
		t.Fatal(err)
	}
	oc := rep.MotokoVsOpenCode
	if !rep.HeadroomWarning || !oc.Headroom.Warn || oc.Headroom.Rate != 1 || oc.OffPass != 1 || oc.OffTotal != 2 {
		t.Errorf("expected 1/1 matched and 1/2 overall, got %+v", oc)
	}
}

func TestHarnessKPIPooledHeadroomRequiresSharedSlots(t *testing.T) {
	cfg := LocalQwen4HarnessKPIConfig(time.Time{})
	cfg.HeadroomCeiling = 0.6
	rows := []*BenchmarkResult{
		makeKPIRow("shared", cfg.MotokoModel, 1, time.Time{}, true, "", nil),
		makeKPIRow("shared", cfg.PiModel, 1, time.Time{}, true, "", nil),
		makeKPIRow("shared", cfg.OpenCodeModel, 1, time.Time{}, true, "", nil),
		makeKPIRow("pi", cfg.MotokoModel, 1, time.Time{}, true, "", nil),
		makeKPIRow("pi", cfg.PiModel, 1, time.Time{}, false, "timeout", nil),
		makeKPIRow("oc", cfg.MotokoModel, 1, time.Time{}, true, "", nil),
		makeKPIRow("oc", cfg.OpenCodeModel, 1, time.Time{}, false, "timeout", nil),
	}
	rep, err := AnalyzeHarnessKPI(rows, cfg)
	if err != nil {
		t.Fatal(err)
	}
	if !rep.HeadroomWarning || !strings.Contains(strings.Join(rep.HeadroomMessages, "\n"), "3/3") {
		t.Errorf("expected pooled warning on the shared slot, got %v", rep.HeadroomMessages)
	}
	rows[2].Seed++
	rep, err = AnalyzeHarnessKPI(rows, cfg)
	if err != nil {
		t.Fatal(err)
	}
	if rep.HeadroomWarning {
		t.Errorf("no shared slot, got %v", rep.HeadroomMessages)
	}
}
