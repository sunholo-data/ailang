package main

import (
	"flag"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/sunholo-data/ailang/internal/config"
	"github.com/sunholo-data/ailang/internal/testutil"
)

func TestSemanticStoreFlagPrecedence(t *testing.T) {
	t.Setenv(config.EnvConfigFile, filepath.Join(t.TempDir(), "missing.yaml"))
	t.Setenv(config.EnvEmbedProvider, "")
	t.Setenv(config.EnvSharedMemDB, "memory-env.db")
	t.Setenv(config.EnvSharedIndexDB, "index-env.db")
	check := func(args []string, policy bool, caps, mem, index, errorPart string) {
		t.Helper()
		fs := flag.NewFlagSet("run", flag.ContinueOnError)
		var flags semanticStoreFlags
		flags.register(fs)
		if err := fs.Parse(args); err != nil {
			t.Fatal(err)
		}
		opts, err := flags.resolve(fs, policy, caps)
		if errorPart != "" {
			if err == nil || !strings.Contains(err.Error(), errorPart) {
				t.Fatalf("expected %q, got %v", errorPart, err)
			}
			return
		}
		if err != nil || opts.SharedMemDB != mem || opts.SharedIndexDB != index || opts.Embedder != nil {
			t.Fatalf("got memory=%q index=%q embedder=%T, %v", opts.SharedMemDB, opts.SharedIndexDB, opts.Embedder, err)
		}
	}
	check(nil, false, "AI", "memory-env.db", "index-env.db", "")
	check([]string{"--sharedmem-db=", "--sharedindex-db=flag.db"}, false, "AI", "", "flag.db", "")
	check([]string{"--embed-cache"}, false, "AI", "", "", "--embed-cache-ttl")
	check([]string{"--embed-cache-ttl=1h"}, false, "AI", "", "", "requires --embed-cache")
	check([]string{"--embed-cache", "--embed-cache-ttl=-1h"}, false, "AI", "", "", "positive")
	t.Setenv(config.EnvEmbedProvider, "bad-provider")
	check(nil, true, "AI", "", "", "")
	// Without AI/SharedIndex caps and without explicit --embed-* flags, embedder config is skipped
	check(nil, false, "IO,FS", "memory-env.db", "index-env.db", "")
	// Explicit --embed-provider none --embed-model foo still fails validation
	check([]string{"--embed-provider=none", "--embed-model=foo"}, false, "IO,FS", "", "", "--embed-model needs an embedding provider")
}

func TestRunSkipsEmbedConfigStatInLockedSandbox(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("chmod 0000 permission test requires unix")
	}
	if os.Geteuid() == 0 {
		t.Skip("root bypasses 0000 directory permissions")
	}

	bin := buildAilang(t)
	dir := t.TempDir()
	lockedHome := filepath.Join(dir, "locked-home")
	if err := os.MkdirAll(filepath.Join(lockedHome, ".ailang"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(lockedHome, 0o000); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(lockedHome, 0o700) })

	testutil.SetHomeDir(t, lockedHome)
	t.Setenv(config.EnvConfigFile, "")
	t.Setenv(config.EnvEmbedProvider, "")

	prog := writeAil(t, dir, "hello.ail", ioProgram)

	// --caps IO,FS skips ~/.ailang/config.yaml stat completely
	out, stderr, code := runAilangBin(t, bin, "run", "--quiet", "--caps", "IO,FS", prog)
	if code != 0 || !strings.Contains(out, "admitted-and-ran") {
		t.Fatalf("--caps IO,FS with locked HOME failed: exit %d, stdout %q, stderr %q", code, out, stderr)
	}

	// --caps AI --embed-provider none short-circuits before config.Load()
	out, stderr, code = runAilangBin(t, bin, "run", "--quiet", "--caps", "IO,AI", "--ai-stub", "--embed-provider", "none", prog)
	if code != 0 || !strings.Contains(out, "admitted-and-ran") {
		t.Fatalf("--caps IO,AI --embed-provider none with locked HOME failed: exit %d, stdout %q, stderr %q", code, out, stderr)
	}

	// --embed-provider none --embed-model foo still errors
	_, stderr, code = runAilangBin(t, bin, "run", "--quiet", "--caps", "IO", "--embed-provider", "none", "--embed-model", "foo", prog)
	if code != 1 || !strings.Contains(stderr, "--embed-model needs an embedding provider") {
		t.Fatalf("--embed-provider none --embed-model foo: exit %d, stderr %q", code, stderr)
	}
}

