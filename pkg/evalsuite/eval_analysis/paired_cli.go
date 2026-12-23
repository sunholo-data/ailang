package eval_analysis

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/sunholo-data/ailang/pkg/evalsuite/eval_harness"
)

// EvalPairedCLIDeps wires the host CLI's flag normalizer, output-flag helper,
// and optional OpenRouter wire-parity callbacks into ExecuteEvalPaired so the
// entire eval-paired CLI flow can be tested without pulling ops/SQLite packages.
type EvalPairedCLIDeps struct {
	RegisterJSONFlags  func(fs *flag.FlagSet) (indent func() bool)
	ParseFlags         func(fs *flag.FlagSet, args []string) error
	APINameResolver    func(model string) (string, bool)
	SpanFetcherFactory func(spansURL string) SpanFetcher
}

// ExecuteEvalPaired runs `ailang eval-paired` in either classic 2-arm mode or
// 3-harness `--kpi` mode, writing output to stdout/stderr and returning the
// process exit code (0 = ok, 1 = usage/load/KPI error, 3 = wire-parity gate).
func ExecuteEvalPaired(rawArgs []string, stdout, stderr io.Writer, deps EvalPairedCLIDeps) int {
	fs := flag.NewFlagSet("eval-paired", flag.ContinueOnError)
	fs.SetOutput(stderr)

	var indent func() bool
	if deps.RegisterJSONFlags != nil {
		indent = deps.RegisterJSONFlags(fs)
	} else {
		jsonOut := fs.Bool("json", false, "Compact machine-readable JSON (the default; wins over --pretty)")
		pretty := fs.Bool("pretty", false, "Indent the JSON output for reading")
		indent = func() bool { return *pretty && !*jsonOut }
	}

	withPairs := fs.Bool("with-pairs", true, "Include the per-benchmark pairs array (set false for a compact summary)")
	wire := fs.Bool("wire", true, "Compare what each arm actually sent, from OpenRouter Broadcast traces (2-arm OpenRouter runs only)")
	requireWire := fs.Bool("require-wire-parity", false, "Exit 3 unless the wire check finds both arms sent the same request parameters (2-arm mode)")
	spansURL := fs.String("spans-url", "https://dashboard.ailang.sunholo.com", "Observatory holding the Broadcast traces (prod)")

	// Three-way Motoko headline KPI flags (design_docs/motoko-mission.md row 23).
	kpiMode := fs.Bool("kpi", false, "Run the 3-way Motoko vs Pi vs OpenCode KPI comparison (excludes and lists harness defects, pairs motoko against pi & opencode, fits ELO)")
	motokoModel := fs.String("motoko", "", "Explicit motoko model key for --kpi (auto-resolved when unambiguous in window)")
	piModel := fs.String("pi", "", "Explicit pi model key for --kpi (auto-resolved when unambiguous in window)")
	opencodeModel := fs.String("opencode", "", "Explicit opencode model key for --kpi (auto-resolved when unambiguous in window)")
	sinceStr := fs.String("since", "", "Inclusive RFC3339 lower timestamp bound for --kpi (e.g. 2026-09-30T10:00:00Z)")
	untilStr := fs.String("until", "", "Inclusive RFC3339 upper timestamp bound for --kpi")
	lang := fs.String("lang", "ailang", "Language filter for --kpi (default \"ailang\"; \"all\" includes every language)")
	allowCrossModel := fs.Bool("allow-cross-model", false, "Permit comparing harnesses across different model_family values in --kpi mode")
	markdown := fs.Bool("markdown", false, "Emit Markdown summary instead of JSON in --kpi mode")

	parseFn := fs.Parse
	if deps.ParseFlags != nil {
		parseFn = func(a []string) error { return deps.ParseFlags(fs, a) }
	}
	if err := parseFn(rawArgs); err != nil {
		return 1
	}

	args := fs.Args()
	if *kpiMode {
		return executePairedKPIMode(args, pairedKPICLIOpts{
			indent:          indent(),
			withPairs:       *withPairs,
			requireWire:     *requireWire,
			motokoModel:     *motokoModel,
			piModel:         *piModel,
			opencodeModel:   *opencodeModel,
			sinceStr:        *sinceStr,
			untilStr:        *untilStr,
			lang:            *lang,
			allowCrossModel: *allowCrossModel,
			markdown:        *markdown,
		}, stdout, stderr)
	}

	if len(args) != 2 {
		fmt.Fprintln(stderr, "Usage: ailang eval-paired [flags] <on-arm-dir> <off-arm-dir>")
		fmt.Fprintln(stderr, "       ailang eval-paired --kpi [--since RFC3339] [--motoko M --pi P --opencode O] <results-dir> [<results-dir>...]")
		fmt.Fprintln(stderr, "\nEmits paired per-benchmark outcomes plus a McNemar result (or 3-harness KPI report with --kpi).")
		return 1
	}

	on, err := LoadArmForPairing(args[0])
	if err != nil {
		fmt.Fprintf(stderr, "Error loading ON arm %s: %v\n", args[0], err)
		return 1
	}
	off, err := LoadArmForPairing(args[1])
	if err != nil {
		fmt.Fprintf(stderr, "Error loading OFF arm %s: %v\n", args[1], err)
		return 1
	}

	result := PairArms(on, off)
	if *wire && deps.APINameResolver != nil && deps.SpanFetcherFactory != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
		wp := CheckWireParity(ctx, on, off, deps.APINameResolver, deps.SpanFetcherFactory(*spansURL))
		cancel()
		result.WireParity = &wp
		switch wp.Status {
		case WireMismatch:
			fmt.Fprintf(stderr, "WARNING: %s. The pass rates below compare two different requests, not two harnesses.\n", wp.Message)
		case WireUnverified:
			fmt.Fprintf(stderr, "WARNING: wire parity UNVERIFIED — %s\n", wp.Message)
		}
	}

	if result.Headroom.Warn {
		fmt.Fprintf(stderr, "WARNING: %s\n", result.Headroom.Message)
	}
	if result.Unpaired > 0 {
		fmt.Fprintf(stderr, "WARNING: %d row(s) could not be paired — one arm is missing benchmarks the other ran. The comparison is over the %d pairs that matched.\n",
			result.Unpaired, len(result.Pairs))
	}
	if !*withPairs {
		result.Pairs = nil
	}

	enc := json.NewEncoder(stdout)
	if indent() {
		enc.SetIndent("", "  ")
	}
	if err := enc.Encode(result); err != nil {
		fmt.Fprintf(stderr, "Error encoding result: %v\n", err)
		return 1
	}
	if *requireWire && (result.WireParity == nil || result.WireParity.Status != WireMatch) {
		return 3
	}
	return 0
}

