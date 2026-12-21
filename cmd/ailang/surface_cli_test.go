//go:build !ailang_lang

package main

import (
	"flag"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// updateSurfaceGolden is set by `make freeze-surface`. Without it the test is
// the freshness gate; with it, the generator.
var updateSurfaceGolden = flag.Bool("update-surface-golden", false, "rewrite .surface-golden/cli.json from the dispatch table")

// TestCLISurfaceGolden keeps .surface-golden/cli.json equal to the dispatch
// table, rendered fresh. The stable-surface gate trusts the file; this test is
// why it may.
func TestCLISurfaceGolden(t *testing.T) {
	want, err := renderCLISurface()
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join("..", "..", cliSurfacePath)
	if *updateSurfaceGolden {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, want, 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v\nRun 'make freeze-surface' to generate it.", cliSurfacePath, err)
	}
	if normalizeLineEndings(string(got)) != normalizeLineEndings(string(want)) {
		t.Errorf("%s is stale: the dispatch table changed.\nRun 'make freeze-surface' and commit the result.\n%s",
			cliSurfacePath, firstDifference(string(got), string(want)))
	}
}

// TestCommandTiersCoverTheTable: every command has a tier, and every tier row
// names a command — a renamed command cannot keep a stale Stable row.
func TestCommandTiersCoverTheTable(t *testing.T) {
	spellings := cliSurfaceSpellings()
	for name := range spellings {
		switch commandTiers[name] {
		case tierStable, tierExperimental, tierInternal:
		case "":
			t.Errorf("command %q has no row in commandTiers (cmd/ailang/command_tiers.go)", name)
		default:
			t.Errorf("command %q has tier %q; want stable, experimental or internal", name, commandTiers[name])
		}
	}
	for name := range commandTiers {
		if _, ok := spellings[name]; !ok {
			t.Errorf("commandTiers names %q, which is not a command", name)
		}
	}
}

// TestCommandTiersMatchStabilityDoc holds the code and the promise together:
// the "Stable CLI" and "Experimental CLI" tables of stability.md list exactly
// the commands commandTiers marks so. Everything else is Internal.
func TestCommandTiersMatchStabilityDoc(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "docs", "docs", "reference", "stability.md"))
	if err != nil {
		t.Fatal(err)
	}
	doc := normalizeLineEndings(string(raw))
	for _, tc := range []struct{ heading, tier string }{
		{"### Stable CLI", tierStable},
		{"### Experimental CLI", tierExperimental},
	} {
		inDoc := docTableCommands(t, doc, tc.heading)
		var inCode []string
		for name, tier := range commandTiers {
			if tier == tc.tier {
				inCode = append(inCode, name)
			}
		}
		sort.Strings(inCode)
		if strings.Join(inDoc, "\n") != strings.Join(inCode, "\n") {
			t.Errorf("%s in stability.md and the %s rows of commandTiers disagree:\n  doc:  %v\n  code: %v",
				tc.heading, tc.tier, inDoc, inCode)
		}
	}
}

var docRowCommand = regexp.MustCompile("^\\| `([^`]+)` \\|")

// docTableCommands is the first-column command of every row of the table under
// heading (up to the next heading).
func docTableCommands(t *testing.T, doc, heading string) []string {
	t.Helper()
	start := strings.Index(doc, heading)
	if start < 0 {
		t.Fatalf("stability.md has no %q section", heading)
	}
	section := doc[start+len(heading):]
	if end := strings.Index(section, "\n#"); end >= 0 {
		section = section[:end]
	}
	var out []string
	for _, line := range strings.Split(section, "\n") {
		if m := docRowCommand.FindStringSubmatch(line); m != nil {
			out = append(out, m[1])
		}
	}
	if len(out) == 0 {
		t.Fatalf("stability.md %q lists no commands", heading)
	}
	sort.Strings(out)
	return out
}
