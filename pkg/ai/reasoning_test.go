package ai

import (
	"errors"
	"testing"
)

// TestResolveReasoning_TableDriven is the AC15 resolver matrix: all five effort
// values, invalid values, invalid option types/ranges, every precedence combo
// of the four inputs (typed effort, reasoning_effort, thinking_budget_tokens,
// reasoning_max_tokens), reasoning_max_tokens on every provider and combined
// with each other control, unsupported models, MaxTokens==0, budget==MaxTokens,
// budget==MaxTokens-1, and Gemini/Anthropic B==0 with MaxTokens unset.
//
// The capability table is EMPTY, so any non-empty effort/enabled-budget on any
// model rejects with ErrUnsupportedReasoningEffort (fail-loud). "off"/B==0 also
// hits the capability gate (exact disablement must be verified too).
func TestResolveReasoning_TableDriven(t *testing.T) {
	tests := []struct {
		name     string
		provider string
		model    string
		req      *Request
		wantKind ReasoningKind
		wantErr  error // sentinel; nil = expect success
	}{
		// --- all controls unset: preserve body (ReasoningNone) --------------
		{"unset_openai", reasoningProviderOpenAI, "gpt-5", &Request{}, ReasoningNone, nil},
		{"unset_gemini", reasoningProviderGemini, "gemini-3", &Request{}, ReasoningNone, nil},
		{"unset_anthropic", reasoningProviderAnthropic, "claude", &Request{}, ReasoningNone, nil},
		{"unset_openrouter", reasoningProviderOpenRouter, "x/y", &Request{}, ReasoningNone, nil},

		// --- invalid typed effort -------------------------------------------
		{"invalid_typed", reasoningProviderOpenAI, "gpt-5",
			&Request{ReasoningEffort: "bogus"}, ReasoningNone, ErrInvalidReasoningEffort},
		{"invalid_typed_caps", reasoningProviderGemini, "g",
			&Request{ReasoningEffort: "HIGH"}, ReasoningNone, ErrInvalidReasoningEffort},

		// --- invalid legacy reasoning_effort (non-string / bad value) -------
		{"legacy_effort_nonstring", reasoningProviderOpenAI, "gpt-5",
			&Request{Options: map[string]any{"reasoning_effort": 3}}, ReasoningNone, ErrInvalidReasoningEffort},
		{"legacy_effort_badvalue", reasoningProviderOpenRouter, "x/y",
			&Request{Options: map[string]any{"reasoning_effort": "turbo"}}, ReasoningNone, ErrInvalidReasoningEffort},

		// --- valid effort but capability table empty => unsupported ---------
		{"effort_off_unregistered", reasoningProviderOpenAI, "gpt-5",
			&Request{ReasoningEffort: "off"}, ReasoningNone, ErrUnsupportedReasoningEffort},
		{"effort_low_unregistered", reasoningProviderOpenRouter, "x/y",
			&Request{ReasoningEffort: "low"}, ReasoningNone, ErrUnsupportedReasoningEffort},
		{"effort_high_gemini_unregistered", reasoningProviderGemini, "gemini-3",
			&Request{ReasoningEffort: "high", MaxTokens: 20000}, ReasoningNone, ErrUnsupportedReasoningEffort},
		{"effort_xhigh_unregistered", reasoningProviderOpenRouter, "deepseek/deepseek-v4.1-flash",
			&Request{ReasoningEffort: "xhigh"}, ReasoningNone, ErrUnsupportedReasoningEffort},
		{"effort_max_ollama_unregistered", reasoningProviderOllama, "deepseek-v4.1-flash:cloud",
			&Request{ReasoningEffort: "max"}, ReasoningNone, ErrUnsupportedReasoningEffort},

		// --- precedence: typed + legacy identical => OK path (still gated) ---
		{"typed_legacy_identical_gated", reasoningProviderOpenAI, "gpt-5",
			&Request{ReasoningEffort: "medium", Options: map[string]any{"reasoning_effort": "medium"}},
			ReasoningNone, ErrUnsupportedReasoningEffort},
		// --- precedence: typed + legacy differ => conflict ------------------
		{"typed_legacy_conflict", reasoningProviderOpenAI, "gpt-5",
			&Request{ReasoningEffort: "high", Options: map[string]any{"reasoning_effort": "low"}},
			ReasoningNone, ErrConflictingReasoningConfig},

		// --- thinking_budget_tokens type checks -----------------------------
		{"budget_float_rejected", reasoningProviderGemini, "g",
			&Request{Options: map[string]any{"thinking_budget_tokens": 1024.0}}, ReasoningNone, ErrInvalidThinkingBudget},
		{"budget_string_rejected", reasoningProviderGemini, "g",
			&Request{Options: map[string]any{"thinking_budget_tokens": "1024"}}, ReasoningNone, ErrInvalidThinkingBudget},
		{"budget_negative_rejected", reasoningProviderGemini, "g",
			&Request{Options: map[string]any{"thinking_budget_tokens": -1}, MaxTokens: 5000}, ReasoningNone, ErrInvalidThinkingBudget},
		// Anthropic 1..1023 rejected
		{"anthropic_budget_below_min", reasoningProviderAnthropic, "claude",
			&Request{Options: map[string]any{"thinking_budget_tokens": 512}, MaxTokens: 5000}, ReasoningNone, ErrInvalidThinkingBudget},

		// --- thinking_budget_tokens on unsupported providers ----------------
		{"budget_on_openai_rejected", reasoningProviderOpenAI, "gpt-5",
			&Request{Options: map[string]any{"thinking_budget_tokens": 1024}}, ReasoningNone, ErrUnsupportedReasoningEffort},
		{"budget_on_openrouter_rejected", reasoningProviderOpenRouter, "x/y",
			&Request{Options: map[string]any{"thinking_budget_tokens": 1024}}, ReasoningNone, ErrUnsupportedReasoningEffort},

		// --- budget vs MaxTokens (Gemini/Anthropic), enabled thinking -------
		{"gemini_budget_maxtokens_unset", reasoningProviderGemini, "g",
			&Request{Options: map[string]any{"thinking_budget_tokens": 1024}}, ReasoningNone, ErrReasoningBudgetExceedsMaxTokens},
		{"gemini_budget_eq_maxtokens", reasoningProviderGemini, "g",
			&Request{Options: map[string]any{"thinking_budget_tokens": 1024}, MaxTokens: 1024}, ReasoningNone, ErrReasoningBudgetExceedsMaxTokens},
		{"anthropic_budget_eq_maxtokens", reasoningProviderAnthropic, "claude",
			&Request{Options: map[string]any{"thinking_budget_tokens": 1024}, MaxTokens: 1024}, ReasoningNone, ErrReasoningBudgetExceedsMaxTokens},
		// budget == MaxTokens-1 passes the MaxTokens gate (1023 < 1024) but hits
		// the empty capability table => unsupported.
		{"gemini_budget_maxtokens_minus1_capgate", reasoningProviderGemini, "g",
			&Request{Options: map[string]any{"thinking_budget_tokens": 1023}, MaxTokens: 1024}, ReasoningNone, ErrUnsupportedReasoningEffort},

		// --- B==0 exemption: no MaxTokens needed, but capability gate fires --
		{"gemini_budget_zero_maxtokens_unset_capgate", reasoningProviderGemini, "g",
			&Request{Options: map[string]any{"thinking_budget_tokens": 0}}, ReasoningNone, ErrUnsupportedReasoningEffort},
		{"anthropic_budget_zero_maxtokens_unset_capgate", reasoningProviderAnthropic, "claude",
			&Request{Options: map[string]any{"thinking_budget_tokens": 0}}, ReasoningNone, ErrUnsupportedReasoningEffort},

		// --- budget disagrees with effort => conflict -----------------------
		{"budget_effort_disagree", reasoningProviderGemini, "g",
			&Request{ReasoningEffort: "low", Options: map[string]any{"thinking_budget_tokens": 4096}, MaxTokens: 20000},
			ReasoningNone, ErrConflictingReasoningConfig},

		// --- reasoning_max_tokens (deprecated OpenRouter-only) --------------
		{"rmax_on_openai_rejected", reasoningProviderOpenAI, "gpt-5",
			&Request{Options: map[string]any{"reasoning_max_tokens": 2000}}, ReasoningNone, ErrUnsupportedReasoningEffort},
		{"rmax_on_gemini_rejected", reasoningProviderGemini, "g",
			&Request{Options: map[string]any{"reasoning_max_tokens": 2000}}, ReasoningNone, ErrUnsupportedReasoningEffort},
		{"rmax_on_anthropic_rejected", reasoningProviderAnthropic, "claude",
			&Request{Options: map[string]any{"reasoning_max_tokens": 2000}}, ReasoningNone, ErrUnsupportedReasoningEffort},
		{"rmax_bad_type", reasoningProviderOpenRouter, "x/y",
			&Request{Options: map[string]any{"reasoning_max_tokens": "2000"}}, ReasoningNone, ErrInvalidThinkingBudget},
		{"rmax_below_one", reasoningProviderOpenRouter, "x/y",
			&Request{Options: map[string]any{"reasoning_max_tokens": 0}}, ReasoningNone, ErrInvalidThinkingBudget},
		// rmax alone on OpenRouter: preserved (today's body)
		{"rmax_alone_openrouter_ok", reasoningProviderOpenRouter, "x/y",
			&Request{Options: map[string]any{"reasoning_max_tokens": 2000}}, ReasoningMaxTokensKind, nil},
		// rmax + effort on OpenRouter => conflict
		{"rmax_plus_effort_conflict", reasoningProviderOpenRouter, "x/y",
			&Request{ReasoningEffort: "low", Options: map[string]any{"reasoning_max_tokens": 2000}},
			ReasoningNone, ErrConflictingReasoningConfig},
		{"rmax_plus_legacy_effort_conflict", reasoningProviderOpenRouter, "x/y",
			&Request{Options: map[string]any{"reasoning_effort": "low", "reasoning_max_tokens": 2000}},
			ReasoningNone, ErrConflictingReasoningConfig},
		// rmax + thinking_budget_tokens => ALWAYS conflict on every provider
		{"rmax_plus_budget_conflict_openrouter", reasoningProviderOpenRouter, "x/y",
			&Request{Options: map[string]any{"reasoning_max_tokens": 2000, "thinking_budget_tokens": 1024}},
			ReasoningNone, ErrConflictingReasoningConfig},
		{"rmax_plus_budget_conflict_gemini", reasoningProviderGemini, "g",
			&Request{Options: map[string]any{"reasoning_max_tokens": 2000, "thinking_budget_tokens": 1024}, MaxTokens: 9000},
			ReasoningNone, ErrConflictingReasoningConfig},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dec, err := ResolveReasoning(tt.req, tt.provider, tt.model)
			if tt.wantErr == nil {
				if err != nil {
					t.Fatalf("expected success, got error: %v", err)
				}
				if dec.Kind != tt.wantKind {
					t.Fatalf("kind = %v, want %v", dec.Kind, tt.wantKind)
				}
				return
			}
			if err == nil {
				t.Fatalf("expected error %v, got nil (decision %+v)", tt.wantErr, dec)
			}
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("errors.Is mismatch: got %v, want sentinel %v", err, tt.wantErr)
			}
			// Wire shape: must be a non-retryable *AIError with SchemaValidation.
			var aiErr *AIError
			if !errors.As(err, &aiErr) {
				t.Fatalf("error is not *AIError: %T", err)
			}
			if aiErr.Code != CodeSchemaValidation {
				t.Fatalf("AIError.Code = %q, want %q", aiErr.Code, CodeSchemaValidation)
			}
			if aiErr.Retryable {
				t.Fatalf("reasoning error must be non-retryable")
			}
		})
	}
}

