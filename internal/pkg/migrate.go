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

// MigrateOptions configures a package namespace migration in a consumer workspace.
type MigrateOptions struct {
	OldPkg  string
	NewPkg  string
	Version string // target registry version (optional for path/git deps)
	DryRun  bool
}

// ManifestMigrateResult describes the result of rewriting ailang.toml.
type ManifestMigrateResult struct {
	Content       string
	Changed       bool
	PathPreserved bool
	Sections      []string
}

// MigrateSummary reports what MigratePackageDir changed (or would change under DryRun).
type MigrateSummary struct {
	OldPkg           string
	NewPkg           string
	Version          string
	DryRun           bool
	ManifestChanged  bool
	PathPreserved    bool
	FilesChanged     []string
	ImportsRewritten int
}

type byteSpanReplacement struct {
	start int
	end   int
	text  string
}

// RewriteSourceImports rewrites `import pkg/<oldPkg>...` declarations in an
// AILANG source file using the AILANG lexer so comments, string literals,
// interpolated strings, and prefix-similar package names are never corrupted.
func RewriteSourceImports(src, filename, oldPkg, newPkg string) (string, int, error) {
	if !IsValidPackageName(oldPkg) {
		return "", 0, fmt.Errorf("invalid old package name %q (must be vendor/name)", oldPkg)
	}
	if !IsValidPackageName(newPkg) {
		return "", 0, fmt.Errorf("invalid new package name %q (must be vendor/name)", newPkg)
	}
	if oldPkg == newPkg {
		return "", 0, fmt.Errorf("old and new package names are identical: %q", oldPkg)
	}

	oldParts := strings.SplitN(oldPkg, "/", 2)
	oldVendor, oldName := oldParts[0], oldParts[1]

	// Match the lexer's normalized buffer so line/column coordinates map 1:1.
	normalized := string(lexer.Normalize([]byte(src)))
	lineStarts := computeLineStarts(normalized)

	l := lexer.New(normalized, filename)
	var toks []lexer.Token
	for {
		tok := l.NextToken()
		if tok.Type == lexer.COMMENT {
			continue
		}
		toks = append(toks, tok)
		if tok.Type == lexer.EOF {
			break
		}
	}

	var reps []byteSpanReplacement
	for i := 0; i < len(toks); i++ {
		if toks[i].Type != lexer.IMPORT {
			continue
		}
		if i+1 >= len(toks) {
			break
		}
		next := toks[i+1]

		// Form 1: quoted import path: import "pkg/oldVendor/oldName/..."
		if next.Type == lexer.STRING {
			prefix := "pkg/" + oldPkg
			if next.Literal == prefix || strings.HasPrefix(next.Literal, prefix+"/") {
				tokStart, ok := lineColToByteOffset(normalized, lineStarts, next.Line, next.Column)
				if !ok || tokStart >= len(normalized) || normalized[tokStart] != '"' {
					return "", 0, fmt.Errorf("%s:%d:%d: could not locate quoted import span", filename, next.Line, next.Column)
				}
				start := tokStart + 1 // skip opening quote
				end := start + len(prefix)
				if end > len(normalized) || normalized[start:end] != prefix {
					return "", 0, fmt.Errorf("%s:%d:%d: quoted import span mismatch", filename, next.Line, next.Column)
				}
				reps = append(reps, byteSpanReplacement{start: start, end: end, text: "pkg/" + newPkg})
			}
			continue
		}

		// Form 2: bare import path: import pkg/oldVendor/oldName[/mod...]
		if next.Type != lexer.IDENT || next.Literal != "pkg" {
			continue
		}
		if i+2 >= len(toks) || toks[i+2].Type != lexer.SLASH {
			continue
		}

		vSeg, vEndIdx, vStartOff, _, ok := readImportSegment(toks, i+3, normalized, lineStarts)
		if !ok || vSeg != oldVendor {
			continue
		}
		if vEndIdx >= len(toks) || toks[vEndIdx].Type != lexer.SLASH {
			continue
		}

		nSeg, nEndIdx, _, nEndOff, ok := readImportSegment(toks, vEndIdx+1, normalized, lineStarts)
		if !ok || nSeg != oldName {
			continue
		}
		_ = nEndIdx

		if vStartOff < 0 || nEndOff > len(normalized) || normalized[vStartOff:nEndOff] != oldPkg {
			return "", 0, fmt.Errorf("%s:%d:%d: import path span mismatch (expected %q)", filename, next.Line, next.Column, oldPkg)
		}
		reps = append(reps, byteSpanReplacement{start: vStartOff, end: nEndOff, text: newPkg})
	}

	if len(reps) == 0 {
		return src, 0, nil
	}

	// Apply replacements in reverse offset order to preserve earlier offsets.
	out := normalized
	for i := len(reps) - 1; i >= 0; i-- {
		r := reps[i]
		out = out[:r.start] + r.text + out[r.end:]
	}
	return out, len(reps), nil
}

