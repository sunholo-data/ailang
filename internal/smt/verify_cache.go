package smt

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"time"

	ailangconfig "github.com/sunholo-data/ailang/internal/config"
	"github.com/sunholo-data/ailang/internal/verification"
	"github.com/sunholo-data/ailang/pkg/statedir"
)

// VerifyCacheEntry is the JSON-persisted solver outcome stored under
// <statedir>/verify-cache/<key[:2]>/<key>.json (M-VERIFY-RESULT-CACHE M1).
// SMTLib and RawOutput are intentionally omitted (re-derivable / bulky).
type VerifyCacheEntry struct {
	Schema     string                  `json:"schema"`
	Key        string                  `json:"key"`
	Status     string                  `json:"status"`
	Error      string                  `json:"error,omitempty"`
	ReasonCode verification.ReasonCode `json:"reason_code,omitempty"`
	Model      []ModelBinding          `json:"model,omitempty"`
	DurationNS int64                   `json:"duration_ns"`
	CreatedAt  string                  `json:"created_at"`
}

// VerifyCacheStore reads and writes content-addressed Z3 solve entries.
type VerifyCacheStore struct {
	root string
}

// NewVerifyCacheStore returns a store rooted at rootDir.
func NewVerifyCacheStore(rootDir string) *VerifyCacheStore {
	return &VerifyCacheStore{root: rootDir}
}

func (s *VerifyCacheStore) entryPath(key string) string {
	shard := "00"
	if len(key) >= 2 {
		shard = key[:2]
	}
	return filepath.Join(s.root, shard, key+".json")
}

// Lookup returns the cached entry for key, or (nil, false) on miss or corrupt data.
func (s *VerifyCacheStore) Lookup(key string) (*VerifyCacheEntry, bool) {
	if s == nil || s.root == "" || key == "" {
		return nil, false
	}
	data, err := os.ReadFile(s.entryPath(key))
	if err != nil {
		return nil, false
	}
	var entry VerifyCacheEntry
	if err := json.Unmarshal(data, &entry); err != nil {
		return nil, false
	}
	if entry.Schema != VerifyCacheSchema || entry.Key != key {
		return nil, false
	}
	return &entry, true
}

