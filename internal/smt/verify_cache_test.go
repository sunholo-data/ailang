package smt

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sunholo-data/ailang/internal/config"
	"github.com/sunholo-data/ailang/internal/verification"
	"github.com/sunholo-data/ailang/pkg/statedir"
)

func TestVerifyCacheKey_Sensitivity(t *testing.T) {
	base := VerifyCacheKeyInput{
		Schema:        VerifyCacheSchema,
		ScriptSHA256:  ScriptSHA256("(set-logic ALL)\n(check-sat)\n"),
		Z3Version:     "Z3 version 4.8.12 - 64 bit",
		AILANGVersion: "v1.9.0+abc123",
		TimeoutMS:     5000,
		GOOS:          "linux",
		GOARCH:        "amd64",
	}
	baseKey := VerifyCacheKey(base)
	if len(baseKey) != 64 {
		t.Fatalf("key length = %d, want 64 hex chars", len(baseKey))
	}
	if again := VerifyCacheKey(base); again != baseKey {
		t.Fatalf("non-deterministic key: %s != %s", again, baseKey)
	}

	cases := []struct {
		name   string
		mutate func(*VerifyCacheKeyInput)
	}{
		{
			name: "script_bytes",
			mutate: func(in *VerifyCacheKeyInput) {
				in.ScriptSHA256 = ScriptSHA256("(set-logic ALL)\n(assert false)\n(check-sat)\n")
			},
		},
		{
			name:   "z3_version",
			mutate: func(in *VerifyCacheKeyInput) { in.Z3Version = "Z3 version 4.13.0 - 64 bit" },
		},
		{
			name:   "ailang_version",
			mutate: func(in *VerifyCacheKeyInput) { in.AILANGVersion = "v1.9.1+def456" },
		},
		{
			name:   "timeout_ms",
			mutate: func(in *VerifyCacheKeyInput) { in.TimeoutMS = 10000 },
		},
		{
			name:   "goos",
			mutate: func(in *VerifyCacheKeyInput) { in.GOOS = "darwin" },
		},
		{
			name:   "goarch",
			mutate: func(in *VerifyCacheKeyInput) { in.GOARCH = "arm64" },
		},
		{
			name:   "schema",
			mutate: func(in *VerifyCacheKeyInput) { in.Schema = "ailang-verify-cache-v2" },
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			mod := base
			tc.mutate(&mod)
			got := VerifyCacheKey(mod)
			if got == baseKey {
				t.Fatalf("mutating %s did not change cache key (%s)", tc.name, got)
			}
		})
	}
}

func TestVerifyCacheEffectiveTimeoutMS(t *testing.T) {
	if got := effectiveTimeoutMS(0); got != 5000 {
		t.Errorf("effectiveTimeoutMS(0) = %d, want 5000", got)
	}
	if got := effectiveTimeoutMS(5 * time.Second); got != 5000 {
		t.Errorf("effectiveTimeoutMS(5s) = %d, want 5000", got)
	}
	if got := effectiveTimeoutMS(10 * time.Second); got != 10000 {
		t.Errorf("effectiveTimeoutMS(10s) = %d, want 10000", got)
	}
}

func TestVerifyCacheEntry_RoundTripAndTermHydration(t *testing.T) {
	dir := t.TempDir()
	store := NewVerifyCacheStore(dir)

	negTerm, err := ParseSExprs("(- 5)")
	if err != nil || len(negTerm) != 1 {
		t.Fatalf("ParseSExprs neg: %v", err)
	}
	strTerm, err := ParseSExprs(`"hello"`)
	if err != nil || len(strTerm) != 1 {
		t.Fatalf("ParseSExprs str: %v", err)
	}
	seqTerm, err := ParseSExprs(`(seq.++ (seq.unit 1) (seq.unit 2))`)
	if err != nil || len(seqTerm) != 1 {
		t.Fatalf("ParseSExprs seq: %v", err)
	}

	orig := &SolverResult{
		Status:     StatusCounterexample,
		ReasonCode: verification.Counterexample,
		Duration:   42 * time.Millisecond,
		SMTLib:     "(declare-const $p_x Int)\n(check-sat)\n(get-model)\n",
		RawOutput:  "sat\n((define-fun $p_x () Int (- 5)))\n",
		Model: []ModelBinding{
			{Name: "x", Sort: "Int", Value: "(- 5)", Term: negTerm[0]},
			{Name: "s", Sort: "String", Value: `"hello"`, Term: strTerm[0]},
			{Name: "xs", Sort: "(Seq Int)", Value: `(seq.++ (seq.unit 1) (seq.unit 2))`, Term: seqTerm[0]},
		},
	}

	key := ScriptSHA256("test-roundtrip")
	entry := entryFromSolverResult(key, orig)
	if err := store.Save(key, entry); err != nil {
		t.Fatalf("Save: %v", err)
	}

	// Verify raw disk JSON does NOT persist SMTLib or RawOutput.
	diskPath := store.entryPath(key)
	raw, err := os.ReadFile(diskPath)
	if err != nil {
		t.Fatalf("ReadFile(%s): %v", diskPath, err)
	}
	if strings.Contains(string(raw), "declare-const") || strings.Contains(string(raw), "define-fun") {
		t.Fatalf("cache file persisted SMTLib or RawOutput: %s", string(raw))
	}

	loaded, ok := store.Lookup(key)
	if !ok {
		t.Fatal("Lookup missed saved entry")
	}
	hydrated, ok := solverResultFromEntry(loaded, orig.SMTLib)
	if !ok {
		t.Fatal("solverResultFromEntry failed")
	}
	if !hydrated.Cached {
		t.Error("expected Cached = true on hydrated result")
	}
	if hydrated.Status != StatusCounterexample {
		t.Errorf("Status = %v, want counterexample", hydrated.Status)
	}
	if hydrated.Duration != 42*time.Millisecond {
		t.Errorf("Duration = %v, want 42ms", hydrated.Duration)
	}
	if hydrated.SMTLib != orig.SMTLib {
		t.Errorf("SMTLib mismatch: got %q", hydrated.SMTLib)
	}
	if len(hydrated.Model) != 3 {
		t.Fatalf("Model len = %d, want 3", len(hydrated.Model))
	}
	for i, b := range hydrated.Model {
		if b.Term == nil {
			t.Errorf("Model[%d] (%s) Term is nil after hydration", i, b.Name)
			continue
		}
		if got, want := b.Term.String(), orig.Model[i].Value; got != want {
			t.Errorf("Model[%d] Term.String() = %q, want %q", i, got, want)
		}
	}
}

