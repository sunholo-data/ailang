package pkg

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// M-PKG-PARALLEL-AGENTS Sprint 3, M2: the content-addressed checkpoint store.

func newTestStore(t *testing.T) *CheckpointStore {
	t.Helper()
	return &CheckpointStore{Root: filepath.Join(t.TempDir(), "store", "checkout")}
}

// stage writes files into a fresh staging dir for pkgName and returns it.
func stage(t *testing.T, s *CheckpointStore, pkgName string, files map[string]string) string {
	t.Helper()
	dir, err := s.NewStaging(pkgName)
	if err != nil {
		t.Fatal(err)
	}
	for rel, body := range files {
		p := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func coreFiles(v int) map[string]string {
	return map[string]string{
		"ailang.toml": "[package]\nname = \"demo/core\"\nversion = \"0.1.0\"\nedition = \"1\"\n",
		"lib.ail":     fmt.Sprintf("module demo/core/lib\nexport pure func value() -> int = %d\n", v),
	}
}

func publish(t *testing.T, s *CheckpointStore, v int) *CheckpointPublish {
	t.Helper()
	res, err := s.Publish("demo/core", stage(t, s, "demo/core", coreFiles(v)), CheckpointMeta{Package: "demo/core", Version: "0.1.0"})
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func TestCheckpointPublishAndVerify(t *testing.T) {
	s := newTestStore(t)
	res := publish(t, s, 1)
	if !res.Created || !res.HeadAdvanced || !strings.HasPrefix(res.Digest, "sha256:") {
		t.Fatalf("first publish: %+v", res)
	}
	head, err := s.Head("demo/core")
	if err != nil || head == nil || head.Digest != res.Digest || head.Seq != 1 || head.PrevDigest != "" {
		t.Fatalf("head after first publish: %+v %v", head, err)
	}
	meta, err := VerifyCheckpoint(res.Dir, res.Digest)
	if err != nil {
		t.Fatalf("verify fresh checkpoint: %v", err)
	}
	if meta.Digest != res.Digest || meta.Package != "demo/core" {
		t.Fatalf("meta: %+v", meta)
	}
	if entries, _ := os.ReadDir(s.PackageDir("demo/core")); len(entries) != 3 { // digest dir, HEAD, HEAD.log; no temp dir left
		var names []string
		for _, e := range entries {
			names = append(names, e.Name())
		}
		t.Fatalf("store dir holds %v, want <digest>, HEAD, HEAD.log and no temp dirs", names)
	}
}

// Identical inputs publish nothing and leave HEAD unmoved.
func TestCheckpointIdenticalInputsPublishNothing(t *testing.T) {
	s := newTestStore(t)
	first := publish(t, s, 1)
	again := publish(t, s, 1)
	if again.Created || again.HeadAdvanced || again.Digest != first.Digest {
		t.Fatalf("identical republish: %+v", again)
	}
	if head, _ := s.Head("demo/core"); head.Seq != 1 {
		t.Fatalf("HEAD moved on an identical republish: %+v", head)
	}
	if entries, _ := os.ReadDir(s.PackageDir("demo/core")); len(entries) != 3 {
		t.Fatalf("temp dir left behind: %d entries", len(entries))
	}
}

// Reverting the live source to content already in the store re-promotes that
// checkpoint: HEAD follows the package, not the set of directories.
func TestCheckpointRevertRepromotes(t *testing.T) {
	s := newTestStore(t)
	a := publish(t, s, 1)
	publish(t, s, 2)
	back := publish(t, s, 1)
	if back.Created || !back.HeadAdvanced || back.Digest != a.Digest {
		t.Fatalf("revert to stored content: %+v", back)
	}
	if head, _ := s.Head("demo/core"); head.Digest != a.Digest || head.Seq != 3 {
		t.Fatalf("HEAD after revert: %+v", head)
	}
}

// The digest covers the pinned closure: a manifest-only change, or a
// re-pinned dependency, is a new checkpoint (TST-PKGPAR-21's store half).
func TestCheckpointDigestCoversClosure(t *testing.T) {
	s := newTestStore(t)
	files := coreFiles(1)
	d1, err := CheckpointDigest(stage(t, s, "demo/core", files), nil)
	if err != nil {
		t.Fatal(err)
	}
	pinned := []PinnedDependency{{Name: "demo/base", Version: "0.1.0", Source: "path", ContentHash: "sha256:x", CheckpointDigest: "sha256:base1"}}
	d2, _ := CheckpointDigest(stage(t, s, "demo/core", files), pinned)
	pinned[0].CheckpointDigest = "sha256:base2"
	d3, _ := CheckpointDigest(stage(t, s, "demo/core", files), pinned)
	if d1 == d2 || d2 == d3 {
		t.Fatalf("closure not in digest: %s %s %s", d1, d2, d3)
	}
	// The absolute store directory is where a pin lives, not what it is.
	pinned[0].CheckpointDir = "/elsewhere"
	if d4, _ := CheckpointDigest(stage(t, s, "demo/core", files), pinned); d4 != d3 {
		t.Fatal("digest depends on the pinned dependency's store location")
	}
}

// TST-PKGPAR-18 (store half): HEAD selection ignores directory mtimes and
// CHECKPOINT.json times; only HEAD names the newest checkpoint.
func TestCheckpointHeadIgnoresTimes(t *testing.T) {
	s := newTestStore(t)
	older := publish(t, s, 1)
	newer := publish(t, s, 2)
	future := time.Now().Add(48 * time.Hour)
	if err := os.Chtimes(older.Dir, future, future); err != nil {
		t.Fatal(err)
	}
	metaPath := filepath.Join(older.Dir, CheckpointMetaFile)
	var m map[string]any
	data, _ := os.ReadFile(metaPath)
	_ = json.Unmarshal(data, &m)
	m["created_at"] = future.UTC().Format(time.RFC3339)
	data, _ = json.Marshal(m)
	_ = os.WriteFile(metaPath, data, 0o644)
	_ = os.Chtimes(metaPath, future, future)

	head, err := s.Head("demo/core")
	if err != nil || head.Digest != newer.Digest {
		t.Fatalf("HEAD = %+v, want %s (times must not decide)", head, newer.Digest)
	}
	// CHECKPOINT.json's time is metadata, not an input: the edit above leaves
	// the older checkpoint verifiable.
	if _, err := VerifyCheckpoint(older.Dir, older.Digest); err != nil {
		t.Fatalf("time-only edit broke verification: %v", err)
	}
}

// A file altered after publish, a missing CHECKPOINT.json, a wrong expected
// digest or a missing pinned dependency is corrupt; a missing directory is
// missing. Neither is ever served.
func TestCheckpointVerifyRefusals(t *testing.T) {
	s := newTestStore(t)
	res := publish(t, s, 1)

	if _, err := VerifyCheckpoint(filepath.Join(s.PackageDir("demo/core"), "sha256-nope"), "sha256:nope"); !isCheckpointCode(err, CheckpointMissing) || !strings.Contains(err.Error(), "ailang pkg checkpoint") {
		t.Fatalf("missing dir: %v", err)
	}
	if _, err := VerifyCheckpoint(res.Dir, "sha256:other"); !isCheckpointCode(err, CheckpointCorrupt) {
		t.Fatalf("wrong digest: %v", err)
	}
	lib := filepath.Join(res.Dir, "lib.ail")
	orig, _ := os.ReadFile(lib)
	_ = os.WriteFile(lib, append(orig, []byte("-- edited\n")...), 0o644)
	if _, err := VerifyCheckpoint(res.Dir, res.Digest); !isCheckpointCode(err, CheckpointCorrupt) {
		t.Fatalf("altered file: %v", err)
	}
	_ = os.WriteFile(lib, orig, 0o644)
	if _, err := VerifyCheckpoint(res.Dir, res.Digest); err != nil {
		t.Fatalf("restored file should verify: %v", err)
	}

	pinned := []PinnedDependency{{Name: "demo/base", Version: "0.1.0", Source: "path", ContentHash: "sha256:x", CheckpointDigest: "sha256:b", CheckpointDir: filepath.Join(t.TempDir(), "gone")}}
	withDep, err := s.Publish("demo/core", stage(t, s, "demo/core", coreFiles(7)), CheckpointMeta{Package: "demo/core", Version: "0.1.0", Closure: pinned})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := VerifyCheckpoint(withDep.Dir, withDep.Digest); !isCheckpointCode(err, CheckpointCorrupt) || !strings.Contains(err.Error(), "demo/base") {
		t.Fatalf("missing pinned dependency: %v", err)
	}

	_ = os.Remove(filepath.Join(res.Dir, CheckpointMetaFile))
	if _, err := VerifyCheckpoint(res.Dir, res.Digest); !isCheckpointCode(err, CheckpointCorrupt) {
		t.Fatalf("missing CHECKPOINT.json: %v", err)
	}
}

func isCheckpointCode(err error, code string) bool {
	var ce *CheckpointError
	return errors.As(err, &ce) && ce.Code == code
}

// TST-PKGPAR-25: concurrent publishers with different content all land, the
// HEAD log's prev_digest chain is one total order holding every published
// digest, and no seq repeats.
func TestCheckpointConcurrentPublishersTotalOrder(t *testing.T) {
	s := newTestStore(t)
	const writers, rounds = 2, 15
	var wg sync.WaitGroup
	errs := make(chan error, writers*rounds)
	for w := 0; w < writers; w++ {
		wg.Add(1)
		go func(w int) {
			defer wg.Done()
			for r := 0; r < rounds; r++ {
				dir, err := s.NewStaging("demo/core")
				if err == nil {
					for rel, body := range coreFiles(1000*(w+1) + r) {
						if err = os.WriteFile(filepath.Join(dir, rel), []byte(body), 0o644); err != nil {
							break
						}
					}
				}
				if err == nil {
					_, err = s.Publish("demo/core", dir, CheckpointMeta{Package: "demo/core", Version: "0.1.0"})
				}
				if err != nil {
					errs <- err
				}
			}
		}(w)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatalf("publisher: %v", err)
	}

	log, err := s.History("demo/core")
	if err != nil {
		t.Fatal(err)
	}
	if len(log) != writers*rounds {
		t.Fatalf("history has %d records, want %d (a digest dropped out)", len(log), writers*rounds)
	}
	seen := map[string]bool{}
	for i, rec := range log {
		if rec.Seq != i+1 {
			t.Fatalf("record %d has seq %d: seqs must be 1..n with no repeat", i, rec.Seq)
		}
		want := ""
		if i > 0 {
			want = log[i-1].Digest
		}
		if rec.PrevDigest != want {
			t.Fatalf("record %d prev_digest %q, want %q: chain broken", i, rec.PrevDigest, want)
		}
		if seen[rec.Digest] {
			t.Fatalf("digest %s published twice", rec.Digest)
		}
		seen[rec.Digest] = true
	}
	if head, _ := s.Head("demo/core"); head.Digest != log[len(log)-1].Digest || head.Seq != len(log) {
		t.Fatalf("HEAD %+v is not the end of the chain", head)
	}
}

// A HEAD.lock that outlives the timeout is reported with its path and age,
// never broken silently.
func TestCheckpointStaleHeadLockReported(t *testing.T) {
	s := newTestStore(t)
	s.LockTimeout = 200 * time.Millisecond
	publish(t, s, 1)
	lock := filepath.Join(s.PackageDir("demo/core"), "HEAD.lock")
	if err := os.WriteFile(lock, []byte("held"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := s.Publish("demo/core", stage(t, s, "demo/core", coreFiles(2)), CheckpointMeta{Package: "demo/core", Version: "0.1.0"})
	if err == nil || !strings.Contains(err.Error(), "HEAD.lock") {
		t.Fatalf("want a reported lock, got %v", err)
	}
	if _, statErr := os.Stat(lock); statErr != nil {
		t.Fatal("the lock was broken")
	}
	if head, _ := s.Head("demo/core"); head.Seq != 1 {
		t.Fatalf("HEAD moved without the lock: %+v", head)
	}
}

func TestCheckoutID(t *testing.T) {
	a, b := t.TempDir(), t.TempDir()
	idA, err := CheckoutID(a)
	if err != nil {
		t.Fatal(err)
	}
	idA2, _ := CheckoutID(a)
	idB, _ := CheckoutID(b)
	if idA != idA2 || idA == idB || len(idA) != 64 {
		t.Fatalf("checkout IDs: %q %q %q", idA, idA2, idB)
	}
	// Inside git, every package of one checkout shares the top level's ID.
	if _, err := gitCommand(".", "rev-parse", "--show-toplevel").Output(); err != nil {
		t.Skip("test tree is not a git checkout")
	}
	here, _ := CheckoutID(".")
	parent, _ := CheckoutID("..")
	if here != parent {
		t.Fatalf("two directories of one checkout got different IDs: %s %s", here, parent)
	}
}

func TestCheckpointRootOverride(t *testing.T) {
	root := t.TempDir()
	t.Setenv("AILANG_CHECKPOINT_ROOT", root)
	pkgDir := t.TempDir()
	s, err := StoreForPackage(pkgDir)
	if err != nil {
		t.Fatal(err)
	}
	id, _ := CheckoutID(pkgDir)
	if s.Root != filepath.Join(root, id) {
		t.Fatalf("store root %q, want %q", s.Root, filepath.Join(root, id))
	}
	if !strings.HasSuffix(filepath.ToSlash(s.PackageDir("demo/core")), "/demo/core") {
		t.Fatalf("package dir layout: %s", s.PackageDir("demo/core"))
	}
}
