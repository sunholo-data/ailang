//go:build !ailang_lang

package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/ops/messaging"
	"github.com/sunholo-data/ailang/internal/pkg"
)

// M-PKG-PARALLEL-AGENTS Sprint 3, M3 + M4: pkg checkpoint and checkpoint
// resolution, over a three-package chain app -> core -> base where every
// path dependency resolves to a checkpoint.

const (
	baseUtil   = "module cp/base/util\nexport pure func twice(x: int) -> int = x * 2\n"
	coreCalc   = "module cp/core/calc\nimport pkg/cp/base/util (twice)\nexport pure func quad(x: int) -> int = twice(twice(x))\n"
	appMain    = "module cp/app/main\nimport pkg/cp/core/calc (quad)\nexport pure func main() -> int = quad(1)\n"
	typeError  = "module cp/base/util\nexport pure func twice(x: int) -> int = \"not an int\"\n"
	coreBroken = "module cp/core/calc\nexport pure func quad(x: int) -> int = true\n"
)

// Command-table declarations for the authority and confinement tests.
// checkpoint writes the store under ~/.ailang, so a confined agent is refused;
// checkpoints only reads (and errors when there is no history).
func init() {
	pkgVerbAuthority["checkpoint"] = []pkg.Authority{pkg.AuthHomeWrite}
	pkgVerbAuthority["checkpoints"] = nil
	pkgVerbMatrix["checkpoint"] = []matrixRow{{args: []string{"pkg", "checkpoint", "--dry-run"}, kind: mustRefuse}}
	pkgVerbMatrix["checkpoints"] = []matrixRow{{args: []string{"pkg", "checkpoints", "--json"}, kind: anyExit}}
}

func cpManifest(name, module string, deps ...string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "[package]\nname = %q\nversion = \"0.1.0\"\nedition = \"1\"\n[exports]\nmodules = [%q]\n", name, module)
	if len(deps) > 0 {
		b.WriteString("[dependencies]\n")
		for _, d := range deps {
			fmt.Fprintf(&b, "%q = { path = \"../%s\", resolve = \"checkpoint\" }\n", d, strings.TrimPrefix(d, "cp/"))
		}
	}
	b.WriteString("[effects]\nmax = []\n")
	return b.String()
}

// checkpointWorkspace isolates the store and stubs the interface measurement
// (production runs this binary as a subprocess) with a deterministic one: the
// contracts marker plus every export line.
func checkpointWorkspace(t *testing.T) (ws string) {
	t.Helper()
	t.Setenv("AILANG_CHECKPOINT_ROOT", t.TempDir())
	old := measureCheckpoint
	measureCheckpoint = func(dir string, _ *pkg.PackageManifest) (string, []string, error) {
		sigs := []string{messaging.SignatureContractsMarker}
		files, _ := filepath.Glob(filepath.Join(dir, "*.ail"))
		for _, f := range files {
			data, _ := os.ReadFile(f)
			for _, line := range strings.Split(string(data), "\n") {
				if strings.HasPrefix(line, "export") {
					sigs = append(sigs, line)
				}
			}
		}
		sort.Strings(sigs)
		return fmt.Sprintf("sha256:%x", sha256.Sum256([]byte(strings.Join(sigs, "\n")))), sigs, nil
	}
	t.Cleanup(func() { measureCheckpoint = old })

	ws = t.TempDir()
	writeFiles(t, filepath.Join(ws, "base"), map[string]string{"ailang.toml": cpManifest("cp/base", "cp/base/util"), "util.ail": baseUtil})
	writeFiles(t, filepath.Join(ws, "core"), map[string]string{"ailang.toml": cpManifest("cp/core", "cp/core/calc", "cp/base"), "calc.ail": coreCalc})
	writeFiles(t, filepath.Join(ws, "app"), map[string]string{"ailang.toml": cpManifest("cp/app", "cp/app/main", "cp/core"), "main.ail": appMain})
	return ws
}

func mustCheckpoint(t *testing.T, dir string) *checkpointOutcome {
	t.Helper()
	out, err := runPkgCheckpoint(checkpointOptions{dir: dir})
	if err != nil {
		t.Fatalf("pkg checkpoint %s: %v", filepath.Base(dir), err)
	}
	return out
}

func lockDir(t *testing.T, dir string, refresh bool) *pkg.LockFile {
	t.Helper()
	lf, err := tryLock(dir, refresh)
	if err != nil {
		t.Fatalf("lock %s: %v", filepath.Base(dir), err)
	}
	return lf
}

