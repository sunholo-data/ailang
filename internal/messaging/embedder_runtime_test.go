package messaging

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/config"
	"github.com/sunholo-data/ailang/internal/testutil"
)

func TestLoadRuntimeEmbedConfig_NoneSkipsConfigStat(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("chmod 0000 permission test requires unix")
	}
	if os.Geteuid() == 0 {
		t.Skip("root bypasses 0000 directory permissions")
	}

	unreadableHome := filepath.Join(t.TempDir(), "locked-home")
	if err := os.MkdirAll(filepath.Join(unreadableHome, ".ailang"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(unreadableHome, 0o000); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(unreadableHome, 0o700) })

	testutil.SetHomeDir(t, unreadableHome)
	t.Setenv(config.EnvConfigFile, "")
	t.Setenv(config.EnvEmbedProvider, "")

	none := "none"
	cfg, err := LoadRuntimeEmbedConfig(&none, nil)
	if err != nil {
		t.Fatalf("LoadRuntimeEmbedConfig(none, nil) failed with unreadable HOME: %v", err)
	}
	if cfg.Provider != "none" {
		t.Fatalf("Provider = %q, want %q", cfg.Provider, "none")
	}

	// --embed-model with --embed-provider none still returns validation error
	model := "foo"
	if _, err := LoadRuntimeEmbedConfig(&none, &model); err == nil || !strings.Contains(err.Error(), "--embed-model needs an embedding provider") {
		t.Fatalf("expected --embed-model error, got %v", err)
	}

	// AILANG_EMBED_PROVIDER=none with nil flag also skips config stat
	t.Setenv(config.EnvEmbedProvider, "none")
	cfgEnv, err := LoadRuntimeEmbedConfig(nil, nil)
	if err != nil {
		t.Fatalf("LoadRuntimeEmbedConfig(nil, nil) with AILANG_EMBED_PROVIDER=none failed: %v", err)
	}
	if cfgEnv.Provider != "none" {
		t.Fatalf("Provider = %q, want %q", cfgEnv.Provider, "none")
	}
}
