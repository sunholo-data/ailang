package pkg

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/BurntSushi/toml"
	"github.com/sunholo-data/ailang/internal/lexer"
)

// MigrateReport summarizes changes made (or previewed under dry-run) by
// MigratePackageWorkspace (M-PKG-NAMESPACE-MIGRATION).
type MigrateReport struct {
	OldPkg              string
	NewPkg              string
	NewVersion          string
	ManifestChanged     bool
	RegistryDepsUpdated int
	HasPathDep          bool
	FilesChanged        []string
	ImportsRewritten    int
}

// ManifestRewriteResult summarizes edits performed by RewriteManifestDependencies.
type ManifestRewriteResult struct {
	Changed             bool
	RegistryDepsUpdated int
	HasPathDep          bool
}

type byteSpan struct {
	start int
	end   int
}

// RewriteAILImports rewrites `import pkg/<oldPkg>...` and `export import pkg/<oldPkg>...`
// declarations using the AILANG lexer so comments, string literals, and
// prefix-similar package names are never modified. Formatting, aliases, and
// selective import lists are preserved byte-for-byte.
func RewriteAILImports(filename string, src []byte, oldPkg, newPkg string) ([]byte, int, error) {
	if err := validateMigrationPair(oldPkg, newPkg); err != nil {
		return nil, 0, err
	}
	oldParts := strings.SplitN(oldPkg, "/", 2)
	oldVendor, oldName := oldParts[0], oldParts[1]

	// Lexer normalizes input (BOM strip + NFC); align byte offsets to the same view.
	normalized := string(lexer.Normalize(src))
	lineStarts := computeLineStarts(normalized)

	l := lexer.New(normalized, filename)
	var toks []lexer.Token
	for {
		tok := l.NextToken()
		toks = append(toks, tok)
		if tok.Type == lexer.EOF {
			break
		}
	}

	var spans []byteSpan
	for i := 0; i+5 < len(toks); i++ {
		if toks[i].Type != lexer.IMPORT {
			continue
		}
		if toks[i+1].Type != lexer.IDENT || toks[i+1].Literal != "pkg" {
			continue
		}
		if toks[i+2].Type != lexer.SLASH || toks[i+4].Type != lexer.SLASH {
			continue
		}
		if !isPathSegmentToken(toks[i+3]) || toks[i+3].Literal != oldVendor {
			continue
		}
		if !isPathSegmentToken(toks[i+5]) || toks[i+5].Literal != oldName {
			continue
		}
		// Reject unexpected continuation like hyphens (e.g. pkg/old/name-extra).
		if i+6 < len(toks) && toks[i+6].Type == lexer.MINUS {
			continue
		}

		start, ok1 := tokenStartByte(normalized, lineStarts, toks[i+3])
		nameStart, ok2 := tokenStartByte(normalized, lineStarts, toks[i+5])
		if !ok1 || !ok2 {
			continue
		}
		end := nameStart + len(toks[i+5].Literal)
		if start < 0 || end > len(normalized) || start >= end {
			continue
		}
		if normalized[start:end] != oldVendor+"/"+oldName {
			continue
		}
		spans = append(spans, byteSpan{start: start, end: end})
	}

	if len(spans) == 0 {
		return src, 0, nil
	}

	out := normalized
	for i := len(spans) - 1; i >= 0; i-- {
		s := spans[i]
		out = out[:s.start] + newPkg + out[s.end:]
	}
	return []byte(out), len(spans), nil
}

func isPathSegmentToken(tok lexer.Token) bool {
	if tok.Literal == "" {
		return false
	}
	switch tok.Type {
	case lexer.EOF, lexer.ILLEGAL, lexer.COMMENT, lexer.STRING, lexer.STRING_PART, lexer.CHAR, lexer.SLASH, lexer.LPAREN, lexer.RPAREN:
		return false
	default:
		return true
	}
}

