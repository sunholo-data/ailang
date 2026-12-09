# M-AI-MAX-TOKENS-DEFAULTS: Stop Starving Unregistered & Per-Call Reasoning Models with Hardcoded 4096

**Status**: Implemented (local, awaiting commit/release)
**Target**: v1.0.1
**Priority**: P1 - High (silent production outages whenever a new thinking model ships before `models.yml` is updated)
**Estimated**: 1–2 days
**Dependencies**: None (complements the `ModelResolver` fallback fix landed in `cmd/ailang/ai_prepare.go` and `cmd/ailang/ai_handlers.go`)

## Axiom Compliance

**Canonical reference:** [Design Axioms](/docs/references/axioms)

### Axiom Scoring

| Axiom | Score | Justification |
|-------|-------|---------------|
| A1: Determinism | 0 | No change to deterministic execution; AI calls remain behind the explicit `AI` effect. |
| A2: Replayability | 0 | Recorded traces already capture response text, token counts, and `finish_reason`. |
| A3: Effect Legibility | +1 | Removes a hidden `4096` cap silently injected by `ai.NewHandler` that overrides provider defaults. |
| A4: Explicit Authority | 0 | No capability or authority changes. |
| A5: Bounded Verification | 0 | No type-system or verification changes. |
| A6: Safe Concurrency | 0 | No concurrency changes (`ai.Handler` remains single-threaded per evaluation). |
| A7: Machines First | +1 | Prevents reasoning models (which think by default) from burning a hidden 4096 budget and returning empty `Ok` responses. |
| A8: Minimal Syntax | 0 | Zero syntax or `std/ai` signature changes. |
| A9: Cost Visibility | +1 | Makes output budgets explicit per model (from `models.yml` or provider native ceiling) instead of a silent `4096` cap that triggers retry loops (Daneel retried 25x/day at 37k input tokens/call). |
| A10: Composability | +1 | Per-call `AI.step(otherModel, ...)` uses `otherModel`'s declared budget rather than leaking the `--ai` bound model's `maxTokens`. |
| A11: Structured Failure | +1 | Surfaces unregistered-model fallback clearly and avoids silent `MAX_TOKENS` empty-output loops. |
| A12: System Boundary | 0 | Wire boundary stays within `internal/ai/*` adapters. |

**Net Score: +5** → **Decision: Proceed to design review / implementation**

### Hard Violation Check

- [x] A1 (Determinism): No implicit nondeterminism introduced
- [x] A3 (Effects): No hidden side effects
- [x] A4 (Authority): No ambient access granted
- [x] A7 (Machines First): Directly eliminates an AI-hostile failure mode (thinking-token starvation)

## Problem Statement

