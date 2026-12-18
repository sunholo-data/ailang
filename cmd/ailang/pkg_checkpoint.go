package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"

	"github.com/sunholo-data/ailang/internal/check"
	"github.com/sunholo-data/ailang/internal/messaging"
	"github.com/sunholo-data/ailang/internal/pkg"
)

// `ailang pkg checkpoint` (M-PKG-PARALLEL-AGENTS C2) publishes an immutable,
// validated snapshot of a package for dependents that declare
// resolve = "checkpoint". It validates the bytes it publishes, never the live
// tree: (1) snapshot the publishable files into the store's staging dir,
// (2) pin the dependency closure, (3) check the snapshot through that closure
// only, (4) measure it, (5) publish. A red step 3 publishes nothing.

// Test seams. checkpointAfterSnapshot runs between steps 1 and 2 (TST-PKGPAR-17
// edits the live tree there); measureCheckpoint is the interface measurement,
// which in production runs this binary as a subprocess.
var (
	checkpointAfterSnapshot = func(pkgDir string) {}
	measureCheckpoint       = func(dir string, m *pkg.PackageManifest) (string, []string, error) {
		return pkg.InterfaceHashV2(context.Background(), dir, m, pkg.DefaultPublishLimits())
	}
)

type checkpointOptions struct {
	dir    string
	dryRun bool
	agent  string
}

// checkpointOutcome is what a run did (or, with --dry-run, would do).
type checkpointOutcome struct {
	Package  string
	Digest   string
	Publish  *pkg.CheckpointPublish // nil on --dry-run
	Class    string                 // vs HEAD: A/B/C/U, or "first"
	DepsDiff bool                   // the pinned closure differs from HEAD's
	Added    []string               // signatures added vs HEAD
	Removed  []string               // signatures removed vs HEAD
}

func runPkgCheckpoint(o checkpointOptions) (*checkpointOutcome, error) {
	dir, err := filepath.Abs(o.dir)
	if err != nil {
		return nil, err
	}
	m, err := pkg.LoadManifest(dir)
	if err != nil {
		return nil, err
	}
	store, err := pkg.StoreForPackage(dir)
	if err != nil {
		return nil, err
	}
	var lf *pkg.LockFile
	if _, statErr := os.Stat(filepath.Join(dir, pkg.LockFileName)); statErr == nil {
		if lf, err = pkg.LoadLockFile(dir); err != nil {
			return nil, err
		}
	}

	staging, err := store.NewStaging(m.Package.Name)
	if err != nil {
		return nil, err
	}
	published := false
	defer func() {
		if !published {
			_ = os.RemoveAll(staging)
		}
	}()

	// (1) Snapshot.
	if err := pkg.CopyPublishableFiles(dir, staging); err != nil {
		return nil, fmt.Errorf("snapshot %s: %w", m.Package.Name, err)
	}
	checkpointAfterSnapshot(dir)

	// (2) Pin the closure; the snapshot carries it as its own lock.
	pins, entries, err := pkg.PinCheckpointClosure(m, lf)
	if err != nil {
		return nil, err
	}
	_ = os.Remove(filepath.Join(staging, pkg.LockFileName))
	if len(entries) > 0 {
		if err := pkg.NewLockFile(entries, "ailang pkg checkpoint").Save(staging); err != nil {
			return nil, err
		}
	}

	// (3) Validate the snapshot, resolving dependencies only through the pins.
	if err := validateCheckpointSnapshot(staging); err != nil {
		// The snapshot holds the package's bytes: name the files where the
		// author edits them, not in the staging directory.
		msg := strings.ReplaceAll(err.Error(), staging, dir)
		msg = strings.ReplaceAll(msg, strings.TrimPrefix(staging, "/"), strings.TrimPrefix(dir, "/"))
		return nil, fmt.Errorf("%s is red; nothing published: %s", m.Package.Name, msg)
	}

	// (4) Measure.
	meta := pkg.CheckpointMeta{Package: m.Package.Name, Version: m.Package.Version, Closure: pins, Agent: o.agent}
	if ih, sigs, mErr := measureCheckpoint(staging, m); mErr == nil {
		meta.InterfaceHash, meta.Signatures = ih, signatureMap(sigs)
	} else {
		fmt.Fprintf(os.Stderr, "%s: interface not measured (%v); dependents will see change class U\n", yellow("Warning"), mErr)
	}
	digest, err := pkg.CheckpointDigest(staging, pins)
	if err != nil {
		return nil, err
	}
	out := &checkpointOutcome{Package: m.Package.Name, Digest: digest}
	if err := compareWithHead(store, out, meta); err != nil {
		return nil, err
	}
	if o.dryRun {
		return out, nil
	}

	// (5) Publish (consumes the staging dir).
	published = true
	out.Publish, err = store.Publish(m.Package.Name, staging, meta)
	return out, err
}

