package ai

import (
	"fmt"
	"strings"
)

// M-AI-REASONING-EFFORT capability table.
//
// This table records the (provider, model) -> supported reasoning-effort set
// that has been LIVE-VERIFIED. It started EMPTY on purpose: every model in the
// design's Verification Log was NEEDS-LIVE-SMOKE, and per the no-silent-fallback
// axiom an unregistered/unknown model + an explicit reasoning control MUST be
// rejected (fail-loud), never optimistically passed through on the guess that
// the server might ignore the field.
//
// Entries are added ONLY after the parked metered smoke verification (M7)
// confirms a provider/model honors a specific effort semantic exactly. Until
// then the table is empty and checkCapability rejects all non-empty controls
// unless the operator explicitly opts in via UnverifiedEffortAllowlist
// (--ai-allow-unverified-effort / AILANG_AI_ALLOW_UNVERIFIED_EFFORT).
//
// Follows the CodeModelNoVision / capability-gate precedent (a deterministic
// predicate keyed by provider+model), but for reasoning semantics rather than
// vision input.

// UnverifiedEffortAllowlist is an immutable operator opt-in allowlist that
// lets validated reasoning controls pass through checkCapability for matching
// (provider, model) pairs not yet in reasoningCapabilities. A nil pointer keeps
// strict fail-loud refusal (the default).
type UnverifiedEffortAllowlist struct {
	raw             string
	allowAll        bool
	allowProvider   map[string]bool
	byProviderModel map[string]map[string]bool
	anyModel        map[string]bool
}

// normalizeReasoningProvider maps known provider aliases to the canonical key
// used by ResolveReasoning's capability table.
func normalizeReasoningProvider(p string) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(p)) {
	case reasoningProviderOpenAI, "chatgpt", "lyceum", "zai", "z-ai", "z.ai":
		return reasoningProviderOpenAI, true
	case reasoningProviderGemini, "google", "vertex":
		return reasoningProviderGemini, true
	case reasoningProviderAnthropic:
		return reasoningProviderAnthropic, true
	case reasoningProviderOpenRouter:
		return reasoningProviderOpenRouter, true
	case reasoningProviderOllama:
		return reasoningProviderOllama, true
	default:
		return "", false
	}
}

// ParseUnverifiedEffortAllowlist parses an operator opt-in spec:
//   - "", "0", "false" (case-insensitive) -> (nil, nil) (disabled; fail-loud default)
//   - "1", "true" (case-insensitive), "*" -> allow all (provider, model) pairs
//   - comma-separated selectors:
//   - "<provider>:*" for a known provider
//   - "<provider>:<model>" for a known provider (preserves colons in Ollama tags
//     such as "ollama:deepseek-v4.1-flash:cloud")
//   - "<model>" matching that model on any provider (including bare colon-tagged
//     Ollama models such as "deepseek-v4.1-flash:cloud")
//
// Malformed specs (empty comma tokens, mixed boolean/wildcard tokens inside a
// list, empty model after "<provider>:", or leading/trailing colon) fail loudly.
func ParseUnverifiedEffortAllowlist(raw string) (*UnverifiedEffortAllowlist, error) {
	s := strings.TrimSpace(raw)
	switch strings.ToLower(s) {
	case "", "0", "false":
		return nil, nil
	case "1", "true", "*":
		return &UnverifiedEffortAllowlist{raw: s, allowAll: true}, nil
	}

	out := &UnverifiedEffortAllowlist{
		raw:             s,
		allowProvider:   make(map[string]bool),
		byProviderModel: make(map[string]map[string]bool),
		anyModel:        make(map[string]bool),
	}

	for _, part := range strings.Split(s, ",") {
		tok := strings.TrimSpace(part)
		if tok == "" {
			return nil, fmt.Errorf("invalid unverified reasoning effort allowlist %q: empty selector", raw)
		}
		switch strings.ToLower(tok) {
		case "0", "1", "true", "false", "*":
			return nil, fmt.Errorf("invalid unverified reasoning effort allowlist %q: %q cannot be combined with comma-separated selectors", raw, tok)
		}
		if strings.HasPrefix(tok, ":") || strings.HasSuffix(tok, ":") {
			return nil, fmt.Errorf("invalid unverified reasoning effort allowlist %q: malformed selector %q", raw, tok)
		}
		if prefix, rest, hasColon := strings.Cut(tok, ":"); hasColon {
			if canon, ok := normalizeReasoningProvider(prefix); ok {
				model := strings.TrimSpace(rest)
				if model == "" {
					return nil, fmt.Errorf("invalid unverified reasoning effort allowlist %q: empty model in selector %q", raw, tok)
				}
				if model == "*" {
					out.allowProvider[canon] = true
					continue
				}
				models := out.byProviderModel[canon]
				if models == nil {
					models = make(map[string]bool)
					out.byProviderModel[canon] = models
				}
				models[model] = true
				continue
			}
		}
		out.anyModel[tok] = true
	}
	return out, nil
}

