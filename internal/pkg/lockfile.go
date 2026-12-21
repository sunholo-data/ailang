package pkg

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"time"

	"github.com/sunholo-data/ailang/internal/schema"
)

// LockFileName is the canonical lock file name.
const LockFileName = "ailang.lock"

// LockFileSchema is the schema identifier for lock files.
const LockFileSchema = "ailang.lock/v1"

// LockFileSchemaV2 marks a lock with at least one checkpoint-resolved entry
// (M-PKG-PARALLEL-AGENTS C2). A binary that reads only v1 refuses it, so no
// binary can silently build a checkpointed dependency from live source (V35).
// A lock with no checkpoint entry is still written as v1.
const LockFileSchemaV2 = "ailang.lock/v2"

// LockFile represents the resolved dependency graph.
type LockFile struct {
	Schema        string          `json:"schema"`
	Version       string          `json:"schema_version"`
	AILANGVersion string          `json:"ailang_version,omitempty"` // AILANG version that generated this lockfile
	GeneratedAt   time.Time       `json:"generated_at"`
	Generator     string          `json:"generator"`
	Packages      []LockedPackage `json:"packages"`
}

// LockedPackage is a resolved dependency entry in the lock file.
type LockedPackage struct {
	Name          string   `json:"name"`
	Version       string   `json:"version"`
	AILANG        string   `json:"ailang,omitempty"` // Minimum AILANG version from package manifest
	ContentHash   string   `json:"content_hash"`
	InterfaceHash string   `json:"interface_hash,omitempty"`
	Source        string   `json:"source"` // "path", "git", or "registry"
	Path          string   `json:"path,omitempty"`
	GitURL        string   `json:"git_url,omitempty"`
	GitRev        string   `json:"git_rev,omitempty"`
	GitTag        string   `json:"git_tag,omitempty"` // #1720 D2: what a confined lock may carry forward
	GitSubdir     string   `json:"git_subdir,omitempty"`
	Effects       []string `json:"effects"`
	Exports       []string `json:"exports"`
	// CheckpointDigest and CheckpointDir are set together, on a path dependency
	// that resolves to a checkpoint: the digest of the snapshot it builds from
	// and the store directory holding it (M-PKG-PARALLEL-AGENTS C2).
	CheckpointDigest string `json:"checkpoint_digest,omitempty"`
	CheckpointDir    string `json:"checkpoint_dir,omitempty"`
	// OverriddenFrom and OverrideReason record root [overrides] provenance (#2687).
	// Both are omitempty so lockfiles without overrides remain byte-for-byte identical.
	OverriddenFrom []string `json:"overridden_from,omitempty"`
	OverrideReason string   `json:"override_reason,omitempty"`
}

// IsCheckpoint reports whether the entry resolves to a checkpoint.
func (p *LockedPackage) IsCheckpoint() bool {
	return p.CheckpointDigest != "" || p.CheckpointDir != ""
}

// schemaForPackages is v2 exactly when some entry is checkpoint-resolved.
func schemaForPackages(pkgs []LockedPackage) string {
	for i := range pkgs {
		if pkgs[i].IsCheckpoint() {
			return LockFileSchemaV2
		}
	}
	return LockFileSchema
}

// NewLockFile creates a lock file from resolved packages.
func NewLockFile(packages []LockedPackage, generator string) *LockFile {
	// Sort packages by name for determinism
	sorted := make([]LockedPackage, len(packages))
	copy(sorted, packages)
	sort.Slice(sorted, func(i, j int) bool {
		return sorted[i].Name < sorted[j].Name
	})

	// Sort effects, exports, and override provenance within each package
	for i := range sorted {
		sort.Strings(sorted[i].Effects)
		sort.Strings(sorted[i].Exports)
		sort.Strings(sorted[i].OverriddenFrom)
	}

	return &LockFile{
		Schema:      schemaForPackages(sorted),
		Version:     "1.0.0",
		GeneratedAt: time.Now().UTC(),
		Generator:   generator,
		Packages:    sorted,
	}
}

// Save writes the lock file as deterministic JSON.
func (lf *LockFile) Save(dir string) error {
	path := filepath.Join(dir, LockFileName)
	// The schema is a function of the entries, never of how the struct was built.
	lf.Schema = schemaForPackages(lf.Packages)

	data, err := schema.MarshalDeterministic(lf)
	if err != nil {
		return fmt.Errorf("failed to marshal lock file: %w", err)
	}

	var buf bytes.Buffer
	if err := json.Indent(&buf, data, "", "  "); err != nil {
		return fmt.Errorf("failed to format lock file: %w", err)
	}
	buf.WriteByte('\n')

	// Atomic: agents sharing a checkout read the lock while others rewrite it.
	return writeFileAtomic(path, buf.Bytes(), 0644)
}

// LoadLockFile reads and validates a lock file from a directory.
func LoadLockFile(dir string) (*LockFile, error) {
	path := filepath.Join(dir, LockFileName)
	return LoadLockFileFromPath(path)
}

