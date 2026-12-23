package clikit

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"sort"
	"strings"
)

// EmitJSON marshals v as indented JSON to stdout.
func EmitJSON(v any) {
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	if err := enc.Encode(v); err != nil {
		fmt.Fprintf(os.Stderr, "json encode error: %v\n", err)
	}
}

// WrapText wraps text lines to the given column width.
func WrapText(text string, width int) string {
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

// OrDash returns "-" when s is empty, otherwise s.
func OrDash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

// ParseInterleaved parses flags that may be interleaved with positional
// arguments, returning the positionals in order.
func ParseInterleaved(fs *flag.FlagSet, args []string) ([]string, error) {
	var pos []string
	for {
		if err := ParseNormalizedFlags(fs, args); err != nil {
			return nil, err
		}
		if fs.NArg() == 0 {
			return pos, nil
		}
		pos = append(pos, fs.Arg(0))
		args = fs.Args()[1:]
	}
}

// MultiFlag collects repeatable string flags.
type MultiFlag []string

func (m *MultiFlag) String() string { return strings.Join(*m, ",") }

func (m *MultiFlag) Set(v string) error {
	*m = append(*m, v)
	return nil
}

// DeriveShortName extracts a short snake_case name from a package ref.
func DeriveShortName(pkgRef string) string {
	name := StripVersion(pkgRef)
	if i := strings.IndexByte(name, '/'); i >= 0 {
		name = name[i+1:]
	}
	name = strings.TrimPrefix(name, "motoko-ext-")
	name = strings.TrimPrefix(name, "motoko_ext_")
	return strings.ReplaceAll(name, "-", "_")
}

// StripVersion returns the name part before '@'.
func StripVersion(pkgRef string) string {
	if i := strings.IndexByte(pkgRef, '@'); i >= 0 {
		return pkgRef[:i]
	}
	return pkgRef
}

// SortedCopy returns a sorted copy of in.
func SortedCopy(in []string) []string {
	out := append([]string(nil), in...)
	sort.Strings(out)
	return out
}

// SplitCSV splits a comma-separated string, trimming whitespace and dropping blanks.
func SplitCSV(s string) []string {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	parts := strings.Split(s, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		t := strings.TrimSpace(p)
		if t != "" {
			out = append(out, t)
		}
	}
	return out
}