// TestResolveReasoning_CapabilityRegistered proves the resolver honors a
// registered capability entry (positive path), using a temporary table override
// so the shipped table stays empty.
func TestResolveReasoning_CapabilityRegistered(t *testing.T) {
	orig := reasoningCapabilities
	defer func() { reasoningCapabilities = orig }()
	reasoningCapabilities = map[string]map[string]map[string]bool{
		reasoningProviderOpenAI: {
			"gpt-verified": {
				ReasoningEffortLow:    true,
				ReasoningEffortMedium: true,
				ReasoningEffortHigh:   true,
			},
		},
		reasoningProviderGemini: {
			"gemini-verified": {
				ReasoningEffortOff:  true,
				ReasoningEffortHigh: true,
			},
		},
	}

	// OpenAI qualitative effort on a registered model.
	dec, err := ResolveReasoning(&Request{ReasoningEffort: "high"}, reasoningProviderOpenAI, "gpt-verified")
	if err != nil {
		t.Fatalf("registered openai high: unexpected error %v", err)
	}
	if dec.Kind != ReasoningEffortKind || dec.Effort != "high" {
		t.Fatalf("registered openai high: got %+v", dec)
	}

	// Gemini effort maps to an absolute budget with MaxTokens > budget.
	dec, err = ResolveReasoning(&Request{ReasoningEffort: "high", MaxTokens: 20000}, reasoningProviderGemini, "gemini-verified")
	if err != nil {
		t.Fatalf("registered gemini high: unexpected error %v", err)
	}
	if dec.Kind != ReasoningEffortKind || dec.Budget != 16384 || !dec.BudgetSet {
		t.Fatalf("registered gemini high: got %+v", dec)
	}

	// Gemini "off" on a registered model => budget 0, no MaxTokens needed.
	dec, err = ResolveReasoning(&Request{ReasoningEffort: "off"}, reasoningProviderGemini, "gemini-verified")
	if err != nil {
		t.Fatalf("registered gemini off: unexpected error %v", err)
	}
	if dec.Kind != ReasoningEffortKind || dec.Budget != 0 || !dec.BudgetSet {
		t.Fatalf("registered gemini off: got %+v", dec)
	}

	// Registered gemini "high" but MaxTokens == budget => reject.
	_, err = ResolveReasoning(&Request{ReasoningEffort: "high", MaxTokens: 16384}, reasoningProviderGemini, "gemini-verified")
	if !errors.Is(err, ErrReasoningBudgetExceedsMaxTokens) {
		t.Fatalf("registered gemini high budget==maxtokens: want ErrReasoningBudgetExceedsMaxTokens, got %v", err)
	}

	// "medium" not in gemini-verified's set => unsupported.
	_, err = ResolveReasoning(&Request{ReasoningEffort: "medium", MaxTokens: 20000}, reasoningProviderGemini, "gemini-verified")
	if !errors.Is(err, ErrUnsupportedReasoningEffort) {
		t.Fatalf("registered gemini medium (not in set): want ErrUnsupportedReasoningEffort, got %v", err)
	}
}