func computeLineStarts(s string) []int {
	// 1-indexed: lineStarts[1] = 0.
	starts := []int{0, 0}
	for i := 0; i < len(s); i++ {
		if s[i] == '\n' {
			starts = append(starts, i+1)
		}
	}
	return starts
}

func tokenStartByte(s string, lineStarts []int, tok lexer.Token) (int, bool) {
	if tok.Line < 1 || tok.Line >= len(lineStarts) || tok.Column < 1 {
		return 0, false
	}
	off := lineStarts[tok.Line]
	for col := 1; col < tok.Column; col++ {
		if off >= len(s) || s[off] == '\n' {
			return 0, false
		}
		_, size := utf8.DecodeRuneInString(s[off:])
		off += size
	}
	return off, true
}

// RewriteManifestDependencies renames oldPkg to newPkg inside [dependencies],
// [dependencies_dev], and [overrides] tables in ailang.toml while preserving
// comments, table formatting, and line endings. Registry version strings are
// updated to newVersion when non-empty; inline tables ({ path = ... }, { git = ... })
// are preserved verbatim. Fails loudly if newPkg already exists in the same table
// or if the rewritten TOML fails to parse.
func RewriteManifestDependencies(content, oldPkg, newPkg, newVersion string) (string, ManifestRewriteResult, error) {
	if err := validateMigrationPair(oldPkg, newPkg); err != nil {
		return "", ManifestRewriteResult{}, err
	}
	if newVersion != "" && (newVersion == "latest" || strings.ContainsAny(newVersion, "^~><=")) {
		return "", ManifestRewriteResult{}, fmt.Errorf("version %q must be an exact semver (no latest or range operators)", newVersion)
	}

	lines := strings.SplitAfter(content, "\n")
	targetSections := map[string]bool{
		"dependencies":     true,
		"dependencies_dev": true,
		"overrides":        true,
	}

	// First pass: detect whether newPkg already exists in any target section that
	// also declares oldPkg.
	oldInSection := map[string]bool{}
	newInSection := map[string]bool{}
	scanSections(lines, func(_ int, section, key, _ string) {
		if !targetSections[section] {
			return
		}
		if key == oldPkg {
			oldInSection[section] = true
		}
		if key == newPkg {
			newInSection[section] = true
		}
	})
	for sec := range oldInSection {
		if newInSection[sec] {
			return "", ManifestRewriteResult{}, fmt.Errorf("section [%s] already declares %q; resolve manually before migrating", sec, newPkg)
		}
	}

	var res ManifestRewriteResult
	scanSections(lines, func(i int, section, key, line string) {
		if !targetSections[section] || key != oldPkg {
			return
		}
		rewritten, isReg, isPath, ok := rewriteDependencyLine(line, newPkg, newVersion)
		if !ok {
			return
		}
		lines[i] = rewritten
		res.Changed = true
		if isReg {
			res.RegistryDepsUpdated++
		}
		if isPath {
			res.HasPathDep = true
		}
	})

	if !res.Changed {
		return content, res, nil
	}

	updated := strings.Join(lines, "")
	var check PackageManifest
	if err := toml.Unmarshal([]byte(updated), &check); err != nil {
		return "", ManifestRewriteResult{}, fmt.Errorf("rewritten ailang.toml failed TOML validation: %w", err)
	}
	return updated, res, nil
}

