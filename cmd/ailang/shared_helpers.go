package main

import (
	"flag"

	"github.com/sunholo-data/ailang/internal/clikit"
)

type multiFlag = clikit.MultiFlag

func wrapText(text string, width int) string { return clikit.WrapText(text, width) }
func orDash(s string) string                 { return clikit.OrDash(s) }
func parseInterleaved(fs *flag.FlagSet, args []string) ([]string, error) {
	return clikit.ParseInterleaved(fs, args)
}
func deriveShortName(pkgRef string) string { return clikit.DeriveShortName(pkgRef) }
func sortedCopy(in []string) []string      { return clikit.SortedCopy(in) }
