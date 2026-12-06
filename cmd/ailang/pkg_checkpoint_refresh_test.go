package main

import (
	"bytes"
	"encoding/json"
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
	if err := reportCheckpointRefresh(&js, prev, resolved, true); err != nil {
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
	if err := reportCheckpointRefresh(&txt, prev, resolved, false); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(txt.String(), "class C") || !strings.Contains(txt.String(), "- export pure func quad(") {
		t.Fatalf("text report changed:\n%s", txt.String())
	}
	if after, _ := os.ReadFile(filepath.Join(app, pkg.LockFileName)); !bytes.Equal(before, after) {
		t.Fatal("dry run wrote the lock")
	}
}
