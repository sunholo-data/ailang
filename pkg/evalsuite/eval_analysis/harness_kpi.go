package eval_analysis

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/sunholo-data/ailang/pkg/evalsuite/eval_harness"
	"github.com/sunholo-data/ailang/pkg/modelreg"
)

// CanonicalKPIHarnesses is the fixed three-way harness cohort for the Motoko
// mission headline KPI (design_docs/motoko-mission.md, row 23): motoko compared
// head-to-head against pi and opencode on the same model, benchmarks, and time
// window.
var CanonicalKPIHarnesses = []string{"motoko", "pi", "opencode"}

// HarnessKPIOptions configures a three-harness paired KPI reading.
type HarnessKPIOptions struct {
	// Dirs lists one or more eval result directories to scan (e.g. a shared
	// rotation dir or separate per-harness suite dirs).
	Dirs []string
	// Models optionally pins the exact model key for each harness
	// ("motoko", "pi", "opencode"). When a key is omitted, ComputeHarnessKPI
	// auto-discovers the model in the window and refuses if zero or multiple
	// distinct models exist for that harness.
	Models map[string]string
	// Since and Until bound row timestamps inclusively. When either bound is
	// set, rows with a zero timestamp are excluded because they cannot be
	// proven to belong to the requested window (e.g. post-2026-09-30T10:00Z).
	Since *time.Time
	Until *time.Time
	// Lang filters rows to a single language (defaults to "ailang"; pass "all"
	// to include all languages).
	Lang string
	// WithPairs retains the per-benchmark Pairs arrays on MotokoVsPi and
	// MotokoVsOpencode.
	WithPairs bool
	// AllowCrossModel overrides the same-ModelFamily safety check when an
	// operator deliberately compares distinct model families.
	AllowCrossModel bool
}

// HarnessKPIWindow summarizes the cohort and time bounds of a KPI reading.
type HarnessKPIWindow struct {
	Since         *time.Time `json:"since,omitempty"`
	Until         *time.Time `json:"until,omitempty"`
	ObservedStart *time.Time `json:"observed_start,omitempty"`
	ObservedEnd   *time.Time `json:"observed_end,omitempty"`
	Lang          string     `json:"lang"`
	ModelFamily   string     `json:"model_family,omitempty"`
}

// HarnessArmSummary reports one harness's valid pass rate, defect count, and
// ELO strength net of benchmark difficulty.
type HarnessArmSummary struct {
	Harness            string   `json:"harness"`
	Model              string   `json:"model"`
	ModelFamily        string   `json:"model_family,omitempty"`
	ValidRuns          int      `json:"valid_runs"`
	PassedRuns         int      `json:"passed_runs"`
	PassRate           float64  `json:"pass_rate"`
	ExcludedDefects    int      `json:"excluded_defects"`
	DistinctBenchmarks int      `json:"distinct_benchmarks"`
	ELO                *float64 `json:"elo,omitempty"`
	ProvisionalELO     bool     `json:"provisional_elo,omitempty"`
}

// HarnessPairs holds the paired motoko-vs-pi and motoko-vs-opencode outcomes.
type HarnessPairs struct {
	MotokoVsPi       *PairedResult `json:"motoko_vs_pi"`
	MotokoVsOpencode *PairedResult `json:"motoko_vs_opencode"`
}

// HarnessDefectRow records one excluded harness/infrastructure failure so
// defects are visible and auditable rather than silently dropped.
type HarnessDefectRow struct {
	Harness         string    `json:"harness"`
	Model           string    `json:"model"`
	ID              string    `json:"id"`
	Lang            string    `json:"lang"`
	Trial           int       `json:"trial"`
	Timestamp       time.Time `json:"timestamp"`
	ErrorCategory   string    `json:"error_category"`
	ValidityReason  string    `json:"validity_reason,omitempty"`
	ExclusionSource string    `json:"exclusion_source"`
	Detail          string    `json:"detail,omitempty"`
}

