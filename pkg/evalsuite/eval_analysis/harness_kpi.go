package eval_analysis

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/sunholo-data/ailang/pkg/evalsuite/eval_harness"
)

// Canonical harness identifiers in the cross-harness KPI (Motoko Mission Row 23).
const (
	HarnessMotoko   = "motoko"
	HarnessPi       = "pi"
	HarnessOpenCode = "opencode"
)

// Default local GPU-rotation model IDs on the Studio rig (Qwen4 35B-A3B cohort).
// Matches tools/rig-value-report.sh and tools/rig-friction-digest.sh.
const (
	DefaultLocalMotokoModel   = "motoko-local-qwen4-35b-a3b-microrag"
	DefaultLocalPiModel       = "pi-qwen4-35b-a3b"
	DefaultLocalOpenCodeModel = "opencode-qwen4-35b-a3b"
)

// HarnessKPIConfig configures one 3-way cross-harness paired KPI evaluation
// (motoko vs pi vs opencode on the same underlying model, benchmark set, and
// time window).
type HarnessKPIConfig struct {
	Label            string    `json:"label,omitempty"`
	MotokoModel      string    `json:"motoko_model"`
	PiModel          string    `json:"pi_model"`
	OpenCodeModel    string    `json:"opencode_model"`
	Lang             string    `json:"lang,omitempty"`
	Since            time.Time `json:"since,omitempty"`
	Until            time.Time `json:"until,omitempty"`
	HeadroomCeiling  float64   `json:"headroom_ceiling,omitempty"`
	IncludePairItems bool      `json:"include_pair_items,omitempty"`
}

// LocalQwen4HarnessKPIConfig returns the standard local GPU-rotation KPI
// configuration starting at `since` (e.g. 2026-09-30T10:00:00Z after the P8
// ollama-rig provider fix).
func LocalQwen4HarnessKPIConfig(since time.Time) HarnessKPIConfig {
	return HarnessKPIConfig{
		Label:         "local-qwen4",
		MotokoModel:   DefaultLocalMotokoModel,
		PiModel:       DefaultLocalPiModel,
		OpenCodeModel: DefaultLocalOpenCodeModel,
		Lang:          "ailang",
		Since:         since,
	}
}

// Validate checks that every harness model is explicitly named and distinct,
// and that the time window and ceiling are well-formed (NO SILENT FALLBACKS).
func (c HarnessKPIConfig) Validate() error {
	mk := strings.TrimSpace(c.MotokoModel)
	pi := strings.TrimSpace(c.PiModel)
	oc := strings.TrimSpace(c.OpenCodeModel)
	switch {
	case mk == "":
		return fmt.Errorf("motoko model is required")
	case pi == "":
		return fmt.Errorf("pi model is required")
	case oc == "":
		return fmt.Errorf("opencode model is required")
	case mk == pi || mk == oc || pi == oc:
		return fmt.Errorf("motoko (%q), pi (%q), and opencode (%q) model IDs must be distinct", mk, pi, oc)
	}
	if !c.Since.IsZero() && !c.Until.IsZero() && c.Until.Before(c.Since) {
		return fmt.Errorf("until (%s) precedes since (%s)", c.Until.Format(time.RFC3339), c.Since.Format(time.RFC3339))
	}
	if c.HeadroomCeiling > 1.0 {
		return fmt.Errorf("headroom ceiling %.2f exceeds 1.0", c.HeadroomCeiling)
	}
	return nil
}

// HarnessKPIDefect records one row excluded BEFORE pass-rate or paired
// computation because it reflects a harness/provider/measurement defect rather
// than model capability. Listed explicitly so shrinking the sample is never
// silent (Motoko Mission Clause 3 & Row 23).
type HarnessKPIDefect struct {
	Harness       string    `json:"harness"`
	Model         string    `json:"model"`
	BenchmarkID   string    `json:"benchmark_id"`
	Lang          string    `json:"lang"`
	Trial         int       `json:"trial"`
	Timestamp     time.Time `json:"timestamp,omitempty"`
	ErrorCategory string    `json:"error_category"`
	InvalidReason string    `json:"invalid_reason,omitempty"`
	Detail        string    `json:"detail,omitempty"`
}

