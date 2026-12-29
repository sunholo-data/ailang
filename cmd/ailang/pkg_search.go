package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/sunholo-data/ailang/internal/pkg"
)

func pkgSearchCommand(args []string) error {
	return runPkgSearch(os.Stdout, pkg.NewRegistryClient(), args)
}

func runPkgSearch(w io.Writer, client *pkg.RegistryClient, args []string) error {
	flagSet := flag.NewFlagSet("search", flag.ContinueOnError)
	flagSet.SetOutput(io.Discard)
	tagFlag := flagSet.String("tag", "", "Filter by tag")
	includeDeprecated := flagSet.Bool("include-deprecated", false, "Include deprecated packages in search results")
	helpFlag := flagSet.Bool("help", false, "Show help")

	if err := parseNormalizedFlags(flagSet, args); err != nil {
		return err
	}

	if *helpFlag {
		fmt.Fprintln(w, "Usage: ailang search [query] [--tag TAG] [--include-deprecated]")
		fmt.Fprintln(w)
		fmt.Fprintln(w, "Search the AILANG package registry.")
		fmt.Fprintln(w)
		fmt.Fprintln(w, "Flags:")
		fmt.Fprintln(w, "  --tag TAG              Filter by tag (e.g., gcp, auth, domain:ml)")
		fmt.Fprintln(w, "  --include-deprecated   Include deprecated packages in results")
		fmt.Fprintln(w)
		fmt.Fprintln(w, "Examples:")
		fmt.Fprintln(w, "  ailang search auth")
		fmt.Fprintln(w, "  ailang search --tag domain:ml")
		fmt.Fprintln(w, "  ailang search --include-deprecated")
		fmt.Fprintln(w, "  ailang search                    # list all active packages")
		return nil
	}

	query := ""
	if flagSet.NArg() > 0 {
		query = flagSet.Arg(0)
	}

	results, err := client.SearchPackagesWithOptions(query, *tagFlag, *includeDeprecated)
	if err != nil {
		return fmt.Errorf("search failed: %w", err)
	}

	if len(results) == 0 {
		if query != "" {
			fmt.Fprintf(w, "No packages found for %q\n", query)
		} else {
			fmt.Fprintln(w, "No packages in registry")
		}
		return nil
	}

	for _, p := range results {
		effects := "Pure"
		if len(p.Effects) > 0 {
			effects = strings.Join(p.Effects, ", ")
		}
		depTag := ""
		if p.Stability == "deprecated" {
			if p.MovedTo != "" {
				depTag = fmt.Sprintf(" [deprecated → %s]", p.MovedTo)
			} else {
				depTag = " [deprecated]"
			}
		}
		fmt.Fprintf(w, "%s@%s — %s [%s]%s\n", cyan(p.Name), p.Latest, p.AISummary, effects, depTag)
	}

	fmt.Fprintf(w, "\n%d package(s) found. Install with: %s\n", len(results), bold("ailang install vendor/name@version"))

	return nil
}