// ExcludedDefectReport summarizes all harness defects removed prior to pairing.
type ExcludedDefectReport struct {
	Total           int                `json:"total"`
	ByHarness       map[string]int     `json:"by_harness"`
	ByErrorCategory map[string]int     `json:"by_error_category"`
	Rows            []HarnessDefectRow `json:"rows"`
}

// HarnessBenchmarkELO reports the fitted difficulty of one benchmark across the
// valid three-harness trials in the window.
type HarnessBenchmarkELO struct {
	Benchmark     string  `json:"benchmark"`
	DifficultyELO float64 `json:"difficulty_elo"`
	Passed        int     `json:"passed"`
	Total         int     `json:"total"`
	PassRate      float64 `json:"pass_rate"`
}

// HarnessELO summarizes the chess-style ELO fit separating harness strength
// from benchmark difficulty.
type HarnessELO struct {
	MaxBenchmarkCoverage int                   `json:"max_benchmark_coverage"`
	Benchmarks           []HarnessBenchmarkELO `json:"benchmarks"`
}

// HarnessKPIHeadroom aggregates ceiling warnings across the three arms.
type HarnessKPIHeadroom struct {
	Warn          bool     `json:"warn"`
	Ceiling       float64  `json:"ceiling"`
	SaturatedArms []string `json:"saturated_arms,omitempty"`
	Message       string   `json:"message,omitempty"`
}

// HarnessKPIResult is the complete Motoko headline KPI reading (row 23).
type HarnessKPIResult struct {
	Window    HarnessKPIWindow     `json:"window"`
	Harnesses []HarnessArmSummary  `json:"harnesses"`
	Pairs     HarnessPairs         `json:"pairs"`
	Headroom  HarnessKPIHeadroom   `json:"headroom"`
	ELO       HarnessELO           `json:"elo"`
	Excluded  ExcludedDefectReport `json:"excluded_defects"`
}

// IsHarnessDefectRow reports whether a banked row is a harness, provider, or
// measurement-contract defect that must be excluded before KPI pairing.
//
// Real model/budget outcomes (timeout, step_exhausted, cost_killed,
// compile_error, runtime_error, logic_error, thrash_aborted, non_agentic,
// refused) remain valid measurements unless explicitly quarantined via Validity.
func IsHarnessDefectRow(m eval_harness.RunMetrics) (bool, string) {
	if !m.IsValid() {
		return true, "validity"
	}
	if ShouldExcludeFromCapability(m.ErrorCategory) || m.ErrorCategory == eval_harness.ErrorCategoryWireDrift {
		return true, "error_category"
	}
	return false, ""
}

// ResolveRowHarness determines which harness ("motoko", "pi", "opencode", ...)
// produced a row, trusting historical per-row Executor first, then models.yml,
// then canonical model-name prefixes.
func ResolveRowHarness(m eval_harness.RunMetrics) string {
	if m.Executor != "" {
		if m.Executor == "motoko_agent" {
			return "motoko"
		}
		return m.Executor
	}
	if cfg := modelreg.GlobalModelsConfig; cfg != nil {
		if cli, err := cfg.GetAgentCLI(m.Model); err == nil && cli != "" {
			return cli
		}
	}
	for _, h := range []string{"motoko", "opencode", "pi", "claude", "codex"} {
		if strings.HasPrefix(m.Model, h+"-") || m.Model == h {
			return h
		}
	}
	return ""
}

func resolveModelFamily(model string, rows []eval_harness.RunMetrics) string {
	for _, r := range rows {
		if r.Model == model && r.ModelFamily != "" {
			return r.ModelFamily
		}
	}
	if cfg := modelreg.GlobalModelsConfig; cfg != nil {
		if mc, ok := cfg.Models[model]; ok && mc.ModelFamily != "" {
			return mc.ModelFamily
		}
	}
	return ""
}

