package pkg

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/BurntSushi/toml"
	"github.com/sunholo-data/ailang/internal/lexer"
)

// MigrateOptions configures a consumer package migration from OldPkg to NewPkg
// (M-PKG-NAMESPACE-MIGRATION).
type MigrateOptions struct {
	OldPkg     string
	NewPkg     string
	NewVersion string // optional exact semver for registry deps (e.g. "0.16.0")
	DryRun     bool
}

// FileRewrite records the import rewrites applied to one .ail file.
type FileRewrite struct {
	Path  string
	Count int
}

// ManifestMigrationResult describes how ailang.toml was updated.
type ManifestMigrationResult struct {
	Content          string
	Changed          bool
	SectionsUpdated  []string
	PathDepPreserved bool
	PreservedPath    string
	GitDepPreserved  bool
}

// MigrateReport summarizes a MigratePackageDir run.
type MigrateReport struct {
	OldPkg              string
	NewPkg              string
	NewVersion          string
	DryRun              bool
	ManifestChanged     bool
	SectionsUpdated     []string
	PathDepPreserved    bool
	PreservedPath       string
	GitDepPreserved     bool
	RewrittenFiles      []FileRewrite
	TotalImportRewrites int
}

type byteEdit struct {
	start int
	end   int
	repl  string
}

// RewriteAILImports rewrites all `import pkg/<oldPkg>...` declarations in src
// to `import pkg/<newPkg>...` using the AILANG lexer so comments and string
// literals are never touched and surrounding formatting, aliases, and selective
// import lists are preserved verbatim.
func RewriteAILImports(filename, src, oldPkg, newPkg string) (string, int, error) {
	if err := ValidatePackageName(oldPkg); err != nil {
		return "", 0, fmt.Errorf("invalid source package %q: %w", oldPkg, err)
	}
	if err := ValidatePackageName(newPkg); err != nil {
		return "", 0, fmt.Errorf("invalid target package %q: %w", newPkg, err)
	}
	if oldPkg == newPkg {
		return "", 0, fmt.Errorf("source and target packages are identical (%q)", oldPkg)
	}
	oldParts := strings.SplitN(oldPkg, "/", 2)
	oldVendor, oldName := oldParts[0], oldParts[1]

	// Tokenize with the real AILANG lexer. Comments are skipped by the lexer and
	// string literals produce STRING/STRING_PART tokens, never IMPORT.
	lex := lexer.New(src, filename)
	var tokens []lexer.Token
	for {
		tok := lex.NextToken()
		tokens = append(tokens, tok)
		if tok.Type == lexer.EOF {
			break
		}
	}

	lineStarts := computeLineStarts(src)
	var edits []byteEdit

	for i := 0; i < len(tokens); i++ {
		if tokens[i].Type != lexer.IMPORT {
			continue
		}
		// Match: IMPORT IDENT("pkg") SLASH <vendor-tokens> SLASH <name-tokens>
		// followed by SLASH, LPAREN, IDENT("as"), or end of path.
		j := i + 1
		if j+4 >= len(tokens) {
			continue
		}
		if tokens[j].Type != lexer.IDENT || tokens[j].Literal != "pkg" {
			continue
		}
		if tokens[j+1].Type != lexer.SLASH {
			continue
		}
		vSeg, nextIdx, ok := readPathSegment(tokens, j+2)
		if !ok || vSeg.literal != oldVendor {
			continue
		}
		if nextIdx >= len(tokens) || tokens[nextIdx].Type != lexer.SLASH {
			continue
		}
		nSeg, afterName, ok := readPathSegment(tokens, nextIdx+1)
		if !ok || nSeg.literal != oldName {
			continue
		}
		// Confirm segment boundary (next token is SLASH, LPAREN, IDENT("as"),
		// or starts on a new line / EOF). Because identifiers like
		// relativity_extra lex as one IDENT, nSeg.literal == oldName already
		// prevents partial-prefix rewrites.
		_ = afterName

		startOff, err := tokenByteOffset(src, lineStarts, vSeg.first)
		if err != nil {
			return "", 0, fmt.Errorf("%s:%d:%d: %w", filename, vSeg.first.Line, vSeg.first.Column, err)
		}
		lastOff, err := tokenByteOffset(src, lineStarts, nSeg.last)
		if err != nil {
			return "", 0, fmt.Errorf("%s:%d:%d: %w", filename, nSeg.last.Line, nSeg.last.Column, err)
		}
		endOff := lastOff + len(nSeg.last.Literal)
		if endOff > len(src) || src[startOff:endOff] != oldPkg {
			return "", 0, fmt.Errorf("%s:%d:%d: span verification failed (got %q, want %q)",
				filename, vSeg.first.Line, vSeg.first.Column, safeSlice(src, startOff, endOff), oldPkg)
		}
		edits = append(edits, byteEdit{start: startOff, end: endOff, repl: newPkg})
	}

	if len(edits) == 0 {
		return src, 0, nil
	}

	// Apply edits back-to-front so earlier byte offsets remain valid.
	sort.Slice(edits, func(i, j int) bool { return edits[i].start > edits[j].start })
	out := src
	for _, e := range edits {
		out = out[:e.start] + e.repl + out[e.end:]
	}
	return out, len(edits), nil
}

