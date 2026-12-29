# std/ai modelInfo + per-row context_tokens in models.yml

- **Date**: 2026-09-15 (report references registry state at 4c3d4d828)
- **Class**: feature
- **Recommend**: design-doc
- **Searched**: `context_tokens`, `long_context`, `max_input_tokens`, `short_context_limit`, `modelInfo`, `model_info`, `num_ctx`, "context window", "compaction" across `design_docs/`; none found that rules on this (closest are `m-eval-token-headroom` — which added `default_thinking`/`max_output_tokens` as the precedent for new required-row policies — and `m-ai-provider-surface-v1-2`, which added `stepWithUsage` but not a registry-introspection function)
- **Estimate**: n/a (design-doc)

The mechanism is confirmed: `pkg/modelreg/models.yml` (8,120 lines, ~227 rows) has no
context-window field except the Claude-credit-lane-specific
`pricing.claude_credit.max_input_tokens` + `short_context_limit`
(`pkg/modelreg/credit_pricing.go:26`); `ModelConfig` (`pkg/modelreg/models.go`) already
carries `MaxOutputTokens` and the pricing triple, so most of the proposed `modelInfo`
record maps onto existing columns. On the consumer side, `std/ai.ail`'s `step()` resolves
names through an injected `ModelResolver` (`internal/effects/ai.go:145`); `modelInfo`
would need the same injection pattern because `internal/effects` deliberately does not
import modelreg (`internal/effects/ai_routes.go`), and `ollama:NAME` prefix routing
already exists (`internal/effects/ai_primary_prefix_test.go`).

This is a design-doc, not a direct fix, for four reasons:

1. **Public surface + file format** — a new std/ai function and a new models.yml
   schema field, both gated surfaces. models.yml in particular is governed: it carries a
   "TWO FIELD POLICIES" header, per-field validation tests
   (`TestModels_DefaultThinkingIsExplicit`, `TestModels_CloudHeadroomEqualised`), and an
   explicit doctrine that prose in `notes:` is not fact. A new `context_tokens` field
   needs the same treatment decided, not improvised: is it required on cloud rows,
   is a stale number a silent confound like pricing drift (it decays the same way), and
   does it need a source comment / verified-on date?
2. **Placement is contested** — `long_context_above` could be a top-level field, a
   sibling of `pricing.claude_credit.short_context_limit` (where the one precedent lives),
   or a `context:` block; the haiku-5-5 precedent argues for keeping the price-step size
   near pricing, the generic use case argues for top level. Both are defensible.
3. **The Ollama caveat is structural, not cosmetic** — served context is decided at
   runtime, not by the row: `pkg/ai/ollama/step.go:98` (`resolveOllamaNumCtx`) reads
   `config.OllamaNumCtx()` (env override) and otherwise deliberately sends NO `num_ctx`
   so the server sizes it — so for local rows a static `context_tokens` can contradict
   what is actually served (the report's marked/ailang-gemma-4-12b case: trained 262k,
   served 16k). The design must decide whether local rows carry the served value, stay
   blank, or expose the runtime override, and whether `modelInfo` for `ollama:NAME`
   should read config rather than the row.
4. **Spans at least five files** — `pkg/modelreg/models.go`, `pkg/modelreg/models.yml`
   (+ validate.go gate), `internal/effects/ai.go`/`ai_step.go` (plumbing + new builtin),
   `internal/builtins/` (registration), `std/ai.ail` (+ docs). Far past
   DIRECT_FIX_MAX_LINES/FILES.

One more design input worth folding in: `modelInfo` returning `0` for absent facts
collides with models.yml's existing conventions — `max_output_tokens: 0` already means
"handler default 4096" and pricing zeros mean "undeclared, bill at full input rate". The
doc should decide whether 0 means "unknown", "unlimited", or "handler default" per field,
or whether Option-wrapped fields per fact is the honest shape (Option[Option[int]]-style
nesting may be too rich; a documented sentinel with a gate is the precedent).

Suggested scope for the design doc: field placement + policy/gate for `context_tokens`
and `long_context_above`; `modelInfo` signature and its plumbing through `AIContext`
(mirroring `ModelResolver` injection, keeping `internal/effects` modelreg-free); Ollama
served-vs-trained semantics; backfill policy for the ~226 rows that lack the field
(none -> what does a harness do with a 0?).
