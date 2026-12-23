package cli

import (
	"testing"

	"github.com/sunholo-data/ailang/internal/effects"
)

func TestSetupDefaultAIHandler_StubAndAPIKey(t *testing.T) {
	t.Run("stub", func(t *testing.T) {
		eff := effects.NewEffContext(nil)
		if err := setupDefaultAIHandler(eff, true, "", 0); err != nil {
			t.Fatalf("stub setup failed: %v", err)
		}
		if eff.AI == nil {
			t.Fatal("expected AI context for --ai-stub")
		}
	})

	t.Run("noop when neither stub nor model", func(t *testing.T) {
		eff := effects.NewEffContext(nil)
		if err := setupDefaultAIHandler(eff, false, "", 0); err != nil {
			t.Fatalf("noop setup failed: %v", err)
		}
		if eff.AI != nil {
			t.Fatal("expected nil AI context when no --ai flag is set")
		}
	})

	t.Run("google model with API key", func(t *testing.T) {
		t.Setenv("GOOGLE_API_KEY", "test-key-not-used")
		t.Setenv("GEMINI_API_KEY", "test-key-not-used")
		eff := effects.NewEffContext(nil)
		if err := setupDefaultAIHandler(eff, false, "gemini-2-5-flash", 256); err != nil {
			t.Fatalf("gemini-2-5-flash setup failed: %v", err)
		}
		if eff.AI == nil {
			t.Fatal("expected AI context for gemini-2-5-flash")
		}
	})
}
