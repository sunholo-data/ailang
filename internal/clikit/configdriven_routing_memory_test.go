package clikit

import (
	"bytes"
	"encoding/json"
	"flag"
	"io"
	"os"
	"path/filepath"
	"runtime/debug"
	"strings"
	"testing"
	"time"

	"github.com/sunholo-data/ailang/internal/iface"
	"github.com/sunholo-data/ailang/internal/pkg"
	"github.com/sunholo-data/ailang/internal/types"
	"github.com/sunholo-data/ailang/pkg/ai"
)

func testProviderManifest(pkgName, providerName string, depLine string) string {
	deps := ""
	if depLine != "" {
		deps = "\n[dependencies]\n" + depLine + "\n"
	}
	return `[package]
name = "` + pkgName + `"
version = "0.1.0"
edition = "1"

[exports]
modules = ["` + pkgName + `/core"]
` + deps + `
[[ai_provider]]
schema_version = 1
name = "` + providerName + `"
endpoint = "http://localhost:8000/v1/chat/completions"
request_shape = "openai_chat"
response_path = "$.choices[0].message.content"
error_path = "$.error.message"
auth = { type = "bearer", env = "TEST_API_KEY" }
cost = { input_per_1m_usd = 0.0, output_per_1m_usd = 0.0, currency = "USD" }
capabilities = { tool_calling = false, json_mode = true, streaming = false, vision = false, structured_outputs = false }
`
}

func TestConfigDrivenProviders(t *testing.T) {
	origGlobal := ai.GlobalProviderRegistry
	ai.GlobalProviderRegistry = ai.NewProviderRegistry()
	t.Cleanup(func() { ai.GlobalProviderRegistry = origGlobal })

	spec := pkg.AIProviderSpec{
		SchemaVersion: 1,
		Name:          "custom_vllm",
		Endpoint:      "http://localhost:8000/v1/chat/completions",
		RequestShape:  "openai_chat",
		ResponsePath:  "$.choices[0].message.content",
	}
	reg := ai.NewProviderRegistry()
	err := RegisterConfigDrivenProviders(reg, []ManifestSource{
		{Manifest: nil, Path: "ignored.toml"},
		{Manifest: &pkg.PackageManifest{AIProviders: []pkg.AIProviderSpec{spec}}, Path: "a/ailang.toml"},
	})
	if err != nil {
		t.Fatalf("RegisterConfigDrivenProviders: %v", err)
	}
	if _, ok := reg.Lookup("custom_vllm"); !ok {
		t.Fatal("expected custom_vllm in explicit registry")
	}

	// Duplicate registration from a different source fails loudly.
	err = RegisterConfigDrivenProviders(reg, []ManifestSource{
		{Manifest: &pkg.PackageManifest{AIProviders: []pkg.AIProviderSpec{spec}}, Path: "b/ailang.toml"},
	})
	if err == nil || !strings.Contains(err.Error(), "failed to register [[ai_provider]]") {
		t.Fatalf("expected duplicate registration error, got: %v", err)
	}

	// Nil registry targets GlobalProviderRegistry; LookupConfigDrivenProvider reads it.
	if p := LookupConfigDrivenProvider("missing_provider"); p != nil {
		t.Fatalf("expected nil for missing provider, got %T", p)
	}
	if err := RegisterConfigDrivenProviders(nil, []ManifestSource{
		{Manifest: &pkg.PackageManifest{AIProviders: []pkg.AIProviderSpec{spec}}, Path: "global/ailang.toml"},
	}); err != nil {
		t.Fatalf("RegisterConfigDrivenProviders(nil): %v", err)
	}
	if p := LookupConfigDrivenProvider("custom_vllm"); p == nil {
		t.Fatal("expected LookupConfigDrivenProvider to find custom_vllm")
	}
}