// readImportSegment reads one slash-delimited import path segment starting at
// toks[idx], handling identifiers and hyphenated/numeric segments (e.g. my-pkg)
// only when tokens are byte-adjacent on the same line.
func readImportSegment(toks []lexer.Token, idx int, src string, lineStarts []int) (seg string, nextIdx int, startOff int, endOff int, ok bool) {
	if idx >= len(toks) || !isImportSegmentToken(toks[idx]) {
		return "", idx, 0, 0, false
	}
	start, ok := lineColToByteOffset(src, lineStarts, toks[idx].Line, toks[idx].Column)
	if !ok {
		return "", idx, 0, 0, false
	}
	end := start + len(toks[idx].Literal)
	line := toks[idx].Line
	var b strings.Builder
	b.WriteString(toks[idx].Literal)
	j := idx + 1
	for j < len(toks) && toks[j].Line == line && isImportSegmentToken(toks[j]) {
		tStart, tOK := lineColToByteOffset(src, lineStarts, toks[j].Line, toks[j].Column)
		if !tOK || tStart != end {
			break // whitespace separates this token from the import path
		}
		b.WriteString(toks[j].Literal)
		end = tStart + len(toks[j].Literal)
		j++
	}
	return b.String(), j, start, end, true
}

func isImportSegmentToken(tok lexer.Token) bool {
	switch tok.Type {
	case lexer.IDENT, lexer.MINUS, lexer.INT:
		return true
	default:
		return false
	}
}

func computeLineStarts(s string) []int {
	starts := []int{0}
	for i := 0; i < len(s); i++ {
		if s[i] == '\n' {
			starts = append(starts, i+1)
		}
	}
	return starts
}

// lineColToByteOffset converts a 1-based line and 1-based rune column into a
// byte offset in s.
func lineColToByteOffset(s string, lineStarts []int, line, col int) (int, bool) {
	if line < 1 || line > len(lineStarts) || col < 1 {
		return 0, false
	}
	off := lineStarts[line-1]
	for r := 1; r < col; r++ {
		if off >= len(s) {
			return 0, false
		}
		_, size := utf8.DecodeRuneInString(s[off:])
		off += size
	}
	return off, true
}

