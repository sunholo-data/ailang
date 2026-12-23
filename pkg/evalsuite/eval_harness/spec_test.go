package eval_harness

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadSpec(t *testing.T) {
	// Create temporary YAML file
	tmpDir := t.TempDir()
	specPath := filepath.Join(tmpDir, "test.yml")

	content := `id: test
description: "Test benchmark"
languages: ["python", "ailang"]
entrypoint: "main"
caps: ["IO"]
difficulty: "easy"
expected_gain: "low"
prompt: "Write a program in <LANG>"
expected_stdout: "Hello"
`

	if err := os.WriteFile(specPath, []byte(content), 0644); err != nil {
		t.Fatalf("Failed to write test file: %v", err)
	}

	// Load spec
	spec, err := LoadSpec(specPath)
	if err != nil {
		t.Fatalf("LoadSpec failed: %v", err)
	}

	// Verify fields
	if spec.ID != "test" {
		t.Errorf("Expected ID 'test', got '%s'", spec.ID)
	}

	if len(spec.Languages) != 2 {
		t.Errorf("Expected 2 languages, got %d", len(spec.Languages))
	}

	if spec.Prompt != "Write a program in <LANG>" {
		t.Errorf("Unexpected prompt: %s", spec.Prompt)
	}
}

func TestLoadSpec_MissingRequired(t *testing.T) {
	tmpDir := t.TempDir()
	specPath := filepath.Join(tmpDir, "invalid.yml")

	// Missing 'id' field
	content := `description: "Test"
languages: ["python"]
prompt: "Test"
`

	if err := os.WriteFile(specPath, []byte(content), 0644); err != nil {
		t.Fatalf("Failed to write test file: %v", err)
	}

	_, err := LoadSpec(specPath)
	if err == nil {
		t.Error("Expected error for missing required field, got nil")
	}
}

// TestRequiresAgentWorkspace pins the mode-compatibility predicate
// (M-EVAL-STANDARD-MODE-INPUT-FILES-GAP): a benchmark requires an agent
// workspace iff it sets grade_entrypoint. Covered via direct struct literals
// AND the real specs — the two benchmarks that carry grade_entrypoint
// (markdown_reimplement, docx_reimplement) must keep reporting true (that is
// what keeps them out of standard mode), and a real benchmark without one must
// stay standard-mode eligible.
func TestRequiresAgentWorkspace(t *testing.T) {
	if (&BenchmarkSpec{}).RequiresAgentWorkspace() {
		t.Error("empty spec: RequiresAgentWorkspace() = true, want false")
	}
	if (&BenchmarkSpec{SolutionFiles: []string{"docparse/services/parser.ail"}}).RequiresAgentWorkspace() {
		t.Error("solution_files without grade_entrypoint: RequiresAgentWorkspace() = true, want false")
	}
	if !(&BenchmarkSpec{GradeEntrypoint: "main.ail"}).RequiresAgentWorkspace() {
		t.Error("grade_entrypoint set: RequiresAgentWorkspace() = false, want true")
	}

	for _, id := range []string{"markdown_reimplement", "docx_reimplement"} {
		specPath := filepath.Join("..", "..", "..", "benchmarks", id+".yml")
		if _, err := os.Stat(specPath); err != nil {
			t.Skipf("%s not present (%v); skipping real-spec cases", specPath, err)
		}
		spec, err := LoadSpec(specPath)
		if err != nil {
			t.Fatalf("%s: LoadSpec failed: %v", id, err)
		}
		if spec.GradeEntrypoint == "" {
			t.Fatalf("%s: fixture drift — expected grade_entrypoint to be set", id)
		}
		if !spec.RequiresAgentWorkspace() {
			t.Errorf("%s: RequiresAgentWorkspace() = false, want true (grade_entrypoint implies agent-mode-only)", id)
		}
	}

	noGradePath := filepath.Join("..", "..", "..", "benchmarks", "fizzbuzz.yml")
	if _, err := os.Stat(noGradePath); err != nil {
		t.Skipf("fizzbuzz.yml not present (%v); skipping real-spec negative case", err)
	}
	noGrade, err := LoadSpec(noGradePath)
	if err != nil {
		t.Fatalf("fizzbuzz: LoadSpec failed: %v", err)
	}
	if noGrade.RequiresAgentWorkspace() {
		t.Errorf("fizzbuzz: RequiresAgentWorkspace() = true, want false (no grade_entrypoint)")
	}
}

