package main

import (
	"testing"
	"time"

	"github.com/sunholo-data/ailang/internal/config"
)

func TestResolvePublishTimeout(t *testing.T) {
	t.Run("default when flag and env unset", func(t *testing.T) {
		t.Setenv(config.EnvPublishTimeout, "")
		got, err := resolvePublishTimeout("")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if got != defaultPublishTimeout {
			t.Fatalf("got %s, want %s", got, defaultPublishTimeout)
		}
	})

	t.Run("env var used when flag unset", func(t *testing.T) {
		t.Setenv(config.EnvPublishTimeout, "12m")
		got, err := resolvePublishTimeout("")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if got != 12*time.Minute {
			t.Fatalf("got %s, want 12m", got)
		}
	})

	t.Run("flag overrides env var", func(t *testing.T) {
		t.Setenv(config.EnvPublishTimeout, "12m")
		got, err := resolvePublishTimeout("7m30s")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if got != 7*time.Minute+30*time.Second {
			t.Fatalf("got %s, want 7m30s", got)
		}
	})

	t.Run("invalid or non-positive rejected", func(t *testing.T) {
		t.Setenv(config.EnvPublishTimeout, "")
		for _, bad := range []string{"0s", "-5m", "nope"} {
			if _, err := resolvePublishTimeout(bad); err == nil {
				t.Fatalf("expected error for %q, got nil", bad)
			}
		}
	})
}
