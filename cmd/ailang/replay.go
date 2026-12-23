package main

import (
	"errors"
	"flag"
	"fmt"
	"os"

	"github.com/sunholo-data/ailang/internal/clikit"
	ailtrace "github.com/sunholo-data/ailang/internal/trace"
)

func replayCommand() {
	opts, err := clikit.ParseReplayFlags(os.Args[2:])
	if err != nil {
		if !errors.Is(err, clikit.ErrReplayMissingTraceArg) && !errors.Is(err, flag.ErrHelp) {
			fmt.Fprintf(os.Stderr, "%s: %v\n\n", red("Error"), err)
		}
		clikit.PrintReplayUsage(os.Stderr)
		os.Exit(2)
	}
	os.Exit(clikit.RunReplay(opts, os.Stdout, os.Stderr))
}

// printCompareResult prints a human-readable comparison result to os.Stderr.
func printCompareResult(result ailtrace.CompareResult, _ bool) {
	clikit.PrintCompareResultWithWarnings(os.Stderr, result, nil)
}
