package main

import (
	"flag"

	"github.com/sunholo-data/ailang/internal/clikit"
)

func normalizeArgsForFlags(args []string, fs *flag.FlagSet) ([]string, error) {
	return clikit.NormalizeArgsForFlags(args, fs)
}

func parseNormalizedFlags(fs *flag.FlagSet, args []string) error {
	return clikit.ParseNormalizedFlags(fs, args)
}
