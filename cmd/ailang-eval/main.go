// Command ailang-eval is the standalone public AILANG benchmark & eval-analysis
// CLI built directly from public sunholo-data/ailang with zero imports of
// internal/ops/* (M-PLATFORM-SPLIT Phase 3 D7).
package main

import (
	"fmt"
	"os"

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
	fmt.Println("  compare <baseline-dir> <new-dir>   Compare two local eval result directories")
	fmt.Println("  matrix <results-dir> [version]     Emit PerformanceMatrix JSON for a results dir")
	fmt.Println("  help                               Show this help")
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