// HarnessArmSummary aggregates valid capability measurements for one harness.
type HarnessArmSummary struct {
	Harness         string         `json:"harness"`
	Model           string         `json:"model"`
	ValidRuns       int            `json:"valid_runs"`
	Passed          int            `json:"passed"`
	PassRate        float64        `json:"pass_rate"`
	ExcludedDefects int            `json:"excluded_defects"`
	Duplicates      int            `json:"duplicates_collapsed,omitempty"`
	FailureCounts   map[string]int `json:"failure_counts,omitempty"`
}

// HarnessKPIReport is the complete cross-harness paired KPI reading for one
// cohort (local GPU rotation or cloud model).
type HarnessKPIReport struct {
	// ParseErrors covers all input files, before model and window filtering.
	// Undecodable files cannot be attributed to a harness.
	ParseErrors []string `json:"parse_errors,omitempty"`

	Label                    string                       `json:"label,omitempty"`
	Lang                     string                       `json:"lang"`
	Since                    *time.Time                   `json:"since,omitempty"`
	Until                    *time.Time                   `json:"until,omitempty"`
	OutOfWindowExcluded      int                          `json:"out_of_window_excluded,omitempty"`
	MissingTimestampExcluded int                          `json:"missing_timestamp_excluded,omitempty"`
	SharedBenchmarks         int                          `json:"shared_benchmarks"`
	Harnesses                map[string]HarnessArmSummary `json:"harnesses"`
	MotokoVsPi               *PairedResult                `json:"motoko_vs_pi"`
	MotokoVsOpenCode         *PairedResult                `json:"motoko_vs_opencode"`
	ExcludedDefects          []HarnessKPIDefect           `json:"excluded_defects"`
	ExcludedByCategory       map[string]int               `json:"excluded_by_category,omitempty"`
	HeadroomWarning          bool                         `json:"headroom_warning"`
	HeadroomMessages         []string                     `json:"headroom_messages,omitempty"`
}

// IsHarnessDefectRow reports whether r must be excluded as a harness,
// provider-config, rig-gateway, wire-drift, or unknown-cause (`api_error`)
// defect before computing cross-harness KPIs, returning its non-empty
// error_category label.
//
// Identifiable model/budget outcomes (compile_error, runtime_error,
// logic_error, verify_error, timeout, step_exhausted, cost_killed,
// thrash_aborted, non_agentic, refused, policy_violation, ...) with
// IsValid()==true are capability measurements and stay IN the KPI.
func IsHarnessDefectRow(r *BenchmarkResult) (bool, string) {
	if r == nil {
		return false, ""
	}
	cat := strings.TrimSpace(r.ErrorCategory)
	isDefect := !r.IsValid() ||
		ShouldExcludeFromCapability(cat) ||
		cat == eval_harness.ErrorCategoryWireDrift
	if !isDefect {
		return false, ""
	}
	if cat == "" {
		cat = "unspecified"
	}
	return true, cat
}

func canonicalTrial(trial int) int {
	if trial < 1 {
		return 1
	}
	return trial
}

func canonicalMode(mode string) string {
	if mode == eval_harness.EvalModeAgent {
		return eval_harness.EvalModeAgent
	}
	return eval_harness.EvalModeStandard
}

// LoadAndAnalyzeHarnessKPI loads all raw result JSONs from dirs WITHOUT
// pre-filtering invalid rows or collapsing cross-window duplicates first, then
// runs AnalyzeHarnessKPI so window bounds and explicit defect accounting see
// every banked file truthfully.
func LoadAndAnalyzeHarnessKPI(dirs []string, cfg HarnessKPIConfig) (*HarnessKPIReport, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	rows, stats, err := eval_harness.LoadRows(dirs, eval_harness.LoadOptions{
		IncludeInvalid: true,
		KeepDuplicates: true,
	})
	if err != nil {
		return nil, err
	}
	if stats.Files == 0 {
		return nil, fmt.Errorf("no JSON result files found in %v", dirs)
	}
	if len(stats.ParseErrors) > 0 && stats.Loaded == 0 {
		return nil, fmt.Errorf("failed to decode any result files: %v", stats.ParseErrors)
	}
	results := make([]*BenchmarkResult, 0, len(rows))
	for i := range rows {
		results = append(results, annotate(rows[i]))
	}
	rep, err := AnalyzeHarnessKPI(results, cfg)
	if err != nil {
		return nil, err
	}
	rep.ParseErrors = stats.ParseErrors
	return rep, nil
}

