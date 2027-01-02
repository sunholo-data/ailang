package smt

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"

	"github.com/sunholo-data/ailang/internal/proctree"
	"github.com/sunholo-data/ailang/pkg/version"
)

// VerifyCacheSchema identifies the on-disk verify result cache format
// (M-VERIFY-RESULT-CACHE M1).
const VerifyCacheSchema = "ailang-verify-cache-v1"

// VerifyCacheKeyInput holds every input that determines a Z3 solve outcome.
// Changing any field changes the content-addressed cache key.
type VerifyCacheKeyInput struct {
	Schema        string `json:"schema"`
	ScriptSHA256  string `json:"script_sha256"`
	Z3Version     string `json:"z3_version"`
	AILANGVersion string `json:"ailang_version"`
	TimeoutMS     int64  `json:"timeout_ms"`
	GOOS          string `json:"goos"`
	GOARCH        string `json:"goarch"`
}

// ScriptSHA256 returns the lowercase hex SHA-256 digest of an SMT-LIB script.
func ScriptSHA256(script string) string {
	sum := sha256.Sum256([]byte(script))
	return hex.EncodeToString(sum[:])
}

// VerifyCacheKey returns the lowercase hex SHA-256 digest of canonical JSON
// encoding of in. Go's encoding/json marshals struct fields in declaration
// order with no insignificant whitespace, making this deterministic.
func VerifyCacheKey(in VerifyCacheKeyInput) string {
	if in.Schema == "" {
		in.Schema = VerifyCacheSchema
	}
	raw, err := json.Marshal(in)
	if err != nil {
		// VerifyCacheKeyInput contains only strings and int64; marshaling cannot fail.
		panic(fmt.Sprintf("smt: marshal verify cache key: %v", err))
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

// effectiveTimeoutMS mirrors Solve's timeout normalization so SolverConfig{Timeout: 0}
// and SolverConfig{Timeout: 5*time.Second} share the same cache key, while
// distinct explicit timeouts stay distinct (D3).
func effectiveTimeoutMS(d time.Duration) int64 {
	if d <= 0 {
		return int64((5 * time.Second) / time.Millisecond)
	}
	return d.Milliseconds()
}

var verifyBuildID struct {
	once  sync.Once
	value string
	err   error
}

// currentVerifyAILANGVersion identifies the running AILANG build for verify
// cache keys. Dirty builds append an executable size/mtime fingerprint so
// local rebuilds never share stale entries across edits.
func currentVerifyAILANGVersion() (string, error) {
	verifyBuildID.once.Do(func() {
		id := version.Version
		if version.Commit != "" && version.Commit != "dev" {
			id = version.Version + "+" + version.Commit
		}
		if version.Dirty() {
			exe, err := os.Executable()
			if err != nil {
				verifyBuildID.err = err
				return
			}
			fi, err := os.Stat(exe)
			if err != nil {
				verifyBuildID.err = err
				return
			}
			id = fmt.Sprintf("%s+build:%d-%d", id, fi.Size(), fi.ModTime().UnixNano())
		}
		verifyBuildID.value = id
	})
	return verifyBuildID.value, verifyBuildID.err
}

type z3VersionStamp struct {
	path    string
	size    int64
	modNano int64
}

var z3VersionCache struct {
	mu      sync.Mutex
	entries map[z3VersionStamp]string
}

// z3VersionForPath probes `z3Path --version` and caches the non-empty result
// in-process keyed by (path, size, mtime), avoiding repeated subprocesses
// across functions in one verify run while detecting binary swaps in tests.
func z3VersionForPath(z3Path string) string {
	fi, err := os.Stat(z3Path)
	if err != nil {
		return ""
	}
	stamp := z3VersionStamp{
		path:    z3Path,
		size:    fi.Size(),
		modNano: fi.ModTime().UnixNano(),
	}

	z3VersionCache.mu.Lock()
	if z3VersionCache.entries != nil {
		if v, ok := z3VersionCache.entries[stamp]; ok {
			z3VersionCache.mu.Unlock()
			return v
		}
	}
	z3VersionCache.mu.Unlock()

	ctx, cancel := context.WithTimeout(context.Background(), versionProbeTimeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, z3Path, "--version")
	proctree.Configure(cmd)
	cmd.WaitDelay = solverKillGrace
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	ver := strings.TrimSpace(string(out))
	if ver == "" {
		return ""
	}

	z3VersionCache.mu.Lock()
	if z3VersionCache.entries == nil {
		z3VersionCache.entries = make(map[z3VersionStamp]string)
	}
	z3VersionCache.entries[stamp] = ver
	z3VersionCache.mu.Unlock()
	return ver
}