func TestRunPersistentSemanticStore(t *testing.T) {
	bin := buildAilang(t)
	dir := t.TempDir()
	path := filepath.Join(dir, "store.db")
	t.Setenv(config.EnvConfigFile, filepath.Join(dir, "missing.yaml"))
	t.Setenv(config.EnvSharedMemDB, "")
	t.Setenv(config.EnvSharedIndexDB, "")
	t.Setenv(config.EnvEmbedProvider, "")
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/api/embed" {
			t.Errorf("unexpected Ollama request: %s %s", r.Method, r.URL.Path)
			http.NotFound(w, r)
			return
		}
		calls.Add(1)
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintln(w, `{"embeddings":[[0.25,0.5]]}`)
	}))
	defer server.Close()
	t.Setenv(config.EnvEmbedOllamaURL, server.URL)
	writer := filepath.Join("examples", "reference", "persistent_semantic_store.ail")
	reader := filepath.Join("examples", "reference", "persistent_semantic_query.ail")
	run := func(extra []string, file string) (string, string, int) {
		t.Helper()
		return runAilangBin(t, bin, append(append([]string{"run", "--quiet"}, extra...), file)...)
	}
	out, stderr, code := run([]string{"--caps", "AI,IO,SharedMem,SharedIndex", "--embed-provider", "openrouter"}, writer)
	if code != 1 || !strings.Contains(stderr, "OpenRouter embeddings are unavailable") || out != "" {
		t.Fatalf("invalid provider: exit %d, stdout %q, stderr %q", code, out, stderr)
	}
	prog := writeAil(t, dir, "prog.ail", ioProgram)
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"--caps", "IO", "--sharedmem-db", path}, "--caps SharedMem"},
		{[]string{"--caps", "IO,SharedIndex", "--sharedindex-db", dir}, "open SharedIndex"},
		{[]string{"--caps", "AI,IO,SharedMem", "--sharedmem-db", path, "--embed-cache", "--embed-cache-ttl=1h"}, "configured embedding provider"},
	} {
		out, stderr, code = run(tc.args, prog)
		if code != 1 || !strings.Contains(stderr, tc.want) || strings.Contains(out, "admitted-and-ran") {
			t.Fatalf("startup %v: exit %d, stdout %q, stderr %q", tc.args, code, out, stderr)
		}
	}
	args := []string{"--caps", "AI,IO,SharedMem,SharedIndex", "--sharedmem-db", path, "--sharedindex-db", path,
		"--embed-provider", "ollama", "--embed-model", "fixture-model", "--embed-cache", "--embed-cache-ttl", "1h"}
	for _, test := range []struct{ file, want string }{
		{writer, "Stored planet-3"}, {reader, "1 SimHash hit, 1 embedding hit"},
	} {
		if _, stderr, code := runAilangBin(t, bin, "check", test.file); code != 0 {
			t.Fatalf("check %s: %s", test.file, stderr)
		}
		out, stderr, code := run(args, test.file)
		if code != 0 || !strings.Contains(out, test.want) {
			t.Fatalf("%s: exit %d, stdout %q, stderr %q", test.file, code, out, stderr)
		}
	}
	if calls.Load() != 1 {
		t.Fatalf("provider calls across restart: %d, want 1", calls.Load())
	}
}

func TestPolicyIgnoresSemanticStoreConfig(t *testing.T) {
	bin := buildAilang(t)
	dir := t.TempDir()
	yaml := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(yaml, []byte("embeddings:\n  provider: openrouter\n"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv(config.EnvConfigFile, yaml)
	t.Setenv(config.EnvEmbedProvider, "bad-provider")
	mem := filepath.Join(dir, "memory.db")
	index := filepath.Join(dir, "index.db")
	t.Setenv(config.EnvSharedMemDB, mem)
	t.Setenv(config.EnvSharedIndexDB, index)
	pol := writePolicyWithAI(t, dir, `"AI", "IO", "SharedMem", "SharedIndex"`, "stub")
	file := filepath.Join("examples", "reference", "persistent_semantic_store.ail")
	out, stderr, code := runAilangBin(t, bin, "run", "--policy", pol, file)
	if code != 0 || !strings.Contains(out, "ProviderNotFound") {
		t.Fatalf("policy run: exit %d, stdout %q, stderr %q", code, out, stderr)
	}
	for _, path := range []string{mem, index} {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatalf("policy run used inherited path %q: %v", path, err)
		}
	}
}