// AnalyzeHarnessKPI computes the 3-way paired cross-harness KPI (motoko vs pi
// vs opencode) over rawRows.
func AnalyzeHarnessKPI(rawRows []*BenchmarkResult, cfg HarnessKPIConfig) (*HarnessKPIReport, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	lang := strings.TrimSpace(cfg.Lang)
	if lang == "" {
		lang = "ailang"
	}
	ceiling := cfg.HeadroomCeiling
	if ceiling <= 0 {
		ceiling = DefaultHeadroomCeiling
	}

	mkModel := strings.TrimSpace(cfg.MotokoModel)
	piModel := strings.TrimSpace(cfg.PiModel)
	ocModel := strings.TrimSpace(cfg.OpenCodeModel)

	modelToHarness := map[string]string{
		mkModel: HarnessMotoko,
		piModel: HarnessPi,
		ocModel: HarnessOpenCode,
	}
	harnessToModel := map[string]string{
		HarnessMotoko:   mkModel,
		HarnessPi:       piModel,
		HarnessOpenCode: ocModel,
	}

	rep := &HarnessKPIReport{
		Label:              cfg.Label,
		Lang:               lang,
		Harnesses:          make(map[string]HarnessArmSummary, 3),
		ExcludedDefects:    []HarnessKPIDefect{},
		ExcludedByCategory: map[string]int{},
	}
	if !cfg.Since.IsZero() {
		s := cfg.Since.UTC()
		rep.Since = &s
	}
	if !cfg.Until.IsZero() {
		u := cfg.Until.UTC()
		rep.Until = &u
	}

	windowActive := !cfg.Since.IsZero() || !cfg.Until.IsZero()
	excludedPerHarness := map[string]int{}
	candidatesByHarness := map[string][]*BenchmarkResult{
		HarnessMotoko:   {},
		HarnessPi:       {},
		HarnessOpenCode: {},
	}

	for _, r := range rawRows {
		if r == nil {
			continue
		}
		harness, ok := modelToHarness[r.Model]
		if !ok {
			continue
		}
		if lang != "*" && r.Lang != lang {
			continue
		}

		// Step 1: enforce time window BEFORE slot deduplication so post-Until or
		// pre-Since rows can never shadow an in-window measurement.
		if windowActive {
			if r.Timestamp.IsZero() {
				rep.MissingTimestampExcluded++
				continue
			}
			if !cfg.Since.IsZero() && r.Timestamp.Before(cfg.Since) {
				rep.OutOfWindowExcluded++
				continue
			}
			if !cfg.Until.IsZero() && r.Timestamp.After(cfg.Until) {
				rep.OutOfWindowExcluded++
				continue
			}
		}

		// Step 2: exclude harness/provider/unknown-cause defects FIRST and list
		// every single one explicitly.
		if isDefect, cat := IsHarnessDefectRow(r); isDefect {
			detail := ""
			if r.Validity != nil {
				detail = r.Validity.Detail
			}
			rep.ExcludedDefects = append(rep.ExcludedDefects, HarnessKPIDefect{
				Harness:       harness,
				Model:         r.Model,
				BenchmarkID:   r.ID,
				Lang:          r.Lang,
				Trial:         canonicalTrial(r.Trial),
				Timestamp:     r.Timestamp,
				ErrorCategory: cat,
				InvalidReason: r.InvalidReason(),
				Detail:        detail,
			})
			rep.ExcludedByCategory[cat]++
			excludedPerHarness[harness]++
			continue
		}

		// Shallow-copy with canonicalized Trial (0 -> 1, per RunMetrics.Trial
		// contract) so legacy/single-trial rows pair cleanly with explicit
		// trial=1 rows.
		cp := *r
		cp.Trial = canonicalTrial(r.Trial)
		candidatesByHarness[harness] = append(candidatesByHarness[harness], &cp)
	}

	sort.SliceStable(rep.ExcludedDefects, func(i, j int) bool {
		a, b := rep.ExcludedDefects[i], rep.ExcludedDefects[j]
		if !a.Timestamp.Equal(b.Timestamp) {
			return a.Timestamp.Before(b.Timestamp)
		}
		if a.Harness != b.Harness {
			return a.Harness < b.Harness
		}
		if a.BenchmarkID != b.BenchmarkID {
			return a.BenchmarkID < b.BenchmarkID
		}
		if a.Trial != b.Trial {
			return a.Trial < b.Trial
		}
		return a.ErrorCategory < b.ErrorCategory
	})
	if len(rep.ExcludedByCategory) == 0 {
		rep.ExcludedByCategory = nil
	}

	// Step 3: deduplicate surviving valid measurements within the window per
	// (model, id, lang, seed, mode, trial) newest-first, then sort by
	// (id, lang, trial, seed, mode) for deterministic pair output.
	type slotKey struct {
		ID   string
		Lang string
		Seed int64
		Mode string
		Tr   int
	}
	slot := func(r *BenchmarkResult) slotKey {
		return slotKey{ID: r.ID, Lang: r.Lang, Seed: r.Seed, Mode: canonicalMode(r.EvalMode), Tr: r.Trial}
	}
	validByHarness := map[string][]*BenchmarkResult{}
	benchSets := map[string]map[string]bool{}
	// After deduplication each harness contributes at most once per slot.
	type slotTotals struct {
		runs, passes int
		motokoPassed bool
	}
	pooled := make(map[slotKey]slotTotals)

	for _, harness := range []string{HarnessMotoko, HarnessPi, HarnessOpenCode} {
		cands := candidatesByHarness[harness]
		sort.SliceStable(cands, func(i, j int) bool {
			if !cands[i].Timestamp.Equal(cands[j].Timestamp) {
				return cands[i].Timestamp.After(cands[j].Timestamp)
			}
			if cands[i].ID != cands[j].ID {
				return cands[i].ID < cands[j].ID
			}
			return cands[i].Trial < cands[j].Trial
		})

		seen := make(map[slotKey]bool, len(cands))
		deduped := make([]*BenchmarkResult, 0, len(cands))
		dups := 0
		for _, r := range cands {
			sk := slot(r)
			if seen[sk] {
				dups++
				continue
			}
			seen[sk] = true
			deduped = append(deduped, r)
		}

		sort.SliceStable(deduped, func(i, j int) bool {
			if deduped[i].ID != deduped[j].ID {
				return deduped[i].ID < deduped[j].ID
			}
			if deduped[i].Lang != deduped[j].Lang {
				return deduped[i].Lang < deduped[j].Lang
			}
			if deduped[i].Trial != deduped[j].Trial {
				return deduped[i].Trial < deduped[j].Trial
			}
			if deduped[i].Seed != deduped[j].Seed {
				return deduped[i].Seed < deduped[j].Seed
			}
			return canonicalMode(deduped[i].EvalMode) < canonicalMode(deduped[j].EvalMode)
		})
		validByHarness[harness] = deduped

		passed := 0
		failures := map[string]int{}
		bset := map[string]bool{}
		for _, r := range deduped {
			bset[r.ID] = true
			k := slot(r)
			totals := pooled[k]
			totals.runs++
			if r.Passed() {
				totals.passes++
				if harness == HarnessMotoko {
					totals.motokoPassed = true
				}
				passed++
			} else {
				cat := r.ErrorCategory
				if cat == "" || cat == eval_harness.ErrorCategoryNone {
					cat = eval_harness.CategorizeError(r.CompileOk, r.RuntimeOk, r.StdoutOk)
				}
				failures[cat]++
			}
			pooled[k] = totals
		}
		benchSets[harness] = bset

		rate := 0.0
		if len(deduped) > 0 {
			rate = float64(passed) / float64(len(deduped))
		}
		if len(failures) == 0 {
			failures = nil
		}
		rep.Harnesses[harness] = HarnessArmSummary{
			Harness:         harness,
			Model:           harnessToModel[harness],
			ValidRuns:       len(deduped),
			Passed:          passed,
			PassRate:        rate,
			ExcludedDefects: excludedPerHarness[harness],
			Duplicates:      dups,
			FailureCounts:   failures,
		}
	}

	// Count distinct benchmarks present with >=1 valid trial on all 3 harnesses.
	for id := range benchSets[HarnessMotoko] {
		if benchSets[HarnessPi][id] && benchSets[HarnessOpenCode][id] {
			rep.SharedBenchmarks++
		}
	}

	// Step 4: match each Motoko run to the same trial, seed and mode on each peer.
	rep.MotokoVsPi = pairArmsBy(validByHarness[HarnessMotoko], validByHarness[HarnessPi], slot)
	rep.MotokoVsPi.Headroom = matchedControlHeadroom(rep.MotokoVsPi.Pairs, ceiling)

	rep.MotokoVsOpenCode = pairArmsBy(validByHarness[HarnessMotoko], validByHarness[HarnessOpenCode], slot)
	rep.MotokoVsOpenCode.Headroom = matchedControlHeadroom(rep.MotokoVsOpenCode.Pairs, ceiling)

	if rep.MotokoVsPi.Headroom.Warn {
		rep.HeadroomWarning = true
		rep.HeadroomMessages = append(rep.HeadroomMessages, fmt.Sprintf("pi control (%s): %s", piModel, rep.MotokoVsPi.Headroom.Message))
	}
	if rep.MotokoVsOpenCode.Headroom.Warn {
		rep.HeadroomWarning = true
		rep.HeadroomMessages = append(rep.HeadroomMessages, fmt.Sprintf("opencode control (%s): %s", ocModel, rep.MotokoVsOpenCode.Headroom.Message))
	}
	// A pooled ceiling requires comparable observations on all three harnesses.
	if !rep.HeadroomWarning {
		var shared, mkPass, totalPass int
		for _, totals := range pooled {
			if totals.runs != 3 {
				continue
			}
			shared++
			totalPass += totals.passes
			if totals.motokoPassed {
				mkPass++
			}
		}
		totalValid := 3 * shared
		mkHeadroom := CheckHeadroom(mkPass, shared, ceiling)
		pooledHeadroom := CheckHeadroom(totalPass, totalValid, ceiling)
		if mkHeadroom.Warn && pooledHeadroom.Warn {
			rep.HeadroomWarning = true
			rep.HeadroomMessages = append(rep.HeadroomMessages, fmt.Sprintf("pooled cohort (%d/%d): %s", totalPass, totalValid, pooledHeadroom.Message))
		}
	}

	if !cfg.IncludePairItems {
		rep.MotokoVsPi.Pairs = nil
		rep.MotokoVsOpenCode.Pairs = nil
	}
	return rep, nil
}

