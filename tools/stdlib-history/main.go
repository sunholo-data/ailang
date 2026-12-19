// Command stdlib-history generates internal/stdlibhistory/data/stdlib-history.json
// by scanning std/**/*.ail across every release tag in git history plus the
// current working tree's std/ directory (M-PKG-VERSION-FLOOR-CONTRACT).
//
// Usage:
//
//	go run ./tools/stdlib-history
//	go run ./tools/stdlib-history --out internal/stdlibhistory/data/stdlib-history.json --tables-dir /tmp/tables
package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/sunholo-data/ailang/internal/importhint"
	"github.com/sunholo-data/ailang/internal/stdlibhistory"
)

var releaseTagRe = regexp.MustCompile(`^v(\d+)\.(\d+)\.(\d+)$`)

type semver struct {
	major, minor, patch int
	raw                 string
}

func parseReleaseTag(s string) (semver, bool) {
	m := releaseTagRe.FindStringSubmatch(strings.TrimSpace(s))
	if m == nil {
		return semver{}, false
	}
	maj, _ := strconv.Atoi(m[1])
	min, _ := strconv.Atoi(m[2])
	pat, _ := strconv.Atoi(m[3])
	return semver{major: maj, minor: min, patch: pat, raw: m[0]}, true
}

func (a semver) less(b semver) bool {
	if a.major != b.major {
		return a.major < b.major
	}
	if a.minor != b.minor {
		return a.minor < b.minor
	}
	return a.patch < b.patch
}

type exportKey struct {
	module string
	name   string
}

type releaseExport struct {
	Kind        string
	Replacement string
}

func main() {
	repoFlag := flag.String("repo", ".", "Path to git repository root")
	outFlag := flag.String("out", "internal/stdlibhistory/data/stdlib-history.json", "Output path for compact ledger JSON")
	tablesDir := flag.String("tables-dir", "", "Optional directory to write per-release intermediate interface tables")
	flag.Parse()

	if err := run(*repoFlag, *outFlag, *tablesDir); err != nil {
		fmt.Fprintf(os.Stderr, "stdlib-history: %v\n", err)
		os.Exit(1)
	}
}

func run(repoDir, outPath, tablesDir string) error {
	tags, err := listReleaseTags(repoDir)
	if err != nil {
		return err
	}
	if len(tags) == 0 {
		return fmt.Errorf("no release tags (vX.Y.Z) found in %s — backfill requires a full (non-shallow) clone", repoDir)
	}

	if tablesDir != "" {
		if err := os.MkdirAll(tablesDir, 0755); err != nil {
			return err
		}
	}

	rows := map[exportKey]*stdlibhistory.Row{}
	active := map[exportKey]bool{}

	applySnapshot := func(tag string, snap map[exportKey]releaseExport) error {
		if tablesDir != "" {
			if err := writeReleaseTable(tablesDir, tag, snap); err != nil {
				return err
			}
		}
		// Mark anything previously active that disappeared in this tag as removed.
		for k := range active {
			if _, stillPresent := snap[k]; !stillPresent {
				if r, ok := rows[k]; ok && r.Removed == "" {
					r.Removed = tag
				}
				delete(active, k)
			}
		}
		// Record new or continuing exports.
		for k, exp := range snap {
			r, exists := rows[k]
			if !exists {
				rows[k] = &stdlibhistory.Row{
					Module:      k.module,
					Name:        k.name,
					Kind:        exp.Kind,
					Introduced:  tag,
					Replacement: exp.Replacement,
				}
			} else {
				if r.Removed != "" {
					// Re-introduced after an earlier removal: the continuous
					// availability window starts at this tag.
					r.Introduced = tag
					r.Removed = ""
				}
				r.Kind = exp.Kind
				if exp.Replacement != "" {
					r.Replacement = exp.Replacement
				}
			}
			active[k] = true
		}
		return nil
	}

	for _, tag := range tags {
		snap, err := scanTagStdlib(repoDir, tag.raw)
		if err != nil {
			return fmt.Errorf("scan %s: %w", tag.raw, err)
		}
		if len(snap) == 0 {
			continue
		}
		if err := applySnapshot(tag.raw, snap); err != nil {
			return err
		}
	}

	// Also apply the current working tree's std/ snapshot so any exports added
	// since the last tag (or in the current release) are included.
	currentVerBytes, err := os.ReadFile(filepath.Join(repoDir, "std", "VERSION"))
	if err != nil {
		return fmt.Errorf("read std/VERSION: %w", err)
	}
	currentVer := strings.TrimSpace(string(currentVerBytes))
	if !strings.HasPrefix(currentVer, "v") {
		currentVer = "v" + currentVer
	}
	liveSnap, err := scanWorkingTreeStdlib(filepath.Join(repoDir, "std"))
	if err != nil {
		return fmt.Errorf("scan working tree std/: %w", err)
	}
	if err := applySnapshot(currentVer, liveSnap); err != nil {
		return err
	}

	// Ensure all known pre-1.0 renames carry their replacement name even if the
	// deprecation annotation was added/removed in the same tag window.
	for _, ren := range importhint.StdlibRenames {
		k := exportKey{module: ren.Module, name: ren.Old}
		if r, ok := rows[k]; ok && r.Replacement == "" {
			r.Replacement = ren.New
		}
	}

	outRows := make([]stdlibhistory.Row, 0, len(rows))
	for _, r := range rows {
		outRows = append(outRows, *r)
	}
	sort.Slice(outRows, func(i, j int) bool {
		if outRows[i].Module != outRows[j].Module {
			return outRows[i].Module < outRows[j].Module
		}
		return outRows[i].Name < outRows[j].Name
	})

	doc := stdlibhistory.LedgerFile{
		Schema:        "ailang.stdlib-history/v1",
		GeneratedFrom: currentVer,
		TagCount:      len(tags),
		Rows:          outRows,
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0755); err != nil {
		return err
	}
	encoded, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return err
	}
	encoded = append(encoded, '\n')
	if err := os.WriteFile(outPath, encoded, 0644); err != nil {
		return err
	}

	fmt.Printf("Wrote %d rows across %d tags (current %s) to %s\n", len(outRows), len(tags), currentVer, outPath)
	return nil
}