// MigratePackageWorkspace rewrites ailang.toml and all .ail imports in dir
// from oldPkg to newPkg. When dryRun is true, no files are written to disk.
func MigratePackageWorkspace(dir, oldPkg, newPkg, newVersion string, dryRun bool) (*MigrateReport, error) {
	if err := validateMigrationPair(oldPkg, newPkg); err != nil {
		return nil, err
	}
	report := &MigrateReport{
		OldPkg:     oldPkg,
		NewPkg:     newPkg,
		NewVersion: newVersion,
	}

	manifestPath := filepath.Join(dir, ManifestFile)
	if rawManifest, err := os.ReadFile(manifestPath); err == nil {
		updated, res, rwErr := RewriteManifestDependencies(string(rawManifest), oldPkg, newPkg, newVersion)
		if rwErr != nil {
			return nil, fmt.Errorf("rewrite %s: %w", ManifestFile, rwErr)
		}
		report.ManifestChanged = res.Changed
		report.RegistryDepsUpdated = res.RegistryDepsUpdated
		report.HasPathDep = res.HasPathDep
		if res.Changed && !dryRun {
			if err := writeFileAtomic(manifestPath, []byte(updated), 0644); err != nil {
				return nil, fmt.Errorf("write %s: %w", ManifestFile, err)
			}
		}
	} else if !os.IsNotExist(err) {
		return nil, fmt.Errorf("read %s: %w", ManifestFile, err)
	}

	var ailFiles []string
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() {
			name := d.Name()
			if path != dir && (name == ".git" || name == "node_modules" || name == "vendor" || name == ".ailang") {
				return filepath.SkipDir
			}
			// Do not cross into nested independent packages.
			if path != dir {
				if _, err := os.Stat(filepath.Join(path, ManifestFile)); err == nil {
					return filepath.SkipDir
				}
			}
			return nil
		}
		if strings.HasSuffix(d.Name(), ".ail") {
			ailFiles = append(ailFiles, path)
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("walk workspace %s: %w", dir, err)
	}
	sort.Strings(ailFiles)

	for _, path := range ailFiles {
		src, err := os.ReadFile(path)
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", path, err)
		}
		updated, n, err := RewriteAILImports(path, src, oldPkg, newPkg)
		if err != nil {
			return nil, err
		}
		if n == 0 {
			continue
		}
		rel, _ := filepath.Rel(dir, path)
		if rel == "" {
			rel = path
		}
		report.FilesChanged = append(report.FilesChanged, rel)
		report.ImportsRewritten += n
		if !dryRun {
			if err := writeFileAtomic(path, updated, 0644); err != nil {
				return nil, fmt.Errorf("write %s: %w", path, err)
			}
		}
	}

	return report, nil
}

func validateMigrationPair(oldPkg, newPkg string) error {
	if err := ValidatePackageName(oldPkg); err != nil {
		return fmt.Errorf("source package %w", err)
	}
	if err := ValidatePackageName(newPkg); err != nil {
		return fmt.Errorf("target package %w", err)
	}
	if oldPkg == newPkg {
		return fmt.Errorf("source and target package are identical (%q)", oldPkg)
	}
	return nil
}

func scanSections(lines []string, fn func(idx int, section, key, rawLine string)) {
	currentSection := ""
	openStr := ""
	for i, line := range lines {
		if openStr != "" {
			if strings.Contains(line, openStr) {
				openStr = ""
			}
			continue
		}
		body, _ := splitTOMLComment(line)
		trimmed := strings.TrimSpace(body)
		if d := detectMultilineOpen(body); d != "" {
			openStr = d
		}
		if openStr == "" && strings.HasPrefix(trimmed, "[") {
			if sec, ok := parseSimpleTableHeader(trimmed); ok {
				currentSection = sec
			} else {
				currentSection = ""
			}
			continue
		}
		if currentSection != "" {
			if key, ok := parseTOMLKey(trimmed); ok {
				fn(i, currentSection, key, line)
			}
		}
	}
}