func matchedControlHeadroom(pairs []Pair, ceiling float64) Headroom {
	passed := 0
	for _, pair := range pairs {
		if pair.OffPass {
			passed++
		}
	}
	return CheckHeadroom(passed, len(pairs), ceiling)
}

// FormatHarnessKPI renders a HarnessKPIReport as deterministic Markdown for CLI
// inspection and mission-dashboard recording.
func FormatHarnessKPI(rep *HarnessKPIReport) string {
	if rep == nil {
		return ""
	}
	var b strings.Builder
	title := "## Cross-Harness Paired KPI"
	if rep.Label != "" {
		title += " — " + rep.Label
	}
	b.WriteString(title + "\n\n")

	winParts := []string{fmt.Sprintf("lang=`%s`", rep.Lang)}
	if rep.Since != nil {
		winParts = append(winParts, fmt.Sprintf("since=`%s`", rep.Since.Format(time.RFC3339)))
	}
	if rep.Until != nil {
		winParts = append(winParts, fmt.Sprintf("until=`%s`", rep.Until.Format(time.RFC3339)))
	}
	winParts = append(winParts, fmt.Sprintf("shared_3way_benchmarks=%d", rep.SharedBenchmarks))
	if rep.OutOfWindowExcluded > 0 {
		winParts = append(winParts, fmt.Sprintf("out_of_window_excluded=%d", rep.OutOfWindowExcluded))
	}
	if rep.MissingTimestampExcluded > 0 {
		winParts = append(winParts, fmt.Sprintf("missing_timestamp_excluded=%d", rep.MissingTimestampExcluded))
	}
	b.WriteString("Scope: " + strings.Join(winParts, " · ") + "\n\n")

	if len(rep.ParseErrors) > 0 {
		fmt.Fprintf(&b, "### Skipped input files (%d)\n\n", len(rep.ParseErrors))
		b.WriteString("These files could not be loaded before model and time filtering.\n\n")
		for _, diagnostic := range rep.ParseErrors {
			b.WriteString("    " + strings.ReplaceAll(diagnostic, "\n", "\n    ") + "\n")
		}
		b.WriteString("\n")
	}

	if rep.HeadroomWarning {
		b.WriteString("### HEADROOM WARNING\n\n")
		for _, msg := range rep.HeadroomMessages {
			b.WriteString("- " + msg + "\n")
		}
		b.WriteString("\n")
	}

	b.WriteString("### Per-harness pass rate (defects excluded first)\n\n")
	b.WriteString("| Harness | Model | Passed / Valid | Pass Rate | Excluded Defects | Failures (capability/budget) |\n")
	b.WriteString("|---|---|---|---|---|---|\n")
	for _, h := range []string{HarnessMotoko, HarnessPi, HarnessOpenCode} {
		s := rep.Harnesses[h]
		rateStr := "—"
		if s.ValidRuns > 0 {
			rateStr = fmt.Sprintf("%.1f%%", 100*s.PassRate)
		}
		b.WriteString(fmt.Sprintf("| %s | `%s` | %d/%d | %s | %d | %s |\n",
			h, s.Model, s.Passed, s.ValidRuns, rateStr, s.ExcludedDefects, formatCategoryCounts(s.FailureCounts)))
	}
	b.WriteString("\n")

	b.WriteString("### Paired comparisons (McNemar / discordant pairs)\n\n")
	b.WriteString("| Pair | Matched | Motoko-only (`b`) | Peer-only (`c`) | Unpaired | Matched delta (pp) | McNemar | Control Headroom |\n")
	b.WriteString("|---|---|---|---|---|---|---|---|")
	b.WriteString("\n")
	writePairedRow(&b, "motoko vs pi", rep.MotokoVsPi)
	writePairedRow(&b, "motoko vs opencode", rep.MotokoVsOpenCode)
	b.WriteString("\n")

	b.WriteString(fmt.Sprintf("### Excluded harness defects (%d)\n\n", len(rep.ExcludedDefects)))
	if len(rep.ExcludedDefects) == 0 {
		b.WriteString("None.\n")
	} else {
		b.WriteString("| Harness | Model | Benchmark | Trial | `error_category` | `invalid_reason` | Timestamp |\n")
		b.WriteString("|---|---|---|---|---|---|---|\n")
		for _, d := range rep.ExcludedDefects {
			ts := "—"
			if !d.Timestamp.IsZero() {
				ts = d.Timestamp.UTC().Format(time.RFC3339)
			}
			reason := d.InvalidReason
			if reason == "" {
				reason = "—"
			}
			b.WriteString(fmt.Sprintf("| %s | `%s` | `%s` | %d | `%s` | `%s` | %s |\n",
				d.Harness, d.Model, d.BenchmarkID, d.Trial, d.ErrorCategory, reason, ts))
		}
	}
	return b.String()
}