// Allows reports whether the allowlist permits unverified reasoning effort for
// (provider, model). A nil allowlist always returns false.
func (a *UnverifiedEffortAllowlist) Allows(provider, model string) bool {
	if a == nil {
		return false
	}
	if a.allowAll {
		return true
	}
	p := strings.ToLower(strings.TrimSpace(provider))
	if canon, ok := normalizeReasoningProvider(p); ok {
		p = canon
	}
	if a.allowProvider[p] {
		return true
	}
	m := strings.TrimSpace(model)
	if a.byProviderModel[p][m] {
		return true
	}
	return a.anyModel[m]
}

// String returns the normalized spec used to construct the allowlist, or "" when nil.
func (a *UnverifiedEffortAllowlist) String() string {
	if a == nil {
		return ""
	}
	return a.raw
}

// reasoningCapabilities maps a provider name to the set of models that have
// been verified to honor reasoning controls, and for each model the exact set
// of effort values it honors. Empty set of efforts for a registered model would
// mean "registered but honors nothing" (not currently used).
//
// INVARIANT: no entry without a live verification, recorded beside it.
var reasoningCapabilities = map[string]map[string]map[string]bool{
	// VERIFIED LIVE 2026-10-16 (OpenRouter Broadcast, prod observatory): over
	// 1,000 glm-5.3-flash calls carried reasoning:{"effort":"high"} across 7
	// hosts (CoreWeave, Together, Parasail, Friendli, Modal, Crusoe, Decart);
	// every one was accepted and returned reasoning tokens. Only "high" is
	// registered — the one value observed. The model cannot disable reasoning
	// ("Reasoning is mandatory for this endpoint", probed 2026-08-27), so "off"
	// must stay unregistered. This is the registry's declared effort for the
	// model (models.yml reasoning_effort), sent by every harness.
	reasoningProviderOpenRouter: {
		"z-ai/glm-5.3-flash": {ReasoningEffortHigh: true},
	},
	// Example shape once verified (DO NOT add without live smoke):
	//   reasoningProviderGemini: {
	//       "gemini-3-pro": {ReasoningEffortOff: true, ReasoningEffortLow: true, ...},
	//   },
}

const unverifiedEffortHint = " (to opt in for unverified models, pass --ai-allow-unverified-effort or set AILANG_AI_ALLOW_UNVERIFIED_EFFORT)"

// checkCapability returns nil if the provider/model is registered as honoring
// the given effort exactly, otherwise a typed ErrUnsupportedReasoningEffort.
//
// effort must be one of the valid non-empty effort values; an empty effort
// should never reach here (callers short-circuit on unset).
func checkCapability(provider, model, effort string) *AIError {
	models, ok := reasoningCapabilities[provider]
	if !ok {
		return reasoningError(ErrUnsupportedReasoningEffort,
			"%s: no verified reasoning-capable models registered; model %q cannot honor reasoning effort %q (fail-loud: unknown capability is not an optimistic pass-through)"+unverifiedEffortHint,
			provider, model, effort)
	}
	efforts, ok := models[model]
	if !ok {
		return reasoningError(ErrUnsupportedReasoningEffort,
			"%s: model %q is not registered as reasoning-capable; cannot honor effort %q"+unverifiedEffortHint, provider, model, effort)
	}
	if !efforts[effort] {
		return reasoningError(ErrUnsupportedReasoningEffort,
			"%s: model %q does not honor reasoning effort %q"+unverifiedEffortHint, provider, model, effort)
	}
	return nil
}

// OverrideReasoningCapabilitiesForTest temporarily replaces the capability
// table for unit tests in sibling provider packages (e.g. ollama, openai)
// without modifying the shipped live-verified table. Always defer the returned
// restore function.
func OverrideReasoningCapabilitiesForTest(caps map[string]map[string]map[string]bool) func() {
	orig := reasoningCapabilities
	reasoningCapabilities = caps
	return func() {
		reasoningCapabilities = orig
	}
}