func defectDetail(m eval_harness.RunMetrics) string {
	if m.Validity != nil && strings.TrimSpace(m.Validity.Detail) != "" {
		return strings.TrimSpace(m.Validity.Detail)
	}
	lines := strings.Split(strings.TrimSpace(m.Stderr), "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		line := strings.TrimSpace(lines[i])
		if line == "" {
			continue
		}
		if len(line) > 300 {
			return line[:300] + "…"
		}
		return line
	}
	return ""
}

// ComputeHarnessKPI loads banked rows across opts.Dirs, filters to the stated
// time window and language, resolves the single model per harness (motoko, pi,
// opencode), excludes and lists every harness defect with its error_category,
// pairs motoko against pi and opencode via PairArms, checks headroom, and fits
// ELO harness strength net of benchmark difficulty via FitFromTrials.
func ComputeHarnessKPI(opts HarnessKPIOptions) (*HarnessKPIResult, error) {
	if len(opts.Dirs) == 0 {
		return nil, fmt.Errorf("no result directories provided")
	}
	if opts.Since != nil && opts.Until != nil && opts.Since.After(*opts.Until) {
		return nil, fmt.Errorf("invalid window: --since (%s) is after --until (%s)",
			opts.Since.UTC().Format(time.RFC3339), opts.Until.UTC().Format(time.RFC3339))
	}

	langFilter := strings.TrimSpace(opts.Lang)
	if langFilter == "" {
		langFilter = "ailang"
	}

	// Load raw rows WITHOUT dedup or validity filtering first: time-window
	// filtering must happen BEFORE slot dedup so a post-Until re-run never
	// evicts an in-window row, and defects followed by retries are still listed.
	rawRows, stats, err := eval_harness.LoadRows(opts.Dirs, eval_harness.LoadOptions{
		IncludeInvalid: true,
		KeepDuplicates: true,
	})
	if err != nil {
		return nil, err
	}
	if stats.Files == 0 {
		return nil, fmt.Errorf("no JSON result files found in %v", opts.Dirs)
	}

	windowBounded := opts.Since != nil || opts.Until != nil
	windowRows := make([]eval_harness.RunMetrics, 0, len(rawRows))
	for _, r := range rawRows {
		if langFilter != "all" && r.Lang != langFilter {
			continue
		}
		if windowBounded && r.Timestamp.IsZero() {
			continue
		}
		if opts.Since != nil && r.Timestamp.Before(*opts.Since) {
			continue
		}
		if opts.Until != nil && r.Timestamp.After(*opts.Until) {
			continue
		}
		windowRows = append(windowRows, r)
	}
	if len(windowRows) == 0 {
		return nil, fmt.Errorf("no rows matched window (lang=%s) in %v", langFilter, opts.Dirs)
	}

	// Resolve exactly one model per canonical harness ("motoko", "pi", "opencode").
	selectedModel := make(map[string]string, len(CanonicalKPIHarnesses))
	seenByHarness := make(map[string]map[string]bool, len(CanonicalKPIHarnesses))
	for _, h := range CanonicalKPIHarnesses {
		seenByHarness[h] = map[string]bool{}
	}
	for _, r := range windowRows {
		h := ResolveRowHarness(r)
		if _, ok := seenByHarness[h]; ok {
			seenByHarness[h][r.Model] = true
		}
	}
	for _, h := range CanonicalKPIHarnesses {
		if explicit := strings.TrimSpace(opts.Models[h]); explicit != "" {
			selectedModel[h] = explicit
			continue
		}
		models := make([]string, 0, len(seenByHarness[h]))
		for m := range seenByHarness[h] {
			models = append(models, m)
		}
		sort.Strings(models)
		switch len(models) {
		case 0:
			return nil, fmt.Errorf("no rows found for harness %q in window; pass --%s <model> or check the directory/window", h, h)
		case 1:
			selectedModel[h] = models[0]
		default:
			return nil, fmt.Errorf("multiple models found for harness %q in window (%s); pass --%s <model> so distinct arms are never pooled",
				h, strings.Join(models, ", "), h)
		}
	}

	// Enforce same underlying model family unless explicitly overridden.
	familyByHarness := make(map[string]string, len(CanonicalKPIHarnesses))
	var sharedFamily, sharedOwner string
	for _, h := range CanonicalKPIHarnesses {
		fam := resolveModelFamily(selectedModel[h], windowRows)
		familyByHarness[h] = fam
		if fam == "" {
			continue
		}
		if sharedFamily == "" {
			sharedFamily = fam
			sharedOwner = h
			continue
		}
		if fam != sharedFamily && !opts.AllowCrossModel {
			return nil, fmt.Errorf("model_family mismatch across harnesses: %s (%s) has %q while %s (%s) has %q; pass --allow-cross-model only when deliberately comparing different models",
				sharedOwner, selectedModel[sharedOwner], sharedFamily, h, selectedModel[h], fam)
		}
	}

	targetHarnessOfModel := make(map[string]string, len(CanonicalKPIHarnesses))
	for _, h := range CanonicalKPIHarnesses {
		targetHarnessOfModel[selectedModel[h]] = h
	}

	// Partition into excluded harness defects FIRST (listed in full) and
	// candidate valid measurements, tracking observed timestamps across the cohort.
	excluded := ExcludedDefectReport{
		ByHarness:       map[string]int{},
		ByErrorCategory: map[string]int{},
		Rows:            []HarnessDefectRow{},
	}
	validCandidates := make([]eval_harness.RunMetrics, 0, len(windowRows))
	var obsStart, obsEnd *time.Time

	for _, r := range windowRows {
		h, ok := targetHarnessOfModel[r.Model]
		if !ok {
			continue
		}
		// Guard against a caller passing e.g. --pi motoko-foo where the row's
		// own recorded harness contradicts the slot.
		if rowH := ResolveRowHarness(r); rowH != "" && rowH != h {
			return nil, fmt.Errorf("model %q was passed for harness %q but its rows report harness %q", r.Model, h, rowH)
		}
		if !r.Timestamp.IsZero() {
			ts := r.Timestamp.UTC()
			if obsStart == nil || ts.Before(*obsStart) {
				tCopy := ts
				obsStart = &tCopy
			}
			if obsEnd == nil || ts.After(*obsEnd) {
				tCopy := ts
				obsEnd = &tCopy
			}
		}

		if isDefect, source := IsHarnessDefectRow(r); isDefect {
			cat := r.ErrorCategory
			if cat == "" {
				cat = "unknown"
			}
			excluded.Total++
			excluded.ByHarness[h]++
			excluded.ByErrorCategory[cat]++
			excluded.Rows = append(excluded.Rows, HarnessDefectRow{
				Harness:         h,
				Model:           r.Model,
				ID:              r.ID,
				Lang:            r.Lang,
				Trial:           r.Trial,
				Timestamp:       r.Timestamp,
				ErrorCategory:   cat,
				ValidityReason:  r.InvalidReason(),
				ExclusionSource: source,
				Detail:          defectDetail(r),
			})
			continue
		}
		validCandidates = append(validCandidates, r)
	}

	sort.SliceStable(excluded.Rows, func(i, j int) bool {
		a, b := excluded.Rows[i], excluded.Rows[j]
		if a.Harness != b.Harness {
			return a.Harness < b.Harness
		}
		if a.ID != b.ID {
			return a.ID < b.ID
		}
		if a.Trial != b.Trial {
			return a.Trial < b.Trial
		}
		return a.Timestamp.Before(b.Timestamp)
	})

	// Newest-wins dedup per (Model, ID, Lang, Seed, Mode, Trial) over the
	// in-window valid rows (matching eval_harness.LoadRowFiles).
	sort.SliceStable(validCandidates, func(i, j int) bool {
		if !validCandidates[i].Timestamp.Equal(validCandidates[j].Timestamp) {
			return validCandidates[i].Timestamp.After(validCandidates[j].Timestamp)
		}
		return validCandidates[i].ID < validCandidates[j].ID
	})
	type dedupSlot struct {
		Model, ID, Lang string
		Seed            int64
		Mode            string
		Trial           int
	}
	seenSlots := make(map[dedupSlot]struct{}, len(validCandidates))
	armRows := map[string][]*BenchmarkResult{
		"motoko":   {},
		"pi":       {},
		"opencode": {},
	}
	for _, r := range validCandidates {
		mode := eval_harness.EvalModeStandard
		if r.EvalMode == eval_harness.EvalModeAgent {
			mode = eval_harness.EvalModeAgent
		}
		k := dedupSlot{r.Model, r.ID, r.Lang, r.Seed, mode, r.Trial}
		if _, dup := seenSlots[k]; dup {
			continue
		}
		seenSlots[k] = struct{}{}
		h := targetHarnessOfModel[r.Model]
		armRows[h] = append(armRows[h], annotate(r))
	}

	// Deterministic order within each arm before pairing and ELO fitting.
	for _, h := range CanonicalKPIHarnesses {
		rows := armRows[h]
		sort.SliceStable(rows, func(i, j int) bool {
			if rows[i].ID != rows[j].ID {
				return rows[i].ID < rows[j].ID
			}
			if rows[i].Lang != rows[j].Lang {
				return rows[i].Lang < rows[j].Lang
			}
			return rows[i].Trial < rows[j].Trial
		})
	}

	// Paired comparisons: motoko (ON) vs pi (OFF) and motoko (ON) vs opencode (OFF).
	motokoVsPi := PairArms(armRows["motoko"], armRows["pi"])
	motokoVsOpencode := PairArms(armRows["motoko"], armRows["opencode"])
	if !opts.WithPairs {
		motokoVsPi.Pairs = nil
		motokoVsOpencode.Pairs = nil
	}

	// Fit ELO harness strength net of benchmark difficulty across all valid trials.
	var trials []eval_harness.Trial
	benchStats := map[string]*struct{ pass, total int }{}
	distinctBenchByH := map[string]map[string]bool{
		"motoko":   {},
		"pi":       {},
		"opencode": {},
	}
	for _, h := range CanonicalKPIHarnesses {
		for _, r := range armRows[h] {
			benchKey := r.ID
			if langFilter == "all" {
				benchKey = r.ID + ":" + r.Lang
			}
			passed := r.Passed()
			trials = append(trials, eval_harness.Trial{
				Model: h,
				Bench: benchKey,
				Pass:  passed,
			})
			distinctBenchByH[h][benchKey] = true
			bs := benchStats[benchKey]
			if bs == nil {
				bs = &struct{ pass, total int }{}
				benchStats[benchKey] = bs
			}
			bs.total++
			if passed {
				bs.pass++
			}
		}
	}

	var harnessELO, benchELO map[string]float64
	if len(trials) > 0 {
		harnessELO, benchELO = eval_harness.FitFromTrials(trials)
	}

	maxCov := 0
	for _, h := range CanonicalKPIHarnesses {
		if n := len(distinctBenchByH[h]); n > maxCov {
			maxCov = n
		}
	}
	covFloor := int(math.Ceil(eval_harness.DefaultCoverageThreshold * float64(maxCov)))

	summaries := make([]HarnessArmSummary, 0, len(CanonicalKPIHarnesses))
	var saturated []string
	for _, h := range CanonicalKPIHarnesses {
		rows := armRows[h]
		passed := 0
		for _, r := range rows {
			if r.Passed() {
				passed++
			}
		}
		var rate float64
		if len(rows) > 0 {
			rate = float64(passed) / float64(len(rows))
		}
		var eloPtr *float64
		provisional := false
		if len(rows) > 0 {
			if v, ok := harnessELO[h]; ok {
				rounded := math.Round(v*10) / 10
				eloPtr = &rounded
			}
			if maxCov > 0 && len(distinctBenchByH[h]) < covFloor {
				provisional = true
			}
		}
		if hr := CheckHeadroom(passed, len(rows), DefaultHeadroomCeiling); hr.Warn {
			saturated = append(saturated, fmt.Sprintf("%s %.1f%% (%d/%d)", h, 100*rate, passed, len(rows)))
		}
		summaries = append(summaries, HarnessArmSummary{
			Harness:            h,
			Model:              selectedModel[h],
			ModelFamily:        familyByHarness[h],
			ValidRuns:          len(rows),
			PassedRuns:         passed,
			PassRate:           rate,
			ExcludedDefects:    excluded.ByHarness[h],
			DistinctBenchmarks: len(distinctBenchByH[h]),
			ELO:                eloPtr,
			ProvisionalELO:     provisional,
		})
	}

	benchRows := make([]HarnessBenchmarkELO, 0, len(benchStats))
	for b, st := range benchStats {
		var rate float64
		if st.total > 0 {
			rate = float64(st.pass) / float64(st.total)
		}
		benchRows = append(benchRows, HarnessBenchmarkELO{
			Benchmark:     b,
			DifficultyELO: math.Round(benchELO[b]*10) / 10,
			Passed:        st.pass,
			Total:         st.total,
			PassRate:      rate,
		})
	}
	sort.Slice(benchRows, func(i, j int) bool {
		if benchRows[i].DifficultyELO != benchRows[j].DifficultyELO {
			return benchRows[i].DifficultyELO > benchRows[j].DifficultyELO
		}
		return benchRows[i].Benchmark < benchRows[j].Benchmark
	})

	headroom := HarnessKPIHeadroom{Ceiling: DefaultHeadroomCeiling}
	if len(saturated) > 0 {
		headroom.Warn = true
		headroom.SaturatedArms = saturated
		headroom.Message = fmt.Sprintf(
			"arm(s) at or above the %.0f%% ceiling (%s): too little headroom to separate harnesses cleanly — measure on a benchmark set or model with real failures (see motoko-mission.md P9 / row 24).",
			100*DefaultHeadroomCeiling, strings.Join(saturated, ", "))
	}

	return &HarnessKPIResult{
		Window: HarnessKPIWindow{
			Since:         opts.Since,
			Until:         opts.Until,
			ObservedStart: obsStart,
			ObservedEnd:   obsEnd,
			Lang:          langFilter,
			ModelFamily:   sharedFamily,
		},
		Harnesses: summaries,
		Pairs: HarnessPairs{
			MotokoVsPi:       motokoVsPi,
			MotokoVsOpencode: motokoVsOpencode,
		},
		Headroom: headroom,
		ELO: HarnessELO{
			MaxBenchmarkCoverage: maxCov,
			Benchmarks:           benchRows,
		},
		Excluded: excluded,
	}, nil
}