func listReleaseTags(repoDir string) ([]semver, error) {
	cmd := exec.Command("git", "-C", repoDir, "tag", "--list")
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("git tag: %w", err)
	}
	var tags []semver
	sc := bufio.NewScanner(bytes.NewReader(out))
	for sc.Scan() {
		if sv, ok := parseReleaseTag(sc.Text()); ok {
			tags = append(tags, sv)
		}
	}
	sort.Slice(tags, func(i, j int) bool { return tags[i].less(tags[j]) })
	return tags, nil
}

func scanTagStdlib(repoDir, tag string) (map[exportKey]releaseExport, error) {
	cmd := exec.Command("git", "-C", repoDir, "ls-tree", "-r", "--name-only", tag, "--", "std")
	out, err := cmd.Output()
	if err != nil {
		return nil, nil // older tags may not have std/ at all
	}
	var paths []string
	sc := bufio.NewScanner(bytes.NewReader(out))
	for sc.Scan() {
		p := strings.TrimSpace(sc.Text())
		if strings.HasSuffix(p, ".ail") {
			paths = append(paths, p)
		}
	}
	if len(paths) == 0 {
		return nil, nil
	}

	var stdinBuf bytes.Buffer
	for _, p := range paths {
		fmt.Fprintf(&stdinBuf, "%s:%s\n", tag, p)
	}
	cat := exec.Command("git", "-C", repoDir, "cat-file", "--batch")
	cat.Stdin = &stdinBuf
	batchOut, err := cat.Output()
	if err != nil {
		return nil, fmt.Errorf("git cat-file --batch: %w", err)
	}

	snap := map[exportKey]releaseExport{}
	r := bufio.NewReader(bytes.NewReader(batchOut))
	for range paths {
		header, err := r.ReadString('\n')
		if err != nil {
			return nil, fmt.Errorf("cat-file header: %w", err)
		}
		fields := strings.Fields(header)
		if len(fields) < 3 || fields[1] == "missing" {
			continue
		}
		size, err := strconv.Atoi(fields[2])
		if err != nil {
			return nil, fmt.Errorf("cat-file size %q: %w", fields[2], err)
		}
		content := make([]byte, size)
		if _, err := io.ReadFull(r, content); err != nil {
			return nil, fmt.Errorf("cat-file body: %w", err)
		}
		// Consume trailing newline after each object.
		_, _ = r.ReadByte()

		mod, exports := stdlibhistory.ScanSource(content)
		if mod == "" {
			continue
		}
		for _, exp := range exports {
			snap[exportKey{module: mod, name: exp.Name}] = releaseExport{
				Kind:        exp.Kind,
				Replacement: exp.Replacement,
			}
		}
	}
	return snap, nil
}

func scanWorkingTreeStdlib(stdDir string) (map[exportKey]releaseExport, error) {
	snap := map[exportKey]releaseExport{}
	err := filepath.WalkDir(stdDir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if d.Name() != "." && strings.HasPrefix(d.Name(), ".") {
				return fs.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".ail") {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		mod, exports := stdlibhistory.ScanSource(data)
		if mod == "" {
			return nil
		}
		for _, exp := range exports {
			snap[exportKey{module: mod, name: exp.Name}] = releaseExport{
				Kind:        exp.Kind,
				Replacement: exp.Replacement,
			}
		}
		return nil
	})
	return snap, err
}

func writeReleaseTable(tablesDir, tag string, snap map[exportKey]releaseExport) error {
	type tableRow struct {
		Module      string `json:"module"`
		Name        string `json:"name"`
		Kind        string `json:"kind"`
		Replacement string `json:"replacement,omitempty"`
	}
	rows := make([]tableRow, 0, len(snap))
	for k, v := range snap {
		rows = append(rows, tableRow{Module: k.module, Name: k.name, Kind: v.Kind, Replacement: v.Replacement})
	}
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].Module != rows[j].Module {
			return rows[i].Module < rows[j].Module
		}
		return rows[i].Name < rows[j].Name
	})
	data, err := json.MarshalIndent(rows, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(tablesDir, tag+".json"), append(data, '\n'), 0644)
}