func rewriteDependencyLine(line, newPkg, newVersion string) (rewritten string, isRegistry, isPath, ok bool) {
	noEnding := strings.TrimRight(line, "\r\n")
	ending := line[len(noEnding):]

	body, comment := splitTOMLComment(noEnding)
	eqIdx := findKeyValueEquals(body)
	if eqIdx < 0 {
		return "", false, false, false
	}
	leading := body[:len(body)-len(strings.TrimLeft(body, " \t"))]
	valRaw := strings.TrimSpace(body[eqIdx+1:])
	trailingSpace := ""
	if comment != "" {
		// Preserve whitespace before inline comment.
		trimmedRight := strings.TrimRight(body, " \t")
		trailingSpace = body[len(trimmedRight):]
	}

	if len(valRaw) >= 2 && ((valRaw[0] == '"' && valRaw[len(valRaw)-1] == '"') || (valRaw[0] == '\'' && valRaw[len(valRaw)-1] == '\'')) {
		isRegistry = true
		valOut := valRaw
		if newVersion != "" {
			valOut = fmt.Sprintf("%q", newVersion)
		}
		return fmt.Sprintf("%s%q = %s%s%s%s", leading, newPkg, valOut, trailingSpace, comment, ending), isRegistry, false, true
	}

	if strings.HasPrefix(valRaw, "{") {
		if strings.Contains(valRaw, "path") {
			isPath = true
		}
		return fmt.Sprintf("%s%q = %s%s%s%s", leading, newPkg, valRaw, trailingSpace, comment, ending), false, isPath, true
	}

	return fmt.Sprintf("%s%q = %s%s%s%s", leading, newPkg, valRaw, trailingSpace, comment, ending), false, false, true
}

func splitTOMLComment(line string) (body, comment string) {
	inDouble := false
	inSingle := false
	escaped := false
	for i := 0; i < len(line); i++ {
		c := line[i]
		if escaped {
			escaped = false
			continue
		}
		if inDouble {
			if c == '\\' {
				escaped = true
			} else if c == '"' {
				inDouble = false
			}
			continue
		}
		if inSingle {
			if c == '\'' {
				inSingle = false
			}
			continue
		}
		switch c {
		case '"':
			inDouble = true
		case '\'':
			inSingle = true
		case '#':
			return line[:i], line[i:]
		}
	}
	return line, ""
}

func detectMultilineOpen(line string) string {
	for _, delim := range []string{`"""`, `'''`} {
		if strings.Count(line, delim)%2 == 1 {
			return delim
		}
	}
	return ""
}

func parseSimpleTableHeader(trimmed string) (string, bool) {
	if len(trimmed) < 2 || trimmed[0] != '[' || trimmed[1] == '[' || trimmed[len(trimmed)-1] != ']' {
		return "", false
	}
	inner := strings.TrimSpace(trimmed[1 : len(trimmed)-1])
	if inner == "" || strings.Contains(inner, ".") {
		return "", false
	}
	if (inner[0] == '"' && inner[len(inner)-1] == '"') || (inner[0] == '\'' && inner[len(inner)-1] == '\'') {
		if len(inner) < 2 {
			return "", false
		}
		inner = inner[1 : len(inner)-1]
	}
	return inner, inner != ""
}

func findKeyValueEquals(s string) int {
	inDouble := false
	inSingle := false
	escaped := false
	for i := 0; i < len(s); i++ {
		c := s[i]
		if escaped {
			escaped = false
			continue
		}
		if inDouble {
			if c == '\\' {
				escaped = true
			} else if c == '"' {
				inDouble = false
			}
			continue
		}
		if inSingle {
			if c == '\'' {
				inSingle = false
			}
			continue
		}
		switch c {
		case '"':
			inDouble = true
		case '\'':
			inSingle = true
		case '=':
			return i
		}
	}
	return -1
}

func parseTOMLKey(trimmed string) (string, bool) {
	eq := findKeyValueEquals(trimmed)
	if eq <= 0 {
		return "", false
	}
	raw := strings.TrimSpace(trimmed[:eq])
	if raw == "" {
		return "", false
	}
	if len(raw) >= 2 && ((raw[0] == '"' && raw[len(raw)-1] == '"') || (raw[0] == '\'' && raw[len(raw)-1] == '\'')) {
		return raw[1 : len(raw)-1], true
	}
	return raw, true
}
