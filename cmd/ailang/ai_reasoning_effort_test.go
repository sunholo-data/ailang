package main

import (
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/effects"
)

func TestAISetup_ValidateReasoningEffort(t *testing.T) {
	for _, valid := range []string{"", "off", "low", "medium", "high", "xhigh", "max"} {
		if err := (aiSetup{ReasoningEffort: valid}).validateReasoningEffort(); err != nil {
			t.Errorf("validateReasoningEffort(%q): unexpected error %v", valid, err)
		}
	}
	for _, invalid := range []string{"turbo", "HIGH", "none", "minimal"} {
		err := (aiSetup{ReasoningEffort: invalid}).validateReasoningEffort()
		if err == nil {
			t.Errorf("validateReasoningEffort(%q): expected error, got nil", invalid)
			continue
		}
		if !strings.Contains(err.Error(), "--ai-reasoning-effort") {
			t.Errorf("validateReasoningEffort(%q): error %q should name flag", invalid, err.Error())
		}
	}
}

func TestPrepareAndSetupAIHandler_RejectsInvalidReasoningEffortEarly(t *testing.T) {
	effCtx := effects.NewEffContext(nil)
	cfg := aiSetup{Stub: true, ReasoningEffort: "bogus"}

	if err := prepareRunAIHandler(effCtx, cfg, nil, nil); err == nil {
		t.Fatal("prepareRunAIHandler: expected error for invalid reasoning effort, got nil")
	}
	if err := setupAIHandler(effCtx, cfg, nil, nil); err == nil {
		t.Fatal("setupAIHandler: expected error for invalid reasoning effort, got nil")
	}
}