func tryLock(dir string, refresh bool) (*pkg.LockFile, error) {
	m, err := pkg.LoadManifest(dir)
	if err != nil {
		return nil, err
	}
	var prev *pkg.LockFile
	if _, sErr := os.Stat(filepath.Join(dir, pkg.LockFileName)); sErr == nil {
		if prev, err = pkg.LoadLockFile(dir); err != nil {
			return nil, err
		}
	}
	resolved, err := pkg.ResolveDependenciesOpts(m, dir, prev, refresh)
	if err != nil {
		return nil, err
	}
	lf := pkg.NewLockFile(pkg.LockedFromResolved(resolved), "test")
	return lf, lf.Save(dir)
}

// buildChain checkpoints base, locks + checkpoints core, locks app.
func buildChain(t *testing.T, ws string) {
	t.Helper()
	mustCheckpoint(t, filepath.Join(ws, "base"))
	lockDir(t, filepath.Join(ws, "core"), false)
	mustCheckpoint(t, filepath.Join(ws, "core"))
	lockDir(t, filepath.Join(ws, "app"), false)
}

// TST-PKGPAR-07, TST-PKGPAR-20, TST-PKGPAR-22: a checkpoint-resolved
// dependent stays green while its dependencies are red live, and nothing in
// the chain is read from a live directory.
func TestPkgCheckpointDependentGreenWhileLiveRed(t *testing.T) {
	ws := checkpointWorkspace(t)
	buildChain(t, ws)
	app := filepath.Join(ws, "app")

	lf, err := pkg.LoadLockFile(app)
	if err != nil {
		t.Fatal(err)
	}
	if lf.Schema != pkg.LockFileSchemaV2 || len(lf.Packages) != 2 {
		t.Fatalf("app lock: schema %s, %d entries; want v2 with core and its pinned base", lf.Schema, len(lf.Packages))
	}
	for _, e := range lf.Packages {
		if !e.IsCheckpoint() {
			t.Fatalf("%s locked live in app: %+v", e.Name, e)
		}
	}
	// TST-PKGPAR-20: the core snapshot pins base by digest and store dir.
	core, _ := lf.FindPackage("cp/core")
	inner, err := pkg.LoadLockFile(core.CheckpointDir)
	if err != nil {
		t.Fatal(err)
	}
	if b, ok := inner.FindPackage("cp/base"); !ok || b.CheckpointDigest == "" || strings.Contains(b.Path, "..") {
		t.Fatalf("core's snapshot lock names base live: %+v", b)
	}

	if err := validateCheckpointSnapshot(app); err != nil {
		t.Fatalf("app red before any edit: %v", err)
	}
	// TST-PKGPAR-07/22: base and core go red live; app stays green.
	writeFiles(t, filepath.Join(ws, "base"), map[string]string{"util.ail": typeError})
	writeFiles(t, filepath.Join(ws, "core"), map[string]string{"calc.ail": coreBroken})
	if err := validateCheckpointSnapshot(app); err != nil {
		t.Fatalf("app went red with its dependencies red live: %v", err)
	}
	// Stronger: the live directories need not exist at all.
	if err := os.Rename(filepath.Join(ws, "base"), filepath.Join(ws, "base-gone")); err != nil {
		t.Fatal(err)
	}
	if err := validateCheckpointSnapshot(app); err != nil {
		t.Fatalf("app read base's live directory: %v", err)
	}
}

// TST-PKGPAR-08: no checkpoint -> MOD019 naming `ailang pkg checkpoint`; a
// deleted checkpoint is MOD019 at check time; red code publishes nothing.
func TestPkgCheckpointMissingAndRed(t *testing.T) {
	ws := checkpointWorkspace(t)
	core := filepath.Join(ws, "core")
	if _, err := tryLock(core, false); err == nil || !strings.Contains(err.Error(), "MOD019") || !strings.Contains(err.Error(), "ailang pkg checkpoint") {
		t.Fatalf("lock without a checkpoint: %v", err)
	}

	base := filepath.Join(ws, "base")
	writeFiles(t, base, map[string]string{"util.ail": typeError})
	if _, err := runPkgCheckpoint(checkpointOptions{dir: base}); err == nil || !strings.Contains(err.Error(), "nothing published") {
		t.Fatalf("red base: %v", err)
	}
	store, _ := pkg.StoreForPackage(base)
	if h, _ := store.Head("cp/base"); h != nil {
		t.Fatalf("red code moved HEAD: %+v", h)
	}
	if entries, _ := os.ReadDir(store.PackageDir("cp/base")); len(entries) != 0 {
		t.Fatalf("red code left %d entries in the store", len(entries))
	}

	writeFiles(t, base, map[string]string{"util.ail": baseUtil})
	buildChain(t, ws)
	lf, _ := pkg.LoadLockFile(filepath.Join(ws, "app"))
	c, _ := lf.FindPackage("cp/core")
	if err := os.RemoveAll(c.CheckpointDir); err != nil {
		t.Fatal(err)
	}
	if err := validateCheckpointSnapshot(filepath.Join(ws, "app")); err == nil || !strings.Contains(err.Error(), "MOD019") {
		t.Fatalf("deleted checkpoint must be MOD019, got %v", err)
	}
}

