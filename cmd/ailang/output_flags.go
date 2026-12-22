package main

import (
	"flag"

	"github.com/sunholo-data/ailang/internal/clikit"
)

const flagJSON = clikit.FlagJSON

func registerJSONFlag(fs *flag.FlagSet, usage string) *bool {
	return clikit.RegisterJSONFlag(fs, usage)
}

func registerJSONOnlyOutputFlags(fs *flag.FlagSet) func() bool {
	return clikit.RegisterJSONOnlyOutputFlags(fs)
}

func aliasStringFlag(fs *flag.FlagSet, target *string, alias, usage string) {
	clikit.AliasStringFlag(fs, target, alias, usage)
}