// validateCheckpointSnapshot type-checks every source file of the snapshot
// in-process and, when the snapshot has *_test.ail files, runs its package
// tests in a child of this binary.
func validateCheckpointSnapshot(dir string) error {
	m, err := pkg.LoadManifest(dir)
	if err != nil {
		return err
	}
	sources, _, err := check.DiscoverPackageSources(dir)
	if err != nil {
		return err
	}
	if len(sources) == 0 && len(m.Exports.Modules) > 0 {
		return fmt.Errorf("found no source files for the %d exported module(s); nothing was checked", len(m.Exports.Modules))
	}
	report := check.CheckPackageFiles(dir, m, sources, check.PackageOptions{})
	if report.Failed > 0 {
		return fmt.Errorf("%d file(s) fail check:\n  %s", report.Failed, strings.Join(firstN(report.Errors, 5), "\n  "))
	}
	tests, _ := filepath.Glob(filepath.Join(dir, "*_test.ail"))
	if len(tests) == 0 {
		return nil
	}
	bin, err := os.Executable()
	if err != nil {
		return err
	}
	cmd := exec.Command(bin, "test", "--package", ".")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "AILANG_QUIET_WARNINGS=1")
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("package tests fail:\n%s", strings.TrimSpace(string(out)))
	}
	return nil
}

func firstN(s []string, n int) []string {
	if len(s) > n {
		return append(append([]string(nil), s[:n]...), fmt.Sprintf("… and %d more", len(s)-n))
	}
	return s
}

// signatureMap keys the v2 signature set by itself, so CHECKPOINT.json keeps
// a stable, diffable record.
func signatureMap(sigs []string) map[string]string {
	if len(sigs) == 0 {
		return nil
	}
	out := make(map[string]string, len(sigs))
	for _, s := range sigs {
		out[s] = ""
	}
	return out
}

func signatureList(m map[string]string) []string {
	out := make([]string, 0, len(m))
	for s := range m {
		out = append(out, s)
	}
	return sortedCopy(out)
}

// compareWithHead fills the change class and signature diff against HEAD.
// A changed closure with unchanged signatures is never folded into A: it is
// "deps changed", classed at least U (review).
func compareWithHead(store *pkg.CheckpointStore, out *checkpointOutcome, meta pkg.CheckpointMeta) error {
	head, err := store.Head(out.Package)
	if err != nil {
		return err
	}
	if head == nil {
		out.Class = "first"
		return nil
	}
	old, err := pkg.VerifyCheckpoint(store.HeadDir(out.Package, head), head.Digest)
	if err != nil {
		return err
	}
	out.Class, out.Added, out.Removed, out.DepsDiff = classifyCheckpointChange(old, &meta)
	return nil
}

// classifyCheckpointChange is the C4 class of moving from one checkpoint to
// another, with the signature diff. A changed closure with unchanged
// signatures is never A: it is "deps changed", classed at least U.
func classifyCheckpointChange(old, new *pkg.CheckpointMeta) (class string, added, removed []string, depsDiff bool) {
	oldSigs, newSigs := signatureList(old.Signatures), signatureList(new.Signatures)
	class = messaging.ClassifyVersionChange(
		messaging.PackageVersionInfo{Name: old.Package, InterfaceHash: old.InterfaceHash, ContentHash: old.ContentHash, Signatures: oldSigs},
		messaging.PackageVersionInfo{Name: new.Package, InterfaceHash: new.InterfaceHash, ContentHash: new.ContentHash, Signatures: newSigs},
	)
	added, removed = diffLines(messaging.CanonicalSignatures(oldSigs), messaging.CanonicalSignatures(newSigs))
	depsDiff = closureKey(old.Closure) != closureKey(new.Closure)
	if depsDiff && class == "A" {
		class = "U"
	}
	return class, added, removed, depsDiff
}