// TST-PKGPAR-17: the published bytes are the snapshot's; a live edit after
// the snapshot cannot reach them, and one before it is checked.
func TestPkgCheckpointValidatesTheSnapshotNotLive(t *testing.T) {
	ws := checkpointWorkspace(t)
	base := filepath.Join(ws, "base")
	t.Cleanup(func() { checkpointAfterSnapshot = func(string) {} })

	checkpointAfterSnapshot = func(dir string) {
		writeFiles(t, dir, map[string]string{"util.ail": typeError})
	}
	out, err := runPkgCheckpoint(checkpointOptions{dir: base})
	if err != nil {
		t.Fatalf("edit after the snapshot must not affect it: %v", err)
	}
	got, _ := os.ReadFile(filepath.Join(out.Publish.Dir, "util.ail"))
	if string(got) != baseUtil {
		t.Fatalf("published bytes are not the snapshot's:\n%s", got)
	}

	// The live tree is now red: the next checkpoint publishes nothing.
	checkpointAfterSnapshot = func(string) {}
	if _, err := runPkgCheckpoint(checkpointOptions{dir: base}); err == nil {
		t.Fatal("red live tree at snapshot time published")
	}
	store, _ := pkg.StoreForPackage(base)
	if h, _ := store.Head("cp/base"); h.Digest != out.Digest || h.Seq != 1 {
		t.Fatalf("HEAD moved: %+v", h)
	}
}

// TST-PKGPAR-21: a manifest-only change, or a re-pinned dependency, is a new
// digest; --dry-run reports "deps changed", classed U, and publishes nothing.
func TestPkgCheckpointClosureChangeIsNewDigest(t *testing.T) {
	ws := checkpointWorkspace(t)
	buildChain(t, ws)
	base, core := filepath.Join(ws, "base"), filepath.Join(ws, "core")
	store, _ := pkg.StoreForPackage(core)
	before, _ := store.Head("cp/core")

	// base changes body only; core re-pins it with identical source.
	writeFiles(t, base, map[string]string{"util.ail": strings.Replace(baseUtil, "x * 2", "x + x", 1)})
	mustCheckpoint(t, base)
	lockDir(t, core, true)
	dry, err := runPkgCheckpoint(checkpointOptions{dir: core, dryRun: true})
	if err != nil {
		t.Fatal(err)
	}
	if dry.Digest == before.Digest || !dry.DepsDiff || dry.Class != "U" || dry.Publish != nil {
		t.Fatalf("re-pinned closure: %+v", dry)
	}
	if h, _ := store.Head("cp/core"); h.Digest != before.Digest {
		t.Fatal("--dry-run moved HEAD")
	}
	var buf bytes.Buffer
	printCheckpointOutcome(&buf, dry, true)
	if !strings.Contains(buf.String(), "class vs HEAD: U, deps changed") {
		t.Fatalf("dry-run report:\n%s", buf.String())
	}

	// A manifest-only edit is a new checkpoint too.
	pub := mustCheckpoint(t, core)
	data, _ := os.ReadFile(filepath.Join(core, "ailang.toml"))
	writeFiles(t, core, map[string]string{"ailang.toml": strings.Replace(string(data), "edition = \"1\"\n", "edition = \"1\"\ndescription = \"quadruples\"\n", 1)})
	again := mustCheckpoint(t, core)
	if again.Digest == pub.Digest || !again.Publish.Created {
		t.Fatalf("manifest-only change was not a new checkpoint: %+v", again.Publish)
	}
}

// TST-PKGPAR-22 (second half): a path dependency that resolves live is MOD021.
func TestPkgCheckpointLiveDependencyRefused(t *testing.T) {
	ws := checkpointWorkspace(t)
	mustCheckpoint(t, filepath.Join(ws, "base"))
	core := filepath.Join(ws, "core")
	data, _ := os.ReadFile(filepath.Join(core, "ailang.toml"))
	writeFiles(t, core, map[string]string{"ailang.toml": strings.Replace(string(data), ", resolve = \"checkpoint\"", "", 1)})
	lockDir(t, core, false)
	_, err := runPkgCheckpoint(checkpointOptions{dir: core})
	if err == nil || !strings.Contains(err.Error(), "MOD021") || !strings.Contains(err.Error(), "cp/base") || !strings.Contains(err.Error(), `resolve = "checkpoint"`) {
		t.Fatalf("live path dependency: %v", err)
	}
}

