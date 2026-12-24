// Command ailang-eval is the standalone public AILANG benchmark & eval-analysis
// CLI built directly from public sunholo-data/ailang with zero imports of
// internal/ops/* (M-PLATFORM-SPLIT Phase 3 D7).
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/sunholo-data/ailang/pkg/evalsuite"
)

func main() {
	if len(os.Args) < 2 {
		printUsage()
		os.Exit(0)
	}
	switch os.Args[1] {
	case "-h", "--help", "help":
		printUsage()
	case "compare":
		if len(os.Args) != 4 {
			fmt.Fprintln(os.Stderr, "usage: ailang-eval compare <baseline-dir> <new-dir>")
			os.Exit(2)
		}
		if err := runCompare(os.Args[2], os.Args[3]); err != nil {
			fmt.Fprintf(os.Stderr, "ailang-eval compare: %v\n", err)
			os.Exit(1)
		}
	case "matrix":
		if len(os.Args) < 3 || len(os.Args) > 4 {
			fmt.Fprintln(os.Stderr, "usage: ailang-eval matrix <results-dir> [version]")
			os.Exit(2)
		}
		ver := "dev"
		if len(os.Args) == 4 {
			ver = os.Args[3]
		}
		if err := runMatrix(os.Args[2], ver); err != nil {
			fmt.Fprintf(os.Stderr, "ailang-eval matrix: %v\n", err)
			os.Exit(1)
		}
	case "paired":
		if err := runPaired(os.Args[2:], os.Stdout, os.Stderr); err != nil {
			fmt.Fprintf(os.Stderr, "ailang-eval paired: %v\n", err)
			os.Exit(1)
		}
	case "harness-kpi":
		if err := runHarnessKPI(os.Args[2:], os.Stdout, os.Stderr); err != nil {
			fmt.Fprintf(os.Stderr, "ailang-eval harness-kpi: %v\n", err)
			os.Exit(1)
		}
	default:
		fmt.Fprintf(os.Stderr, "ailang-eval: unknown command %q\n", os.Args[1])
		printUsage()
		os.Exit(2)
	}
}

func printUsage() {
	fmt.Println("ailang-eval — standalone public AILANG benchmark analysis CLI")
	fmt.Println()
	fmt.Println("Commands:")
	fmt.Println("  compare <baseline-dir> <new-dir>         Compare two local eval result directories")
	fmt.Println("  matrix <results-dir> [version]           Emit PerformanceMatrix JSON for a results dir")
	fmt.Println("  paired [flags] <on-dir> <off-dir>        Emit paired per-benchmark outcomes + McNemar JSON")
	fmt.Println("  harness-kpi [flags] <results-dir>...     Paired motoko vs pi vs opencode KPI with defect exclusion")
	fmt.Println("  help                                     Show this help")
}

func runCompare(baselineDir, newDir string) error {
	base, err := evalsuite.LoadResults(baselineDir)
	if err != nil {
		return fmt.Errorf("load baseline %s: %w", baselineDir, err)
	}
	curr, err := evalsuite.LoadResults(newDir)
	if err != nil {
		return fmt.Errorf("load new %s: %w", newDir, err)
	}
	report, err := evalsuite.Compare(base, curr, baselineDir, newDir)
	if err != nil {
		return err
	}
	fmt.Print(evalsuite.FormatComparison(report, false))
	return nil
}

func runMatrix(dir, version string) error {
	results, err := evalsuite.LoadResults(dir)
	if err != nil {
		return fmt.Errorf("load results %s: %w", dir, err)
	}
	matrix, err := evalsuite.GenerateMatrix(results, version)
	if err != nil {
		return err
	}
	out, err := evalsuite.FormatJSON(matrix)
	if err != nil {
		return err
	}
	fmt.Println(out)
	return nil
}