// RewriteManifestDependency renames oldPkg to newPkg across [dependencies],
// [dependencies_dev], and [overrides] in an ailang.toml document while
// preserving formatting and comments. Registry version entries are updated to
// newVersion when non-empty; path and git specs are preserved verbatim.
func RewriteManifestDependency(tomlSrc, oldPkg, newPkg, newVersion string) (*ManifestMigrateResult, error) {
	if !IsValidPackageName(oldPkg) {
		return nil, fmt.Errorf("invalid old package name %q (must be vendor/name)", oldPkg)
	}
	if !IsValidPackageName(newPkg) {
		return nil, fmt.Errorf("invalid new package name %q (must be vendor/name)", newPkg)
	}
	if oldPkg == newPkg {
		return nil, fmt.Errorf("old and new package names are identical: %q", oldPkg)
	}

	var parsed PackageManifest
	if err := toml.Unmarshal([]byte(tomlSrc), &parsed); err != nil {
		return nil, fmt.Errorf("parse ailang.toml: %w", err)
	}

	_, inDeps := parsed.Dependencies[oldPkg]
	_, inDevDeps := parsed.DevDeps[oldPkg]
	_, inOverrides := parsed.Overrides[oldPkg]
	if !inDeps && !inDevDeps && !inOverrides {
		return nil, fmt.Errorf("package %q is not listed in [dependencies], [dependencies_dev], or [overrides]", oldPkg)
	}
	if inDeps {
		if _, exists := parsed.Dependencies[newPkg]; exists {
			return nil, fmt.Errorf("target package %q already exists in [dependencies]", newPkg)
		}
	}
	if inDevDeps {
		if _, exists := parsed.DevDeps[newPkg]; exists {
			return nil, fmt.Errorf("target package %q already exists in [dependencies_dev]", newPkg)
		}
	}
	if inOverrides {
		if _, exists := parsed.Overrides[newPkg]; exists {
			return nil, fmt.Errorf("target package %q already exists in [overrides]", newPkg)
		}
	}

	lines := strings.SplitAfter(tomlSrc, "\n")
	section := ""
	res := &ManifestMigrateResult{}
	seenSection := map[string]bool{}

	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		if name, ok := migrateTOMLTableHeader(trimmed); ok {
			section = name
			continue
		}
		if section != "dependencies" && section != "dependencies_dev" && section != "overrides" {
			continue
		}
		key, keyStart, keyEnd, eqIdx, ok := parseTOMLKeySpan(line)
		if !ok || key != oldPkg {
			continue
		}

		isPath := false
		isGit := false
		switch section {
		case "dependencies":
			dep := parsed.Dependencies[oldPkg]
			isPath, isGit = dep.Path != "", dep.Git != ""
		case "dependencies_dev":
			dep := parsed.DevDeps[oldPkg]
			isPath, isGit = dep.Path != "", dep.Git != ""
		case "overrides":
			ov := parsed.Overrides[oldPkg]
			isPath, isGit = ov.Path != "", ov.Git != ""
		}

		rhs := line[eqIdx+1:]
		if isPath {
			res.PathPreserved = true
		} else if !isGit && newVersion != "" {
			rhs = rewriteTOMLVersionRHS(rhs, newVersion)
		}

		lines[i] = line[:keyStart] + fmt.Sprintf("%q", newPkg) + line[keyEnd:eqIdx+1] + rhs
		res.Changed = true
		if !seenSection[section] {
			seenSection[section] = true
			res.Sections = append(res.Sections, section)
		}
	}

	if !res.Changed {
		return nil, fmt.Errorf("could not locate %q key line in ailang.toml", oldPkg)
	}

	res.Content = strings.Join(lines, "")
	var check PackageManifest
	if err := toml.Unmarshal([]byte(res.Content), &check); err != nil {
		return nil, fmt.Errorf("rewritten ailang.toml failed TOML validation: %w", err)
	}
	if err := check.Validate(); err != nil {
		return nil, fmt.Errorf("rewritten ailang.toml failed manifest validation: %w", err)
	}
	return res, nil
}

func migrateTOMLTableHeader(trimmed string) (string, bool) {
	if len(trimmed) < 2 || trimmed[0] != '[' || trimmed[1] == '[' {
		return "", false
	}
	closeIdx := strings.Index(trimmed, "]")
	if closeIdx < 0 {
		return "", false
	}
	rest := strings.TrimSpace(trimmed[closeIdx+1:])
	if rest != "" && !strings.HasPrefix(rest, "#") {
		return "", false
	}
	body := strings.TrimSpace(trimmed[1:closeIdx])
	if body == "" || strings.Contains(body, ".") {
		return "", false
	}
	if (body[0] == '"' && body[len(body)-1] == '"') || (body[0] == '\'' && body[len(body)-1] == '\'') {
		body = body[1 : len(body)-1]
	}
	return body, true
}

func parseTOMLKeySpan(line string) (key string, start, end, eqIdx int, ok bool) {
	i := 0
	for i < len(line) && (line[i] == ' ' || line[i] == '\t') {
		i++
	}
	if i >= len(line) || line[i] == '#' || line[i] == '\n' || line[i] == '\r' || line[i] == '[' {
		return "", 0, 0, 0, false
	}
	start = i
	if line[i] == '"' || line[i] == '\'' {
		quote := line[i]
		j := i + 1
		for j < len(line) && line[j] != quote {
			if quote == '"' && line[j] == '\\' {
				j++
			}
			j++
		}
		if j >= len(line) {
			return "", 0, 0, 0, false
		}
		key = line[i+1 : j]
		end = j + 1
	} else {
		j := i
		for j < len(line) && line[j] != '=' && line[j] != ' ' && line[j] != '\t' {
			j++
		}
		key = line[i:j]
		end = j
	}
	k := end
	for k < len(line) && (line[k] == ' ' || line[k] == '\t') {
		k++
	}
	if k >= len(line) || line[k] != '=' {
		return "", 0, 0, 0, false
	}
	return key, start, end, k, true
}

