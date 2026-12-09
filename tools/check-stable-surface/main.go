// Command check-stable-surface fails when the working tree breaks the AILANG
// 1.x Stable promise for the standard library, measured against the last final
// release (design_docs/planned/v1_0_0/m-v1-release-gates.md §4).
//
// It compares each Stable export in `git show <baseline>:.stdlib-golden/*.json`
// with the working tree's golden. `make verify-stdlib` already proves the
// working-tree goldens equal the code, so the two together prove "code vs last
// release" without building an old binary. Re-freezing the goldens cannot get a
// removal past it: the baseline comes from the tag, not the working tree.
//
//	go run ./tools/check-stable-surface                 # enforce against the last final tag
//	go run ./tools/check-stable-surface --report        # print findings, exit 0
//	go run ./tools/check-stable-surface --write-baseline-rows   # see baseline-type-rows
//
// Exit codes: 0 no unaccepted break; 1 a breaking change with no override;
// 2 the gate could not run (no baseline tag, unreadable golden, bad overrides).
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strings"
)

type options struct {
	baseline  string
	goldenDir string
	overrides string
	rowsDir   string
	report    bool
	github    bool
	writeRows bool
}

func main() {
	var o options
	flag.StringVar(&o.baseline, "baseline", "", "final release tag to compare against (default: the last final tag reachable from HEAD)")
	flag.StringVar(&o.goldenDir, "golden-dir", ".stdlib-golden", "working-tree golden directory")
	flag.StringVar(&o.overrides, "overrides", "stability/overrides.toml", "accepted breaks")
	flag.StringVar(&o.rowsDir, "rows-dir", "stability/baseline-type-rows", "type_rows for baselines frozen before the field existed")
	flag.BoolVar(&o.report, "report", false, "print findings and exit 0")
	flag.BoolVar(&o.github, "github", false, "also emit GitHub Actions ::error annotations")
	flag.BoolVar(&o.writeRows, "write-baseline-rows", false, "write <rows-dir>/<baseline>.json from the working-tree goldens (only when std/ is unchanged since the baseline)")
	flag.Parse()
	os.Exit(run(o, os.Stdout, os.Stderr))
}

func run(o options, stdout, stderr io.Writer) int {
	fail := func(format string, args ...any) int {
		fmt.Fprintf(stderr, "check-stable-surface: "+format+"\n", args...)
		return 2
	}
	if o.baseline == "" {
		tag, err := git("describe", "--tags", "--abbrev=0", "--exclude=*-*")
		if err != nil {
			return fail("no final release tag reachable from HEAD (is the clone shallow? CI needs fetch-depth: 0): %v", err)
		}
		o.baseline = tag
	}
	base, err := loadBaseline(o.baseline)
	if err != nil {
		return fail("baseline %s: %v", o.baseline, err)
	}
	head, err := loadDir(o.goldenDir)
	if err != nil {
		return fail("%v", err)
	}
	if o.writeRows {
		return writeBaselineRows(o, head, stdout, stderr)
	}
	rows, note, err := baselineRows(o, base)
	if err != nil {
		return fail("%v", err)
	}
	overrides, err := LoadOverrides(o.overrides)
	if err != nil {
		return fail("%v", err)
	}

	findings := Compare(base, head, rows)
	used := make(map[int]bool)
	var breaking, accepted, notices []Finding
	for _, f := range findings {
		if !f.Breaking {
			notices = append(notices, f)
			continue
		}
		covered := false
		for i, ov := range overrides {
			if ov.covers(f.Item, o.baseline) {
				used[i] = true
				covered = true
			}
		}
		if covered {
			accepted = append(accepted, f)
		} else {
			breaking = append(breaking, f)
		}
	}

	fmt.Fprintf(stdout, "Stable surface vs %s: %d module(s), %d Stable export(s) in the baseline.\n",
		o.baseline, len(base), stableTotal(base))
	if note != "" {
		fmt.Fprintln(stdout, note)
	}
	for _, f := range accepted {
		fmt.Fprintf(stdout, "  ACCEPTED  %s (stability/overrides.toml)\n", f)
	}
	for _, f := range notices {
		fmt.Fprintf(stdout, "  NOTICE    %s\n", f)
	}
	for i, ov := range overrides {
		if ov.Baseline == o.baseline && !used[i] {
			fmt.Fprintf(stdout, "  UNUSED    override for %s (%s): nothing breaks there any more; delete it\n", ov.Item, ov.Issue)
		}
	}
	for _, f := range breaking {
		fmt.Fprintf(stdout, "  BREAKING  %s\n", f)
		if o.github {
			fmt.Fprintf(stdout, "::error title=Stable surface (%s)::%s\n", o.baseline, f)
		}
	}
	if len(breaking) == 0 {
		fmt.Fprintf(stdout, "✓ no unaccepted break of the Stable surface since %s\n", o.baseline)
		return 0
	}
	fmt.Fprintf(stdout, `✗ %d breaking change(s) to the Stable surface since %s.
  Stable exports cannot be removed, re-typed, change effects or lose their tier in 1.x
  (docs/docs/reference/stability.md). Restore the export, add a new name beside it, or,
  if the break is a soundness fix or otherwise accepted, add an entry to %s
  naming item, baseline = %q, reason, issue and approved_by.
`, len(breaking), o.baseline, o.overrides, o.baseline)
	if o.report {
		fmt.Fprintln(stdout, "  (--report: not failing)")
		return 0
	}
	return 1
}

