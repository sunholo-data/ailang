package main

import (
	"strings"
	"testing"
	"time"

	"github.com/sunholo-data/ailang/internal/config"
	"github.com/sunholo-data/ailang/internal/effects"
)

func TestAISetup_ResolveTimeout(t *testing.T) {
	t.Setenv(config.EnvAITimeout, "")

	if d, err := (aiSetup{}).resolveTimeout(); err != nil || d != 0 {
		t.Fatalf("unset: got (%v, %v), want (0, nil)", d, err)
	}

	if d, err := (aiSetup{Timeout: "30s"}).resolveTimeout(); err != nil || d != 30*time.Second {
		t.Fatalf("flag 30s: got (%v, %v), want (30s, nil)", d, err)
	}

	if d, err := (aiSetup{Timeout: "120"}).resolveTimeout(); err != nil || d != 120*time.Second {
		t.Fatalf("flag 120: got (%v, %v), want (120s, nil)", d, err)
	}

	t.Setenv(config.EnvAITimeout, "45s")
	if d, err := (aiSetup{}).resolveTimeout(); err != nil || d != 45*time.Second {
		t.Fatalf("env 45s: got (%v, %v), want (45s, nil)", d, err)
	}

	// Flag beats env var.
	if d, err := (aiSetup{Timeout: "2m"}).resolveTimeout(); err != nil || d != 2*time.Minute {
		t.Fatalf("flag over env: got (%v, %v), want (2m, nil)", d, err)
	}

	// Invalid flag fails loudly and names --ai-timeout.
	for _, bad := range []string{"0", "0s", "-5s", "nope"} {
		_, err := (aiSetup{Timeout: bad}).resolveTimeout()
		if err == nil || !strings.Contains(err.Error(), "--ai-timeout") {
			t.Errorf("flag %q: got %v, want error naming --ai-timeout", bad, err)
		}
	}

	// Invalid env fails loudly and names AILANG_AI_TIMEOUT.
	t.Setenv(config.EnvAITimeout, "bad-dur")
	if _, err := (aiSetup{}).resolveTimeout(); err == nil || !strings.Contains(err.Error(), config.EnvAITimeout) {
		t.Errorf("env bad-dur: got %v, want error naming %s", err, config.EnvAITimeout)
	}
}

func TestSetupAIHandler_RejectsInvalidTimeout(t *testing.T) {
	t.Setenv(config.EnvAITimeout, "")
	effCtx := effects.NewEffContext(nil)

	if err := prepareRunAIHandler(effCtx, aiSetup{Stub: true, Timeout: "bogus"}, nil, nil); err == nil || !strings.Contains(err.Error(), "--ai-timeout") {
		t.Fatalf("prepareRunAIHandler invalid --ai-timeout: got %v", err)
	}

	t.Setenv(config.EnvAITimeout, "-1s")
	if err := prepareRunAIHandler(effCtx, aiSetup{Stub: true}, nil, nil); err == nil || !strings.Contains(err.Error(), config.EnvAITimeout) {
		t.Fatalf("prepareRunAIHandler invalid AILANG_AI_TIMEOUT: got %v", err)
	}
}