// rewriteTOMLVersionRHS replaces either a bare string version (`"0.15.0"`) or
// an inline table `version = "0.15.0"` value on the RHS of a TOML dependency line.
func rewriteTOMLVersionRHS(rhs, newVersion string) string {
	trimmed := strings.TrimLeft(rhs, " \t")
	lead := rhs[:len(rhs)-len(trimmed)]
	if len(trimmed) > 0 && (trimmed[0] == '"' || trimmed[0] == '\'') {
		quote := trimmed[0]
		end := strings.IndexByte(trimmed[1:], quote)
		if end >= 0 {
			return lead + fmt.Sprintf("%q", newVersion) + trimmed[end+2:]
		}
	}
	// Inline table: look for version = "..."
	if idx := strings.Index(rhs, "version"); idx >= 0 {
		afterKey := rhs[idx+len("version"):]
		eq := strings.IndexByte(afterKey, '=')
		if eq >= 0 {
			valPart := afterKey[eq+1:]
			valTrim := strings.TrimLeft(valPart, " \t")
			valLead := valPart[:len(valPart)-len(valTrim)]
			if len(valTrim) > 0 && (valTrim[0] == '"' || valTrim[0] == '\'') {
				quote := valTrim[0]
				end := strings.IndexByte(valTrim[1:], quote)
				if end >= 0 {
					return rhs[:idx+len("version")+eq+1] + valLead + fmt.Sprintf("%q", newVersion) + valTrim[end+2:]
				}
			}
		}
	}
	return rhs
}

// MigratePackageDir rewrites ailang.toml and all .ail files under dir from
// opts.OldPkg to opts.NewPkg. Under opts.DryRun no files are modified.
func MigratePackageDir(dir string, opts MigrateOptions) (*MigrateSummary, error) {
	manifestPath := filepath.Join(dir, ManifestFile)
	tomlBytes, err := os.ReadFile(manifestPath)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", manifestPath, err)
	}

	mRes, err := RewriteManifestDependency(string(tomlBytes), opts.OldPkg, opts.NewPkg, opts.Version)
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

	err = filepath.WalkDir(dir, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() {
			name := d.Name()
			if path != dir && (strings.HasPrefix(name, ".") || name == "vendor" || name == "node_modules") {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(d.Name(), ".ail") {
			return nil
		}
		data, rErr := os.ReadFile(path)
		if rErr != nil {
			return rErr
		}
		rel, rErr := filepath.Rel(dir, path)
		if rErr != nil {
			rel = path
		}
		rewritten, count, rwErr := RewriteSourceImports(string(data), rel, opts.OldPkg, opts.NewPkg)
		if rwErr != nil {
			return rwErr
		}
		if count > 0 {
			pending = append(pending, pendingFile{
				absPath: path,
				relPath: filepath.ToSlash(rel),
				content: rewritten,
				count:   count,
			})
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	sort.Slice(pending, func(i, j int) bool { return pending[i].relPath < pending[j].relPath })

	summary := &MigrateSummary{
		OldPkg:          opts.OldPkg,
		NewPkg:          opts.NewPkg,
		Version:         opts.Version,
		DryRun:          opts.DryRun,
		ManifestChanged: mRes.Changed,
		PathPreserved:   mRes.PathPreserved,
	}
	for _, pf := range pending {
		summary.FilesChanged = append(summary.FilesChanged, pf.relPath)
		summary.ImportsRewritten += pf.count
	}

	if !opts.DryRun {
		if mRes.Changed {
			if err := os.WriteFile(manifestPath, []byte(mRes.Content), 0644); err != nil {
				return nil, fmt.Errorf("write %s: %w", manifestPath, err)
			}
		}
		for _, pf := range pending {
			if err := os.WriteFile(pf.absPath, []byte(pf.content), 0644); err != nil {
				return nil, fmt.Errorf("write %s: %w", pf.absPath, err)
			}
		}
	}

	return summary, nil
}