// TestResolveReasoning_XHighMax_And_AdaptiveAnthropicBypass verifies M1:
// xhigh/max are accepted for qualitative providers (openrouter/ollama/openai)
// and adaptive Anthropic models (bypassing effortToBudget and MaxTokens),
// while legacy budget-style Anthropic models and Gemini reject xhigh/max.
func TestResolveReasoning_XHighMax_And_AdaptiveAnthropicBypass(t *testing.T) {
	restore := OverrideReasoningCapabilitiesForTest(map[string]map[string]map[string]bool{
		reasoningProviderOpenRouter: {
			"deepseek/deepseek-v4.1-flash": {
				ReasoningEffortLow: true, ReasoningEffortMedium: true,
				ReasoningEffortHigh: true, ReasoningEffortXHigh: true, ReasoningEffortMax: true,
			},
		},
		reasoningProviderOllama: {
			"deepseek-v4.1-flash:cloud": {
				ReasoningEffortOff: true, ReasoningEffortLow: true,
				ReasoningEffortHigh: true, ReasoningEffortXHigh: true, ReasoningEffortMax: true,
			},
		},
		reasoningProviderAnthropic: {
			"claude-opus-5": {
				ReasoningEffortOff: true, ReasoningEffortLow: true,
				ReasoningEffortMedium: true, ReasoningEffortHigh: true,
				ReasoningEffortXHigh: true, ReasoningEffortMax: true,
			},
			"claude-sonnet-4-6": {
				ReasoningEffortHigh: true, ReasoningEffortXHigh: true, ReasoningEffortMax: true,
			},
		},
		reasoningProviderGemini: {
			"gemini-3-pro": {
				ReasoningEffortHigh: true, ReasoningEffortMax: true,
			},
		},
	})
	defer restore()

	// OpenRouter & Ollama accept xhigh and max as qualitative decisions.
	for _, tc := range []struct {
		provider, model, effort string
	}{
		{reasoningProviderOpenRouter, "deepseek/deepseek-v4.1-flash", ReasoningEffortXHigh},
		{reasoningProviderOpenRouter, "deepseek/deepseek-v4.1-flash", ReasoningEffortMax},
		{reasoningProviderOllama, "deepseek-v4.1-flash:cloud", ReasoningEffortXHigh},
		{reasoningProviderOllama, "deepseek-v4.1-flash:cloud", ReasoningEffortMax},
		{reasoningProviderOllama, "deepseek-v4.1-flash:cloud", ReasoningEffortOff},
	} {
		dec, err := ResolveReasoning(&Request{ReasoningEffort: tc.effort}, tc.provider, tc.model)
		if err != nil {
			t.Fatalf("%s/%s/%s: unexpected error: %v", tc.provider, tc.model, tc.effort, err)
		}
		if dec.Kind != ReasoningEffortKind || dec.Effort != tc.effort || dec.BudgetSet {
			t.Fatalf("%s/%s/%s: got %+v", tc.provider, tc.model, tc.effort, dec)
		}
	}

	// Adaptive Anthropic bypasses effortToBudget + MaxTokens for xhigh, max, and high.
	for _, effort := range []string{ReasoningEffortHigh, ReasoningEffortXHigh, ReasoningEffortMax} {
		dec, err := ResolveReasoning(&Request{ReasoningEffort: effort, MaxTokens: 0}, reasoningProviderAnthropic, "claude-opus-5")
		if err != nil {
			t.Fatalf("adaptive anthropic %s (MaxTokens=0): unexpected error %v", effort, err)
		}
		if dec.Kind != ReasoningEffortKind || dec.Effort != effort || dec.BudgetSet {
			t.Fatalf("adaptive anthropic %s: got %+v, want qualitative without BudgetSet", effort, dec)
		}
	}

	// Adaptive Anthropic "off" still sets Budget=0, BudgetSet=true for thinkingConfigFor.
	dec, err := ResolveReasoning(&Request{ReasoningEffort: ReasoningEffortOff}, reasoningProviderAnthropic, "claude-opus-5")
	if err != nil {
		t.Fatalf("adaptive anthropic off: unexpected error %v", err)
	}
	if dec.Kind != ReasoningEffortKind || dec.Effort != ReasoningEffortOff || !dec.BudgetSet || dec.Budget != 0 {
		t.Fatalf("adaptive anthropic off: got %+v", dec)
	}

	// Legacy budget-style Anthropic rejects xhigh and max (no fixed-budget mapping).
	for _, effort := range []string{ReasoningEffortXHigh, ReasoningEffortMax} {
		_, err := ResolveReasoning(&Request{ReasoningEffort: effort, MaxTokens: 64000}, reasoningProviderAnthropic, "claude-sonnet-4-6")
		if !errors.Is(err, ErrUnsupportedReasoningEffort) {
			t.Fatalf("legacy anthropic %s: got %v, want ErrUnsupportedReasoningEffort", effort, err)
		}
	}

	// Gemini rejects max (no fixed-budget mapping).
	_, err = ResolveReasoning(&Request{ReasoningEffort: ReasoningEffortMax, MaxTokens: 64000}, reasoningProviderGemini, "gemini-3-pro")
	if !errors.Is(err, ErrUnsupportedReasoningEffort) {
		t.Fatalf("gemini max: got %v, want ErrUnsupportedReasoningEffort", err)
	}
}