func TestHarvestAndRegisterFromDir(t *testing.T) {
	origGlobal := ai.GlobalProviderRegistry
	ai.GlobalProviderRegistry = ai.NewProviderRegistry()
	t.Cleanup(func() { ai.GlobalProviderRegistry = origGlobal })

	// No manifest -> no error.
	if err := HarvestAndRegisterFromDir(t.TempDir()); err != nil {
		t.Fatalf("empty dir: %v", err)
	}

	// Invalid manifest -> returns nil (best-effort harvest).
	badDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(badDir, pkg.ManifestFile), []byte("not valid toml [[["), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := HarvestAndRegisterFromDir(badDir); err != nil {
		t.Fatalf("invalid manifest dir: %v", err)
	}

	// Root manifest + lockfile transitive path dep, each declaring an [[ai_provider]].
	ws := t.TempDir()
	depDir := filepath.Join(ws, "dep")
	rootDir := filepath.Join(ws, "root")
	if err := os.MkdirAll(depDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(rootDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(depDir, pkg.ManifestFile), []byte(testProviderManifest("sunholo/dep_ai", "dep_provider", "")), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(rootDir, pkg.ManifestFile), []byte(testProviderManifest("sunholo/root_app", "root_provider", `"sunholo/dep_ai" = { path = "../dep" }`)), 0o644); err != nil {
		t.Fatal(err)
	}
	lock := pkg.LockFile{
		Schema:      pkg.LockFileSchema,
		Version:     "1.0.0",
		GeneratedAt: time.Unix(100, 0).UTC(),
		Generator:   "test",
		Packages: []pkg.LockedPackage{
			{
				Name:        "sunholo/dep_ai",
				Version:     "0.1.0",
				ContentHash: "sha256:0000",
				Source:      "path",
				Path:        "../dep",
			},
		},
	}
	lockBytes, err := json.Marshal(lock)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(rootDir, pkg.LockFileName), lockBytes, 0o644); err != nil {
		t.Fatal(err)
	}

	if err := HarvestAndRegisterFromDir(rootDir); err != nil {
		t.Fatalf("HarvestAndRegisterFromDir: %v", err)
	}
	if LookupConfigDrivenProvider("root_provider") == nil {
		t.Error("expected root_provider to be registered")
	}
	if LookupConfigDrivenProvider("dep_provider") == nil {
		t.Error("expected dep_provider from transitive lockfile dep to be registered")
	}
}

