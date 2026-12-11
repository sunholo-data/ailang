# std/ai: implement Anthropic `last_user` / `tool_result` cache breakpoints (agent loops cache only the system prompt)

- **Date**: 2026-12-07
- **Class**: feature
- **Recommend**: design-doc
- **Searched**: `last_user|tool_result|cache_control|cache breakpoint` across design_docs/; `CacheBreakpoint` across internal/ai/; read `design_docs/implemented/v0_18_4/m-ai-prompt-caching.md`, `design_docs/implemented/v0_31_0/m-anthropic-cache-hit-rate.md`, `internal/ai/anthropic/cache.go`, `internal/ai/anthropic/step.go`, `internal/ai/openrouter/cache.go`, `internal/ai/provider.go`, `std/ai.ail`, `internal/builtins/ai_step.go`, `internal/effects/ai_host.go`
- **Estimate**: not a direct fix — multi-file semantic change (anthropic/cache.go + step.go, openrouter/cache.go, provider.go docs, std/ai.ail docs, tests); design-doc required

## Why

The report's state claims all check out. `std/ai.ail:126` already advertises `"last_user" | "tool_result"` positions; `internal/ai/provider.go` (`CacheBreakpoint`) documents both as "reserved, still unimplemented"; `internal/ai/anthropic/cache.go` implements only `system` (via `systemFieldFromPrompt`) and `user_prefix` (via `userContentFromPrompt`), and `internal/ai/openrouter/cache.go` (`stampAnthropicCacheControl`) likewise handles `system` only, with a comment citing the deferral.

This is the deliberate Phase 2 of an already-designed line of work, and the deferral's own trigger condition has now been met:

- `m-ai-prompt-caching.md` (v0.18.4) froze the position vocabulary at `system | last_user | tool_result`, specified the per-provider mapping contract ("declare intent; each provider maps it"), and deferred wider placement to "Phase 2 … after telemetry confirms ROI".
- `m-anthropic-cache-hit-rate.md` (v0.31.0) Non-Goals / Future Work defers `tool_result`/multi-turn breakpoints as "real and worth doing, but the Generate path carries our volume today … matters once agentic loops move onto the API path".

The PLE evidence (2026-12-07: 202 steps, 5.20M input tokens, 94% input share, re-sent conversation window per request) is exactly that trigger. So this is not a duplicate to file away — it is the scheduled Phase 2, now justified by measurement. It still needs a design doc rather than a direct fix because:

1. **It changes the documented public surface.** `std/ai.ail` and `internal/ai/provider.go` doc comments currently say Phase 1 = `system` only; `last_user`/`tool_result` semantics on multi-block user messages and tool-result blocks have never been specified (which block gets the marker, interaction with the existing 2-block `user_prefix` shape, how the 4-breakpoint budget is allocated when callers send `system` + `last_user` + `tool_result` together).
2. **Semantic decisions remain.** `minCacheablePrefixTokens` / `warnIfCachePrefixTooSmall` diagnostics currently cover `system` and `user_prefix` text only; the same silent-miss failure applies to a short last-user turn in an agent loop and the doc should say how that's handled.
3. **It spans multiple files and providers** with wire-shape tests needed per surface.

## Corrections to the report (for the design doc)

- **"Bedrock and Vertex" don't exist as Anthropic paths in this codebase.** `internal/ai/factory/factory.go` routes Vertex to `gemini.NewVertexAIClient` (Gemini-only); there is no Bedrock client anywhere in `internal/ai/` — "Bedrock" appears only in stale doc comments (e.g. `internal/ai/provider.go:154`, `internal/builtins/ai_step.go` "Anthropic (direct/Bedrock/Vertex)"). The real scope is **Anthropic direct + OpenRouter `anthropic/` prefix**, plus fixing those stale comments. The report's ask (1) overstates the surface by two providers.
- **Ask (3) is already satisfied.** `StepResult.cache_creation_input_tokens` is populated end-to-end today on the Anthropic Step path: `internal/ai/anthropic/step.go` (`CacheCreationInputTokens` from `result.Usage`) → `internal/effects/ai.go` / `ai_host.go` → `std/ai.ail:155` StepResult field. Design doc should carry this as a verification item, not new work.
- Automatic-prefix providers (OpenAI-compatible, GLM, Ollama) staying no-ops matches the existing contract and needs only regression tests, not design.

## Recommended next step

Design doc (Phase 2 of M-AI-PROMPT-CACHING) that inherits the frozen vocabulary and mapping contract from `m-ai-prompt-caching.md` rather than re-litigating them, sizes the Anthropic direct + OpenRouter work, specifies last_user/tool_result block placement and the breakpoint-budget rule, and cites the PLE run as the ROI trigger the v0.31.0 doc named.
