package pkg

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/sunholo-data/ailang/internal/config"
	ailerrors "github.com/sunholo-data/ailang/internal/errors"
	"github.com/sunholo-data/ailang/internal/statedir"
)

// The checkpoint store (M-PKG-PARALLEL-AGENTS C2, ruling D3: a separate
// content-addressed store). A checkpoint is an immutable snapshot of a package
// that passed its own check; a dependent with resolve = "checkpoint" builds
// from it instead of the sibling's live source, so an agent mid-edit in that
// sibling cannot break the dependent.
//
// Layout: <root>/<checkout-id>/<vendor>/<name>/
//
//	<digest-hex>/      one directory per checkpoint, never modified after publish
//	HEAD               the current checkpoint {seq, digest, prev_digest}
//	HEAD.log           every HEAD record, in seq order (the history)
//	HEAD.lock          held while HEAD advances (O_CREATE|O_EXCL)
//	.tmp-*             a checkpoint being staged
//
// The store lies outside every package directory: any .ail file under a
// package changes the content hash the store is keyed by (design V20).

// CheckpointMetaFile is written into each checkpoint directory, last.
const CheckpointMetaFile = "CHECKPOINT.json"

// CheckpointMetaSchema identifies CHECKPOINT.json.
const CheckpointMetaSchema = "ailang.checkpoint/v1"

// Checkpoint error codes. A checkpoint is never served unverified, and there
// is no fallback to live source.
const (
	CheckpointMissing = ailerrors.MOD019 // the locked checkpoint directory does not exist
	CheckpointCorrupt = ailerrors.MOD020 // the directory does not hash to its digest, or lacks metadata or a pinned dependency
	CheckpointLiveDep = ailerrors.MOD021 // pkg checkpoint: a path dependency would resolve live
)

// CheckpointError carries a checkpoint error code.
type CheckpointError struct {
	Code string
	Msg  string
}

func (e *CheckpointError) Error() string { return e.Code + ": " + e.Msg }

func checkpointErr(code, format string, args ...any) error {
	return &CheckpointError{Code: code, Msg: fmt.Sprintf(format, args...)}
}

// PinnedDependency is one entry of a checkpoint's pinned closure: an immutable
// identity per dependency (a registry or git pin, or a dependency checkpoint).
type PinnedDependency struct {
	Name             string `json:"name"`
	Version          string `json:"version"`
	Source           string `json:"source"`
	ContentHash      string `json:"content_hash"`
	GitURL           string `json:"git_url,omitempty"`
	GitRev           string `json:"git_rev,omitempty"`
	CheckpointDigest string `json:"checkpoint_digest,omitempty"`
	// CheckpointDir is where the pinned checkpoint lives. Resolution from
	// inside a snapshot follows it and never derives a checkout ID. It is a
	// location, not an identity, so it is not part of the digest.
	CheckpointDir string `json:"checkpoint_dir,omitempty"`
}

// CheckpointMeta is CHECKPOINT.json. CreatedAt and Agent are metadata, never
// inputs: "newest" is defined by HEAD, never by time.
type CheckpointMeta struct {
	Schema        string             `json:"schema"`
	Package       string             `json:"package"`
	Version       string             `json:"version"`
	Digest        string             `json:"checkpoint_digest"`
	ContentHash   string             `json:"content_hash"`
	InterfaceHash string             `json:"interface_hash,omitempty"`
	Closure       []PinnedDependency `json:"closure"`
	Signatures    map[string]string  `json:"signatures,omitempty"`
	Agent         string             `json:"agent,omitempty"`
	CreatedAt     string             `json:"created_at"`
}

// CheckpointStore is one checkout's store: Root is <root>/<checkout-id>.
type CheckpointStore struct {
	Root string
	// LockTimeout bounds the wait for HEAD.lock; zero means 30s.
	LockTimeout time.Duration
}

// CheckoutID is the sha256 of the absolute git top level containing pkgDir,
// or of pkgDir itself outside git. Compute it from the source package, never
// from a snapshot (a snapshot sits outside any repo).
func CheckoutID(pkgDir string) (string, error) {
	abs, err := filepath.Abs(pkgDir)
	if err != nil {
		return "", err
	}
	if real, rErr := filepath.EvalSymlinks(abs); rErr == nil {
		abs = real
	}
	key := abs
	// gitCommand, not Git: outside a repo git's "not a git repository" is the
	// expected answer, not something to stream to the user.
	if out, gErr := gitCommand(abs, "rev-parse", "--show-toplevel").Output(); gErr == nil {
		if top := strings.TrimSpace(string(out)); top != "" {
			key = filepath.Clean(top)
		}
	}
	sum := sha256.Sum256([]byte(filepath.ToSlash(key)))
	return hex.EncodeToString(sum[:]), nil
}