func TestRoutingSnapshotAndResolve(t *testing.T) {
	fs := flag.NewFlagSet("routing", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	rfs := RegisterRoutingFlags(fs)
	if err := fs.Parse([]string{
		"--routing-fallback", "anthropic, openai",
		"--routing-require", "structured_outputs, tool_calling",
		"--routing-prefer", "fastest",
		"--routing-max-price", "2.50",
		"--allow-routing",
	}); err != nil {
		t.Fatal(err)
	}
	snap := rfs.Snapshot()
	if snap.Fallback != "anthropic, openai" || snap.Require != "structured_outputs, tool_calling" ||
		snap.Prefer != "fastest" || snap.MaxPrice != "2.50" || !snap.AllowRouting {
		t.Fatalf("unexpected snapshot: %+v", snap)
	}

	pol, err := BuildRoutingPolicy("openrouter", snap.Fallback, snap.Require, snap.Prefer, snap.MaxPrice, true)
	if err != nil {
		t.Fatalf("BuildRoutingPolicy: %v", err)
	}
	if len(pol.Require) != 2 || pol.Require[0] != "structured_outputs" || pol.Require[1] != "tool_calling" {
		t.Errorf("Require = %v", pol.Require)
	}
	if _, err := BuildRoutingPolicy("openrouter", "", "", "", "not-a-price", true); err == nil {
		t.Fatal("expected error for invalid --routing-max-price")
	}

	// DetermineDeclaredAIMode edge cases.
	if got := DetermineDeclaredAIMode(nil, "main"); got != "" {
		t.Errorf("nil iface = %q, want empty", got)
	}
	ifc := iface.NewIface("test/mod")
	if got := DetermineDeclaredAIMode(ifc, "missing"); got != "" {
		t.Errorf("missing export = %q, want empty", got)
	}
	ifc.AddExport("nilType", nil, false)
	if got := DetermineDeclaredAIMode(ifc, "nilType"); got != "" {
		t.Errorf("nil type = %q, want empty", got)
	}
	ifc.AddExport("notFunc", &types.Scheme{Type: types.TInt}, true)
	if got := DetermineDeclaredAIMode(ifc, "notFunc"); got != "" {
		t.Errorf("non-func = %q, want empty", got)
	}

	makeAIFunc := func(name, mode string) {
		row := &types.Row{
			Kind:   types.EffectRow,
			Labels: map[string]types.Type{"AI": types.TUnit},
			Params: map[string]map[string]string{"AI": {"mode": mode}},
		}
		ifc.AddExport(name, &types.Scheme{Type: &types.TFunc2{EffectRow: row, Return: types.TUnit}}, false)
	}
	makeAIFunc("routeableMain", "routeable")
	makeAIFunc("replayMain", "replay-only")
	makeAIFunc("strictMain", "pinned")

	if got := DetermineDeclaredAIMode(ifc, "routeableMain"); got != "routeable" {
		t.Errorf("routeableMain mode = %q", got)
	}

	// ResolveRoutingPolicy relaxes --allow-routing for routeable and replay-only.
	noAck := RoutingFlagValues{Fallback: "anthropic", AllowRouting: false}
	if _, err := ResolveRoutingPolicy(noAck, ifc, "strictMain"); err == nil {
		t.Fatal("strict mode without --allow-routing should fail")
	}
	for _, entry := range []string{"routeableMain", "replayMain"} {
		pol, err := ResolveRoutingPolicy(noAck, ifc, entry)
		if err != nil || pol == nil {
			t.Fatalf("ResolveRoutingPolicy(%s) = %v, %v", entry, pol, err)
		}
	}
}

func TestMemoryLimitApplyAndErrors(t *testing.T) {
	origLimit := debug.SetMemoryLimit(-1)
	t.Cleanup(func() { debug.SetMemoryLimit(origLimit) })
	t.Setenv("AILANG_MEMLIMIT", "")

	// Unparseable cgroup file and read error (directory where file expected).
	badRoot := fakeCgroup(t, map[string]string{"memory.max": "notanumber\n"})
	if _, _, err := CgroupMemoryLimitFrom(badRoot); err == nil {
		t.Fatal("expected unparseable cgroup error")
	}
	dirRoot := t.TempDir()
	if err := os.Mkdir(filepath.Join(dirRoot, "memory.max"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, _, err := CgroupMemoryLimitFrom(dirRoot); err == nil {
		t.Fatal("expected read error when memory.max is a directory")
	}

	// ResolveMemoryLimit error paths: non-positive, cgroup error, cgroup max.
	if _, _, err := ResolveMemoryLimit("0MB"); err == nil {
		t.Fatal("expected non-positive memory limit error")
	}
	prevCgroup := CgroupRootForTest
	t.Cleanup(func() { CgroupRootForTest = prevCgroup })

	CgroupRootForTest = badRoot
	if _, _, err := ResolveMemoryLimit("cgroup"); err == nil {
		t.Fatal("expected cgroup resolve error")
	}
	CgroupRootForTest = fakeCgroup(t, map[string]string{"memory.max": "max\n"})
	if n, src, err := ResolveMemoryLimit("cgroup"); err != nil || n != 0 || !strings.Contains(src, "max") {
		t.Fatalf("cgroup max: %d %q %v", n, src, err)
	}

	// ApplyResolvedMemoryLimit: error, positive (verbose + quiet), cgroup-max (verbose), none.
	if _, err := ApplyResolvedMemoryLimit("badsize", true); err == nil {
		t.Fatal("expected error from ApplyResolvedMemoryLimit(badsize)")
	}
	_, stderr := captureStdoutStderr(t, func() {
		n, err := ApplyResolvedMemoryLimit("256MB", false)
		if err != nil || n != 256<<20 {
			t.Errorf("ApplyResolvedMemoryLimit(256MB) = %d, %v", n, err)
		}
	})
	if !strings.Contains(stderr, "memory limit: 256 MB") {
		t.Errorf("stderr = %q, want memory limit message", stderr)
	}

	_, stderr = captureStdoutStderr(t, func() {
		n, err := ApplyResolvedMemoryLimit("cgroup", false)
		if err != nil || n != 0 {
			t.Errorf("ApplyResolvedMemoryLimit(cgroup max) = %d, %v", n, err)
		}
	})
	if !strings.Contains(stderr, "memory limit: none") {
		t.Errorf("stderr = %q, want memory limit: none", stderr)
	}

	_, stderr = captureStdoutStderr(t, func() {
		n, err := ApplyResolvedMemoryLimit("", false)
		if err != nil || n != 0 {
			t.Errorf("ApplyResolvedMemoryLimit(empty) = %d, %v", n, err)
		}
	})
	if stderr != "" {
		t.Errorf("expected no stderr for empty limit, got %q", stderr)
	}
}

func TestNormalizeAndParseNormalizedFlagsEdgeCases(t *testing.T) {
	// nil FlagSet is a safe no-op.
	if got, err := NormalizeArgsForFlags([]string{"a", "-b"}, nil); err != nil || len(got) != 2 {
		t.Fatalf("nil fs NormalizeArgsForFlags = %v, %v", got, err)
	}
	if err := ParseNormalizedFlags(nil, []string{"a"}); err != nil {
		t.Fatalf("nil fs ParseNormalizedFlags = %v", err)
	}

	// Unknown flags and lone "-" stay intact.
	fs := sendLikeFlagSet()
	out, err := NormalizeArgsForFlags([]string{"-", "--unknown=1", "--other", "pos"}, fs)
	if err != nil {
		t.Fatalf("NormalizeArgsForFlags: %v", err)
	}
	if len(out) != 4 || out[0] != "--unknown=1" || out[1] != "--other" || out[2] != "-" || out[3] != "pos" {
		t.Errorf("unexpected normalized args: %v", out)
	}

	// ParseNormalizedFlags error path: ContinueOnError with default PrintDefaults.
	var buf bytes.Buffer
	fsDefault := flag.NewFlagSet("def", flag.ContinueOnError)
	fsDefault.SetOutput(&buf)
	fsDefault.String("name", "", "a name")
	if err := ParseNormalizedFlags(fsDefault, []string{"pos", "--name"}); err == nil {
		t.Fatal("expected missing-value error")
	}
	if !strings.Contains(buf.String(), "flag --name needs a value") {
		t.Errorf("output = %q", buf.String())
	}

	// ContinueOnError with custom Usage hook.
	usageCalled := false
	fsUsage := flag.NewFlagSet("custom", flag.ContinueOnError)
	fsUsage.SetOutput(io.Discard)
	fsUsage.String("name", "", "")
	fsUsage.Usage = func() { usageCalled = true }
	if err := ParseNormalizedFlags(fsUsage, []string{"--name"}); err == nil {
		t.Fatal("expected error with custom Usage")
	}
	if !usageCalled {
		t.Error("expected custom Usage to be invoked")
	}

	// PanicOnError panics on normalize error.
	fsPanic := flag.NewFlagSet("panic", flag.PanicOnError)
	fsPanic.SetOutput(io.Discard)
	fsPanic.String("name", "", "")
	didPanic := false
	func() {
		defer func() {
			if recover() != nil {
				didPanic = true
			}
		}()
		_ = ParseNormalizedFlags(fsPanic, []string{"--name"})
	}()
	if !didPanic {
		t.Error("expected PanicOnError FlagSet to panic")
	}
}