type pathSegment struct {
	literal string
	first   lexer.Token
	last    lexer.Token
}

// readPathSegment reads one import path segment starting at idx (an IDENT,
// optionally joined by MINUS tokens for hyphenated vendor/package names).
func readPathSegment(tokens []lexer.Token, idx int) (pathSegment, int, bool) {
	if idx >= len(tokens) || tokens[idx].Type != lexer.IDENT {
		return pathSegment{}, idx, false
	}
	first := tokens[idx]
	last := first
	var b strings.Builder
	b.WriteString(first.Literal)
	j := idx + 1
	for j+1 < len(tokens) && tokens[j].Type == lexer.MINUS && tokens[j+1].Type == lexer.IDENT &&
		tokens[j].Line == first.Line && tokens[j+1].Line == first.Line {
		b.WriteString("-")
		b.WriteString(tokens[j+1].Literal)
		last = tokens[j+1]
		j += 2
	}
	return pathSegment{literal: b.String(), first: first, last: last}, j, true
}

func computeLineStarts(src string) []int {
	starts := []int{0}
	for i := 0; i < len(src); i++ {
		if src[i] == '\n' {
			starts = append(starts, i+1)
		}
	}
	return starts
}

func tokenByteOffset(src string, lineStarts []int, tok lexer.Token) (int, error) {
	if tok.Line < 1 || tok.Line > len(lineStarts) {
		return 0, fmt.Errorf("token line %d out of range", tok.Line)
	}
	if tok.Column < 1 {
		return 0, fmt.Errorf("token column %d out of range", tok.Column)
	}
	off := lineStarts[tok.Line-1]
	col := 1
	for col < tok.Column && off < len(src) {
		_, size := utf8.DecodeRuneInString(src[off:])
		off += size
		col++
	}
	if col != tok.Column {
		return 0, fmt.Errorf("token column %d exceeds line length", tok.Column)
	}
	return off, nil
}

func safeSlice(s string, start, end int) string {
	if start < 0 || end > len(s) || start > end {
		return "<out-of-bounds>"
	}
	return s[start:end]
}

var (
	inlineVersionKeyRe = regexp.MustCompile(`(\bversion\s*=\s*)"([^"]*)"`)
	quotedStringValRe  = regexp.MustCompile(`^(\s*)"([^"]*)"(.*)$`)
)