`ai.NewHandler` ([internal/ai/handler.go:86-96](internal/ai/handler.go)) unconditionally initializes `h.maxTokens = 4096` whenever `ai.WithMaxTokens(...)` is not passed. Because `ai.Handler` forwards `h.maxTokens` on every `Call`, `CallWithContext`, `Step`, `StepWithCache`, and `StepWithStream` request, **any** model that misses `models.yml` — or is invoked via a per-call `AI.step(otherModel, ...)` override — is silently capped at `4096` output tokens (or inherits the `--ai` model's cap).

This exact hardcoded `4096` default has now caused **three separate production/eval failures** on thinking-by-default models, each previously patched case-by-case:

1. **2026-09-27 (Motoko A/B — OpenRouter DeepSeek):** Passing a harness wire name (`openrouter/deepseek/deepseek-v4-flash-0731`) missed `models.GetModel`, fell through to `4096`, and DeepSeek spent the entire 4096 budget thinking (`finish_reason=length`, empty text, no tool calls). Patched locally via `declaredMaxOutputTokens` in [cmd/ailang/ai_handlers.go:227-236](cmd/ailang/ai_handlers.go).
2. **Ollama agentic `Step`:** `motoko` hit the `4096` default on local reasoning models. Patched locally via `defaultOllamaMaxTokens = 16384` floor in [internal/ai/ollama/step.go:81-135](internal/ai/ollama/step.go).
3. **2026-12-09 (Daneel — Vertex `gemini-4-neon` on `v0.60.4`):** Daneel moved long-output jobs (dream, reading digest, LinkedIn drafts) to `--ai gemini-4-neon` before upgrading past `v0.60.4` (`gemini-4-neon` was added in `v0.61.0`). Because `gemini-4-neon` was unregistered in `v0.60.4`'s `models.yml`, `prepareRunAIBinding` fell through to `GuessProvider` with `maxTokens = 0`, which `ai.NewHandler` silently turned into `4096`. `gemini-4-neon` has heavy thinking on by default (~3,900 thoughts on normal prompts), so every 600–900 word request burned all 4,096 tokens thinking (~40s) and returned `Ok` with `output_tokens = 0, content = "", finish_reason = "length"`. Daneel's three jobs were silently dead for 4 days, retrying 25x/day at 37k input tokens per call.

### Current Provider Matrix (Audited Against Code)

Several providers were **already written to omit `max_tokens` when `req.MaxTokens == 0`**, letting the provider use the model's native output limit — but `ai.NewHandler` never lets `0` reach them:

| Provider | Path | Behaviour when `req.MaxTokens == 0` | API requires `max_tokens`? |
|----------|------|-------------------------------------|----------------------------|
| **Gemini** (`internal/ai/gemini/generate.go:62`, `step.go:288`) | `Generate` & `Step` | **Omits** `generationConfig.maxOutputTokens` (uses model native limit, e.g. 65536) | No (optional) |
| **OpenAI** (`internal/ai/openai/step.go:341`) | `Step` | **Omits** `max_tokens` / `max_completion_tokens` | No (optional) |
| **OpenAI** (`internal/ai/openai/chat.go:36`, `responses.go:37`) | `Generate` | Substitutes `4096` | No (optional) |
| **OpenRouter** (`internal/ai/openrouter/step.go`) | `Step` | Delegates to OpenAI step builder → **omits** `max_tokens` | No (optional) |
| **OpenRouter** (`internal/ai/openrouter/chat.go:56`) | `Generate` | Substitutes `4096` | No (optional) |
| **Anthropic** (`internal/ai/anthropic/client.go:234`, `step.go:204`) | `Generate` & `Step` | Substitutes `4096` | **Yes** (Messages API requires `max_tokens`) |
| **Ollama** (`internal/ai/ollama/step.go:127`) | `Step` | Floors `< 16384` to `16384` (overridable via `AILANG_OLLAMA_MAX_TOKENS`) | No |
| **Ollama** (`internal/ai/ollama/client.go:171`) | `Generate` | Substitutes `num_predict: 4096` | No |
| **Config-driven** (`internal/ai/configdriven/shapes.go`) | `Generate` | `openai_chat` / `simple_completion` omit (`omitempty`); `anthropic_messages` substitutes `4096` | Only Anthropic shape |

### Second Related Gap: Per-Call `AI.step(otherModel, ...)`

In [internal/ai/handler.go:271-333](internal/ai/handler.go), `StepWithCache` and `StepWithStream` accept a per-call `model` string, resolve its API name via `effects.AIContext.resolveModel`, and then send `MaxTokens: h.maxTokens` — the `--ai` flag's model budget, **not** `otherModel`'s `max_output_tokens`. If a process starts with a smaller `--ai` model (e.g., `max_output_tokens: 8192`) and calls `AI.step("gemini-4-neon", ...)`, Neon is capped at `8192`.

## Goals

**Primary Goal:** Eliminate the silent `4096` output-token starvation across all providers and per-call `AI.step` invocations, so an unregistered or per-call reasoning model never gets silently truncated by a legacy handler default.

**Success Metrics:**
1. Calling `ai.NewHandler(provider, model)` without `WithMaxTokens` passes `req.MaxTokens = 0` to providers, allowing Gemini, OpenAI `Step`, and OpenRouter `Step` to omit the cap and use the model's native output limit.
2. Providers that *require* a wire `max_tokens` (Anthropic, `configdriven` Anthropic shape) use a single well-documented default that does not starve modern thinking models (e.g. `16384`, or explicit per-provider constant).
3. Per-call `AI.step(otherModel, ...)` resolves `otherModel`'s `max_output_tokens` from `models.yml` when available (falling back to `0` / unset rather than leaking an unrelated `--ai` model's smaller cap).
4. Zero regressions on `CallJson` (`jsonMaxTokensMinimum = 8192` preserved when a cap is sent) and on explicit `ai.WithMaxTokens(n)` callers.

## High-Impact Decisions

