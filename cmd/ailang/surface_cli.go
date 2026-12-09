package main

import (
	"encoding/json"
	"sort"
)

// The CLI part of the 1.x stable-surface gate (m-v1-release-gates §4.7).
//
// .surface-golden/cli.json records every command under its canonical spelling,
// with its tier (commandTiers) and every spelling that reaches it. The gate,
// tools/stable_surface/, compares that file with the same file at the last
// final release: a Stable command that disappears, loses a spelling, or drops
// tier fails CI. TestCLISurfaceGolden keeps the file equal to this table.
//
// Flags are not recorded yet: they are parsed inside each command, and the
// Stable commands' --help output is not uniform enough to read them from.

const cliSurfacePath = ".surface-golden/cli.json"

// surfaceSnapshot is the shared shape of every .surface-golden/*.json file
// (schema ailang.surface/v1), read by tools/stable_surface/rules.ail. For a
// Stable item: attrs must stay equal, kept sets may grow but never lose a
// member, bounded sets may shrink but never grow.
type surfaceSnapshot struct {
	Schema  string        `json:"schema"`
	Surface string        `json:"surface"`
	Items   []surfaceItem `json:"items"`
}

type surfaceItem struct {
	Name    string              `json:"name"`
	Tier    string              `json:"tier"`
	Attrs   map[string]string   `json:"attrs,omitempty"`
	Kept    map[string][]string `json:"kept,omitempty"`
	Bounded map[string][]string `json:"bounded,omitempty"`
}

// canonicalCommandName is the spelling stability.md lists a command under:
// `pkg <verb>` for the pkg verbs (also reached bare), `eval <sub>` for the eval
// family, `chains` for the namespaces folded into it, and the command's own
// name otherwise (dev and ops only decide which help list a command is in).
func canonicalCommandName(c *Command) string {
	for _, ns := range foldedNamespaces() {
		if ns.Legacy == c.Name {
			return "chains"
		}
	}
	switch c.Group {
	case groupPkg:
		return "pkg " + pkgVerbFor(c.Name)
	case groupEval:
		return "eval " + groupSubName(groupEval, c.Name)
	}
	return c.Name
}

// cliSurfaceSpellings maps each canonical command to every spelling the
// dispatcher accepts for it. Removed rows (which only print a replacement) and
// the group drawers themselves are not commands.
func cliSurfaceSpellings() map[string][]string {
	out := map[string][]string{}
	add := func(canon string, spellings ...string) {
		out[canon] = append(out[canon], spellings...)
	}
	for i := range allCommands {
		c := &allCommands[i]
		if c.Removed || isGroupName(c.Name) || c.Name == groupPkg {
			continue
		}
		canon := canonicalCommandName(c)
		add(canon, c.Name)
		add(canon, c.Aliases...)
		if c.Group != "" && c.Group != groupPkg && isGroupName(c.Group) {
			add(canon, c.Group+" "+groupSubName(c.Group, c.Name))
		}
	}
	for _, sub := range pkgSubcommands() {
		add("pkg "+sub.Name, "pkg "+sub.Name)
		for _, a := range sub.Aliases {
			add("pkg "+sub.Name, "pkg "+a)
		}
	}
	for _, ns := range foldedNamespaces() {
		add("chains", "chains "+ns.Sub)
	}
	for canon, s := range out {
		out[canon] = sortedUnique(s)
	}
	return out
}

func sortedUnique(xs []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, x := range xs {
		if !seen[x] {
			seen[x] = true
			out = append(out, x)
		}
	}
	sort.Strings(out)
	return out
}

// renderCLISurface is the content of .surface-golden/cli.json. A command with
// no row in commandTiers is recorded with tier "" — TestCommandTiersCoverTheTable
// fails on it, so a new command cannot ship untiered.
func renderCLISurface() ([]byte, error) {
	spellings := cliSurfaceSpellings()
	names := make([]string, 0, len(spellings))
	for n := range spellings {
		names = append(names, n)
	}
	sort.Strings(names)
	snap := surfaceSnapshot{Schema: "ailang.surface/v1", Surface: "cli"}
	for _, n := range names {
		snap.Items = append(snap.Items, surfaceItem{
			Name: n,
			Tier: commandTiers[n],
			Kept: map[string][]string{"spellings": spellings[n]},
		})
	}
	raw, err := json.MarshalIndent(snap, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(raw, '\n'), nil
}