func runPaired(args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("paired", flag.ContinueOnError)
	fs.SetOutput(stderr)
	withPairs := fs.Bool("with-pairs", true, "Include per-benchmark pairs array")
	posArgs, err := parseInterspersedFlags(fs, args)
	if err != nil {
		return err
	}
	if len(posArgs) != 2 {
		return fmt.Errorf("usage: ailang-eval paired [--with-pairs=true|false] <on-arm-dir> <off-arm-dir>")
	}
	on, err := evalsuite.LoadArmForPairing(posArgs[0])
	if err != nil {
		return fmt.Errorf("load ON arm %s: %w", posArgs[0], err)
	}
	off, err := evalsuite.LoadArmForPairing(posArgs[1])
	if err != nil {
		return fmt.Errorf("load OFF arm %s: %w", posArgs[1], err)
	}
	res := evalsuite.PairArms(on, off)
	if res.Headroom.Warn {
		fmt.Fprintf(stderr, "WARNING: %s\n", res.Headroom.Message)
	}
	if res.Unpaired > 0 {
		fmt.Fprintf(stderr, "WARNING: %d row(s) could not be paired; comparison is over %d matched pairs.\n",
			res.Unpaired, len(res.Pairs))
	}
	if !*withPairs {
		res.Pairs = nil
	}
	enc := json.NewEncoder(stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(res)
}

func runHarnessKPI(args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("harness-kpi", flag.ContinueOnError)
	fs.SetOutput(stderr)
	preset := fs.String("preset", "", "Named cohort preset (e.g. local-qwen3.8)")
	label := fs.String("label", "", "Cohort label in output")
	motokoModel := fs.String("motoko", "", "Model ID for the motoko harness arm")
	piModel := fs.String("pi", "", "Model ID for the pi harness arm")
	opencodeModel := fs.String("opencode", "", "Model ID for the opencode harness arm")
	lang := fs.String("lang", "ailang", "Language filter ('*' for all languages)")
	sinceStr := fs.String("since", "", "Inclusive RFC3339 lower timestamp bound (e.g. 2026-09-30T10:00:00Z)")
	untilStr := fs.String("until", "", "Inclusive RFC3339 upper timestamp bound")
	ceiling := fs.Float64("ceiling", evalsuite.DefaultHeadroomCeiling, "Control-arm headroom warning ceiling in (0,1]")
	withPairs := fs.Bool("with-pairs", false, "Include per-benchmark pair items in JSON output")
	jsonOut := fs.Bool("json", false, "Emit indented JSON instead of Markdown")

	dirs, err := parseInterspersedFlags(fs, args)
	if err != nil {
		return err
	}
	if len(dirs) == 0 {
		return fmt.Errorf("usage: ailang-eval harness-kpi [--preset local-qwen3.8 | --motoko M --pi P --opencode O] [--since RFC3339] [--json] <results-dir>...")
	}

	var cfg evalsuite.HarnessKPIConfig
	switch strings.TrimSpace(*preset) {
	case "":
	case "local-qwen3.8":
		cfg = evalsuite.LocalQwen38HarnessKPIConfig(time.Time{})
	default:
		return fmt.Errorf("unknown --preset %q (supported: local-qwen3.8)", *preset)
	}

	if *label != "" {
		cfg.Label = *label
	}
	if *motokoModel != "" {
		cfg.MotokoModel = *motokoModel
	}
	if *piModel != "" {
		cfg.PiModel = *piModel
	}
	if *opencodeModel != "" {
		cfg.OpenCodeModel = *opencodeModel
	}
	cfg.Lang = *lang
	cfg.HeadroomCeiling = *ceiling
	cfg.IncludePairItems = *withPairs

	if strings.TrimSpace(*sinceStr) != "" {
		ts, perr := time.Parse(time.RFC3339, strings.TrimSpace(*sinceStr))
		if perr != nil {
			return fmt.Errorf("invalid --since %q (expected RFC3339): %w", *sinceStr, perr)
		}
		cfg.Since = ts
	}
	if strings.TrimSpace(*untilStr) != "" {
		ts, perr := time.Parse(time.RFC3339, strings.TrimSpace(*untilStr))
		if perr != nil {
			return fmt.Errorf("invalid --until %q (expected RFC3339): %w", *untilStr, perr)
		}
		cfg.Until = ts
	}

	rep, err := evalsuite.LoadAndAnalyzeHarnessKPI(dirs, cfg)
	if err != nil {
		return err
	}

	if *jsonOut {
		if rep.HeadroomWarning {
			for _, msg := range rep.HeadroomMessages {
				fmt.Fprintf(stderr, "WARNING: %s\n", msg)
			}
		}
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(rep)
	}

	_, err = io.WriteString(stdout, evalsuite.FormatHarnessKPI(rep))
	return err
}

// parseInterspersedFlags allows flags before or after positional directory arguments.
func parseInterspersedFlags(fs *flag.FlagSet, args []string) ([]string, error) {
	var flagArgs, posArgs []string
	boolFlags := map[string]bool{}
	fs.VisitAll(func(f *flag.Flag) {
		if bf, ok := f.Value.(interface{ IsBoolFlag() bool }); ok && bf.IsBoolFlag() {
			boolFlags[f.Name] = true
		}
	})

	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			posArgs = append(posArgs, args[i+1:]...)
			break
		}
		if !strings.HasPrefix(a, "-") || a == "-" {
			posArgs = append(posArgs, a)
			continue
		}
		flagArgs = append(flagArgs, a)
		trimmed := strings.TrimLeft(a, "-")
		if strings.Contains(trimmed, "=") || boolFlags[trimmed] {
			continue
		}
		if i+1 < len(args) {
			i++
			flagArgs = append(flagArgs, args[i])
		}
	}
	if err := fs.Parse(flagArgs); err != nil {
		return nil, err
	}
	return append(fs.Args(), posArgs...), nil
}