func TestParseUnverifiedEffortAllowlist(t *testing.T) {
	disabled := []string{"", "   ", "0", "false", "FALSE", " False "}
	for _, raw := range disabled {
		allow, err := ParseUnverifiedEffortAllowlist(raw)
		if err != nil {
			t.Fatalf("ParseUnverifiedEffortAllowlist(%q): unexpected error %v", raw, err)
		}
		if allow != nil {
			t.Fatalf("ParseUnverifiedEffortAllowlist(%q) = %+v, want nil", raw, allow)
		}
		if allow.Allows("ollama", "deepseek-v4.1-flash:cloud") {
			t.Fatalf("nil allowlist must reject")
		}
	}

	all := []string{"1", "true", "TRUE", "*", " * "}
	for _, raw := range all {
		allow, err := ParseUnverifiedEffortAllowlist(raw)
		if err != nil {
			t.Fatalf("ParseUnverifiedEffortAllowlist(%q): unexpected error %v", raw, err)
		}
		if !allow.Allows("ollama", "deepseek-v4.1-flash:cloud") || !allow.Allows("openai", "gpt-6-luna") || !allow.Allows("gemini", "gemini-helium") {
			t.Fatalf("ParseUnverifiedEffortAllowlist(%q): expected allow-all", raw)
		}
	}

	allow, err := ParseUnverifiedEffortAllowlist("ollama:deepseek-v4.1-flash:cloud, ollama:gemini-helium")
	if err != nil {
		t.Fatalf("ollama list: unexpected error %v", err)
	}
	if !allow.Allows("ollama", "deepseek-v4.1-flash:cloud") {
		t.Fatal("expected ollama:deepseek-v4.1-flash:cloud to match")
	}
	if !allow.Allows("ollama", "gemini-helium") {
		t.Fatal("expected ollama:gemini-helium to match")
	}
	if allow.Allows("openai", "gemini-helium") {
		t.Fatal("ollama:gemini-helium must not match openai")
	}
	if allow.Allows("ollama", "other:cloud") {
		t.Fatal("unlisted ollama model must not match")
	}

	// Bare selector with colon (Ollama tag) must NOT be mis-parsed as provider:model.
	bare, err := ParseUnverifiedEffortAllowlist("deepseek-v4.1-flash:cloud")
	if err != nil {
		t.Fatalf("bare tag: unexpected error %v", err)
	}
	if !bare.Allows("ollama", "deepseek-v4.1-flash:cloud") || !bare.Allows("openai", "deepseek-v4.1-flash:cloud") {
		t.Fatal("bare deepseek-v4.1-flash:cloud should match any provider")
	}
	if bare.Allows("ollama", "deepseek-v4.1-flash") {
		t.Fatal("bare deepseek-v4.1-flash:cloud should not match untagged model")
	}

	// Provider aliases normalize to ResolveReasoning's provider keys.
	alias, err := ParseUnverifiedEffortAllowlist("google:gemini-helium, chatgpt:gpt-6-luna, lyceum:m1, zai:glm-5, openrouter:z-ai/glm-5.3-flash")
	if err != nil {
		t.Fatalf("alias list: unexpected error %v", err)
	}
	for _, tc := range []struct {
		provider, model string
		want            bool
	}{
		{"gemini", "gemini-helium", true},
		{"google", "gemini-helium", true},
		{"openai", "gemini-helium", false},
		{"openai", "gpt-6-luna", true},
		{"openai", "m1", true},
		{"openai", "glm-5", true},
		{"openrouter", "z-ai/glm-5.3-flash", true},
		{"ollama", "z-ai/glm-5.3-flash", false},
	} {
		if got := alias.Allows(tc.provider, tc.model); got != tc.want {
			t.Errorf("Allows(%q, %q) = %v, want %v", tc.provider, tc.model, got, tc.want)
		}
	}

	// Provider wildcard.
	wild, err := ParseUnverifiedEffortAllowlist("ollama:*, google:*")
	if err != nil {
		t.Fatalf("provider wildcard: unexpected error %v", err)
	}
	if !wild.Allows("ollama", "anything:cloud") || !wild.Allows("gemini", "gemini-helium") {
		t.Fatal("expected ollama:* and google:* to match")
	}
	if wild.Allows("openai", "gpt-6-luna") {
		t.Fatal("openai must not match ollama:*, google:*")
	}

	// Malformed inputs fail loudly.
	invalid := []string{
		",",
		"a,,b",
		",ollama:*",
		"ollama:*,",
		"1,ollama:*",
		"true,foo",
		"0,ollama:*",
		"false,foo",
		"*,ollama:*",
		"foo,*",
		"ollama:",
		"google: ",
		":cloud",
		"deepseek-v4.1-flash:",
	}
	for _, raw := range invalid {
		if got, err := ParseUnverifiedEffortAllowlist(raw); err == nil {
			t.Errorf("ParseUnverifiedEffortAllowlist(%q) = %+v, want error", raw, got)
		}
	}
}