| Decision | Why High Impact | Chosen By | Deadline | Change Cost |
|----------|-----------------|-----------|----------|-------------|
| **D1: Change `ai.NewHandler` default `maxTokens` from `4096` to `0` ("unset / provider decides")** | Breaks existing unit tests asserting `mock.lastReq.MaxTokens == 4096` (`internal/ai/provider_test.go:276`) and changes wire bodies for callers that omit `WithMaxTokens`. | human | design | high |
| **D2: Provider-level fallback for required `max_tokens` (Anthropic) vs optional (`Generate` on OpenAI/OpenRouter)** | Anthropic Messages API rejects requests without `max_tokens`; choosing `4096` vs `16384` (and whether OpenAI/OpenRouter `Generate` should omit `max_tokens` when `0`) affects wire tests across 4 provider packages. | human | design | med |
| **D3: Per-call `AI.step(otherModel, ...)` budget lookup** | Extending `ModelResolver` (or adding a `MaxTokensForModel` lookup on `Handler` / `AIContext`) touches `internal/effects/ai.go`, `internal/ai/handler.go`, and `cmd/ailang/ai_prepare.go`. | human | design | med |
| **D4: Diagnostic warning on unregistered `--ai` model** | Emitting a one-line stderr warning (`AI: model %q not in models.yml; using provider default output budget`) makes version skew (like Daneel's `v0.60.4`) immediately visible, but affects CLI stderr output. | human | design | low |

### Design Freeze

Before implementation begins, these must be resolved:

- [x] **D1**: Approved — `ai.NewHandler` default `maxTokens` changed from `4096` to `0` (unset); `internal/ai/provider_test.go` updated.
- [x] **D2**: Confirmed — Gemini omits `maxOutputTokens`; OpenAI & OpenRouter (`Generate` + `Step`) omit `max_tokens`/`max_completion_tokens` when `0`; Anthropic keeps its required `4096` fallback (safe for older 4096/8192-ceiling Claude models, while all registered Claude 4/5 models carry `max_output_tokens: 64000` in `models.yml`).
- [x] **D3**: Approved — per-call `WithModelMaxTokens` lookup wired for `AI.step(otherModel, ...)`.
- [x] **D4**: Deferred — no stderr notice added (avoids breaking CLI stderr expectations on existing tests).

## Solution Design

### Overview

Move the responsibility for "what to send when no output cap was specified" from `ai.NewHandler` (which cannot know whether a provider even requires `max_tokens`) down to the two places that actually have the information:
1. **`models.yml` lookup** (both for `--ai <model>` and for per-call `AI.step(otherModel, ...)`), which supplies the model's declared `max_output_tokens` when registered.
2. **Each provider adapter**, which omits the field when optional (Gemini, OpenAI, OpenRouter, Ollama) or supplies a provider-appropriate required default when the API mandates it (Anthropic).

### Architecture

**Components:**
1. **`internal/ai/handler.go`**:
   - Change `NewHandler` default `maxTokens` from `4096` to `0` (meaning "no explicit cap; let provider use its native limit or required default").
   - In `CallJson`: only apply `jsonMaxTokensMinimum` (`8192`) if `h.maxTokens > 0 && h.maxTokens < jsonMaxTokensMinimum` (when `h.maxTokens == 0`, leave `0` so providers with optional caps don't get artificially capped at `8192`).
   - Optional `WithModelMaxTokens(fn func(apiName string) int)` (or return `(apiName string, maxTokens int, err error)` from a resolver) so `StepWithCache` / `StepWithStream` uses the per-call model's declared `max_output_tokens` when `model != ""` and `model != h.model`.
2. **Provider adapters (`internal/ai/{gemini,openai,openrouter,anthropic,ollama}`)**:
   - **Gemini**: Already omits `maxOutputTokens` when `req.MaxTokens == 0` in both `generate.go` and `step.go`. Add explicit unit tests pinning this for `Handler` without `WithMaxTokens`.
   - **OpenAI & OpenRouter**: Already omit on `Step`; update `chat.go` / `responses.go` to omit when `req.MaxTokens == 0` (per D2) so `AI.call` and `AI.step` behave consistently.
   - **Anthropic**: Messages API requires `max_tokens`; keep explicit default (either `4096` or `16384` per D2), preserving the `ErrReasoningBudgetExceedsMaxTokens` validation in `client.go:222` (which runs *before* defaulting).
   - **Ollama**: Preserve existing `resolveOllamaMaxTokens` (`16384` floor on `Step`) and wire-parity tests on `Generate`.
3. **CLI setup (`cmd/ailang/ai_prepare.go`, `cmd/ailang/ai_handlers.go`)**:
   - Wire `max_output_tokens` lookup for per-call `AI.step` alongside `frozenModelResolver` / `makeModelResolver`.
   - (If D4 approved) Emit a single stderr notice on unregistered `--ai` models so operators immediately spot stale binaries / missing `models.yml` entries.

### Implementation Plan

**Phase 1: Handler default & Gemini/OpenAI/OpenRouter wire behavior** (~3 hours)
- [ ] Change `ai.NewHandler` default `maxTokens` from `4096` to `0` in `internal/ai/handler.go`
- [ ] Update `CallJson` floor guard (`h.maxTokens > 0 && h.maxTokens < jsonMaxTokensMinimum`)
- [ ] Align `internal/ai/openai/chat.go`, `responses.go`, and `internal/ai/openrouter/chat.go` with D2
- [ ] Update Anthropic required fallback in `internal/ai/anthropic/{client,step}.go` per D2
- [ ] Update existing unit tests asserting `4096` default where intentionally changed

**Phase 2: Per-call `AI.step` `max_output_tokens` resolution** (~2 hours)
- [ ] Add `WithModelMaxTokens(func(model string) int)` on `ai.Handler` (used in `StepWithCache` / `StepWithStream` when `model != ""`)
- [ ] Wire from frozen `models` snapshot in `cmd/ailang/ai_prepare.go` and `modelreg.GlobalModelsConfig` in `cmd/ailang/ai_handlers.go`
- [ ] Add unit tests covering: (a) unregistered `--ai` + registered per-call `AI.step`, (b) small-cap `--ai` + large-cap per-call `AI.step`, (c) registered `--ai` + unregistered per-call `AI.step`

**Phase 3: Unregistered model diagnostic & verification** (~1 hour)
- [ ] (Per D4) Add one-line stderr notice when `--ai` falls through to `GuessProvider`
- [ ] Run `go test ./internal/ai/... ./internal/effects/... ./cmd/ailang/...` and `make check-boundaries`

### Files to Modify/Create

**Modified files:**
- `internal/ai/handler.go` — Default `maxTokens: 0`, `CallJson` floor guard, optional `WithModelMaxTokens` (~30 LOC)
- `internal/ai/provider_test.go` — Update default `MaxTokens` assertion + add `WithMaxTokens` / `0` tests (~25 LOC)
- `internal/ai/openai/chat.go`, `internal/ai/openai/responses.go`, `internal/ai/openrouter/chat.go` — Omit `max_tokens` when `0` (per D2) (~20 LOC)
- `internal/ai/anthropic/client.go`, `internal/ai/anthropic/step.go` — Provider default constant per D2 (~10 LOC)
- `cmd/ailang/ai_prepare.go`, `cmd/ailang/ai_handlers.go` — Wire `WithModelMaxTokens` (+ optional D4 notice) (~30 LOC)
- `cmd/ailang/ai_prepare_test.go` — Unit tests for per-call `max_output_tokens` and unregistered `--ai` (~50 LOC)

## Examples

### Example 1: Unregistered thinking model on Gemini/Vertex

**Before:**
```
$ ailang run --caps AI --ai gemini-5-new-thinking prog.ail
# gemini-5-new-thinking not yet in models.yml
# → GuessProvider("google"), maxTokens=0 → ai.NewHandler sets maxTokens=4096
# → Wire body: {"generationConfig": {"maxOutputTokens": 4096}}
# → Model spends 4096 tokens thinking → Ok(content="", output_tokens=0, finish_reason="length")
```

**After:**
```
$ ailang run --caps AI --ai gemini-5-new-thinking prog.ail
# → GuessProvider("google"), maxTokens=0 → ai.NewHandler keeps maxTokens=0
# → Gemini omits generationConfig.maxOutputTokens → model uses native 65536 limit
# → Full response returned with finish_reason="stop"
```

### Example 2: Per-call `AI.step` switching to a higher-budget model

**Before:**
```ailang
-- Process started with --ai gemini-2-5-flash-lite (smaller max_output_tokens)
AI.step("gemini-4-neon", msgs, [])
-- Sends gemini-2-5-flash-lite's max_output_tokens to gemini-4-neon
```

**After:**
```ailang
AI.step("gemini-4-neon", msgs, [])
-- Resolves api_name="gemini-4-neon" AND max_output_tokens=65536 from models.yml
```

## Success Criteria

- [ ] `ai.NewHandler(geminiClient, "gemini-99-unregistered").Step(...)` omits `generationConfig.maxOutputTokens` on the wire (unit test)
- [ ] `ai.NewHandler(client, m, ai.WithMaxTokens(2048))` still sends `2048` on every provider (unit test)
- [ ] Per-call `AI.step("gemini-4-neon", ...)` from a differently-bound `--ai` handler sends `65536` (unit test)
- [ ] `go test ./internal/ai/... ./internal/effects/... ./cmd/ailang/...` passes
- [ ] `make check-boundaries` passes

## Testing Strategy

**Unit tests:**
- Wire-body assertions in `internal/ai/gemini/`, `internal/ai/openai/`, `internal/ai/openrouter/`, `internal/ai/anthropic/` verifying `req.MaxTokens == 0` produces the intended JSON payload (omitted vs required fallback).
- `internal/ai/handler_test.go` / `provider_test.go`: verify `NewHandler` default `0`, explicit `WithMaxTokens`, `CallJson` floor behavior, and `WithModelMaxTokens` per-call override.
- `cmd/ailang/ai_prepare_test.go`: verify frozen `models.yml` lookup supplies per-call `max_output_tokens` on both registered and unregistered `--ai` bindings.

**Integration / manual testing:**
- Live Vertex probe with an unregistered Gemini thinking model alias or `--ai gemini-4-neon` with `AILANG_MODELS_PATH` pointing to an empty `models.yml`, confirming a 900-word prose prompt returns `finish_reason="stop"` and non-empty text.

## Deferred Decisions

The following are intentionally left open for the implementer:
- Exact helper shape for per-call `max_output_tokens` (`WithModelMaxTokens(func(string) int)` on `ai.Handler` vs extending `effects.ModelResolver`) — agent may choose the cleanest option that preserves `internal/ai` ↔ `internal/effects` layer boundaries (`make check-boundaries`).
- Exact wording of the D4 stderr notice (if D4 is approved) — agent may choose.

## Non-Goals

- **Changing `AI.step` to return `Err` on `finish_reason == "length"`**: `StepResult` already carries `finish_reason: string` ([std/ai.ail:155](std/ai.ail)), and returning `Ok(StepResult)` preserves partial text and token usage across all providers. Callers should inspect `r.finish_reason`.
- **Adding `max_tokens` as a parameter to `std/ai.step`**: Changing the `std/ai` public signature is unnecessary for fixing the default-starvation bug and belongs in a separate API design if ever needed.
- **Fixing `ModelResolver` on fallback `--ai` paths**: Already fixed separately in `cmd/ailang/ai_prepare.go` and `cmd/ailang/ai_handlers.go`.

## Risks & Mitigations

| Risk | Impact | Mitigation |
|------|--------|-----------|
| Existing unit tests in `internal/ai/*` assert `4096` when `MaxTokens` is omitted | Med | Audit all `4096` assertions (already located in `provider_test.go`, `openai/client_test.go`, `openrouter/client_test.go`, `anthropic/client_test.go`, `ollama/testdata/wire/generate.json`) and update intentionally per D1/D2. |
| Omitting `max_tokens` on an OpenRouter/OpenAI model could allow unexpectedly long outputs on runaway prompts | Low | Registered models in `models.yml` still pass their explicit `max_output_tokens`; only unregistered models omit the cap (and providers enforce their own server-side ceiling). |
| Anthropic API rejects requests with `max_tokens: 0` | High | Anthropic adapter keeps a non-zero required fallback (D2) and preserves existing `ErrReasoningBudgetExceedsMaxTokens` validation. |

## Verification Log

All code claims verified against `HEAD` (`695bfbea7`):
- `internal/ai/handler.go:90`: `maxTokens: 4096` default confirmed.
- `internal/ai/gemini/generate.go:62-64` & `internal/ai/gemini/step.go:288-290`: omits `maxOutputTokens` when `req.MaxTokens == 0` confirmed.
- `internal/ai/openai/step.go:341`: omits `max_tokens`/`max_completion_tokens` when `req.MaxTokens == 0` confirmed.
- `internal/ai/anthropic/client.go:222-252` & `step.go:204-211`: substitutes `4096` when `req.MaxTokens == 0` confirmed.
- `internal/ai/ollama/step.go:81-135`: `defaultOllamaMaxTokens = 16384` floor confirmed.
- `std/ai.ail:155`: `StepResult` already carries `finish_reason: string` confirmed.
- `internal/modelreg/models.yml:2012-2024`: `gemini-4-neon` registered in `v0.61.0` with `max_output_tokens: 65536`; absent in `v0.60.4` (`git show v0.60.4:internal/modelreg/models.yml`).

## Related Documents

- [cmd/ailang/ai_handlers_maxtokens_test.go](cmd/ailang/ai_handlers_maxtokens_test.go) — Prior Motoko OpenRouter DeepSeek `4096` starvation regression test (2026-09-27)
- [internal/ai/ollama/maxtokens_test.go](internal/ai/ollama/maxtokens_test.go) — Prior Ollama `4096` floor regression test
- Daneel bug reports: `inbox_1796804834653_689d402c` and `inbox_1796804950838_d0646139` (2026-12-09)

---

**Document created**: 2026-12-09
**Last updated**: 2026-12-09
