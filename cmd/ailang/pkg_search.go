package main

import (
	"flag"
	"fmt"
	"strings"

	"github.com/sunholo-data/ailang/internal/pkg"
)

func pkgSearchCommand(args []string) error {
	flagSet := flag.NewFlagSet("search", flag.ExitOnError)
	tagFlag := flagSet.String("tag", "", "Filter by tag")
	includeDeprecated := flagSet.Bool("include-deprecated", false, "Include deprecated packages in search results")
	helpFlag := flagSet.Bool("help", false, "Show help")

	if err := parseNormalizedFlags(flagSet, args); err != nil {
		return err
	}

	if *helpFlag {
		fmt.Println("Usage: ailang search [query] [--tag TAG] [--include-deprecated]")
		fmt.Println()
		fmt.Println("Search the AILANG package registry.")
		fmt.Println()
		fmt.Println("Flags:")
		fmt.Println("  --tag TAG              Filter by tag (e.g., gcp, auth, domain:ml)")
		fmt.Println("  --include-deprecated   Include deprecated/moved packages")
		fmt.Println()
		fmt.Println("Examples:")
		fmt.Println("  ailang search auth")
		fmt.Println("  ailang search --tag domain:ml")
		fmt.Println("  ailang search --include-deprecated")
		fmt.Println("  ailang search                    # list all active packages")
		return nil
	}

	query := ""
	if flagSet.NArg() > 0 {
		query = flagSet.Arg(0)
	}

	client := pkg.NewRegistryClient()

	results, err := client.SearchPackagesWithOptions(query, *tagFlag, pkg.SearchOptions{
		IncludeDeprecated: *includeDeprecated,
	})
	if err != nil {
		return fmt.Errorf("search failed: %w", err)
	}

	if len(results) == 0 {
		if query != "" {
			fmt.Printf("No packages found for %q\n", query)
		} else {
			fmt.Println("No packages in registry")
		}
		return nil
	}

	for _, p := range results {
		fmt.Println(formatSearchEntry(p))
	}

	fmt.Printf("\n%d package(s) found. Install with: %s\n", len(results), bold("ailang install vendor/name@version"))

	return nil
}

func formatSearchEntry(p pkg.IndexEntry) string {
	effects := "Pure"
	if len(p.Effects) > 0 {
		effects = strings.Join(p.Effects, ", ")
	}
	depBadge := ""
	if p.IsDeprecated() {
		if p.MovedTo != "" {
			depBadge = " " + yellow(fmt.Sprintf("[deprecated → %s]", p.MovedTo))
		} else {
			depBadge = " " + yellow("[deprecated]")
		}
	}
	return fmt.Sprintf("%s@%s — %s [%s]%s", cyan(p.Name), p.Latest, p.AISummary, effects, depBadge)
}