// RewriteManifestForMigration rewrites oldPkg -> newPkg across [dependencies],
// [dependencies_dev], and [overrides] in an ailang.toml string while preserving
// comments and formatting. Validates the resulting manifest before returning.
func RewriteManifestForMigration(content, oldPkg, newPkg, newVersion string) (ManifestMigrationResult, error) {
	if err := ValidatePackageName(oldPkg); err != nil {
		return ManifestMigrationResult{}, fmt.Errorf("invalid source package %q: %w", oldPkg, err)
	}
	if err := ValidatePackageName(newPkg); err != nil {
		return ManifestMigrationResult{}, fmt.Errorf("invalid target package %q: %w", newPkg, err)
	}
	if oldPkg == newPkg {
		return ManifestMigrationResult{}, fmt.Errorf("source and target packages are identical (%q)", oldPkg)
	}
	if newVersion != "" && (newVersion == "latest" || strings.ContainsAny(newVersion, "^~><=")) {
		return ManifestMigrationResult{}, fmt.Errorf("invalid --version %q: exact semver required (e.g. \"0.1.0\")", newVersion)
	}

	var orig PackageManifest
	if err := toml.Unmarshal([]byte(content), &orig); err != nil {
		return ManifestMigrationResult{}, fmt.Errorf("failed to parse manifest: %w", err)
	}

	_, inDeps := orig.Dependencies[oldPkg]
	_, inDev := orig.DevDeps[oldPkg]
	_, inOverrides := orig.Overrides[oldPkg]
	if !inDeps && !inDev && !inOverrides {
		return ManifestMigrationResult{Content: content, Changed: false}, nil
	}

	if inDeps {
		if _, dup := orig.Dependencies[newPkg]; dup {
			return ManifestMigrationResult{}, fmt.Errorf("target package %q already exists in [dependencies]", newPkg)
		}
	}
	if inDev {
		if _, dup := orig.DevDeps[newPkg]; dup {
			return ManifestMigrationResult{}, fmt.Errorf("target package %q already exists in [dependencies_dev]", newPkg)
		}
	}
	if inOverrides {
		if _, dup := orig.Overrides[newPkg]; dup {
			return ManifestMigrationResult{}, fmt.Errorf("target package %q already exists in [overrides]", newPkg)
		}
	}

	res := ManifestMigrationResult{}
	if d, ok := orig.Dependencies[oldPkg]; ok {
		if d.Path != "" {
			res.PathDepPreserved = true
			res.PreservedPath = d.Path
		}
		if d.Git != "" {
			res.GitDepPreserved = true
		}
	}

	lines := strings.Split(content, "\n")
	section := ""
	updatedSections := map[string]bool{}

	for idx, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "[") && !strings.HasPrefix(trimmed, "[[") {
			if end := strings.Index(trimmed, "]"); end > 1 {
				section = strings.TrimSpace(trimmed[1:end])
			}
			continue
		}
		if section != "dependencies" && section != "dependencies_dev" && section != "overrides" {
			continue
		}
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		rewritten, matched := rewriteTOMLDepLine(line, oldPkg, newPkg, newVersion)
		if matched {
			lines[idx] = rewritten
			updatedSections[section] = true
		}
	}

	newContent := strings.Join(lines, "\n")
	var candidate PackageManifest
	if err := toml.Unmarshal([]byte(newContent), &candidate); err != nil {
		return ManifestMigrationResult{}, fmt.Errorf("rewritten manifest is invalid TOML: %w", err)
	}
	if err := candidate.Validate(); err != nil {
		return ManifestMigrationResult{}, fmt.Errorf("rewritten manifest failed validation: %w", err)
	}
	if _, still := candidate.Dependencies[oldPkg]; still {
		return ManifestMigrationResult{}, fmt.Errorf("could not rewrite %q in [dependencies]: unsupported TOML spelling", oldPkg)
	}
	if _, still := candidate.DevDeps[oldPkg]; still {
		return ManifestMigrationResult{}, fmt.Errorf("could not rewrite %q in [dependencies_dev]: unsupported TOML spelling", oldPkg)
	}
	if _, still := candidate.Overrides[oldPkg]; still {
		return ManifestMigrationResult{}, fmt.Errorf("could not rewrite %q in [overrides]: unsupported TOML spelling", oldPkg)
	}

	for s := range updatedSections {
		res.SectionsUpdated = append(res.SectionsUpdated, s)
	}
	sort.Strings(res.SectionsUpdated)
	res.Content = newContent
	res.Changed = len(res.SectionsUpdated) > 0
	return res, nil
}

// rewriteTOMLDepLine rewrites a single key = value line inside [dependencies],
// [dependencies_dev], or [overrides] when the key matches oldPkg.
func rewriteTOMLDepLine(line, oldPkg, newPkg, newVersion string) (string, bool) {
	eqIdx := findTOMLEquals(line)
	if eqIdx < 0 {
		return line, false
	}
	lhs := line[:eqIdx]
	rhs := line[eqIdx+1:]

	keyTrim := strings.TrimSpace(lhs)
	var quote string
	switch {
	case keyTrim == `"`+oldPkg+`"`:
		quote = `"`
	case keyTrim == `'`+oldPkg+`'`:
		quote = `'`
	default:
		return line, false
	}

	newLHS := strings.Replace(lhs, quote+oldPkg+quote, quote+newPkg+quote, 1)
	newRHS := rhs
	if newVersion != "" {
		code, comment := splitTOMLComment(rhs)
		if m := quotedStringValRe.FindStringSubmatch(code); m != nil && strings.TrimSpace(m[3]) == "" {
			newRHS = m[1] + `"` + newVersion + `"` + m[3] + comment
		} else if strings.Contains(code, "{") && inlineVersionKeyRe.MatchString(code) {
			newCode := inlineVersionKeyRe.ReplaceAllString(code, `${1}"`+newVersion+`"`)
			newRHS = newCode + comment
		}
	}
	return newLHS + "=" + newRHS, true
}

