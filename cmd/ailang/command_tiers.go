package main

// commandTiers is the 1.x tier of every command, keyed by the canonical
// spelling stability.md lists it under (canonicalCommandName). It is the CLI's
// tier manifest, as std/STABILITY.toml is the stdlib's: the stable-surface gate
// reads it through .surface-golden/cli.json, and two tests hold it in place —
// TestCommandTiersCoverTheTable (every command has a tier, every row is a
// command) and TestCommandTiersMatchStabilityDoc (the Stable and Experimental
// tables in docs/docs/reference/stability.md name exactly these commands).
//
// A new command needs a row here. Stable is a promise for all of 1.x: list a
// command Stable only when stability.md says so in the same change.
//
// Fleet/ops commands (coordinator, messages, chains, observatory, eval *,
// serve, etc.) live in private sunholo-data/ailang-ops and are delegated via
// ops_absent.go (M-PLATFORM-SPLIT Phase 3).
var commandTiers = map[string]string{
	// Stable (stability.md "Stable CLI")
	"check":        tierStable,
	"docs":         tierStable,
	"help":         tierStable,
	"init":         tierStable,
	"pkg add":      tierStable,
	"pkg bin":      tierStable,
	"pkg docs":     tierStable,
	"pkg info":     tierStable,
	"pkg install":  tierStable,
	"pkg lock":     tierStable,
	"pkg publish":  tierStable,
	"pkg search":   tierStable,
	"pkg tree":     tierStable,
	"pkg versions": tierStable,
	"prompt":       tierStable,
	"repl":         tierStable,
	"run":          tierStable,
	"test":         tierStable,
	"version":      tierStable,

	// Experimental (stability.md "Experimental CLI")
	"agent-prompt":       tierExperimental,
	"axioms":             tierExperimental,
	"editor":             tierExperimental,
	"examples":           tierExperimental,
	"export-training":    tierExperimental,
	"fmt":                tierExperimental,
	"lsp":                tierExperimental,
	"mcp":                tierExperimental,
	"pkg affected-by":    tierExperimental,
	"pkg cascade":        tierExperimental,
	"pkg checkpoint":     tierExperimental,
	"pkg checkpoints":    tierExperimental,
	"pkg claim":          tierExperimental,
	"pkg claims":         tierExperimental,
	"pkg commit":         tierExperimental,
	"pkg history":        tierExperimental,
	"pkg migrate":        tierExperimental,
	"pkg notify-upgrade": tierExperimental,
	"pkg provenance":     tierExperimental,
	"pkg quality":        tierExperimental,
	"pkg release":        tierExperimental,
	"pkg stats":          tierExperimental,
	"pkg unpublish":      tierExperimental,
	"replay":             tierExperimental,
	"sandbox-check":      tierExperimental,
	"serve-api":          tierExperimental,
	"verify":             tierExperimental,
	"watch":              tierExperimental,

	// Internal: no promise
	"ast-edit":            tierInternal,
	"builtins":            tierInternal,
	"cache":               tierInternal,
	"debug":               tierInternal,
	"devtools-prompt":     tierInternal,
	"disasm":              tierInternal,
	"doctor":              tierInternal,
	"iface":               tierInternal,
	"inspect":             tierInternal,
	"internal-dump-iface": tierInternal,
	"micro-rag":           tierInternal,
	"pkg key":             tierInternal,
	"policy-check":        tierInternal,
	"policy-tool":         tierInternal,
	"select-best":         tierInternal,
}

const (
	tierStable       = "stable"
	tierExperimental = "experimental"
	tierInternal     = "internal"
)