func TestVerifyCache_StatusCacheability(t *testing.T) {
	if !isCacheableSolverStatus(StatusVerified) {
		t.Error("StatusVerified must be cacheable")
	}
	if !isCacheableSolverStatus(StatusCounterexample) {
		t.Error("StatusCounterexample must be cacheable")
	}
	if !isCacheableSolverStatus(StatusUnknown) {
		t.Error("StatusUnknown must be cacheable (keyed by timeout)")
	}
	if isCacheableSolverStatus(StatusError) {
		t.Error("StatusError must NOT be cacheable")
	}
}

func TestVerifyCache_CorruptEntryIsMiss(t *testing.T) {
	dir := t.TempDir()
	store := NewVerifyCacheStore(dir)
	key := ScriptSHA256("corrupt-entry")
	p := store.entryPath(key)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte("{not-valid-json"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, ok := store.Lookup(key); ok {
		t.Fatal("corrupt JSON entry must be treated as a cache miss")
	}

	// Unrecognized status must also be rejected cleanly.
	bad := VerifyCacheEntry{Schema: VerifyCacheSchema, Key: key, Status: "bogus"}
	b, _ := json.Marshal(bad)
	if err := os.WriteFile(p, b, 0o644); err != nil {
		t.Fatal(err)
	}
	if loaded, ok := store.Lookup(key); ok {
		if _, valid := solverResultFromEntry(loaded, ""); valid {
			t.Fatal("bogus status must not hydrate as a valid solver result")
		}
	}
}

func TestVerifyCache_DisabledByEnvAndUnwritableFallback(t *testing.T) {
	if !Z3Available() {
		t.Skip("Z3 not installed")
	}
	script := "(set-logic ALL)\n(declare-const $p_x Int)\n(assert (not (= (+ $p_x 0) $p_x)))\n(check-sat)\n"

	t.Run("disabled_by_env", func(t *testing.T) {
		t.Setenv(statedir.EnvVar, t.TempDir())
		t.Setenv(config.EnvVerifyCache, "off")

		r1, err := solveChecked(script, DefaultSolverConfig())
		if err != nil {
			t.Fatalf("solveChecked 1: %v", err)
		}
		if r1.Status != StatusVerified || r1.Cached {
			t.Fatalf("r1 = (%v, cached=%v), want (verified, cached=false)", r1.Status, r1.Cached)
		}
		r2, err := solveChecked(script, DefaultSolverConfig())
		if err != nil {
			t.Fatalf("solveChecked 2: %v", err)
		}
		if r2.Status != StatusVerified || r2.Cached {
			t.Fatalf("r2 = (%v, cached=%v), want (verified, cached=false) when cache is off", r2.Status, r2.Cached)
		}
	})

	t.Run("unwritable_dir_warns_and_proceeds", func(t *testing.T) {
		// Create a regular file at AILANG_STATE_DIR so MkdirAll fails cleanly.
		blocker := filepath.Join(t.TempDir(), "not-a-dir")
		if err := os.WriteFile(blocker, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
		t.Setenv(statedir.EnvVar, blocker)
		t.Setenv(config.EnvVerifyCache, "on")

		var warnBuf bytes.Buffer
		prevWarn := verifyCacheWarnWriter
		verifyCacheWarnWriter = &warnBuf
		resetVerifyCacheWarnings()
		defer func() {
			verifyCacheWarnWriter = prevWarn
			resetVerifyCacheWarnings()
		}()

		r, err := solveChecked(script, DefaultSolverConfig())
		if err != nil {
			t.Fatalf("solveChecked with unwritable cache: %v", err)
		}
		if r.Status != StatusVerified || r.Cached {
			t.Fatalf("r = (%v, cached=%v), want (verified, cached=false)", r.Status, r.Cached)
		}
		if !strings.Contains(warnBuf.String(), "verify cache") {
			t.Errorf("expected warning on unwritable cache dir, got %q", warnBuf.String())
		}
	})
}