// findTOMLEquals finds the '=' separating key and value, ignoring '=' inside
// quoted strings or after '#'.
func findTOMLEquals(line string) int {
	inDouble, inSingle := false, false
	for i := 0; i < len(line); i++ {
		c := line[i]
		if c == '"' && !inSingle && (i == 0 || line[i-1] != '\\') {
			inDouble = !inDouble
		} else if c == '\'' && !inDouble {
			inSingle = !inSingle
		} else if c == '#' && !inDouble && !inSingle {
			return -1
		} else if c == '=' && !inDouble && !inSingle {
			return i
		}
	}
	return -1
}

// splitTOMLComment splits a TOML value fragment into (code, comment) where
// comment starts at the first unquoted '#'.
func splitTOMLComment(s string) (string, string) {
	inDouble, inSingle := false, false
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c == '"' && !inSingle && (i == 0 || s[i-1] != '\\') {
			inDouble = !inDouble
		} else if c == '\'' && !inDouble {
			inSingle = !inSingle
		} else if c == '#' && !inDouble && !inSingle {
			return s[:i], s[i:]
		}
	}
	return s, ""
}

// MigratePackageDir rewrites ailang.toml and all .ail imports under dir from
// opts.OldPkg to opts.NewPkg. When opts.DryRun is true, no files are modified.
func MigratePackageDir(dir string, opts MigrateOptions) (*MigrateReport, error) {
	if err := ValidatePackageName(opts.OldPkg); err != nil {
		return nil, fmt.Errorf("invalid source package %q: %w", opts.OldPkg, err)
	}
	if err := ValidatePackageName(opts.NewPkg); err != nil {
		return nil, fmt.Errorf("invalid target package %q: %w", opts.NewPkg, err)
	}
	if opts.OldPkg == opts.NewPkg {
		return nil, fmt.Errorf("source and target packages are identical (%q)", opts.OldPkg)
	}

	manifestPath := filepath.Join(dir, ManifestFile)
	manifestBytes, err := os.ReadFile(manifestPath)
	if err != nil {
		return nil, fmt.Errorf("failed to read %s: %w", manifestPath, err)
	}
	manifestRes, err := RewriteManifestForMigration(string(manifestBytes), opts.OldPkg, opts.NewPkg, opts.NewVersion)
	if err != nil {
		return nil, err
	}

	type pendingFile struct {
		absPath string
		relPath string
		content string
		count   int
	}
	var pending []pendingFile

	err = filepath.Walk(dir, SkipVanished(dir, func(path string, info os.FileInfo, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if info.IsDir() {
			base := info.Name()
			if path != dir && (strings.HasPrefix(base, ".") || base == "node_modules" || base == "vendor") {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(info.Name(), ".ail") {
			return nil
		}
		raw, rErr := os.ReadFile(path)
		if rErr != nil {
			return rErr
		}
		rewritten, count, rwErr := RewriteAILImports(path, string(raw), opts.OldPkg, opts.NewPkg)
		if rwErr != nil {
			return rwErr
		}
		if count > 0 {
			rel, _ := filepath.Rel(dir, path)
			if rel == "" {
				rel = path
			}
			pending = append(pending, pendingFile{
				absPath: path,
				relPath: filepath.ToSlash(rel),
				content: rewritten,
				count:   count,
			})
		}
		return nil
	}))
	if err != nil {
		return nil, err
	}

	sort.Slice(pending, func(i, j int) bool { return pending[i].relPath < pending[j].relPath })

	if !manifestRes.Changed && len(pending) == 0 {
		return nil, fmt.Errorf("package %q is not referenced in %s or any .ail file under %s", opts.OldPkg, ManifestFile, dir)
	}

	report := &MigrateReport{
		OldPkg:           opts.OldPkg,
		NewPkg:           opts.NewPkg,
		NewVersion:       opts.NewVersion,
		DryRun:           opts.DryRun,
		ManifestChanged:  manifestRes.Changed,
		SectionsUpdated:  manifestRes.SectionsUpdated,
		PathDepPreserved: manifestRes.PathDepPreserved,
		PreservedPath:    manifestRes.PreservedPath,
		GitDepPreserved:  manifestRes.GitDepPreserved,
	}
	for _, p := range pending {
		report.RewrittenFiles = append(report.RewrittenFiles, FileRewrite{Path: p.relPath, Count: p.count})
		report.TotalImportRewrites += p.count
	}

	if !opts.DryRun {
		if manifestRes.Changed {
			if err := writeFileAtomic(manifestPath, []byte(manifestRes.Content), 0644); err != nil {
				return nil, fmt.Errorf("failed to write %s: %w", manifestPath, err)
			}
		}
		for _, p := range pending {
			if err := writeFileAtomic(p.absPath, []byte(p.content), 0644); err != nil {
				return nil, fmt.Errorf("failed to write %s: %w", p.absPath, err)
			}
		}
	}
	return report, nil
}