// CheckpointsRoot is AILANG_CHECKPOINT_ROOT, else <state dir>/checkpoints.
func CheckpointsRoot() (string, error) {
	if r := config.CheckpointRoot(); r != "" {
		return filepath.Abs(r)
	}
	return statedir.Path("checkpoints")
}

// StoreForPackage returns the store of the checkout holding pkgDir.
func StoreForPackage(pkgDir string) (*CheckpointStore, error) {
	root, err := CheckpointsRoot()
	if err != nil {
		return nil, err
	}
	id, err := CheckoutID(pkgDir)
	if err != nil {
		return nil, err
	}
	return &CheckpointStore{Root: filepath.Join(root, id)}, nil
}

// PackageDir is <root>/<checkout-id>/<vendor>/<name>.
func (s *CheckpointStore) PackageDir(pkgName string) string {
	return filepath.Join(s.Root, filepath.FromSlash(pkgName))
}

// NewStaging creates a temp directory beside the package's checkpoints, on the
// same filesystem, so Publish can rename it into place.
func (s *CheckpointStore) NewStaging(pkgName string) (string, error) {
	dir := s.PackageDir(pkgName)
	if err := ensureDir(dir, "writing a package checkpoint", OperatorRemedy); err != nil {
		return "", err
	}
	return os.MkdirTemp(dir, ".tmp-")
}

// digestDirName drops the "sha256:" prefix: a colon is not a portable file name.
func digestDirName(digest string) string { return strings.TrimPrefix(digest, "sha256:") }

// CheckpointDigest hashes a checkpoint's inputs: every file in dir except
// CHECKPOINT.json, the snapshot's own lock (which carries a generation time)
// and the .ailang/ state directory, plus the pinned closure's identities.
// .ailang/ holds build output: measuring the interface compiles the snapshot
// and writes a cache there with temp paths and timestamps, so hashing it made
// identical sources digest differently on every checkpoint.
// stateDirName is a package's local state directory (compile caches); never a checkpoint input.
const stateDirName = ".ailang"

func CheckpointDigest(dir string, closure []PinnedDependency) (string, error) {
	h := sha256.New()
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, rErr := filepath.Rel(dir, path)
		if rErr != nil {
			return rErr
		}
		rel = filepath.ToSlash(rel)
		if d.IsDir() {
			if rel == stateDirName {
				return filepath.SkipDir
			}
			return nil
		}
		if rel == CheckpointMetaFile || rel == LockFileName {
			return nil
		}
		if !d.Type().IsRegular() {
			return fmt.Errorf("%s: checkpoints hold regular files only", rel)
		}
		data, rdErr := os.ReadFile(path)
		if rdErr != nil {
			return rdErr
		}
		fmt.Fprintf(h, "file %q %x\n", rel, sha256.Sum256(data))
		return nil
	})
	if err != nil {
		return "", err
	}
	pins := append([]PinnedDependency(nil), closure...)
	sort.Slice(pins, func(i, j int) bool { return pins[i].Name < pins[j].Name })
	for _, p := range pins {
		fmt.Fprintf(h, "dep %q %q %q %q %q %q %q\n", p.Name, p.Version, p.Source, p.ContentHash, p.GitURL, p.GitRev, p.CheckpointDigest)
	}
	return "sha256:" + hex.EncodeToString(h.Sum(nil)), nil
}

// CheckpointPublish reports what Publish did.
type CheckpointPublish struct {
	Digest       string
	Dir          string
	Created      bool // a new checkpoint directory was published
	HeadAdvanced bool // HEAD now names Digest and did not before
}