func TestSupportsLanguage(t *testing.T) {
	spec := &BenchmarkSpec{
		ID:        "test",
		Languages: []string{"python", "ailang"},
		Prompt:    "test",
	}

	tests := []struct {
		lang     string
		expected bool
	}{
		{"python", true},
		{"ailang", true},
		{"javascript", false},
		{"", false},
	}

	for _, tt := range tests {
		result := spec.SupportsLanguage(tt.lang)
		if result != tt.expected {
			t.Errorf("SupportsLanguage(%s) = %v, want %v", tt.lang, result, tt.expected)
		}
	}
}

func TestPromptForLanguage(t *testing.T) {
	spec := &BenchmarkSpec{
		ID:     "test",
		Prompt: "Write code in <LANG> that prints hello",
	}

	// Test Python - should use guidelines as base + task appended
	pythonResult := spec.PromptForLanguage("python")

	// Python result should contain the default guidelines
	if !containsSubstring(pythonResult, "expert Python programmer") {
		t.Errorf("PromptForLanguage(python) should contain Python guidelines, got: %s", pythonResult[:min(100, len(pythonResult))])
	}

	// Python result should contain the task with <LANG> replaced
	if !containsSubstring(pythonResult, "## Task") {
		t.Errorf("PromptForLanguage(python) should contain '## Task' section")
	}
	if !containsSubstring(pythonResult, "prints hello") {
		t.Errorf("PromptForLanguage(python) should contain task description 'prints hello'")
	}
	if !containsSubstring(pythonResult, "Python 3") {
		t.Errorf("PromptForLanguage(python) should replace <LANG> with 'Python 3'")
	}

	// Test AILANG - should always include teaching prompt with task appended
	ailangResult := spec.PromptForLanguage("ailang")

	// For AILANG, the result should:
	// 1. Start with the teaching prompt (contains "AILANG v0.6")
	// 2. Have the task description appended after "## Task"
	if len(ailangResult) < 100 {
		t.Errorf("PromptForLanguage(ailang) result too short, expected teaching prompt + task")
	}

	// Check that teaching prompt is included (starts with # AILANG)
	if ailangResult[:9] != "# AILANG " {
		t.Errorf("PromptForLanguage(ailang) should start with teaching prompt header, got: %s", ailangResult[:50])
	}

	// Check that task description is appended
	if !containsSubstring(ailangResult, "## Task") {
		t.Errorf("PromptForLanguage(ailang) should contain '## Task' section")
	}
	if !containsSubstring(ailangResult, "prints hello") {
		t.Errorf("PromptForLanguage(ailang) should contain task description 'prints hello'")
	}
}

// containsSubstring checks if s contains substr
func containsSubstring(s, substr string) bool {
	return findSubstring(s, substr) != -1
}

// ─── Tier + Tags: parsing, validation, defaults ────────────────────────────

func TestLoadSpec_TierAndTags_Valid(t *testing.T) {
	tmpDir := t.TempDir()
	specPath := filepath.Join(tmpDir, "t.yml")

	content := `id: test
description: "Test"
languages: ["python", "ailang"]
prompt: "x"
tier: smoke
tags: [adt_pattern_match, recursion]
`
	if err := os.WriteFile(specPath, []byte(content), 0644); err != nil {
		t.Fatalf("write: %v", err)
	}

	spec, err := LoadSpec(specPath)
	if err != nil {
		t.Fatalf("LoadSpec: %v", err)
	}
	if spec.Tier != "smoke" {
		t.Errorf("Tier = %q, want %q", spec.Tier, "smoke")
	}
	if len(spec.Tags) != 2 || spec.Tags[0] != "adt_pattern_match" {
		t.Errorf("Tags = %v, want [adt_pattern_match recursion]", spec.Tags)
	}
}

func TestLoadSpec_MissingTier_DefaultsToCore(t *testing.T) {
	tmpDir := t.TempDir()
	specPath := filepath.Join(tmpDir, "t.yml")

	content := `id: test
description: "Test"
languages: ["python"]
prompt: "x"
tags: [algorithmic]
`
	if err := os.WriteFile(specPath, []byte(content), 0644); err != nil {
		t.Fatalf("write: %v", err)
	}

	spec, err := LoadSpec(specPath)
	if err != nil {
		t.Fatalf("LoadSpec: %v", err)
	}
	if spec.Tier != "core" {
		t.Errorf("Tier = %q, want default %q", spec.Tier, "core")
	}
}

func TestLoadSpec_InvalidTier_Rejected(t *testing.T) {
	tmpDir := t.TempDir()
	specPath := filepath.Join(tmpDir, "t.yml")

	content := `id: test
description: "Test"
languages: ["python"]
prompt: "x"
tier: bogus
tags: [algorithmic]
`
	if err := os.WriteFile(specPath, []byte(content), 0644); err != nil {
		t.Fatalf("write: %v", err)
	}

	_, err := LoadSpec(specPath)
	if err == nil {
		t.Fatal("expected error for invalid tier 'bogus', got nil")
	}
	if !containsSubstring(err.Error(), "tier") {
		t.Errorf("error should mention 'tier', got: %v", err)
	}
}