type pairedKPICLIOpts struct {
	indent          bool
	withPairs       bool
	requireWire     bool
	motokoModel     string
	piModel         string
	opencodeModel   string
	sinceStr        string
	untilStr        string
	lang            string
	allowCrossModel bool
	markdown        bool
}

func parseRFC3339Bound(flagName, val string) (*time.Time, error) {
	s := strings.TrimSpace(val)
	if s == "" {
		return nil, nil
	}
	for _, layout := range []string{time.RFC3339Nano, time.RFC3339} {
		if ts, err := time.Parse(layout, s); err == nil {
			u := ts.UTC()
			return &u, nil
		}
	}
	return nil, fmt.Errorf("invalid %s %q: expected RFC3339 timestamp (e.g. 2026-09-30T10:00:00Z)", flagName, val)
}

func executePairedKPIMode(dirs []string, opts pairedKPICLIOpts, stdout, stderr io.Writer) int {
	if len(dirs) == 0 {
		fmt.Fprintln(stderr, "Usage: ailang eval-paired --kpi [--since RFC3339] [--until RFC3339] [--motoko M --pi P --opencode O] <results-dir> [<results-dir>...]")
		return 1
	}
	if opts.requireWire {
		fmt.Fprintln(stderr, "Error: --require-wire-parity applies to 2-arm eval-paired runs; run eval-paired <motoko-dir> <peer-dir> --require-wire-parity per pair")
		return 1
	}

	since, err := parseRFC3339Bound("--since", opts.sinceStr)
	if err != nil {
		fmt.Fprintf(stderr, "Error: %v\n", err)
		return 1
	}
	until, err := parseRFC3339Bound("--until", opts.untilStr)
	if err != nil {
		fmt.Fprintf(stderr, "Error: %v\n", err)
		return 1
	}

	_ = eval_harness.InitModelsConfig()

	res, err := ComputeHarnessKPI(HarnessKPIOptions{
		Dirs: dirs,
		Models: map[string]string{
			"motoko":   opts.motokoModel,
			"pi":       opts.piModel,
			"opencode": opts.opencodeModel,
		},
		Since:           since,
		Until:           until,
		Lang:            opts.lang,
		WithPairs:       opts.withPairs,
		AllowCrossModel: opts.allowCrossModel,
	})
	if err != nil {
		fmt.Fprintf(stderr, "Error computing harness KPI: %v\n", err)
		return 1
	}

	if res.Excluded.Total > 0 {
		fmt.Fprintf(stderr, "WARNING: excluded %d harness-defect row(s) before pairing (listed in excluded_defects): by_harness=%v by_error_category=%v\n",
			res.Excluded.Total, res.Excluded.ByHarness, res.Excluded.ByErrorCategory)
	}
	if res.Headroom.Warn {
		fmt.Fprintf(stderr, "WARNING: %s\n", res.Headroom.Message)
	}
	if res.Pairs.MotokoVsPi != nil && res.Pairs.MotokoVsPi.Unpaired > 0 {
		fmt.Fprintf(stderr, "WARNING: motoko vs pi has %d unpaired row(s).\n", res.Pairs.MotokoVsPi.Unpaired)
	}
	if res.Pairs.MotokoVsOpencode != nil && res.Pairs.MotokoVsOpencode.Unpaired > 0 {
		fmt.Fprintf(stderr, "WARNING: motoko vs opencode has %d unpaired row(s).\n", res.Pairs.MotokoVsOpencode.Unpaired)
	}

	if opts.markdown {
		_, _ = io.WriteString(stdout, FormatHarnessKPIMarkdown(res))
		return 0
	}

	enc := json.NewEncoder(stdout)
	if opts.indent {
		enc.SetIndent("", "  ")
	}
	if err := enc.Encode(res); err != nil {
		fmt.Fprintf(stderr, "Error encoding KPI result: %v\n", err)
		return 1
	}
	return 0
}