// M4: plain `lock` keeps the locked checkpoint; --refresh-checkpoints moves
// to HEAD; --dry-run reports the class and writes nothing; and two refreshes
// with the same HEAD write identical entries (TST-PKGPAR-18, lock half).
func TestLockRefreshCheckpoints(t *testing.T) {
	ws := checkpointWorkspace(t)
	buildChain(t, ws)
	core, app := filepath.Join(ws, "core"), filepath.Join(ws, "app")
	locked, _ := pkg.LoadLockFile(app)
	was, _ := locked.FindPackage("cp/core")

	writeFiles(t, core, map[string]string{"calc.ail": coreCalc + "export pure func octo(x: int) -> int = quad(twice(x))\n"})
	mustCheckpoint(t, core)

	if lf := lockDir(t, app, false); mustFind(t, lf, "cp/core").CheckpointDigest != was.CheckpointDigest {
		t.Fatal("plain lock advanced a checkpoint dependency")
	}
	before, _ := os.ReadFile(filepath.Join(app, pkg.LockFileName))
	m, _ := pkg.LoadManifest(app)
	prev, _ := pkg.LoadLockFile(app)
	resolved, err := pkg.ResolveDependenciesOpts(m, app, prev, true)
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := reportCheckpointRefresh(&buf, prev, resolved, nil, false); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(buf.String(), "class B") || !strings.Contains(buf.String(), "+ export pure func octo") {
		t.Fatalf("refresh dry-run report:\n%s", buf.String())
	}
	if after, _ := os.ReadFile(filepath.Join(app, pkg.LockFileName)); !bytes.Equal(before, after) {
		t.Fatal("dry run wrote the lock")
	}

	first := lockDir(t, app, true)
	if mustFind(t, first, "cp/core").CheckpointDigest == was.CheckpointDigest {
		t.Fatal("refresh did not advance to HEAD")
	}
	second := lockDir(t, app, true)
	a, _ := json.Marshal(first.Packages)
	b, _ := json.Marshal(second.Packages)
	if !bytes.Equal(a, b) {
		t.Fatalf("two refreshes with one HEAD differ:\n%s\n%s", a, b)
	}
}

func mustFind(t *testing.T, lf *pkg.LockFile, name string) *pkg.LockedPackage {
	t.Helper()
	e, ok := lf.FindPackage(name)
	if !ok {
		t.Fatalf("%s not in lock", name)
	}
	return e
}

// TST-PKGPAR-15 (in-process half): a dependent re-locking and checking in a
// loop while its dependency publishes checkpoints never fails and never reads
// a partial checkpoint. The 200-checkpoint multi-process run is M7's script.
func TestCheckpointResolutionDuringPublishes(t *testing.T) {
	ws := checkpointWorkspace(t)
	buildChain(t, ws)
	core, app := filepath.Join(ws, "core"), filepath.Join(ws, "app")
	store, _ := pkg.StoreForPackage(core)
	coreLock, _ := pkg.LoadLockFile(core)
	pins, entries, err := pkg.PinCheckpointClosure(mustManifest(t, core), coreLock)
	if err != nil {
		t.Fatal(err)
	}

	done := make(chan error, 1)
	go func() {
		for i := 0; i < 40; i++ {
			dir, err := store.NewStaging("cp/core")
			if err != nil {
				done <- err
				return
			}
			body := coreCalc + fmt.Sprintf("export pure func k%d() -> int = %d\n", i%2, i)
			os.WriteFile(filepath.Join(dir, "ailang.toml"), []byte(cpManifest("cp/core", "cp/core/calc", "cp/base")), 0o644)
			os.WriteFile(filepath.Join(dir, "calc.ail"), []byte(body), 0o644)
			if err := pkg.NewLockFile(entries, "test").Save(dir); err != nil {
				done <- err
				return
			}
			if _, err := store.Publish("cp/core", dir, pkg.CheckpointMeta{Version: "0.1.0", Closure: pins}); err != nil {
				done <- err
				return
			}
		}
		done <- nil
	}()
	checks := 0
	for running := true; running; {
		select {
		case err := <-done:
			if err != nil {
				t.Fatal(err)
			}
			running = false
		default:
		}
		if _, err := tryLock(app, true); err != nil {
			t.Fatalf("lock during publishes (after %d checks): %v", checks, err)
		}
		if err := validateCheckpointSnapshot(app); err != nil {
			t.Fatalf("check during publishes (after %d checks): %v", checks, err)
		}
		checks++
	}
	if checks < 2 {
		t.Logf("only %d checks overlapped the publishes", checks)
	}
}

func mustManifest(t *testing.T, dir string) *pkg.PackageManifest {
	t.Helper()
	m, err := pkg.LoadManifest(dir)
	if err != nil {
		t.Fatal(err)
	}
	return m
}
