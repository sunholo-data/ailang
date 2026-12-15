# Reasoning effort 'max' unreachable from ple-harness on DeepSeek V4.1 Flash — four gaps (values, Ollama think levels, CLI/std-ai surface, capability table)

- **Date**: 2026-12-15
- **Class**: feature
- **Recommend**: design-doc
- **Searched**: `reasoning effort` / `M-AI-REASONING` across `design_docs/`, `design_docs/planned/ailang-core-triage/` (all 107 rows) and `ailang-core-backlog.md` — no row covers these gaps. The governing doc is `design_docs/implemented/v0_31_0/m-ai-reasoning-effort.md` (landed 2026-07-22), which *defines* the current contract but does not rule on extending it.
- **Estimate**: ~150–400 lines across 8+ files (`internal/ai/reasoning.go`, `internal/ai/reasoning_capability.go`, `internal/ai/ollama/wire/types.go`, `internal/ai/ollama/client.go`, `internal/ai/ollama/step.go`, `internal/ai/handler.go`, `cmd/ailang/ai_handlers.go` or run-flag wiring, `std/ai.ail`, `internal/effects/ai.go`) — far past DIRECT_FIX_MAX_LINES (2) / MAX_FILES (1).

## Why

All four reported facts verify against HEAD 68da33ec (installed v1.0.0-134-g06a47fd44):

1. **Effort value set** — `internal/ai/reasoning.go` (`isValidEffort`) accepts only `""`/`off`/`low`/`medium`/`high`; `max`/`xhigh` → `ErrInvalidReasoningEffort`. The v0.31.0 doc (line ~143) declares the field "intentionally qualitative" with exactly this set, so adding values is a deliberate contract change, not a bug fix.
2. **Ollama think levels** — `wire.GenerateRequest.Think` / `wire.ChatRequest.Think` are `*bool`; `resolveOllamaThink` (`internal/ai/ollama/client.go`) maps only `off`/`none` → `think:false`, so string levels (`low`/`medium`/`high`/`max`) cannot ride the native `/api/chat` path; `ollama/step.go`'s native path never sets `chatReq.Think` at all, and the `/v1` delegation path routes through `openai.Client.Step`, whose resolver checks the capability table under provider name `openai` — so Ollama models can never pass a capability check registered under `ollama`.
3. **CLI + std/ai surface** — no `--ai-reasoning-effort` flag on `ailang run`, no `ai.Handler.WithReasoningEffort` (the only reasoning wiring is `openrouter.SetReasoningDefaults(GlobalModelsConfig.OpenRouterReasoningEffortByAPIName())` in `cmd/ailang/ai_handlers.go`), and `std/ai.ail` has no way to pass effort (only stream/comment mentions of thinking).
4. **Capability table** — `internal/ai/reasoning_capability.go` (`reasoningCapabilities`) holds exactly one verified entry (`openrouter → z-ai/glm-5.3-flash → {high}`); DeepSeek V4.1 Flash (present in `internal/modelreg/models.yml` as `pi-or-deepseek-v4-1-flash`, `pi-cloud-deepseek-v4-1-flash`, plus a `-1017` variant) is unregistered, so any explicit effort → `ErrUnsupportedReasoningEffort`.

**Two acceptance notes a design doc must rule on** (this is why the answer is design-doc, not direct-fix):

- **Gap 4 conflicts with the registry's own invariant.** `reasoning_capability.go` states "no entry without a live verification, recorded beside it", and both `pi-*` DeepSeek V4.1 Flash rows in `models.yml` carry `default_thinking: "unknown" # NOT VERIFIED on this harness`. Adding entries first requires a live smoke (OpenRouter Broadcast trace / Ollama Cloud probe) recording which efforts are actually honored — the report's "verified capability entries" wording agrees, but the design doc must specify the verification procedure and evidence location, or the fail-closed guarantee is quietly broken.
- **Row 3 (multiple acceptable designs)** applies throughout: how `max`/`xhigh` map per-provider (OpenRouter `reasoning.effort`, Gemini thinkingBudget, Anthropic budget tiers); whether Ollama string think levels bypass or join the shared resolver (currently the Ollama native path is *outside* `ResolveReasoning` entirely — an architectural inconsistency the fix should close, and there is more than one way to close it); and the std/ai shape (new builtin parameter vs. options-record field vs. effect-row extension) with its knock-on to `internal/effects/ai.go` and session/effect typing.

These four gaps are one coherent feature ("effort control everywhere, fail-closed") and should be designed together: fixing 1 without 4, or 3 without 2, still leaves ple-harness blocked.

## Suggested route

`design-doc-creator` → user approval → `sprint-planner`. The doc should extend (not replace) `m-ai-reasoning-effort.md`: cite its precedence/conflict matrix and capability-table contract, and enumerate the deltas (new values, Ollama resolver unification, CLI flag + `WithReasoningEffort`, std/ai surface) plus the live-smoke gate for every new capability entry.