// FormatHarnessKPIMarkdown renders a human-readable Markdown summary of a
// three-harness KPI reading for mission logs, bookkeeping issues, and reviews.
func FormatHarnessKPIMarkdown(res *HarnessKPIResult) string {
	if res == nil {
		return ""
	}
	var b strings.Builder
	b.WriteString("## Motoko Harness KPI — motoko vs pi vs opencode\n\n")

	fmt.Fprintf(&b, "- **Language**: `%s`", res.Window.Lang)
	if res.Window.ModelFamily != "" {
		fmt.Fprintf(&b, " · **Model family**: `%s`", res.Window.ModelFamily)
	}
	if res.Window.Since != nil {
		fmt.Fprintf(&b, " · **Since**: `%s`", res.Window.Since.UTC().Format(time.RFC3339))
	}
	if res.Window.Until != nil {
		fmt.Fprintf(&b, " · **Until**: `%s`", res.Window.Until.UTC().Format(time.RFC3339))
	}
	b.WriteString("\n\n")

	b.WriteString("### Per-Harness Pass Rate & ELO (net of benchmark difficulty)\n\n")
	b.WriteString("| Harness | Model | Pass / Valid | Pass Rate | Benchmarks | ELO | Excluded Defects |\n")
	b.WriteString("|---|---|---:|---:|---:|---:|---:|\n")
	for _, h := range res.Harnesses {
		eloStr := "—"
		if h.ELO != nil {
			eloStr = fmt.Sprintf("%.1f", *h.ELO)
			if h.ProvisionalELO {
				eloStr += " (provisional)"
			}
		}
		fmt.Fprintf(&b, "| `%s` | `%s` | %d / %d | %.1f%% | %d | %s | %d |\n",
			h.Harness, h.Model, h.PassedRuns, h.ValidRuns, 100*h.PassRate,
			h.DistinctBenchmarks, eloStr, h.ExcludedDefects)
	}
	b.WriteString("\n")

	b.WriteString("### Paired Comparisons (McNemar discordant pairs)\n\n")
	b.WriteString("| Pair | Delta (pp) | Only motoko passed (b) | Only peer passed (c) | Unpaired | McNemar | Peer Headroom |\n")
	b.WriteString("|---|---:|---:|---:|---:|---|---|\n")
	writePairRow := func(label string, p *PairedResult) {
		if p == nil {
			return
		}
		mc := "unreportable (<10 discordant)"
		if p.McNemar.Reportable {
			mc = fmt.Sprintf("p=%.4f (%s)", p.McNemar.PValue, p.McNemar.Method)
		}
		hr := fmt.Sprintf("ok (%.1f%% < %.0f%%)", 100*p.Headroom.Rate, 100*p.Headroom.Ceiling)
		if p.Headroom.Warn {
			hr = fmt.Sprintf("WARN (%.1f%% >= %.0f%%)", 100*p.Headroom.Rate, 100*p.Headroom.Ceiling)
		}
		fmt.Fprintf(&b, "| %s | %+.1fpp | %d | %d | %d | %s | %s |\n",
			label, p.DeltaPP, p.OnlyOnPassed, p.OnlyOffPassed, p.Unpaired, mc, hr)
	}
	writePairRow("motoko vs pi", res.Pairs.MotokoVsPi)
	writePairRow("motoko vs opencode", res.Pairs.MotokoVsOpencode)
	b.WriteString("\n")

	b.WriteString("### Headroom\n\n")
	if res.Headroom.Warn {
		fmt.Fprintf(&b, "- **WARNING**: %s\n\n", res.Headroom.Message)
	} else {
		fmt.Fprintf(&b, "- OK: all arms below the %.0f%% ceiling.\n\n", 100*res.Headroom.Ceiling)
	}

	fmt.Fprintf(&b, "### Excluded Harness Defects (%d)\n\n", res.Excluded.Total)
	if res.Excluded.Total == 0 {
		b.WriteString("None in window.\n")
	} else {
		b.WriteString("| Harness | Model | Benchmark | Trial | Error Category | Validity Reason | Timestamp | Detail |\n")
		b.WriteString("|---|---|---|---:|---|---|---|---|")
		b.WriteString("\n")
		for _, d := range res.Excluded.Rows {
			ts := "—"
			if !d.Timestamp.IsZero() {
				ts = d.Timestamp.UTC().Format(time.RFC3339)
			}
			val := d.ValidityReason
			if val == "" {
				val = "—"
			}
			detail := strings.ReplaceAll(d.Detail, "|", "\\|")
			if detail == "" {
				detail = "—"
			}
			fmt.Fprintf(&b, "| `%s` | `%s` | `%s` | %d | `%s` | `%s` | `%s` | %s |\n",
				d.Harness, d.Model, d.ID, d.Trial, d.ErrorCategory, val, ts, detail)
		}
	}

	return b.String()
}
