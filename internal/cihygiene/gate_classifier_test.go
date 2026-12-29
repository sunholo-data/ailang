package cihygiene

import "testing"

func TestGateTargetNonPrefixGates(t *testing.T) {
	for _, target := range []string{"fmt-check", "shellcheck-autopush", "test-fmt-check", "test-shellcheck-autopush"} {
		if !gateTarget(target) {
			t.Errorf("%s escapes workflow wiring checks", target)
		}
	}
	for _, target := range []string{"fmt", "fmt-check-ail", "test-parser"} {
		if gateTarget(target) {
			t.Errorf("%s incorrectly classified as a check gate", target)
		}
	}
}