// Save writes entry atomically via temp file + sync + rename inside its shard dir.
func (s *VerifyCacheStore) Save(key string, entry VerifyCacheEntry) error {
	if s == nil || s.root == "" || key == "" {
		return fmt.Errorf("verify cache: empty store root or key")
	}
	target := s.entryPath(key)
	shardDir := filepath.Dir(target)
	if err := os.MkdirAll(shardDir, 0o755); err != nil {
		return fmt.Errorf("verify cache mkdir: %w", err)
	}
	data, err := json.Marshal(entry)
	if err != nil {
		return fmt.Errorf("verify cache marshal: %w", err)
	}
	tmp, err := os.CreateTemp(shardDir, ".tmp-verify-cache-*")
	if err != nil {
		return fmt.Errorf("verify cache temp file: %w", err)
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("verify cache write: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("verify cache sync: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("verify cache close: %w", err)
	}
	if err := os.Rename(tmpPath, target); err != nil {
		return fmt.Errorf("verify cache rename: %w", err)
	}
	cleanup = false
	return nil
}

// isCacheableSolverStatus reports whether res.Status should be memoized (D3).
// StatusVerified (unsat), StatusCounterexample (sat), and StatusUnknown
// (timeout/unknown/invalid_model, keyed by timeout_ms) are cached.
// StatusError (environment faults, missing z3, crashes) is never cached.
func isCacheableSolverStatus(status SolverStatus) bool {
	switch status {
	case StatusVerified, StatusCounterexample, StatusUnknown:
		return true
	default:
		return false
	}
}

// isCacheableSolverResult reports whether res should be stored in the local
// verify result cache. Results that hit the wall-clock timeout
// (verification.SolverTimeout) are never stored so a busy machine cannot
// poison future runs with a cached timeout (M-INTENT-ASSURANCE). Deterministic
// work-limit unknowns (rlimit embedded in the SMT script) remain cacheable
// because rlimit is part of ScriptSHA256.
func isCacheableSolverResult(res *SolverResult) bool {
	if res == nil || !isCacheableSolverStatus(res.Status) {
		return false
	}
	if res.Status == StatusUnknown && res.ReasonCode == verification.SolverTimeout {
		return false
	}
	return true
}

func entryFromSolverResult(key string, res *SolverResult) VerifyCacheEntry {
	var model []ModelBinding
	if len(res.Model) > 0 {
		model = make([]ModelBinding, len(res.Model))
		for i, b := range res.Model {
			model[i] = ModelBinding{
				Name:  b.Name,
				Sort:  b.Sort,
				Value: b.Value,
			}
		}
	}
	return VerifyCacheEntry{
		Schema:     VerifyCacheSchema,
		Key:        key,
		Status:     res.Status.String(),
		Error:      res.Error,
		ReasonCode: res.ReasonCode,
		Model:      model,
		DurationNS: int64(res.Duration),
		CreatedAt:  time.Now().UTC().Format(time.RFC3339),
	}
}

func solverResultFromEntry(entry *VerifyCacheEntry, script string) (*SolverResult, bool) {
	if entry == nil {
		return nil, false
	}
	var status SolverStatus
	switch entry.Status {
	case "verified":
		status = StatusVerified
	case "counterexample":
		status = StatusCounterexample
	case "unknown":
		if entry.ReasonCode == verification.SolverTimeout {
			return nil, false
		}
		status = StatusUnknown
	default:
		return nil, false
	}

	var model []ModelBinding
	if len(entry.Model) > 0 {
		model = make([]ModelBinding, len(entry.Model))
		for i, b := range entry.Model {
			mb := ModelBinding{
				Name:  b.Name,
				Sort:  b.Sort,
				Value: b.Value,
			}
			if b.Value != "" {
				if exprs, err := ParseSExprs(b.Value); err == nil && len(exprs) == 1 {
					mb.Term = exprs[0]
				}
			}
			model[i] = mb
		}
	}

	return &SolverResult{
		ReasonCode: entry.ReasonCode,
		Status:     status,
		Model:      model,
		Duration:   time.Duration(entry.DurationNS),
		SMTLib:     script,
		Error:      entry.Error,
		Cached:     true,
	}, true
}

// verifyCacheWarnWriter is stderr in production and overridden in unit tests.
var verifyCacheWarnWriter io.Writer = os.Stderr

var verifyCacheWarnState struct {
	mu     sync.Mutex
	warned map[string]bool
}

func resetVerifyCacheWarnings() {
	verifyCacheWarnState.mu.Lock()
	verifyCacheWarnState.warned = nil
	verifyCacheWarnState.mu.Unlock()
}

func warnVerifyCacheOnce(root string, err error) {
	verifyCacheWarnState.mu.Lock()
	if verifyCacheWarnState.warned == nil {
		verifyCacheWarnState.warned = make(map[string]bool)
	}
	if verifyCacheWarnState.warned[root] {
		verifyCacheWarnState.mu.Unlock()
		return
	}
	verifyCacheWarnState.warned[root] = true
	w := verifyCacheWarnWriter
	verifyCacheWarnState.mu.Unlock()
	if w != nil {
		fmt.Fprintf(w, "warning: verify cache unavailable (%s): %v; proceeding uncached\n", root, err)
	}
}

// solveCached is the M-VERIFY-RESULT-CACHE M1 seam beneath solveChecked.
// It checks the content-addressed verify cache before invoking Z3, and saves
// cacheable solver outcomes atomically on a miss.
func solveCached(script string, cfg SolverConfig) (*SolverResult, error) {
	if !ailangconfig.VerifyCacheEnabled() {
		return Solve(script, cfg)
	}

	z3Path := cfg.Z3Path
	if z3Path == "" {
		var err error
		z3Path, err = FindZ3()
		if err != nil {
			// Let Solve return the canonical StatusError for missing Z3.
			return Solve(script, cfg)
		}
	}
	z3Ver := z3VersionForPath(z3Path)
	if z3Ver == "" {
		return Solve(script, cfg)
	}
	ailangVer, err := currentVerifyAILANGVersion()
	if err != nil {
		return Solve(script, cfg)
	}

	cacheDir, err := statedir.Path("verify-cache")
	if err != nil {
		warnVerifyCacheOnce("statedir", err)
		return Solve(script, cfg)
	}

	key := VerifyCacheKey(VerifyCacheKeyInput{
		Schema:        VerifyCacheSchema,
		ScriptSHA256:  ScriptSHA256(script),
		Z3Version:     z3Ver,
		AILANGVersion: ailangVer,
		TimeoutMS:     effectiveTimeoutMS(cfg.Timeout),
		GOOS:          runtime.GOOS,
		GOARCH:        runtime.GOARCH,
	})

	store := NewVerifyCacheStore(cacheDir)
	if entry, ok := store.Lookup(key); ok {
		if res, valid := solverResultFromEntry(entry, script); valid {
			return res, nil
		}
	}

	res, err := Solve(script, cfg)
	if err != nil || res == nil {
		return res, err
	}
	if isCacheableSolverResult(res) {
		if saveErr := store.Save(key, entryFromSolverResult(key, res)); saveErr != nil {
			warnVerifyCacheOnce(cacheDir, saveErr)
		}
	}
	return res, nil
}