func writePairedRow(b *strings.Builder, label string, p *PairedResult) {
	if p == nil {
		return
	}
	matched := p.OnTotal + p.OffTotal - p.Unpaired
	matched /= 2
	// DeltaPP includes unmatched runs. Among matched runs, concordant
	// outcomes cancel in the numerator but still count in the denominator.
	delta := "—"
	if matched > 0 {
		delta = fmt.Sprintf("%+.1f", 100*float64(p.OnlyOnPassed-p.OnlyOffPassed)/float64(matched))
	}
	mcnemarStr := "unreportable (<10 discordant)"
	if p.McNemar.Reportable {
		mcnemarStr = fmt.Sprintf("p=%.4f (%s)", p.McNemar.PValue, p.McNemar.Method)
	}
	hrStr := "ok"
	if matched == 0 {
		hrStr = "—"
	} else if p.Headroom.Warn {
		hrStr = fmt.Sprintf("WARN (%.1f%% >= %.0f%%)", 100*p.Headroom.Rate, 100*p.Headroom.Ceiling)
	}
	b.WriteString(fmt.Sprintf("| %s | %d | %d | %d | %d | %s | %s | %s |\n",
		label, matched, p.OnlyOnPassed, p.OnlyOffPassed, p.Unpaired, delta, mcnemarStr, hrStr))
}

func formatCategoryCounts(m map[string]int) string {
	if len(m) == 0 {
		return "—"
	}
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, fmt.Sprintf("%s=%d", k, m[k]))
	}
	return strings.Join(parts, ", ")
}