func TestResolveReasoning_UnverifiedEffortOptIn(t *testing.T) {
	// Default (nil allowlist) still refuses unregistered models.
	_, err := ResolveReasoning(&Request{ReasoningEffort: ReasoningEffortLow}, reasoningProviderOllama, "deepseek-v4.1-flash:cloud")
	if !errors.Is(err, ErrUnsupportedReasoningEffort) {
		t.Fatalf("default refusal: got %v, want ErrUnsupportedReasoningEffort", err)
	}

	// Matching allowlist bypasses checkCapability for qualitative effort and thinking_budget_tokens.
	allow, err := ParseUnverifiedEffortAllowlist("ollama:deepseek-v4.1-flash:cloud,google:gemini-helium,openai:gpt-6-luna")
	if err != nil {
		t.Fatalf("parse allowlist: %v", err)
	}

	dec, err := ResolveReasoning(&Request{
		ReasoningEffort:                ReasoningEffortLow,
		AllowUnverifiedReasoningEffort: allow,
	}, reasoningProviderOllama, "deepseek-v4.1-flash:cloud")
	if err != nil {
		t.Fatalf("opted-in ollama low: unexpected error %v", err)
	}
	if dec.Kind != ReasoningEffortKind || dec.Effort != ReasoningEffortLow {
		t.Fatalf("opted-in ollama low: got %+v", dec)
	}

	// openai:gpt-6-luna with "off" passes resolver so client can emit reasoning_effort:"none".
	dec, err = ResolveReasoning(&Request{
		ReasoningEffort:                ReasoningEffortOff,
		AllowUnverifiedReasoningEffort: allow,
	}, reasoningProviderOpenAI, "gpt-6-luna")
	if err != nil {
		t.Fatalf("opted-in openai gpt-6-luna off: unexpected error %v", err)
	}
	if dec.Kind != ReasoningEffortKind || dec.Effort != ReasoningEffortOff {
		t.Fatalf("opted-in openai gpt-6-luna off: got %+v", dec)
	}

	// gemini thinking_budget_tokens passes capability check when opted in (still checks MaxTokens).
	dec, err = ResolveReasoning(&Request{
		Options:                        map[string]any{"thinking_budget_tokens": 1024},
		MaxTokens:                      2048,
		AllowUnverifiedReasoningEffort: allow,
	}, reasoningProviderGemini, "gemini-helium")
	if err != nil {
		t.Fatalf("opted-in gemini budget: unexpected error %v", err)
	}
	if dec.Kind != ReasoningBudgetKind || dec.Budget != 1024 || !dec.BudgetSet {
		t.Fatalf("opted-in gemini budget: got %+v", dec)
	}

	// Other validation STILL runs and fails loudly even when opted in.
	stillRejected := []struct {
		name     string
		provider string
		model    string
		req      *Request
		wantErr  error
	}{
		{
			name:     "invalid_effort",
			provider: reasoningProviderOllama,
			model:    "deepseek-v4.1-flash:cloud",
			req:      &Request{ReasoningEffort: "bogus", AllowUnverifiedReasoningEffort: allow},
			wantErr:  ErrInvalidReasoningEffort,
		},
		{
			name:     "gemini_max_no_budget_mapping",
			provider: reasoningProviderGemini,
			model:    "gemini-helium",
			req:      &Request{ReasoningEffort: ReasoningEffortMax, MaxTokens: 64000, AllowUnverifiedReasoningEffort: allow},
			wantErr:  ErrUnsupportedReasoningEffort,
		},
		{
			name:     "gemini_budget_exceeds_max_tokens",
			provider: reasoningProviderGemini,
			model:    "gemini-helium",
			req:      &Request{Options: map[string]any{"thinking_budget_tokens": 4096}, MaxTokens: 4096, AllowUnverifiedReasoningEffort: allow},
			wantErr:  ErrReasoningBudgetExceedsMaxTokens,
		},
		{
			name:     "conflicting_typed_and_option",
			provider: reasoningProviderOpenAI,
			model:    "gpt-6-luna",
			req:      &Request{ReasoningEffort: ReasoningEffortLow, Options: map[string]any{"reasoning_effort": "high"}, AllowUnverifiedReasoningEffort: allow},
			wantErr:  ErrConflictingReasoningConfig,
		},
		{
			name:     "non_matching_model_refused",
			provider: reasoningProviderOllama,
			model:    "other-model:cloud",
			req:      &Request{ReasoningEffort: ReasoningEffortLow, AllowUnverifiedReasoningEffort: allow},
			wantErr:  ErrUnsupportedReasoningEffort,
		},
	}
	for _, tc := range stillRejected {
		t.Run(tc.name, func(t *testing.T) {
			_, err := ResolveReasoning(tc.req, tc.provider, tc.model)
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("%s: got %v, want %v", tc.name, err, tc.wantErr)
			}
		})
	}
}
