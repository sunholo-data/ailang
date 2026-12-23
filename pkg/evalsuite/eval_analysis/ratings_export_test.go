package eval_analysis

import (
	"testing"
	"time"

	"github.com/sunholo-data/ailang/pkg/evalsuite/eval_harness"
)

// TestRatingsForMode_ByLang constructs trials across two languages where one
// model is strong on AILANG but weak on Python (and vice versa), then asserts
// ratingsForMode returns a per-language "byLang" block with distinct per-language
// model ELOs — i.e. the fits are not blended across languages.
func TestRatingsForMode_ByLang(t *testing.T) {
	pass := func(id, lang, model string, ok bool) *BenchmarkResult {
		return &BenchmarkResult{RunMetrics: eval_harness.RunMetrics{ID: id, Lang: lang, Model: model, CompileOk: ok, RuntimeOk: ok, StdoutOk: ok}}
	}

	var results []*BenchmarkResult
	benches := []string{"b1", "b2", "b3"}
	// modelA: passes everything in AILANG, fails everything in Python.
	// modelB: fails everything in AILANG, passes everything in Python.
	for _, b := range benches {
		results = append(results,
			pass(b, "ailang", "modelA", true),
			pass(b, "ailang", "modelB", false),
			pass(b, "python", "modelA", false),
			pass(b, "python", "modelB", true),
		)
	}

	block := ratingsForMode(results, false)
	if block == nil {
		t.Fatal("ratingsForMode returned nil")
	}

	// Backward-compat: combined keys still present.
	for _, k := range []string{"models", "benchmarks", "saturation"} {
		if _, ok := block[k]; !ok {
			t.Errorf("combined block missing key %q", k)
		}
	}

	byLangAny, ok := block["byLang"]
	if !ok {
		t.Fatal("block missing byLang sub-map")
	}
	byLang, ok := byLangAny.(map[string]interface{})
	if !ok {
		t.Fatalf("byLang is %T, want map[string]interface{}", byLangAny)
	}

	elo := func(lang, model string) float64 {
		langBlockAny, ok := byLang[lang]
		if !ok {
			t.Fatalf("byLang missing language %q", lang)
		}
		langBlock := langBlockAny.(map[string]interface{})
		for _, m := range langBlock["models"].([]map[string]interface{}) {
			if m["id"].(string) == model {
				return m["elo"].(float64)
			}
		}
		t.Fatalf("model %q not found in byLang[%q]", model, lang)
		return 0
	}

	aAilang := elo("ailang", "modelA")
	aPython := elo("python", "modelA")
	bAilang := elo("ailang", "modelB")
	bPython := elo("python", "modelB")

	// modelA should dominate AILANG; modelB should dominate Python. If the fits
	// were blended, these per-language ELOs would collapse toward each other.
	if aAilang <= aPython {
		t.Errorf("modelA AILANG-ELO (%.1f) should exceed Python-ELO (%.1f)", aAilang, aPython)
	}
	if bPython <= bAilang {
		t.Errorf("modelB Python-ELO (%.1f) should exceed AILANG-ELO (%.1f)", bPython, bAilang)
	}
	// Cross-language: modelA strong on AILANG, modelB strong on Python.
	if aAilang <= bAilang {
		t.Errorf("modelA AILANG-ELO (%.1f) should exceed modelB AILANG-ELO (%.1f)", aAilang, bAilang)
	}
	if bPython <= aPython {
		t.Errorf("modelB Python-ELO (%.1f) should exceed modelA Python-ELO (%.1f)", bPython, aPython)
	}
}

