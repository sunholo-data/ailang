package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/pkg"
)

// TST-SWARMX-07: a dependency checkpoint that removes an export reports class C
// in `lock --refresh-checkpoints --dry-run --json`, with the removed signature,
// and the text report for the same change is unchanged. The swarm harness
// reads this JSON to fire its "unapproved breaking change" escalation.
//
// Red mutation (measured): render the JSON from a report whose entries drop
// Removed; the "removed" assertion fails.
func TestRefreshDryRunJSONReportsClassC(t *testing.T) {
	ws := checkpointWorkspace(t)
	buildChain(t, ws)
	core, app := filepath.Join(ws, "core"), filepath.Join(ws, "app")

	renamed := strings.Replace(coreCalc, "func quad(", "func quadruple(", 1)
	writeFiles(t, core, map[string]string{"calc.ail": renamed})
	mustCheckpoint(t, core)

	before, _ := os.ReadFile(filepath.Join(app, pkg.LockFileName))
	m, _ := pkg.LoadManifest(app)
	prev, _ := pkg.LoadLockFile(app)
	resolved, err := pkg.ResolveDependenciesOpts(m, app, prev, true)
	if err != nil {
		t.Fatal(err)
	}

	var js bytes.Buffer
	if err := reportCheckpointRefresh(&js, prev, resolved, nil, true); err != nil {
		t.Fatal(err)
	}
	var rep refreshReport
	if err := json.Unmarshal(js.Bytes(), &rep); err != nil {
		t.Fatalf("not JSON: %v\n%s", err, js.String())
	}
	if rep.Written {
		t.Fatal("dry run reports written=true")
	}
	var coreEntry *refreshEntry
	for i := range rep.Dependencies {
		if rep.Dependencies[i].Name == "cp/core" {
			coreEntry = &rep.Dependencies[i]
		}
	}
	if coreEntry == nil {
		t.Fatalf("cp/core missing from report:\n%s", js.String())
	}
	if coreEntry.Status != "change" || coreEntry.Class != "C" {
		t.Fatalf("want status change, class C; got %+v", *coreEntry)
	}
	if len(coreEntry.Removed) != 1 || !strings.Contains(coreEntry.Removed[0], "quad(") {
		t.Fatalf("removed signatures: %v", coreEntry.Removed)
	}
	if len(coreEntry.Added) != 1 || !strings.Contains(coreEntry.Added[0], "quadruple(") {
		t.Fatalf("added signatures: %v", coreEntry.Added)
	}

	var txt bytes.Buffer
	if err := reportCheckpointRefresh(&txt, prev, resolved, nil, false); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(txt.String(), "class C") || !strings.Contains(txt.String(), "- export pure func quad(") {
		t.Fatalf("text report changed:\n%s", txt.String())
	}
	if after, _ := os.ReadFile(filepath.Join(app, pkg.LockFileName)); !bytes.Equal(before, after) {
		t.Fatal("dry run wrote the lock")
	}
}

// A diamond: app depends on core and directly on base, and core depends on
// base. When base checkpoints a breaking change, the full refresh in app is
// refused (core's checkpoint still pins the old base), and the dry run must
// still report base's class instead of failing. Found by the swarm pilot's
// mock run (2026-12-06): the harness got no JSON in exactly this case.
//
// Red mutation (measured): in pkgLockCommand, drop the dry-run fallback so a
// resolution error returns; the command errors and the JSON assertion fails.
func TestRefreshDryRunReportsDiamondConflict(t *testing.T) {
	ws := checkpointWorkspace(t)
	app := filepath.Join(ws, "app")
	writeFiles(t, app, map[string]string{"ailang.toml": cpManifest("cp/app", "cp/app/main", "cp/core", "cp/base")})
	buildChain(t, ws)

	base := filepath.Join(ws, "base")
	writeFiles(t, base, map[string]string{"util.ail": strings.Replace(baseUtil, "func twice(", "func double(", 1)})
	mustCheckpoint(t, base)
	t.Chdir(app)

	var cmdErr error
	out := captureStdout(t, func() { cmdErr = pkgLockCommand([]string{"--refresh-checkpoints", "--dry-run", "--json"}) })
	if cmdErr != nil {
		t.Fatalf("dry run failed instead of reporting: %v", cmdErr)
	}
	var rep refreshReport
	if err := json.Unmarshal([]byte(out), &rep); err != nil {
		t.Fatalf("not JSON: %v\n%s", err, out)
	}
	if !strings.Contains(rep.RefreshError, "dependency conflict") {
		t.Fatalf("refresh_error = %q, want the conflict", rep.RefreshError)
	}
	classes := map[string]string{}
	for _, e := range rep.Dependencies {
		classes[e.Name] = e.Status + "/" + e.Class
	}
	if classes["cp/base"] != "change/C" || classes["cp/core"] != "current/" {
		t.Fatalf("classes = %v, want cp/base change/C and cp/core current", classes)
	}

	text := captureStdout(t, func() { cmdErr = pkgLockCommand([]string{"--refresh-checkpoints", "--dry-run"}) })
	if cmdErr != nil || !strings.Contains(text, "class C") || !strings.Contains(text, "refused now") {
		t.Fatalf("text dry run: err=%v\n%s", cmdErr, text)
	}
	if err := pkgLockCommand([]string{"--refresh-checkpoints"}); err == nil || !strings.Contains(err.Error(), "dependency conflict") {
		t.Fatalf("the real refresh must still be refused: %v", err)
	}
}