// LoadLockFileFromPath reads and validates a lock file from a specific path.
func LoadLockFileFromPath(path string) (*LockFile, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("failed to read %s: %w", path, err)
	}

	var lf LockFile
	if err := json.Unmarshal(data, &lf); err != nil {
		return nil, fmt.Errorf("failed to parse %s: %w", path, err)
	}

	if err := lf.Validate(); err != nil {
		return nil, fmt.Errorf("invalid lock file %s: %w", path, err)
	}

	return &lf, nil
}

// Validate checks the lock file for consistency.
func (lf *LockFile) Validate() error {
	isV2 := lf.Schema == LockFileSchemaV2
	if !isV2 && !schema.Accepts(lf.Schema, LockFileSchema) {
		return fmt.Errorf("unsupported lock file schema: %s (expected %s or %s)", lf.Schema, LockFileSchema, LockFileSchemaV2)
	}
	if err := validateCheckpointEntries(lf.Packages, isV2); err != nil {
		return err
	}

	// Check for duplicate package names
	seen := make(map[string]bool)
	for _, p := range lf.Packages {
		if seen[p.Name] {
			return fmt.Errorf("duplicate package in lock file: %s", p.Name)
		}
		seen[p.Name] = true

		if p.ContentHash == "" {
			return fmt.Errorf("package %s missing content_hash", p.Name)
		}
		if p.Source == "" {
			return fmt.Errorf("package %s missing source", p.Name)
		}
	}

	return nil
}

// FindPackage looks up a package by name in the lock file.
func (lf *LockFile) FindPackage(name string) (*LockedPackage, bool) {
	for i := range lf.Packages {
		if lf.Packages[i].Name == name {
			return &lf.Packages[i], true
		}
	}
	return nil, false
}

// ValidateContentHashes re-computes content hashes for registry, git and path dependencies
// and verifies they match the lock file. Returns an error if any dependency
// has changed since the lock file was generated.
func (lf *LockFile) ValidateContentHashes() error {
	return lf.ValidateContentHashesFrom("")
}

// ValidateContentHashesFrom is ValidateContentHashes with relative path
// dependencies resolved against rootDir (the lock file's directory).
func (lf *LockFile) ValidateContentHashesFrom(rootDir string) error {
	if err := lf.validateRegistryContentHashes(); err != nil {
		return err
	}
	if err := lf.validateGitContentHashes(); err != nil {
		return err
	}
	for _, p := range lf.Packages {
		if p.IsCheckpoint() {
			// Live drift is expected here: the dependency builds from its
			// checkpoint, which must verify and carry the locked content hash.
			meta, err := VerifyCheckpoint(p.CheckpointDir, p.CheckpointDigest)
			if err != nil {
				return fmt.Errorf("dependency %s: %w", p.Name, err)
			}
			if meta.ContentHash != p.ContentHash {
				return contentHashDrift(p.Name, p.ContentHash, meta.ContentHash)
			}
			continue
		}
		if p.Source != "path" || p.Path == "" {
			continue
		}
		dir := filepath.FromSlash(p.Path)
		if !filepath.IsAbs(dir) && rootDir != "" {
			dir = filepath.Join(rootDir, dir)
		}
		currentHash, err := ContentHash(dir)
		if err != nil {
			return fmt.Errorf("failed to hash dependency %s at %s: %w%s", p.Name, dir, err, staleAbsolutePathHint(&p))
		}
		if currentHash != p.ContentHash {
			return contentHashDrift(p.Name, p.ContentHash, currentHash)
		}
	}
	return nil
}

// ValidateAgainstManifest checks that the lock file is consistent with a manifest.
// Returns an error if the manifest declares dependencies not in the lock file.
func (lf *LockFile) ValidateAgainstManifest(m *PackageManifest) error {
	for name := range m.Dependencies {
		if _, found := lf.FindPackage(name); !found {
			return fmt.Errorf("dependency %q in manifest but not in lock file; run 'ailang lock' to update", name)
		}
	}
	return nil
}

func validateCheckpointEntries(pkgs []LockedPackage, isV2 bool) error {
	for _, p := range pkgs {
		if !p.IsCheckpoint() {
			continue
		}
		switch {
		case !isV2:
			return fmt.Errorf("package %s is checkpoint-resolved, which requires schema %s", p.Name, LockFileSchemaV2)
		case p.Source != "path":
			return fmt.Errorf("package %s: checkpoint resolution applies to only a path dependency (source %q)", p.Name, p.Source)
		case p.CheckpointDigest == "":
			return fmt.Errorf("package %s has checkpoint_dir but no checkpoint_digest", p.Name)
		case p.CheckpointDir == "":
			return fmt.Errorf("package %s has checkpoint_digest but no checkpoint_dir", p.Name)
		}
	}
	return nil
}