// Publish moves a staged snapshot into the store and advances HEAD to it.
// Identical inputs to HEAD publish nothing and leave HEAD alone. Content
// already in the store but not at HEAD (a revert) re-promotes that checkpoint.
// The staging directory is consumed in every case.
func (s *CheckpointStore) Publish(pkgName, staging string, meta CheckpointMeta) (res *CheckpointPublish, err error) {
	defer func() {
		if res == nil || !res.Created {
			_ = os.RemoveAll(staging)
		}
	}()
	pkgDir := s.PackageDir(pkgName)
	if filepath.Clean(filepath.Dir(staging)) != filepath.Clean(pkgDir) {
		return nil, fmt.Errorf("staging dir %s is not in %s (use NewStaging)", staging, pkgDir)
	}
	digest, err := CheckpointDigest(staging, meta.Closure)
	if err != nil {
		return nil, err
	}
	if meta.ContentHash == "" {
		if meta.ContentHash, err = ContentHash(staging); err != nil {
			return nil, err
		}
	}
	meta.Schema, meta.Package, meta.Digest = CheckpointMetaSchema, pkgName, digest
	if meta.CreatedAt == "" {
		meta.CreatedAt = time.Now().UTC().Format(time.RFC3339)
	}
	if meta.Closure == nil {
		meta.Closure = []PinnedDependency{}
	}
	data, err := json.MarshalIndent(meta, "", "  ")
	if err != nil {
		return nil, err
	}
	if err := os.WriteFile(filepath.Join(staging, CheckpointMetaFile), append(data, '\n'), 0o644); err != nil {
		return nil, err
	}

	res = &CheckpointPublish{Digest: digest, Dir: filepath.Join(pkgDir, digestDirName(digest))}
	if _, statErr := os.Stat(res.Dir); statErr != nil {
		if rnErr := os.Rename(staging, res.Dir); rnErr == nil {
			res.Created = true
		} else if _, again := os.Stat(res.Dir); again != nil {
			// Not a lost race with an identical publisher: a real failure.
			return nil, fmt.Errorf("publish checkpoint: %w", rnErr)
		}
	}
	res.HeadAdvanced, err = s.advanceHead(pkgName, digest, meta.Agent)
	if err != nil {
		return res, err
	}
	return res, nil
}

// VerifyCheckpoint checks a checkpoint directory before anything is compiled
// from it: it exists (else MOD019), holds CHECKPOINT.json, hashes to
// wantDigest, and every pinned dependency checkpoint it names exists (else
// MOD020). It never derives a checkout ID: dir is the recorded location.
func VerifyCheckpoint(dir, wantDigest string) (*CheckpointMeta, error) {
	if st, err := os.Stat(dir); err != nil || !st.IsDir() {
		return nil, checkpointErr(CheckpointMissing, "checkpoint %s is not in the store (%s); run `ailang pkg checkpoint` in that package, then `ailang lock --refresh-checkpoints`", wantDigest, dir)
	}
	data, err := os.ReadFile(filepath.Join(dir, CheckpointMetaFile))
	if err != nil {
		return nil, checkpointErr(CheckpointCorrupt, "checkpoint %s has no readable %s: %v", dir, CheckpointMetaFile, err)
	}
	var meta CheckpointMeta
	if err := json.Unmarshal(data, &meta); err != nil {
		return nil, checkpointErr(CheckpointCorrupt, "checkpoint %s: %s does not parse: %v", dir, CheckpointMetaFile, err)
	}
	got, err := CheckpointDigest(dir, meta.Closure)
	if err != nil {
		return nil, checkpointErr(CheckpointCorrupt, "checkpoint %s cannot be hashed: %v", dir, err)
	}
	if got != wantDigest || meta.Digest != wantDigest {
		return nil, checkpointErr(CheckpointCorrupt, "checkpoint %s was altered after publish: it hashes to %s, the lock expects %s (CHECKPOINT.json says %s)", dir, got, wantDigest, meta.Digest)
	}
	for _, p := range meta.Closure {
		if p.CheckpointDigest == "" {
			continue
		}
		if st, sErr := os.Stat(p.CheckpointDir); sErr != nil || !st.IsDir() {
			return nil, checkpointErr(CheckpointCorrupt, "checkpoint %s pins %s at %s, which is not in the store (%s)", dir, p.Name, p.CheckpointDigest, p.CheckpointDir)
		}
	}
	return &meta, nil
}

// IsCheckpointError reports whether err carries the given checkpoint code.
func IsCheckpointError(err error, code string) bool {
	var ce *CheckpointError
	return errors.As(err, &ce) && ce.Code == code
}
