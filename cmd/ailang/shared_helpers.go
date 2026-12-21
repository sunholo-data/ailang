package main

import (
	"flag"
	"sort"
	"strings"
)

// shared_helpers.go holds small stdlib-only CLI helpers shared by both
// language-side commands and ops-side commands (M-PLATFORM-SPLIT M2).

func wrapText(text string, width int) string {
	var result strings.Builder
	lines := strings.Split(text, "\n")

	for i, line := range lines {
		if i > 0 {
			result.WriteString("\n")
		}
		if len(line) <= width {
			result.WriteString(line)
			continue
		}
		words := strings.Fields(line)
		currentLine := ""
		for _, word := range words {
			if currentLine == "" {
				currentLine = word
			} else if len(currentLine)+1+len(word) <= width {
				currentLine += " " + word
			} else {
				result.WriteString(currentLine + "\n")
				currentLine = word
			}
		}
		if currentLine != "" {
			result.WriteString(currentLine)
		}
	}
	return result.String()
}

func orDash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

// parseInterleaved parses flags that may be interleaved with positional
// arguments, returning the positionals in order.
func parseInterleaved(fs *flag.FlagSet, args []string) ([]string, error) {
	var pos []string
	for {
		if err := parseNormalizedFlags(fs, args); err != nil {
			return nil, err
		}
		if fs.NArg() == 0 {
			return pos, nil
		}
		pos = append(pos, fs.Arg(0))
		args = fs.Args()[1:]
	}
}

// multiFlag collects repeatable string flags.
type multiFlag []string

func (m *multiFlag) String() string { return strings.Join(*m, ",") }

func (m *multiFlag) Set(v string) error {
	*m = append(*m, v)
	return nil
}

// deriveShortName extracts a short snake_case name from a package ref.
func deriveShortName(pkgRef string) string {
	name := stripVersion(pkgRef)
	if i := strings.IndexByte(name, '/'); i >= 0 {
		name = name[i+1:]
	}
	name = strings.TrimPrefix(name, "motoko-ext-")
	name = strings.TrimPrefix(name, "motoko_ext_")
	return strings.ReplaceAll(name, "-", "_")
}

// stripVersion returns the name part before '@'.
func stripVersion(pkgRef string) string {
	if i := strings.IndexByte(pkgRef, '@'); i >= 0 {
		return pkgRef[:i]
	}
	return pkgRef
}

func sortedCopy(in []string) []string {
	out := append([]string(nil), in...)
	sort.Strings(out)
	return out
}
