# M-AI-REASONING-EFFORT-OPT-IN — Operator Opt-In for Unverified Reasoning Effort

**Status:** Implemented (v1.6.4)
**Date:** 2026-12-25
**Related Triage:**
- [`design_docs/planned/ailang-core-triage/ai-reasoning-effort-unverified-model-opt-in.md`](../../planned/ailang-core-triage/ai-reasoning-effort-unverified-model-opt-in.md)
- [`design_docs/planned/ailang-core-triage/openai-step-tools-gpt6-luna-chat-conflict.md`](../../planned/ailang-core-triage/openai-step-tools-gpt6-luna-chat-conflict.md)
- [`design_docs/planned/v1_1_0/m-ai-reasoning-effort-levels.md`](../../planned/v1_1_0/m-ai-reasoning-effort-levels.md)

## Problem

`pkg/ai/reasoning_capability.go` (`reasoningCapabilities`) only contains live-verified `(provider, model) -> effort` entries (currently `openrouter` → `z-ai/glm-5.3-flash` → `{high}`). Every other provider/model is rejected pre-dispatch with `ErrUnsupportedReasoningEffort` (`CodeSchemaValidation`, non-retryable).

Two concrete operator workflows were blocked by the lack of an explicit opt-in:
1. **`ple-harness` truncation mitigation**: DeepSeek V4.1 Flash on Ollama (`ollama:deepseek-v4.1-flash:cloud`) and proxy-routed models (e.g. `gemini-helium`) truncated replies at 32,768 output tokens (426 across 90 runs, ~11% of model time), preventing lower-effort retries via `std/ai.stepWithOptions`.
2. **`gpt-6-luna` tool-call unblock**: On OpenAI Chat Completions, `gpt-6-luna` rejects tool calls unless `reasoning_effort: "none"` (mapped from AILANG's `"off"`), while full Responses API tool-step support remains tracked separately (`std-ai-tool-steps-openai-responses-api.md`).

## Design

### Default Fail-Loud Contract Preserved

The live-verified `reasoningCapabilities` table stays unchanged ("no entry without a live verification"). When neither `--ai-allow-unverified-effort` nor `AILANG_AI_ALLOW_UNVERIFIED_EFFORT` is enabled (or when set to `""`, `"0"`, or `"false"`), `Request.AllowUnverifiedReasoningEffort` is `nil` and `checkCapability` rejects unregistered models exactly as before.

This keeps explicit operator opt-in strictly distinct from a silent fallback:
- Opt-in is **scoped** via selectors (`<provider>:*`, `<provider>:<model>`, or `<model>`) rather than forcing an all-or-nothing global bypass.
- Even when opted in for a `(provider, model)` pair, **all other validation still runs and fails loudly**: invalid effort strings (`"bogus"`), conflicting typed vs. option controls, invalid numeric budgets, unmappable efforts on budget-only providers (e.g. `gemini` `"xhigh"`/`"max"`, non-adaptive `anthropic` `"xhigh"`/`"max"`), and `MaxTokens` budget constraints.
- The `checkCapability` error message appends a parenthetical hint naming `--ai-allow-unverified-effort` and `AILANG_AI_ALLOW_UNVERIFIED_EFFORT`.

### Architecture & Boundary Hygiene

- `internal/config/ai.go`: registers `EnvAIAllowUnverifiedEffort = "AILANG_AI_ALLOW_UNVERIFIED_EFFORT"` with `AIAllowUnverifiedEffort() string` (single env-var registry; `pkg/ai/reasoning_capability.go` never calls `os.Getenv` or imports `internal/config`).
- `pkg/ai/factory/frozen.go`: snapshots `config.EnvAIAllowUnverifiedEffort` in `FreezeConfiguration`.
- `pkg/ai/reasoning_capability.go`: defines immutable `UnverifiedEffortAllowlist`, `ParseUnverifiedEffortAllowlist(raw string) (*UnverifiedEffortAllowlist, error)`, and `(a *UnverifiedEffortAllowlist) Allows(provider, model string) bool`.
- `pkg/ai/provider.go`: attaches `AllowUnverifiedReasoningEffort *UnverifiedEffortAllowlist` to `ai.Request`.
- `pkg/ai/handler.go`: adds `WithAllowUnverifiedReasoningEffort(*UnverifiedEffortAllowlist)` and forwards it onto every `&Request{...}` built by `Handler` (`Call`, `CallJson`, `CallWithContext`, `GenerateWithDetails`, `StepWithOptions`, `StepWithStreamOptions`).
- `pkg/ai/reasoning.go`: checks `if !req.AllowUnverifiedReasoningEffort.Allows(provider, model)` around both `checkCapability` call sites (`thinking_budget_tokens` and qualitative `resolvedEffort`).
- `cmd/ailang/{main_run,ai_setup,ai_prepare,ai_handlers,ai_routes}.go`: wires `--ai-allow-unverified-effort` with `AILANG_AI_ALLOW_UNVERIFIED_EFFORT` fallback across both deferred (`prepareRunAIHandler`) and eager (`setupAIHandler`) paths, plus secondary `--ai-route` handlers.

### Selector Syntax

| Input | Effect |
| --- | --- |
| `""`, `"0"`, `"false"` (case-insensitive) | Disabled (`nil`); strict fail-loud refusal |
| `"1"`, `"true"` (case-insensitive), `"*"` | Allow all `(provider, model)` pairs |
| `<provider>:*` | Allow all models on `<provider>` |
| `<provider>:<model>` | Allow `<model>` on `<provider>` only |
| `<model>` | Allow `<model>` on any provider |

**Provider normalization:** case-insensitive; `google` and `vertex` normalize to `gemini`; `chatgpt`, `lyceum`, `zai`, `z-ai`, and `z.ai` normalize to `openai` (matching `ai.ProviderFromString` and the provider strings passed to `ResolveReasoning`).

**Colon-bearing Ollama tags:** `pkg/ai/ollama/step.go`'s `bareModel` strips only the `ollama:` / `ollama/` prefix and preserves tags such as `:cloud`. `ParseUnverifiedEffortAllowlist` splits on the first `:` only when the prefix is a known provider name:
- `ollama:deepseek-v4.1-flash:cloud` → provider `ollama`, model `deepseek-v4.1-flash:cloud`.
- `ollama:deepseek-v4.1-flash` → provider `ollama`, model `deepseek-v4.1-flash`.
- `deepseek-v4.1-flash:cloud` (no known provider prefix) → bare model `deepseek-v4.1-flash:cloud` on any provider.

**Precedence & validation:** a non-empty `--ai-allow-unverified-effort` flag wins over `AILANG_AI_ALLOW_UNVERIFIED_EFFORT` — including `--ai-allow-unverified-effort=0` or `false` to explicitly disable an inherited env var. Empty comma tokens (`"a,,b"`, `","`), leading/trailing colons (`":cloud"`, `"ollama:"`), and boolean/wildcard tokens mixed into comma lists (`"1,ollama:*"`, `"foo,*"`) fail loudly before execution.

## Retry-at-Lower-Effort via `std/ai`

`std/ai.ail` already exposes per-call reasoning options on both non-streaming and streaming tool steps:
- `stepWithOptions(model, messages, tools, cache_breakpoints, options)`
- `stepWithUsage(model, messages, tools, cache_breakpoints, options)`
- `stepWithStreamOptions(model, messages, tools, cache_breakpoints, options, on_event)`

All three parse `options` JSON (`{"reasoning_effort":"low"}` / `{"max_output_tokens":...}`) via `ai.ParseStepOptions` and forward through `Handler.StepWithOptions` / `Handler.StepWithStreamOptions`. With `--ai-allow-unverified-effort` (or `AILANG_AI_ALLOW_UNVERIFIED_EFFORT`) enabled, callers can inspect `finish_reason == "length"` and immediately retry the turn at a lower `reasoning_effort` without waiting on per-model live-smoke registration in `reasoningCapabilities`, and OpenAI Chat Completions callers targeting `gpt-6-luna` can pass `{"reasoning_effort":"off"}` (emitted as `"reasoning_effort":"none"`).
