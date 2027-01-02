package main

import (
	"flag"
	"fmt"
	"strings"
)

const runUsage = `Usage: ailang run [--caps IO] [--entry main] [--args-json '<json>'] <file.ail> [-- <program arguments>]
Put ailang run flags before the file. Put -- immediately after the file to pass all remaining arguments to the program, even flags like --seed.
  ailang run --caps IO,Env args.ail -- report --seed 7`

// misplacedRunFlag returns the first token after the file path that names one
// of `ailang run`'s own flags, or "" if there is none.
//
// Go's flag package stops at the first positional argument, and `run` hands
// everything after the file to the program as its arguments. So
// `ailang run --entry main file.ail --args-json '{…}'` used to give the entry
// no arguments and the program a stray "--args-json", and the failure surfaced
// later as ARG_DECODE_MISMATCH "got <nil>" (stapledons_godot, 2026-10-01).
// Tokens after a literal "--" are the program's by explicit request and are
// never reported.
func misplacedRunFlag(fs *flag.FlagSet, afterFile []string) string {
	for _, tok := range afterFile {
		if tok == "--" {
			return ""
		}
		if !strings.HasPrefix(tok, "-") || tok == "-" {
			continue
		}
		name := strings.TrimLeft(tok, "-")
		if i := strings.IndexByte(name, '='); i >= 0 {
			name = name[:i]
		}
		if fs.Lookup(name) != nil {
			return tok
		}
	}
	return ""
}

func misplacedRunFlagError(tok string) error {
	return fmt.Errorf("flag %s comes after the file path. For `ailang run`, put it before the file. "+
		"To pass it to the program, put `--` immediately after the file and before all program arguments", tok)
}