func TestLoadSpec_TooManyTags_Rejected(t *testing.T) {
	tmpDir := t.TempDir()
	specPath := filepath.Join(tmpDir, "t.yml")

	content := `id: test
description: "Test"
languages: ["python"]
prompt: "x"
tier: core
tags: [a, b, c, d]
`
	if err := os.WriteFile(specPath, []byte(content), 0644); err != nil {
		t.Fatalf("write: %v", err)
	}

	_, err := LoadSpec(specPath)
	if err == nil {
		t.Fatal("expected error for 4 tags, got nil")
	}
	if !containsSubstring(err.Error(), "tags") {
		t.Errorf("error should mention 'tags', got: %v", err)
	}
}

func TestValidTiers_EnumMembers(t *testing.T) {
	// Every tier in ValidTiers should be accepted; unknown should be rejected.
	// "frontier" added M-EVAL-FRONTIER-TIER (v0.29.0), sits above stretch.
	// "experimental" reserved for diagnostic probes — see spec.go ValidTiers comment.
	want := map[string]bool{"smoke": true, "core": true, "stretch": true, "frontier": true, "long-frontier": true, "vision": true, "experimental": true}
	if len(ValidTiers) != len(want) {
		t.Errorf("ValidTiers has %d entries, want %d", len(ValidTiers), len(want))
	}
	for _, tier := range ValidTiers {
		if !want[tier] {
			t.Errorf("ValidTiers contains unexpected %q", tier)
		}
	}
}