// loadBaseline reads every golden at the tag.
func loadBaseline(tag string) (map[string]*Golden, error) {
	if _, err := git("rev-parse", "--verify", "--quiet", tag+"^{commit}"); err != nil {
		return nil, fmt.Errorf("tag not found locally (fetch tags): %w", err)
	}
	list, err := git("ls-tree", "--name-only", tag, ".stdlib-golden/")
	if err != nil {
		return nil, err
	}
	out := make(map[string]*Golden)
	for _, p := range strings.Split(list, "\n") {
		if path.Ext(p) != ".json" {
			continue
		}
		raw, err := git("show", tag+":"+p)
		if err != nil {
			return nil, err
		}
		g, err := parseGolden([]byte(raw), tag+":"+p)
		if err != nil {
			return nil, err
		}
		out[g.Module] = g
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("no goldens under .stdlib-golden/")
	}
	return out, nil
}

func loadDir(dir string) (map[string]*Golden, error) {
	files, err := filepath.Glob(filepath.Join(dir, "*.json"))
	if err != nil {
		return nil, err
	}
	if len(files) == 0 {
		return nil, fmt.Errorf("no goldens in %s", dir)
	}
	out := make(map[string]*Golden)
	for _, f := range files {
		raw, err := os.ReadFile(f)
		if err != nil {
			return nil, err
		}
		g, err := parseGolden(raw, f)
		if err != nil {
			return nil, err
		}
		out[g.Module] = g
	}
	return out, nil
}

func parseGolden(raw []byte, where string) (*Golden, error) {
	var g Golden
	if err := json.Unmarshal(raw, &g); err != nil {
		return nil, fmt.Errorf("%s: %w", where, err)
	}
	if g.Module == "" {
		return nil, fmt.Errorf("%s: no module field", where)
	}
	return &g, nil
}

// rowsFile records a baseline's type_rows when its goldens predate the field.
// StdTree pins it to the baseline's exact std/ sources.
type rowsFile struct {
	Baseline string            `json:"baseline"`
	StdTree  string            `json:"std_tree"`
	Note     string            `json:"note"`
	TypeRows map[string]string `json:"type_rows"`
}

// baselineRows returns the baseline's type_rows: nil when its goldens carry
// the field themselves, else the pinned file under rowsDir.
func baselineRows(o options, base map[string]*Golden) (map[string]string, string, error) {
	if hasTypeRows(base) {
		return nil, "", nil
	}
	p := filepath.Join(o.rowsDir, o.baseline+".json")
	raw, err := os.ReadFile(p)
	if os.IsNotExist(err) {
		return nil, fmt.Sprintf("  NOTE      %s predates type_rows and %s is absent: effect-row variables are not compared (labels still are)", o.baseline, p), nil
	}
	if err != nil {
		return nil, "", err
	}
	var rf rowsFile
	if err := json.Unmarshal(raw, &rf); err != nil {
		return nil, "", fmt.Errorf("%s: %w", p, err)
	}
	tree, err := git("rev-parse", o.baseline+":std")
	if err != nil {
		return nil, "", err
	}
	if rf.Baseline != o.baseline || rf.StdTree != tree {
		return nil, "", fmt.Errorf("%s is for %s std tree %s, but %s:std is %s; regenerate it only from that tree", p, rf.Baseline, rf.StdTree, o.baseline, tree)
	}
	if rf.TypeRows == nil {
		rf.TypeRows = map[string]string{}
	}
	return rf.TypeRows, "", nil
}

// writeBaselineRows records the working tree's type_rows as the baseline's.
// That is only true when std/ is byte-identical to the baseline's, so it
// refuses otherwise.
func writeBaselineRows(o options, head map[string]*Golden, stdout, stderr io.Writer) int {
	baseTree, err := git("rev-parse", o.baseline+":std")
	if err != nil {
		fmt.Fprintf(stderr, "check-stable-surface: %v\n", err)
		return 2
	}
	if diff, err := git("diff", "--name-only", o.baseline, "--", "std/"); err != nil || diff != "" {
		fmt.Fprintf(stderr, "check-stable-surface: std/ differs from %s (%s); its type_rows cannot be taken from this tree\n", o.baseline, strings.ReplaceAll(diff, "\n", ", "))
		return 2
	}
	rf := rowsFile{
		Baseline: o.baseline,
		StdTree:  baseTree,
		Note:     "type_rows of " + o.baseline + "'s Stable exports, recorded from a tree whose std/ equals " + o.baseline + ":std (check-stable-surface --write-baseline-rows). Exports absent here had type_rows equal to type.",
		TypeRows: map[string]string{},
	}
	for _, mod := range sortedKeys(head) {
		for _, f := range head[mod].Funcs {
			if f.Tier == tierStable && f.TypeRows != "" {
				rf.TypeRows[mod+"."+f.Name] = f.TypeRows
			}
		}
	}
	raw, _ := json.MarshalIndent(rf, "", "  ")
	p := filepath.Join(o.rowsDir, o.baseline+".json")
	if err := os.MkdirAll(o.rowsDir, 0o755); err != nil {
		fmt.Fprintf(stderr, "check-stable-surface: %v\n", err)
		return 2
	}
	if err := os.WriteFile(p, append(raw, '\n'), 0o644); err != nil {
		fmt.Fprintf(stderr, "check-stable-surface: %v\n", err)
		return 2
	}
	fmt.Fprintf(stdout, "wrote %s (%d Stable export(s) with effect-row variables)\n", p, len(rf.TypeRows))
	return 0
}

func stableTotal(m map[string]*Golden) int {
	n := 0
	for _, g := range m {
		n += stableCount(g)
	}
	return n
}

func git(args ...string) (string, error) {
	out, err := exec.Command("git", args...).Output()
	if err != nil {
		var stderr string
		if ee, ok := err.(*exec.ExitError); ok {
			stderr = strings.TrimSpace(string(ee.Stderr))
		}
		return "", fmt.Errorf("git %s: %v %s", strings.Join(args, " "), err, stderr)
	}
	return strings.TrimSpace(string(out)), nil
}