// A package directory can hold an .ailang/cache with temp paths and timestamps:
// until v1.6 the interface measurement itself wrote a compile cache there, and
// nothing removes those. The digest must ignore it, or identical sources never digest the same: a no-op
// checkpoint would advance HEAD and a revert could never re-promote the old
// checkpoint. The Sprint 3 tests stubbed the measurement and missed this; the
// swarm pilot's revert step found it (2026-12-06).
//
// Red mutation (measured): stop skipping .ailang/ in pkg.CheckpointDigest; the
// second checkpoint advances HEAD and the revert lands on a new digest.
func TestCheckpointDigestIgnoresBuildCache(t *testing.T) {
	ws := checkpointWorkspace(t)
	stub := measureCheckpoint
	n := 0
	measureCheckpoint = func(dir string, m *pkg.PackageManifest) (string, []string, error) {
		n++ // as the measurer of v1.6 did: a cache that differs on every run
		writeFiles(t, filepath.Join(dir, ".ailang", "cache", "compile"), map[string]string{"manifest.json": fmt.Sprintf(`{"staging":%q,"run":%d}`, dir, n)})
		return stub(dir, m)
	}
	base := filepath.Join(ws, "base")
	first := mustCheckpoint(t, base)

	again := mustCheckpoint(t, base)
	if again.Digest != first.Digest || again.Publish.HeadAdvanced {
		t.Fatalf("identical sources: digest %s then %s (HEAD advanced: %v)", first.Digest, again.Digest, again.Publish.HeadAdvanced)
	}

	writeFiles(t, base, map[string]string{"util.ail": baseUtil + "export pure func thrice(x: int) -> int = x * 3\n"})
	changed := mustCheckpoint(t, base)
	if changed.Digest == first.Digest {
		t.Fatal("a real change kept the digest")
	}
	writeFiles(t, base, map[string]string{"util.ail": baseUtil})
	reverted := mustCheckpoint(t, base)
	if reverted.Digest != first.Digest || !reverted.Publish.HeadAdvanced || reverted.Publish.Created {
		t.Fatalf("revert: digest %s (want %s), head advanced %v, created %v", reverted.Digest, first.Digest, reverted.Publish.HeadAdvanced, reverted.Publish.Created)
	}
}

// A package with no dependencies is the bottom of every refresh cascade. Its
// dry run must still be a dry run: report nothing to refresh, in JSON when
// asked, and write no lock. It used to print the plain "No dependencies"
// text and generate ailang.lock. Found by the swarm harness's cascade
// (2026-12-06).
//
// Red mutation (measured): drop the dry-run branch in pkgLockCommand's
// no-dependencies path; the output is not JSON and the lock is written.
func TestRefreshDryRunWithoutDependencies(t *testing.T) {
	ws := checkpointWorkspace(t)
	base := filepath.Join(ws, "base")
	_ = os.Remove(filepath.Join(base, pkg.LockFileName))
	t.Chdir(base)

	var cmdErr error
	out := captureStdout(t, func() { cmdErr = pkgLockCommand([]string{"--refresh-checkpoints", "--dry-run", "--json"}) })
	if cmdErr != nil {
		t.Fatal(cmdErr)
	}
	var rep refreshReport
	if err := json.Unmarshal([]byte(out), &rep); err != nil {
		t.Fatalf("not JSON: %v\n%s", err, out)
	}
	if rep.Dependencies == nil || len(rep.Dependencies) != 0 || rep.Written {
		t.Fatalf("want an empty, unwritten report; got %+v", rep)
	}
	if _, err := os.Stat(filepath.Join(base, pkg.LockFileName)); !os.IsNotExist(err) {
		t.Fatalf("the dry run wrote %s (stat err %v)", pkg.LockFileName, err)
	}
	if err := pkgLockCommand([]string{"--refresh-checkpoints", "--dry-run"}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(base, pkg.LockFileName)); !os.IsNotExist(err) {
		t.Fatal("the text dry run wrote the lock")
	}
}
