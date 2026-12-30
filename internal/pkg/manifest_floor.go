package pkg

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/BurntSushi/toml"
	"github.com/sunholo-data/ailang/internal/strutil"
)

var (
	pkgTableHeaderRe = strutil.NewLazyRegexp(`^[ \t]*\[[ \t]*package[ \t]*\][ \t]*(?:#.*)?$`)
	anyTableHeaderRe = strutil.NewLazyRegexp(`^[ \t]*\[`)
	ailangKeyPrefix  = strutil.NewLazyRegexp(`^[ \t]*ailang[ \t]*=`)
	ailangKeyValueRe = strutil.NewLazyRegexp(`^[ \t]*ailang[ \t]*=[ \t]*("(?:[^"\\]|\\.)*"|'[^']*')[ \t]*(?:#.*)?$`)
)

// RaisePackageFloor rewrites [package] ailang in pkgDir/ailang.toml to newFloor.
// Returns whether a write happened, the previous floor, and any error.
//
// Raise-only: when newFloor equals the current floor, returns raised=false with
// no write; attempting to lower the floor returns an error leaving the file
// untouched. Missing keys, unsupported constraints, ambiguous matches, or
// unrecognized spellings fail loudly rather than re-serializing the manifest
// (M-VER002-PACKAGE-FLOOR-SCOPE D3/D4).
func RaisePackageFloor(pkgDir, newFloor string) (raised bool, oldFloor string, err error) {
	path := filepath.Join(pkgDir, ManifestFile)
	manifest, err := LoadManifest(pkgDir)
	if err != nil {
		return false, "", err
	}
	oldFloor = strings.TrimSpace(manifest.Package.AILANG)
	if oldFloor == "" {
		return false, "", fmt.Errorf("manifest %s has no [package] ailang floor to raise", path)
	}
	oldVer, err := parseStrictFloor(oldFloor)
	if err != nil {
		return false, oldFloor, fmt.Errorf("cannot raise unsupported [package] ailang floor %q in %s: %w", oldFloor, path, err)
	}
	targetFloor := strings.TrimSpace(newFloor)
	newVer, err := parseStrictFloor(targetFloor)
	if err != nil {
		return false, oldFloor, fmt.Errorf("invalid target floor %q: %w", newFloor, err)
	}
	if oldVer == newVer {
		return false, oldFloor, nil
	}
	if oldVer.gte(newVer) {
		return false, oldFloor, fmt.Errorf("refusing to lower [package] ailang from %q to %q in %s: floor updates are raise-only", oldFloor, targetFloor, path)
	}

	info, err := os.Stat(path)
	if err != nil {
		return false, oldFloor, err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return false, oldFloor, err
	}
	updated, err := rewritePackageFloorBytes(data, targetFloor, path)
	if err != nil {
		return false, oldFloor, err
	}

	var candidate PackageManifest
	if err := toml.Unmarshal(updated, &candidate); err != nil {
		return false, oldFloor, fmt.Errorf("invalid rewritten manifest %s: %w", path, err)
	}
	if err := candidate.Validate(); err != nil {
		return false, oldFloor, fmt.Errorf("invalid rewritten manifest %s: %w", path, err)
	}
	if candidate.Package.AILANG != targetFloor {
		return false, oldFloor, fmt.Errorf("rewritten manifest %s did not update [package] ailang to %q (got %q)", path, targetFloor, candidate.Package.AILANG)
	}
	if err := writeFileAtomic(path, updated, info.Mode().Perm()); err != nil {
		return false, oldFloor, err
	}
	return true, oldFloor, nil
}

// parseStrictFloor accepts only >=X.Y.Z constraints with concrete semver versions
// (rejecting dev, unknown, ranges, and non->= operators).
func parseStrictFloor(constraint string) (semverTuple, error) {
	c := strings.TrimSpace(constraint)
	if c == "" {
		return semverTuple{}, fmt.Errorf("empty version constraint")
	}
	if strings.Contains(c, ",") || strings.Contains(c, "||") {
		return semverTuple{}, fmt.Errorf("unsupported version constraint %q: only >=X.Y.Z is supported", constraint)
	}
	if !strings.HasPrefix(c, ">=") {
		return semverTuple{}, fmt.Errorf("unsupported version constraint %q: only >=X.Y.Z is supported", constraint)
	}
	raw := strings.TrimSpace(strings.TrimPrefix(c, ">="))
	if raw == "" || raw == "dev" || raw == "unknown" {
		return semverTuple{}, fmt.Errorf("unsupported non-semver floor %q", constraint)
	}
	return ParseSemver(raw)
}