func TestValidTagTaxonomy_HasTwelveTags(t *testing.T) {
	// Per m-eval-category-analysis.md §Component 1: 12-tag taxonomy
	if len(ValidTagTaxonomy) != 12 {
		t.Errorf("ValidTagTaxonomy has %d tags, want 12 per design doc", len(ValidTagTaxonomy))
	}
	// Spot-check a few expected tags
	expected := []string{"adt_pattern_match", "recursion", "effects_io", "contracts"}
	for _, tag := range expected {
		found := false
		for _, t := range ValidTagTaxonomy {
			if t == tag {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("ValidTagTaxonomy missing expected tag %q", tag)
		}
	}
}

// TestAllBenchmarksHaveTierAndTags loads every YAML under benchmarks/ and asserts
// each one parses cleanly with a valid tier and between 1 and 3 tags from the taxonomy.
// This is the M2 CI gate for the Eval Suite Prep sprint.
func TestAllBenchmarksHaveTierAndTags(t *testing.T) {
	matches, err := filepath.Glob("../../../benchmarks/*.yml")
	if err != nil {
		t.Fatalf("glob: %v", err)
	}
	if len(matches) == 0 {
		t.Skip("no benchmark YAMLs found at ../../benchmarks/*.yml")
	}

	tierCounts := map[string]int{}
	benchCount := 0
	for _, path := range matches {
		base := filepath.Base(path)
		// Skip non-spec meta-files (suite-change log, etc.). See
		// isBenchmarkMetaFile in cmd/ailang/eval_helpers.go for the
		// canonical list — keep them in sync.
		if base == "events.yml" {
			continue
		}
		benchCount++
		spec, err := LoadSpec(path)
		if err != nil {
			t.Errorf("%s: LoadSpec failed: %v", base, err)
			continue
		}
		if spec.Tier == "" {
			t.Errorf("%s: tier is empty (should default to %q)", base, "core")
		}
		if len(spec.Tags) == 0 {
			t.Errorf("%s: no tags (every benchmark must have 1-3 tags from taxonomy)", base)
		}
		// Tag count cap: standard tiers are 1-3 canonical taxonomy tags;
		// experimental probes are permitted up to 5 (see spec.go LoadSpec).
		maxTags := 3
		if spec.Tier == "experimental" {
			maxTags = 5
		}
		if len(spec.Tags) > maxTags {
			t.Errorf("%s: %d tags (max %d for tier %q)", base, len(spec.Tags), maxTags, spec.Tier)
		}
		tierCounts[spec.Tier]++
	}

	// Sanity check: tier distribution drift check. The check exists to flag
	// distribution changes for conscious review, not to forbid them — when a
	// shift is intentional, re-center here (as M-THREE-CAMPS did when it added
	// 14 gap benchmarks).
	//
	// Re-centered 2026-07-11 (M-EVAL-FRONTIER-TIER, v0.29.0): the `frontier`
	// tier value landed and the 8 frontier-class benchmarks authored 2026-07-08
	// (ssa_constant_fold, bytecode_vm_trace, lfu_cache_trace, parse_prec_climb,
	// effect_txn_rollback, glob_match_spec, dep_resolver_backtrack,
	// stream_lcg_topk) were re-tiered stretch -> frontier. stretch 30 -> 22,
	// frontier 0 -> 8.
	// Same sprint (M5 saturation demotion): 7 saturated core benchmarks
	// (audit_chain_replay, effect_composition, float_eq, graph_bfs, merge_sort,
	// pattern_matching_complex, shadowing_heavy_contract) that pass 100% on ALL
	// four std/agent x AILANG/Python dims in the banked v0.25.0 baseline were
	// demoted core -> stretch. core 26 -> 19, stretch 22 -> 29. (symbolic_diff
	// was also saturated but is a STRETCH benchmark; kept-for-coverage, no move.)
	// Prior re-center 2026-07-09: wave-3 self-reference (+2: quine,
	// emit_exact_bytes_varied), wave-4 conjunction (+1: gauntlet_10) and
	// wave-5 language-delta (+1: legal_obligation_engine) benchmarks;
	// stretch 26 -> 30.
	// Prior re-center 2026-07-08 (second pass): +4 constrained-construction /
	// insight-forced benchmarks (emit_exact_bytes, digitless_constants,
	// commonmark_emphasis, binary_strings_1e18) after the sonnet probe showed
	// the first 8 sat at the top of stretch; stretch 22 → 26.
	// Earlier same day: 8 frontier-class benchmarks added to stretch
	// (M-EVAL-FRONTIER-TIER authoring phase — see design doc), moving stretch
	// 14 → 22 (now re-tiered to frontier, above).
	// Prior re-center 2026-06-06: 6 benchmarks promoted into smoke (the
	// local-ollama nightly set), moving smoke 17 → 23 and core 31 → 26.
	// Re-centered 2026-08-04 (v0.32.0 curation cycle, commit f574c4b58): 4
	// promoted stretch -> core (float_eq, effect_composition, merge_sort,
	// contract_leap_year) and 8 demoted frontier -> stretch (bytecode_vm_trace,
	// dep_resolver_backtrack, effect_txn_rollback, emit_exact_bytes,
	// glob_match_spec, lfu_cache_trace, parse_prec_climb, stream_lcg_topk —
	// all 3 flagships now pass them in standard mode, so they no longer satisfy
	// frontier's defining property). core 19 -> 23, stretch 21 -> 25,
	// frontier 16 -> 8. Pure redistribution: core+stretch+frontier stays 56.
	// Centers now 23/23/25/8/9 ("experimental" diagnostic probes are excluded —
	// they measure language gaps, not score capability, so their growth is
	// independent of the smoke/core/stretch/frontier/vision budget). Tolerance
	// ±3 kept so future drift still trips this check.
	// Re-centered 2026-10-06 (long-frontier tier): quine, gauntlet_10,
	// legal_obligation_engine (frontier) and commonmark_emphasis (stretch) moved
	// to long-frontier — 38-83% of their local agent runs hit the 1h timeout.
	// stretch 25 -> 24, frontier 8 -> 5, long-frontier 0 -> 4.
	// 2026-10-28 (M-EVAL-HIDDEN-TESTS): +2 stretch (cp_60166, cp_60159, graded by
	// hidden tests) and +2 experimental (cp_60164, cp_60153). Same day, +2 more
	// stretch (cp_60149, cp_60197): re-centered stretch 24 -> 28.
	if smoke := tierCounts["smoke"]; smoke < 20 || smoke > 26 {
		t.Errorf("smoke count = %d, want 23±3", smoke)
	}
	if core := tierCounts["core"]; core < 20 || core > 26 {
		t.Errorf("core count = %d, want 23±3", core)
	}
	if stretch := tierCounts["stretch"]; stretch < 25 || stretch > 31 {
		t.Errorf("stretch count = %d, want 28±3", stretch)
	}
	if frontier := tierCounts["frontier"]; frontier < 2 || frontier > 8 {
		t.Errorf("frontier count = %d, want 5±3", frontier)
	}
	if lf := tierCounts["long-frontier"]; lf < 1 || lf > 7 {
		t.Errorf("long-frontier count = %d, want 4±3", lf)
	}
	if vision := tierCounts["vision"]; vision < 6 || vision > 12 {
		t.Errorf("vision count = %d, want 9±3", vision)
	}
	t.Logf("Tier distribution: smoke=%d core=%d stretch=%d frontier=%d long-frontier=%d vision=%d experimental=%d (total %d)",
		tierCounts["smoke"], tierCounts["core"], tierCounts["stretch"], tierCounts["frontier"],
		tierCounts["long-frontier"], tierCounts["vision"], tierCounts["experimental"], benchCount)
}
