package clikit

import "flag"

// FlagJSON is the canonical flag name for machine-readable output.
const FlagJSON = "json"

// RegisterJSONFlag registers the canonical --json output flag on fs.
func RegisterJSONFlag(fs *flag.FlagSet, usage string) *bool {
	return fs.Bool(FlagJSON, false, usage)
}

// RegisterJSONOnlyOutputFlags registers --json / --pretty for JSON-only commands.
func RegisterJSONOnlyOutputFlags(fs *flag.FlagSet) func() bool {
	jsonOut := fs.Bool(FlagJSON, false, "Compact machine-readable JSON (the default; wins over --pretty)")
	pretty := fs.Bool("pretty", false, "Indent the JSON output for reading")
	return func() bool { return *pretty && !*jsonOut }
}

// AliasStringFlag registers alias as an additional spelling for an already
// registered string flag, writing into the same target.
func AliasStringFlag(fs *flag.FlagSet, target *string, alias, usage string) {
	fs.StringVar(target, alias, *target, usage)
}