func closureKey(pins []pkg.PinnedDependency) string {
	var b strings.Builder
	sorted := append([]pkg.PinnedDependency(nil), pins...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].Name < sorted[j].Name })
	for _, p := range sorted {
		fmt.Fprintf(&b, "%s@%s %s %s %s|", p.Name, p.Version, p.ContentHash, p.GitRev, p.CheckpointDigest)
	}
	return b.String()
}

func diffLines(old, new []string) (added, removed []string) {
	inOld, inNew := map[string]bool{}, map[string]bool{}
	for _, s := range old {
		inOld[s] = true
	}
	for _, s := range new {
		inNew[s] = true
		if !inOld[s] {
			added = append(added, s)
		}
	}
	for _, s := range old {
		if !inNew[s] {
			removed = append(removed, s)
		}
	}
	return added, removed
}

func printCheckpointOutcome(w io.Writer, o *checkpointOutcome, dryRun bool) {
	switch {
	case dryRun:
		fmt.Fprintf(w, "%s %s would checkpoint as %s (dry run; nothing published, HEAD unchanged)\n", cyan("→"), o.Package, o.Digest)
	case o.Publish.Created:
		fmt.Fprintf(w, "%s %s checkpoint %s published\n", green("✓"), o.Package, o.Digest)
	case o.Publish.HeadAdvanced:
		fmt.Fprintf(w, "%s %s HEAD moved back to stored checkpoint %s\n", green("✓"), o.Package, o.Digest)
	default:
		fmt.Fprintf(w, "%s %s unchanged since HEAD %s; nothing published\n", cyan("="), o.Package, o.Digest)
	}
	if o.Class == "first" {
		fmt.Fprintf(w, "  first checkpoint of %s\n", o.Package)
		return
	}
	note := ""
	if o.DepsDiff {
		note = ", deps changed"
	}
	fmt.Fprintf(w, "  class vs HEAD: %s%s\n", o.Class, note)
	for _, s := range o.Added {
		fmt.Fprintf(w, "  + %s\n", s)
	}
	for _, s := range o.Removed {
		fmt.Fprintf(w, "  - %s\n", s)
	}
}

// historyJSON is one row of `pkg checkpoints --json`.
type historyJSON struct {
	pkg.CheckpointHead
	Head bool `json:"head"`
}

func printCheckpointHistory(w io.Writer, store *pkg.CheckpointStore, name string, asJSON bool) error {
	hist, err := store.History(name)
	if err != nil {
		return err
	}
	if len(hist) == 0 {
		return fmt.Errorf("no checkpoints of %s in %s; run `ailang pkg checkpoint` in the package", name, store.PackageDir(name))
	}
	rows := make([]historyJSON, 0, len(hist))
	for i := len(hist) - 1; i >= 0; i-- {
		rows = append(rows, historyJSON{CheckpointHead: hist[i], Head: i == len(hist)-1})
	}
	if asJSON {
		enc := json.NewEncoder(w)
		enc.SetIndent("", "  ")
		return enc.Encode(rows)
	}
	size, _ := dirSize(store.PackageDir(name))
	fmt.Fprintf(w, "%s: %d checkpoint(s), store %s (%s)\n", name, len(hist), store.PackageDir(name), humanBytes(size))
	for _, r := range rows {
		mark := " "
		if r.Head {
			mark = "*"
		}
		agent := r.Agent
		if agent == "" {
			agent = "-"
		}
		fmt.Fprintf(w, "%s %4d  %s  %s  %s\n", mark, r.Seq, shortDigest(r.Digest), r.Time, agent)
	}
	return nil
}

func shortDigest(d string) string {
	d = strings.TrimPrefix(d, "sha256:")
	if len(d) > 12 {
		return d[:12]
	}
	return d
}

func dirSize(dir string) (int64, error) {
	var n int64
	err := filepath.Walk(dir, func(_ string, info os.FileInfo, err error) error {
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				return nil
			}
			return err
		}
		if !info.IsDir() {
			n += info.Size()
		}
		return nil
	})
	return n, err
}

func humanBytes(n int64) string {
	switch {
	case n >= 1<<20:
		return fmt.Sprintf("%.1f MiB", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%.1f KiB", float64(n)/(1<<10))
	}
	return fmt.Sprintf("%d B", n)
}
