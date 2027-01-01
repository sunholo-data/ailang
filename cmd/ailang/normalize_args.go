package main

import (
	"flag"

	"github.com/sunholo-data/ailang/internal/clikit"
)

func parseNormalizedFlags(fs *flag.FlagSet, args []string) error {
	return clikit.ParseNormalizedFlags(fs, args)
}