// TestRatingsForMode_Coverage verifies per-model benchmark coverage + maxCoverage
// are surfaced so consumers can gate under-covered models out of the ranking
// (M-EVAL-VALIDITY-DISCIPLINE): an ELO over 1 benchmark must not rank next to one
// over 3.
func TestRatingsForMode_Coverage(t *testing.T) {
	mk := func(id, model string, ok bool) *BenchmarkResult {
		return &BenchmarkResult{RunMetrics: eval_harness.RunMetrics{ID: id, Lang: "ailang", Model: model, CompileOk: ok, RuntimeOk: ok, StdoutOk: ok}}
	}
	var results []*BenchmarkResult
	// full: runs b1,b2,b3 ; sparse: runs only b1
	for _, b := range []string{"b1", "b2", "b3"} {
		results = append(results, mk(b, "full", true))
	}
	results = append(results, mk("b1", "sparse", true))

	block := ratingsForMode(results, false)
	if got, ok := block["maxCoverage"].(int); !ok || got != 3 {
		t.Fatalf("maxCoverage = %v, want 3", block["maxCoverage"])
	}
	cov := map[string]int{}
	for _, m := range block["models"].([]map[string]interface{}) {
		cov[m["id"].(string)] = m["benchmarks"].(int)
	}
	if cov["full"] != 3 {
		t.Errorf("full coverage = %d, want 3", cov["full"])
	}
	if cov["sparse"] != 1 {
		t.Errorf("sparse coverage = %d, want 1", cov["sparse"])
	}
}

// TestRatingsForMode_AnchoredDropsDegenerateAndStampsLastRun: in the anchored
// fit an undefeated model has no finite rating and must not be published; every
// published row carries the date of its newest result (rolling publication).
func TestRatingsForMode_AnchoredDropsDegenerateAndStampsLastRun(t *testing.T) {
	day := func(d int) time.Time { return time.Date(2026, 9, d, 12, 0, 0, 0, time.UTC) }
	mk := func(id, model string, ok bool, ts time.Time) *BenchmarkResult {
		return &BenchmarkResult{RunMetrics: eval_harness.RunMetrics{ID: id, Lang: "ailang", Model: model,
			CompileOk: ok, RuntimeOk: ok, StdoutOk: ok, Timestamp: ts,
			AilangVersion: "v0.52." + string(rune('0'+ts.Day()))}}
	}
	var results []*BenchmarkResult
	for i, b := range []string{"fizzbuzz", "gcd_lcm", "csv_to_json_converter"} {
		results = append(results,
			mk(b, "mixed", i != 2, day(1+i)),
			mk(b, "undefeated", true, day(1)))
	}

	block := ratingsForMode(results, true)
	rows := map[string]map[string]interface{}{}
	for _, m := range block["models"].([]map[string]interface{}) {
		rows[m["id"].(string)] = m
	}
	if _, ok := rows["undefeated"]; ok {
		t.Errorf("undefeated model published in the anchored fit: %v", rows["undefeated"])
	}
	m, ok := rows["mixed"]
	if !ok {
		t.Fatal("mixed model missing")
	}
	if m["lastRun"] != "2026-09-03" {
		t.Errorf("lastRun = %v, want 2026-09-03 (newest result)", m["lastRun"])
	}
	if m["lastVersion"] != "v0.52.3" {
		t.Errorf("lastVersion = %v, want v0.52.3 (version of the newest result)", m["lastVersion"])
	}
}

// TestRatingsForMode_CoreGate: each row reports how many core-tier benchmarks it
// ran and the block reports the core total, so the site ranks only full-core models.
func TestRatingsForMode_CoreGate(t *testing.T) {
	coreOnce.Do(func() {}) // pin the set below instead of reading ./benchmarks
	saved := coreSet
	coreSet = map[string]bool{"c1": true, "c2": true}
	defer func() { coreSet = saved }()

	mk := func(id, model string, ok bool) *BenchmarkResult {
		return &BenchmarkResult{RunMetrics: eval_harness.RunMetrics{ID: id, Lang: "ailang", Model: model, CompileOk: ok, RuntimeOk: ok, StdoutOk: ok}}
	}
	results := []*BenchmarkResult{
		mk("c1", "full", true), mk("c2", "full", false), mk("x", "full", true),
		mk("c1", "partial", true), mk("x", "partial", false),
	}
	block := ratingsForMode(results, false)
	if block["coreTotal"] != 2 {
		t.Fatalf("coreTotal = %v, want 2", block["coreTotal"])
	}
	core := map[string]interface{}{}
	for _, m := range block["models"].([]map[string]interface{}) {
		core[m["id"].(string)] = m["core"]
	}
	if core["full"] != 2 || core["partial"] != 1 {
		t.Errorf("core coverage = %v, want full=2 partial=1", core)
	}
}