type byteSpan struct{ start, end int }

// rewritePackageFloorBytes surgically replaces the single `ailang = "..."` value
// inside the [package] table while leaving every other byte untouched.
func rewritePackageFloorBytes(data []byte, newFloor, path string) ([]byte, error) {
	text := string(data)
	inPackage := false
	pkgSections := 0
	inMultiQuote := ""
	var matches []byteSpan

	offset := 0
	for offset < len(text) {
		nl := strings.IndexByte(text[offset:], '\n')
		var lineEnd, nextOffset int
		if nl == -1 {
			lineEnd = len(text)
			nextOffset = len(text)
		} else {
			lineEnd = offset + nl
			nextOffset = lineEnd + 1
		}
		line := strings.TrimSuffix(text[offset:lineEnd], "\r")

		if inMultiQuote != "" {
			if closeIdx := findMultiQuoteClose(line, inMultiQuote); closeIdx >= 0 {
				inMultiQuote = ""
			}
			offset = nextOffset
			continue
		}

		if pkgTableHeaderRe.Get().MatchString(line) {
			inPackage = true
			pkgSections++
			offset = nextOffset
			continue
		}
		if anyTableHeaderRe.Get().MatchString(line) {
			inPackage = false
			offset = nextOffset
			continue
		}

		if inPackage && ailangKeyPrefix.Get().MatchString(line) {
			loc := ailangKeyValueRe.Get().FindStringSubmatchIndex(line)
			if loc == nil {
				return nil, fmt.Errorf("cannot rewrite [package] ailang in %s: unsupported manifest spelling", path)
			}
			matches = append(matches, byteSpan{start: offset + loc[2], end: offset + loc[3]})
		} else {
			inMultiQuote = scanLineMultiQuoteOpen(line)
		}
		offset = nextOffset
	}

	if pkgSections > 1 {
		return nil, fmt.Errorf("ambiguous [package] section in %s: found %d headers", path, pkgSections)
	}
	if len(matches) == 0 {
		return nil, fmt.Errorf("cannot locate [package] ailang key in %s: expected ailang = \">=X.Y.Z\" under [package]", path)
	}
	if len(matches) > 1 {
		return nil, fmt.Errorf("ambiguous [package] ailang key in %s: found %d matches", path, len(matches))
	}

	quoted := strconv.Quote(newFloor)
	out := make([]byte, 0, len(data)-(matches[0].end-matches[0].start)+len(quoted))
	out = append(out, data[:matches[0].start]...)
	out = append(out, quoted...)
	out = append(out, data[matches[0].end:]...)
	return out, nil
}

func findMultiQuoteClose(line, delim string) int {
	for i := 0; i+3 <= len(line); i++ {
		if delim == `"""` && line[i] == '\\' {
			i++
			continue
		}
		if line[i:i+3] == delim {
			return i + 3
		}
	}
	return -1
}

// scanLineMultiQuoteOpen returns `"""` or `”'` if line opens a multiline TOML
// string that stays open past the end of the line.
func scanLineMultiQuoteOpen(line string) string {
	for i := 0; i < len(line); i++ {
		switch line[i] {
		case '#':
			return ""
		case '"':
			if i+3 <= len(line) && line[i:i+3] == `"""` {
				rest := line[i+3:]
				closeIdx := findMultiQuoteClose(rest, `"""`)
				if closeIdx < 0 {
					return `"""`
				}
				i += 3 + closeIdx - 1
				continue
			}
			// Single-line double-quoted string
			for i++; i < len(line); i++ {
				if line[i] == '\\' {
					i++
					continue
				}
				if line[i] == '"' {
					break
				}
			}
		case '\'':
			if i+3 <= len(line) && line[i:i+3] == `'''` {
				rest := line[i+3:]
				closeIdx := findMultiQuoteClose(rest, `'''`)
				if closeIdx < 0 {
					return `'''`
				}
				i += 3 + closeIdx - 1
				continue
			}
			// Single-line literal string
			for i++; i < len(line); i++ {
				if line[i] == '\'' {
					break
				}
			}
		}
	}
	return ""
}
