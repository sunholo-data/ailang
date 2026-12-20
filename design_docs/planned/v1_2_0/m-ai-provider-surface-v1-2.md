# M-AI-PROVIDER-SURFACE-V1-2: Unified additive `std/ai` and `std/embedding` surface for per-call step options, reasoning tokens, multi-provider routing, and Result-returning image/Ollama-embed calls

**Status**: Planned
**Target**: v1.2.0
**Priority**: P2 (Medium — three related `stapledons_godot` requests bundled into one additive, backwards-compatible surface)
**Estimated**: 6–8 days (1.5 d per-call `max_output_tokens` + `reasoning_tokens` + stream options; 2 d multi-provider routing; 1 d `callImageBase64Result` + `WithRefs` sibling; 1 d `std/embedding` Ollama `Result` variants; 1–2 d `HostAIHandler`, tests, parity, docs)
**Dependencies**: Builds on Wave 7's `callSpeechWithUsage` / `AISpeechUsageHandler` precedent (`internal/effects/ai_speech.go`, `internal/ai/speech.go`, `std/ai.ail`), M-AI-REASONING-EFFORT (`internal/ai/reasoning.go`), M-AI-REASONING-EFFORT-LEVELS (`std/ai.stepWithOptions`), and `internal/effects/ai_providers.go`.
**Change class**: **Runtime/effect-surface change — additive only** (`internal/effects/`, `internal/builtins/`, `internal/ai/`, `std/ai.ail`, `std/embedding.ail`; zero breaking signature or closed-record changes).

**Source**: GitHub issues `#2601`, `#1536`, and `#1798` (`sunholo-data/ailang`), filed by `stapledons_godot` maintainers.

## Problem Statement

Three `stapledons_godot` requests share a single root cause: AILANG's `std/ai` and `std/embedding` surfaces grew one narrow function at a time, leaving gaps where Go-side capabilities already exist or where legacy throwing/single-provider bindings prevent safe composition:

1. **Issue `#2601` — Per-call `max_output_tokens`, streaming options, and `reasoning_tokens` telemetry.**
   - `std/ai.stepWithOptions` (`std/ai.ail:267`, `internal/ai/handler.go:115`) already accepts `"reasoning_effort"` (`"off"|"low"|"medium"|"high"|"xhigh"|"max"`), **but** `StepOptions` rejects `"max_output_tokens"` (`dec.DisallowUnknownFields()` at `internal/ai/handler.go:128`). Callers cannot override output-token caps per call for `step`/`stepWithCache`/`stepWithStream` without changing process-wide `--ai-max-tokens`.
   - `stepWithStream` (`std/ai.ail:361`) and `stepWithStreamRecorded` (`std/ai.ail:377`) have **no** options parameter at all; `Handler.StepWithStream` (`internal/ai/handler.go:391-401`) hard-codes `h.reasoningEffort` and `h.maxTokensForStep(chosenModel)`.
   - Every provider **already** populates `ai.Response.ReasonTokens` (disjoint from `OutputTokens`; see V3), **but** `StepResult` (`std/ai.ail:155`, `internal/builtins/ai_step.go:96-106`, `internal/effects/ai_encode.go:71-99`) and `StreamChunk.Usage` (`std/ai.ail:319`, `internal/ai/provider.go:238-243`, `internal/effects/ai_encode.go:29-41`, `internal/effects/ai_host.go:586-592`) drop `ReasonTokens` on the floor. `std/ai.ail:289-292` explicitly notes `#2601`.

2. **Issue `#1536` — Single-provider process lock-in & throwing `callImageBase64`.**
   - `AIContext` (`internal/effects/ai.go:143-147`) binds exactly one `handler AIHandler`. Both `makeModelResolver` (`cmd/ailang/ai_handlers.go:224-250`) and `frozenModelResolver` (`cmd/ailang/ai_prepare.go:230-245`) reject any per-call model that resolves in `models.yml` to a different provider with `CodeModelNotAllowed` (unless `OPENAI_BASE_URL` passthrough is set). A single game or pipeline process therefore cannot send text turns to OpenRouter while generating images via Gemini.
   - `std/ai.callImageBase64` (`std/ai.ail:467`, `internal/effects/ai_image.go:221-237`) and `callImageBase64WithRefs` (`std/ai.ail:484`, `internal/effects/ai_image.go:270-295`) return throwing `string ! {AI}` rather than `Result[_, AIError] ! {AI}`. A transient 429/5xx or `ModelNotAllowed` aborts the host with `E_AI_CALL_ERROR` instead of returning a structured, retryable error — unlike `callResult`, `callJsonResult`, `callJsonSimpleResult`, `callMediaResult`, `callSpeech`, and `callSpeechWithUsage`.

3. **Issue `#1798` — Crashing `_ollama_embed` / `_ollama_embed_media` when Ollama is unavailable.**
   - `_ollama_embed` (`internal/builtins/ollama_embed.go:24-80`) and `_ollama_embed_media` (`internal/builtins/ollama_embed.go:83-161`) return `list[float] ! {IO}` and propagate raw Go errors (`fmt.Errorf("%s: Ollama embed failed: %w", ...)`) on connection refused, timeout, missing model, or empty embeddings. Callers cannot catch an unavailable local Ollama daemon in AILANG and degrade cleanly to SimHash or prompt the user.
   - Meanwhile `std/ai.embed` (`std/ai.ail:489`, `internal/effects/ai_embed.go:15-35`) already returns `Result[[float], AIError] ! {AI}`, showing the exact typed-error pattern — though it operates over the operator-configured `ctx.Embedder`, whereas `_ollama_embed` targets the local Ollama wire endpoint directly with `! {IO}`.

**Current State (verified against HEAD `7de37dd72`)**:
- `std/ai.ail` exports `step`, `stepWithCache`, `stepWithOptions`, `stepWithStream`, `stepWithStreamRecorded`, `callImage`, `callImageBase64`, `callImageWithRefs`, `callImageBase64WithRefs`, `callSpeech`, `callSpeechWithUsage`, `embed`, `embedBatch`.
- `std/embedding.ail` exports pure vector ops and float binary codecs; its header comments reference `_ollama_embed` and `_ollama_embed_media`, which are registered under `Module: "std/ai"` in `internal/builtins/ollama_embed.go` with effect `! {IO}`.
- `internal/effects/ai_providers.go` already defines an immutable per-execution `ProviderLookup` snapshot on `EffContext` for config-driven providers, separate from `AIContext.handler`.
- No multi-provider CLI flags (`--ai-image`, `--ai-provider`, `--ai-extra`) exist under `cmd/ailang/` (V6).

## Goals

1. **Zero breaking changes**: Every existing export in `std/ai` and `std/embedding` and every closed record (`StepResult`, `StreamChunk.Usage`, `AIError`) keeps its exact type signature and field set.
2. **Complete per-call step options & reasoning accounting (`#2601`)**: Callers can set `reasoning_effort` and `max_output_tokens` per call on both non-streaming and streaming step APIs, and read `reasoning_tokens` (disjoint from `output_tokens`) from the returned result and terminal stream usage.
3. **Explicit multi-provider routing (`#1536`)**: A single process can route distinct calls (e.g. text on OpenRouter, images on Gemini) across explicitly configured providers, with no implicit provider guessing or silent cross-provider fallbacks.
4. **Non-throwing image & Ollama-embed APIs (`#1536`, `#1798`)**: Every new surface returns `Result[..., AIError]` (or structurally identical `{code, message, retryable}` in `std/embedding` to avoid import cycles) so transient/availability errors are values, never process crashes.
5. **Follow existing Wave 7 & optional-interface patterns**: Mirror `AISpeechUsageHandler` (`internal/effects/ai_speech.go:25-27`) and `AIHandlerWithOptions` (`internal/effects/ai.go:111-114`) so external `AIHandler` implementations keep compiling unchanged.

## Non-Goals

- Changing existing `StepResult` or `StreamChunk.Usage` closed record definitions in place (would break existing pattern matches and record literals).
- Removing or altering legacy throwing `callImage`, `callImageBase64`, `_ollama_embed`, or `_ollama_embed_media`.
- Relaxing `internal/ai/reasoning_capability.go`'s fail-loud capability table — unverified `(provider, model)` reasoning pairs continue to fail with `ErrUnsupportedReasoningEffort` / `CodeSchemaValidation`.
- Implicitly auto-spawning credentials or picking a fallback provider when a secondary provider was not configured.
- Changing `std/ai.embed` / `std/ai.embedBatch` semantics (they remain bound to `ctx.Embedder`).

## Design Options

### Part A — `#2601` (`reasoning_tokens` + `max_output_tokens` + streaming options)

| Option | Approach | Pros | Cons | Verdict |
|---|---|---|---|---|
| A1 | Mutate `StepResult` and `StreamChunk.Usage` to add `reasoning_tokens` | Single record type | Breaks existing closed-record matches/literals in user code & tests; violates 100% back-compat requirement | Rejected |
| A2 | **Additive `StepOptions.MaxOutputTokens` + `StepResultWithUsage` / `StreamUsageWithReasoning` via new `std/ai` exports (Wave 7 `callSpeechWithUsage` pattern)** | 100% backwards compatible; reuses `ai.Response.ReasonTokens`; zero change to existing callers | Slightly more exported names until v2.0 | **Recommended** |

### Part B — `#1536` (Multi-provider routing in one process)

| Option | Approach | Pros | Cons | Verdict |
|---|---|---|---|---|
| B1 | Auto-instantiate any provider mentioned in `models.yml` on demand from ambient env vars | Zero CLI flags | Violates Explicit Authority / no silent credential spend; breaks deterministic lazy-init error contract | Rejected |
| B2 | **Explicit per-provider route table (`--ai-route provider=model` / `WithProviderHandler`) resolved by `provider:` prefix or `models.yml` provider** | Explicit credentials & cap gating per route; single `AIContext` snapshot; works identically for `step*`, `callImage*`, `callSpeech*` | Caller/host opts in with one flag per secondary provider | **Recommended** |
| B3 | Separate `--ai-image <model>` flag only | Smallest diff for Gemini images | Special-cases one modality; fails when the next request needs a separate TTS or embedding provider | Rejected |

### Part C — `#1798` (Non-throwing `_ollama_embed`)

| Option | Approach | Pros | Cons | Verdict |
|---|---|---|---|---|
| C1 | Change `_ollama_embed` return type from `list[float]` to `Result[[float], AIError]` | Reuses name | Breaking change for `sharedindex.go` examples and existing prompts (`cmd/ailang/prompts/v0.6.6.md` etc.) | Rejected |
| C2 | **Additive `_ollama_embed_result` / `_ollama_embed_media_result` builtins + `std/embedding` wrappers returning `Result[[float], EmbedError]` (exact structural match to `AIError`)** | 100% back-compat; preserves `! {IO}` effect; zero `std/embedding -> std/ai` import cycle | Two new builtins | **Recommended** |

## Solution Design

### 1. Concrete Additive Signatures

#### `std/ai.ail` — `#2601` (per-call options, streaming options, `reasoning_tokens`)

Extend `StepOptions` (`internal/ai/handler.go:115-117`) additively — empty JSON / omitted field preserves exact current behavior:

```go
type StepOptions struct {
    ReasoningEffort string `json:"reasoning_effort,omitempty"`
    MaxOutputTokens int    `json:"max_output_tokens,omitempty"` // 0 = inherit handler/registry cap
}
```

Validation in `ai.ParseStepOptions` (`internal/ai/handler.go:122-143`):
- `max_output_tokens < 0` → `Err(AIError{Code: "SchemaValidation", Retryable: false})`.
- `max_output_tokens > 0` sets `req.MaxTokens = opts.MaxOutputTokens` and `req.MaxTokensExplicit = true` (so provider floors such as Ollama's 16384 thinking floor honor explicit caller caps verbatim — matching `ai.Request.MaxTokensExplicit` at `internal/ai/provider.go:51-55`).
- Unknown JSON keys remain rejected (`DisallowUnknownFields()`).
- Both `stepWithOptions` (existing) **and** the new functions below share `ParseStepOptions` — no second parser.

New additive types and exports in `std/ai.ail`:

```ailang
-- Mirrors StepResult plus reasoning_tokens (disjoint from output_tokens, matching ai.Response.ReasonTokens).
export type StepResultWithUsage = {
  message: Message,
  tool_calls: [ToolCall],
  finish_reason: string,
  input_tokens: int,
  output_tokens: int,
  reasoning_tokens: int,
  cache_read_input_tokens: int,
  cache_creation_input_tokens: int
}

-- Usage-bearing StreamChunk counterpart; preserves existing StreamChunk untouched.
export type StreamEvent =
  TextDelta(string)
| ReasonDelta(string)
| UsageDetail({
    input_tokens: int,
    output_tokens: int,
    reasoning_tokens: int,
    cache_read_input_tokens: int,
    cache_creation_input_tokens: int
  })
deriving (Eq)

export type RecordedStreamWithUsage = {
  events: [StreamEvent],
  outcome: Result[StepResultWithUsage, AIError]
}

-- Non-streaming: stepWithOptions returning StepResultWithUsage (Wave 7 callSpeechWithUsage naming).
export func stepWithUsage(
  model: string,
  messages: [Message],
  tools: [ToolSchema],
  cache_breakpoints: [CacheBreakpoint],
  options: string
) -> Result[StepResultWithUsage, AIError] ! {AI} =
  _ai_step_with_usage(model, messages, tools, cache_breakpoints, options)

-- Streaming with per-call options JSON (reasoning_effort, max_output_tokens) and reasoning_tokens in UsageDetail.
export func stepWithStreamOptions(
  model: string,
  messages: [Message],
  tools: [ToolSchema],
  cache_breakpoints: [CacheBreakpoint],
  options: string,
  on_event: StreamEvent -> () ! {e}
) -> Result[StepResultWithUsage, AIError] ! {AI, e} =
  _ai_step_with_stream_options(model, messages, tools, cache_breakpoints, options, on_event)

export func stepWithStreamOptionsRecorded(
  model: string,
  messages: [Message],
  tools: [ToolSchema],
  cache_breakpoints: [CacheBreakpoint],
  options: string,
  on_event: StreamEvent -> () ! {e}
) -> RecordedStreamWithUsage ! {AI, e} =
  _ai_step_with_stream_options_recorded(model, messages, tools, cache_breakpoints, options, on_event)
```

Backwards-compat notes:
- Existing `stepWithOptions` immediately gains `max_output_tokens` support with zero signature change.
- Existing `step`, `stepWithCache`, `stepWithStream`, `stepWithStreamRecorded`, `StepResult`, and `StreamChunk` are completely untouched.
- Optional Go interfaces (zero break to external handlers):
  - Extend `internal/effects/ai.go` with `AIHandlerWithStreamOptions` (`StepWithStreamOptions(..., opts ai.StepOptions, onChunk func(ai.StreamChunk)) (*ai.Response, error)`).
  - Add `ReasoningTokens int` to `ai.StreamUsage` (`internal/ai/provider.go:238-243`). Because `encodeStreamChunk` (`internal/effects/ai_encode.go:29-41`) explicitly selects the 4 existing fields for legacy `StreamChunk.Usage`, existing AILANG callers see zero shape change; a new `encodeStreamEvent` emits `UsageDetail` with all 5 fields.

#### `std/ai.ail` — `#1536` (Result-returning `callImageBase64*` + multi-provider routing)

```ailang
-- ImagePayload is the typed Ok payload of callImageBase64Result*.
export type ImagePayload = { base64: string, mime_type: string }

-- Non-throwing Result variant of callImageBase64.
export func callImageBase64Result(prompt: string, options: string) -> Result[ImagePayload, AIError] ! {AI} =
  _ai_call_image_base64_result(prompt, options)

-- Non-throwing Result variant of callImageBase64WithRefs.
export func callImageBase64WithRefsResult(prompt: string, refs: [ImagePart], options: string) -> Result[ImagePayload, AIError] ! {AI} =
  _ai_call_image_base64_with_refs_result(prompt, refs, options)
```

Multi-provider routing (no signature break on any `std/ai` call):
- CLI flag (repeatable): `--ai-route <provider>=<model>` (e.g. `--ai openrouter/anthropic/claude-sonnet-4-6 --ai-route gemini=gemini-2.5-flash-image`).
  - Also supports Go host API `AIContext.WithProviderHandler(provider string, handler AIHandler, resolver ModelResolver) *AIContext` (`internal/effects/ai.go`), snapshotted immutably like `EffContext.WithProviderLookup` (`internal/effects/ai_providers.go:12-15`).
  - Each route is initialized explicitly at startup (or lazily per route, reusing `internal/effects/ai_lazy.go`) with its own provider credentials; **zero** ambient lookup for unconfigured providers.
- Resolution order when a call supplies a non-empty `model` (in `step*`, `callImage*`, `callMediaResult`, `callSpeech*`):
  1. Empty `model` → primary bound handler (`--ai`).
  2. Explicit prefix `<provider>/<model>` or `<provider>:<model>` where `<provider>` matches a configured route (or the primary bound provider) → dispatch to that handler with the stripped model (or full slug for `openrouter`, which expects `vendor/model`).
  3. Friendly `models.yml` name whose `provider` matches a configured route → dispatch to that route's handler with `api_name`.
  4. Matches neither primary nor any configured route → fail loudly with `AIError{Code: "ModelNotAllowed", Retryable: false}` naming the configured providers and suggesting `--ai-route <provider>=<model>`.
  - Preserves existing `allowsCustomBaseURLPassthrough` (`cmd/ailang/ai_handlers.go:211-213`) when `OPENAI_BASE_URL` is set.
- Note: `callImage*` options JSON already accepts `"model"`; routing works identically through `AIContext.resolveImageRoute(options)`.

#### `std/embedding.ail` — `#1798` (Result-returning Ollama embed)

`std/embedding` does not currently import `std/ai` (`std/embedding.ail:21-24`). To keep the module DAG minimal while remaining structurally identical to `std/ai.AIError`:

```ailang
-- Structural match to std/ai.AIError: { code, message, retryable }.
export type EmbedError = { code: string, message: string, retryable: bool }

export func ollamaEmbedResult(model: string, text: string) -> Result[[float], EmbedError] ! {IO} =
  _ollama_embed_result(model, text)

export func ollamaEmbedMediaResult(model: string, text: string, image: bytes, audio: bytes) -> Result[[float], EmbedError] ! {IO} =
  _ollama_embed_media_result(model, text, image, audio)
```

Error classification inside `internal/builtins/ollama_embed.go` reuses `ai.ClassifyError(err)` (`internal/ai/errors.go`) so codes and retryability stay aligned with `std/ai`:
- Connection refused / DNS / daemon down → `ConnectionFailed` (`retryable: true`).
- Context deadline (30 s text / 120 s media) → `Timeout` (`retryable: true`).
- Model not found (HTTP 404 / "try pulling it first") → `ModelNotFound` (`retryable: false`).
- All three media parts empty (`text == "" && len(image) == 0 && len(audio) == 0`) → `SchemaValidation` (`retryable: false`).
- Empty `resp.Embeddings` or invalid JSON → `ProtocolError` (`retryable: false`).
- Type mismatches on builtin arguments remain internal `E_TYPE_ERROR` / Go errors (guarded by typechecker).

### 2. Provider Wire Mappings

All 5 built-in providers plus `HostAIHandler` (`--ai-host`):

| Provider | `reasoning_effort` (`req.ReasoningEffort`) | `max_output_tokens` (`req.MaxTokens`, `MaxTokensExplicit=true`) | `reasoning_tokens` (`ai.Response.ReasonTokens`) | Multi-provider route key |
|---|---|---|---|---|
| **Gemini** (`internal/ai/gemini/{generate,step,streamstep}.go`) | `ResolveReasoning` maps `off→0`, `low→1024`, `medium→4096`, `high→16384`; requires `MaxTokens > Budget` when `Budget > 0` (`internal/ai/reasoning.go:361-370`) | `generationConfig.maxOutputTokens` (`internal/ai/gemini/step.go:283`) | `usageMetadata.thoughtsTokenCount` (`generate.go:144`, `step.go:403`, `streamstep.go:209`) | `gemini` (alias `google`) |
| **OpenAI** (`internal/ai/openai/{chat,responses,step,streamstep,types,client}.go`) | Qualitative `ReasoningEffortKind` via `ResolveReasoning` (`internal/ai/reasoning.go:371-374`) | `max_completion_tokens` for GPT-5+/o-series (`usesMaxCompletionTokens` in `client.go:219`); `max_tokens` for legacy (`step.go:191-192,354-355`); `max_output_tokens` on Responses API (`types.go:101`) | `usage.completion_tokens_details.reasoning_tokens` (`chat.go:113`) / `usage.output_tokens_details.reasoning_tokens` (`responses.go:131`); **ensure `streamstep.go` populates `StreamUsage.ReasoningTokens` and `out.ReasonTokens`** | `openai` |
| **Anthropic** (`internal/ai/anthropic/{client,step,streamstep}.go`) | Adaptive models (Opus 4.7+): qualitative effort (`reasoning_anthropic.go`, `reasoning.go:346-351`). Legacy budget models: `effortToBudget` + `MaxTokens > Budget` (`reasoning.go:352-360`) | `max_tokens` (`anthropic/step.go:142`, `anthropic/client.go:104`) | `usage.output_tokens_details.thinking_tokens` (`client.go:444`, `step.go:97`, `streamstep.go:389`); propagate to `StreamUsage.ReasoningTokens` at `streamstep.go:393` | `anthropic` |
| **OpenRouter** (`internal/ai/openrouter/{chat,step,streamstep,types}.go`) | Qualitative `reasoning.effort` via `ResolveReasoning` (`chat.go:79`, `step.go:211`); deprecated `reasoning_max_tokens` preserved as-is | Always `max_tokens` (`openrouter/chat.go:41-42,54`) | `usage.completion_tokens_details.reasoning_tokens` (`openrouter/chat.go:159,188`); propagate to `StreamUsage.ReasoningTokens` in `streamstep.go` | `openrouter` |
| **Ollama** (`internal/ai/ollama/{client,step,streamstep}.go`) | Qualitative `ReasoningEffortKind` via `ResolveReasoning` (`reasoning.go:371-374`); gated by `reasoning_capability.go` | `options.num_predict` (native) / `max_tokens` (OpenAI-compat, `ollama/step.go:188,436`); `MaxTokensExplicit=true` bypasses the 16384 floor (`internal/ai/provider.go:51-55`) | `thinkingChunks` estimate / capped at `OutputTokens` (`ollama/client.go:292-296`) | `ollama` |
| **`HostAIHandler`** (`internal/effects/ai_host.go`) | Forwarded in `HostAIRequest.Options` JSON (`step_with_options` and new `step_with_stream_options` op); `StepOptions` JSON marshal already handles new `max_output_tokens` field (`ai_host.go:473-483`) | Forwarded in `HostAIRequest.Options` JSON; **update `StepWithStreamOptions`** to pass `options` (currently `stepOp("step_with_stream", ..., "", onChunk)` passes empty string at `ai_host.go:490`) | Already decoded as `HostAIResponse.ReasonTokens` (`reason_tokens` at `ai_host.go:149,646`); **add `reason_tokens` forwarding in `usage` stream chunk at `ai_host.go:586-592`** | Host owns multi-provider routing when `--ai-host` is active |

**Wire compatibility invariant**: When `options` is `""` or `"{}"`, every provider's outgoing HTTP body is byte-identical to HEAD.

## Conflict Surface

Touches `internal/effects/` (`ai.go`, `ai_step.go`, `ai_image.go`, `ai_encode.go`, `ai_host.go`, `ai_stream_core.go`) and `internal/builtins/` (`ai.go`, `ai_step.go`, `ai_image.go`, `ollama_embed.go`). Does **not** touch lexer, parser, AST, typechecker, or VM opcodes.

1. **Positions extended**: New stdlib functions and ADTs in `std/ai.ail` (`StepResultWithUsage`, `StreamEvent`, `RecordedStreamWithUsage`, `ImagePayload`, `stepWithUsage`, `stepWithStreamOptions`, `stepWithStreamOptionsRecorded`, `callImageBase64Result`, `callImageBase64WithRefsResult`) and `std/embedding.ail` (`EmbedError`, `ollamaEmbedResult`, `ollamaEmbedMediaResult`). New JSON key `"max_output_tokens"` in `ai.StepOptions`. New CLI flag `--ai-route`.
2. **Existing constructs in those positions**: Existing `StepResult`, `StreamChunk`, `step`, `stepWithCache`, `stepWithOptions`, `stepWithStream`, `stepWithStreamRecorded`, `callImage*`, `_ollama_embed*`, `std/ai.embed*`. None change type or behavior.
3. **Disambiguation**: All new exports have distinct names (`*WithUsage`, `*Options`, `*Result`). `StreamEvent` is a separate ADT from `StreamChunk` so existing exhaustive `match` expressions on `StreamChunk` never gain an unhandled constructor.
4. **Existing tests/programs that MUST still pass**: `internal/builtins/ai_stream_effect_rows_test.go`, `internal/builtins/ollama_embed_wire_test.go`, `internal/builtins/embedding_test.go`, `internal/effects/ai_step_options_test.go`, `internal/effects/ai_step_with_stream_test.go`, `internal/effects/ai_step_with_stream_recorded_test.go`, `internal/effects/ai_image_test.go`, `internal/effects/ai_host_test.go`, `internal/ai/reasoning_hookpoints_test.go`.
5. **Intentional incompatibilities**: None for existing programs. One intentional behavior addition: `stepWithOptions(..., "{\"max_output_tokens\": 2048}")` now succeeds instead of failing with `SchemaValidation` (unknown field).

## Implementation Plan

- **Phase 1 — `#2601`: `StepOptions.MaxOutputTokens`, `reasoning_tokens`, stream options (1.5 d)**
  - Add `MaxOutputTokens int` + validation to `StepOptions` / `ParseStepOptions` in `internal/ai/handler.go`.
  - Thread `opts.MaxOutputTokens` (with `MaxTokensExplicit = true` when `> 0`) in `Handler.StepWithOptions` and new `Handler.StepWithStreamOptions`.
  - Add `ReasoningTokens int` to `ai.StreamUsage` (`internal/ai/provider.go`) and populate it in `anthropic/streamstep.go`, `openai/streamstep.go`, `openrouter/streamstep.go`, `gemini/streamstep.go`, `ollama/streamstep.go`, and `internal/effects/ai_host.go`.
  - Add `AIHandlerWithStreamOptions` in `internal/effects/ai.go`, `encodeStreamEvent` / `makeOkStepResultWithUsage` in `internal/effects/ai_encode.go`, ops in `internal/effects/ai_step.go` + `ai_stream_core.go`, builtins in `internal/builtins/ai_step.go`, and exports in `std/ai.ail`.
- **Phase 2 — `#1536`: `callImageBase64Result*` + multi-provider routing (2 d)**
  - Add `aiCallImageBase64Result` and `aiCallImageBase64WithRefsResult` in `internal/effects/ai_image.go` (using `classifyOpError` + `makeAIErrorResultRecord`), builtins in `internal/builtins/ai_image.go`, and `ImagePayload` + exports in `std/ai.ail`.
  - Add `routes map[string]aiRoute` + `WithProviderHandler` on `AIContext` (`internal/effects/ai.go`, copied in `internal/effects/ai_lazy.go`).
  - Wire repeatable `--ai-route provider=model` in `cmd/ailang/ai_handlers.go` and `cmd/ailang/ai_prepare.go` with immutable snapshot semantics and fail-loud `CodeModelNotAllowed` on unconfigured providers.
- **Phase 3 — `#1798`: Result-returning Ollama embed builtins (1 d)**
  - Factor shared request helper in `internal/builtins/ollama_embed.go` returning `([]float64, error)`; keep existing `_ollama_embed` / `_ollama_embed_media` returning raw errors, add `_ollama_embed_result` / `_ollama_embed_media_result` mapping errors via `ai.ClassifyError` into `Result[[float], EmbedError]`.
  - Add `EmbedError`, `ollamaEmbedResult`, and `ollamaEmbedMediaResult` wrappers in `std/embedding.ail`.
- **Phase 4 — Tests, `HostAIHandler`, & golden updates (1–2 d)**
  - Unit tests per phase covering: negative `max_output_tokens`, `Budget >= MaxTokens` rejection, `ReasoningTokens` disjointness, `StreamEvent` exhaustiveness, cross-provider route dispatch vs unconfigured `ModelNotAllowed`, `callImageBase64Result` error conversion, Ollama connection-refused / 404 / empty-embeddings `Err(EmbedError)`.
  - Update `internal/pipeline/testdata/builtin_types.golden` (if checked by CI) and `HostAIHandler` tests.

## Acceptance Criteria

- [ ] `stepWithOptions(m, msgs, tools, [], "{\"max_output_tokens\": 512}")` sets `req.MaxTokens = 512` and `req.MaxTokensExplicit = true`; `max_output_tokens: -1` returns `Err(AIError{code: "SchemaValidation", retryable: false})`.
- [ ] `stepWithUsage` returns `Ok(StepResultWithUsage)` whose `reasoning_tokens` matches `ai.Response.ReasonTokens` for Gemini, OpenAI, Anthropic, OpenRouter, Ollama, and `HostAIHandler`, and is disjoint from `output_tokens`.
- [ ] `stepWithStreamOptions` and `stepWithStreamOptionsRecorded` accept both `reasoning_effort` and `max_output_tokens` and emit `UsageDetail` carrying `reasoning_tokens`.
- [ ] With `--ai openrouter/<text-model> --ai-route gemini=gemini-2.5-flash-image`, a single process executes `step` on OpenRouter and `callImageBase64Result` on Gemini; requesting an unconfigured provider (e.g. `openai/gpt-5`) fails with `Err(AIError{code: "ModelNotAllowed"})`.
- [ ] `callImageBase64Result` and `callImageBase64WithRefsResult` return `Ok({base64, mime_type})` on success and `Err(AIError)` on provider/auth/rate-limit/model errors without throwing.
- [ ] `ollamaEmbedResult` and `ollamaEmbedMediaResult` return `Err({code: "ConnectionFailed", retryable: true, ...})` when Ollama is stopped instead of terminating the process.
- [ ] All pre-existing `std/ai` and `std/embedding` signatures and closed records remain byte-identical; `go test ./internal/ai/... ./internal/effects/... ./internal/builtins/...` and `make check-boundaries` pass.

## Risks

| Risk | Impact | Mitigation |
|---|---|---|
| `StepOptions` validation mismatch between `stepWithOptions`, `stepWithUsage`, and `stepWithStreamOptions` | Medium | Single shared `ai.ParseStepOptions` entry point consumed by all ops and `HostAIHandler`. |
| Unconfigured secondary provider silently bills ambient API key | High | `--ai-route` is strictly opt-in; resolver refuses any provider not in `{primary} ∪ routes` with `CodeModelNotAllowed`. |
| `HostAIHandler` protocol drift for `step_with_stream_options` | Medium | Keep `AIHostProtocolVersion = 1` additive (optional `options` and `reason_tokens` fields); old hosts fall back via `HostAIHandler` synthetic `UsageDetail` with `reasoning_tokens: 0`. |
| OpenAI/OpenRouter stream chunks missing `reasoning_tokens` on non-final chunks | Low | Populate `ReasoningTokens` from final `usage` chunk only (matching `OutputTokens`). |
| Circular import if `std/embedding` imports `std/ai` | Low | Define structurally identical `EmbedError` record in `std/embedding.ail`; Go builtin reuses `ai.ClassifyError`. |

## Axiom Compliance

**Canonical reference:** [Design Axioms](/docs/references/axioms)

| Axiom | Score | Justification |
|-------|-------|---------------|
| A1: Determinism | +1 | Immutable route snapshot at run start; empty options produce byte-identical wire bodies |
| A2: Replayability | +1 | `RecordedStreamWithUsage` preserves all events and `reasoning_tokens` on both outcomes; `HostAIHandler` records `options` and `reason_tokens` |
| A3: Effect Legibility | +1 | No new effects (`! {AI}`, `! {AI, e}`, `! {IO}` unchanged); callback rows propagate via existing row polymorphism |
| A4: Explicit Authority | +1 | Multi-provider routing requires explicit `--ai-route` or `WithProviderHandler`; no ambient provider instantiation |
| A5: Bounded Verification | +1 | Per-call `max_output_tokens` + strict JSON decoding (`DisallowUnknownFields`) + fail-loud capability checks |
| A6: Safe Concurrency | 0 | Single-threaded per-evaluation `AIContext` contract unchanged; route map frozen before execution |
| A7: Machines First | +1 | Structured `AIError`/`EmbedError` records and `reasoning_tokens` replace untyped error strings and hidden token spend |
| A8: Minimal Syntax | 0 | Zero grammar/syntax changes; pure stdlib + builtin additions |
| A9: Cost Visibility | +1 | Exposes disjoint `reasoning_tokens` on both non-streaming and streaming results so callers can bill accurately |
| A10: Composability | +1 | Single process composes text + image + speech + embedding providers cleanly via `Result` |
| A11: Structured Failure | +1 | Eliminates crashing throws on `callImageBase64*` and `_ollama_embed*` |
| A12: System Boundary | 0 | Preserves existing `AI`/`IO` boundaries and `HostAIHandler` socket protocol |

**Net Score: +9** ✅ Proceed to sprint planning.

### Hard Violation Check

- [x] A1 (Determinism): frozen route snapshot; empty options preserve exact wire bytes
- [x] A3 (Effects): existing `! {AI}` / `! {AI, e}` / `! {IO}` rows preserved
- [x] A4 (Authority): explicit opt-in `--ai-route` only; zero silent credential fallback
- [x] A7 (Machines First): structured `Result[..., AIError]` and explicit `reasoning_tokens`

## References

- **Issues**: `#2601` (per-call `reasoning_effort` / `max_output_tokens` + `reasoning_tokens`), `#1536` (multi-provider routing + `callImageBase64` `Result`), `#1798` (`_ollama_embed` `Result`).
- **Wave 7 precedent**: `internal/ai/speech.go`, `internal/effects/ai_speech.go`, `internal/builtins/ai_speech.go`, `std/ai.ail` (`callSpeechWithUsage`).
- **Reasoning & options**: `internal/ai/reasoning.go`, `internal/ai/reasoning_capability.go`, `internal/ai/reasoning_anthropic.go`, `internal/ai/handler.go`.
- **Provider registry & routing**: `internal/ai/registry.go`, `internal/ai/routing.go`, `internal/effects/ai_providers.go`, `cmd/ailang/ai_handlers.go`, `cmd/ailang/ai_prepare.go`.
- **Ollama embeddings**: `internal/builtins/ollama_embed.go`, `internal/builtins/ollama_embed_wire_test.go`, `internal/builtins/sharedindex.go`, `std/embedding.ail`.
- **Host AI socket protocol**: `internal/effects/ai_host.go`.

## Verification Log

| # | Claim | Method | Result |
|---|---|---|---|
| V1 | `std/ai.stepWithOptions` exists and supports `reasoning_effort` only (no `max_output_tokens`) | Read `std/ai.ail:262-268`, `internal/ai/handler.go:115-143`, `internal/builtins/ai_step.go:429-493` | **Confirmed** — `StepOptions` has only `ReasoningEffort`; `DisallowUnknownFields()` rejects `max_output_tokens` |
| V2 | `stepWithStream` and `stepWithStreamRecorded` take no `options` argument | Read `std/ai.ail:361-378`, `internal/effects/ai_stream_core.go:120-144`, `internal/ai/handler.go:391-401` | **Confirmed** — 5 args only; `Handler.StepWithStream` uses `h.reasoningEffort` directly |
| V3 | `ai.Response.ReasonTokens` is populated across all 5 providers (disjoint from `OutputTokens`), but dropped from `StepResult` and `StreamChunk.Usage` | Read `internal/ai/provider.go:238-243,401-404`, `internal/effects/ai_encode.go:29-41,71-99`, grep `ReasonTokens` across `internal/ai/*/` | **Confirmed** — populated in `anthropic/{client,step,streamstep}.go`, `openai/{chat,responses}.go`, `openrouter/chat.go`, `gemini/{generate,step,streamstep}.go`, `ollama/client.go`; omitted in `StepResult` and `StreamUsage` |
| V4 | Wave 7 `callSpeechWithUsage` uses optional handler interface `AISpeechUsageHandler` with fallback to `AISpeechHandler` | Read `internal/effects/ai_speech.go:25-98`, `internal/ai/speech.go:44-56`, `std/ai.ail:215-226` | **Confirmed** — exact precedent for `AIHandlerWithStreamOptions` and `stepWithUsage` |
| V5 | `makeModelResolver` and `frozenModelResolver` reject cross-provider models with `CodeModelNotAllowed` (except `OPENAI_BASE_URL` passthrough) | Read `cmd/ailang/ai_handlers.go:211-250`, `cmd/ailang/ai_prepare.go:230-245` | **Confirmed** — single `handler` per `AIContext` (`internal/effects/ai.go:143-147`) |
| V6 | No multi-provider CLI flag (`--ai-image`, `--ai-provider`, `--ai-extra`, `AILANG_AI_PROVIDER`) exists under `cmd/ailang/` | Grep `cmd/ailang/` | **Confirmed** — 0 hits |
| V7 | `callImageBase64` and `callImageBase64WithRefs` return throwing `string ! {AI}` instead of `Result` | Read `std/ai.ail:467,484`, `internal/builtins/ai_image.go:93-141,198-248`, `internal/effects/ai_image.go:221-295` | **Confirmed** — wraps errors in `E_AI_CALL_ERROR` |
| V8 | `_ollama_embed` and `_ollama_embed_media` return `list[float] ! {IO}` and throw Go errors on failure; registered under `Module: "std/ai"` | Read `internal/builtins/ollama_embed.go:24-208`, `std/embedding.ail:16-17` | **Confirmed** — no `Result` variant exists |
| V9 | `std/ai.embed` and `std/ai.embedBatch` already return `Result[[float], AIError] ! {AI}` via `ctx.Embedder` | Read `internal/builtins/ai_embed.go:9-59`, `internal/effects/ai_embed.go:15-79` | **Confirmed** — separate from `_ollama_embed` (`! {IO}`) |
| V10 | `HostAIHandler` already decodes `reason_tokens` on `HostAIResponse`, but does not forward `reason_tokens` in `usage` stream chunks or pass `options` in `StepWithStream` | Read `internal/effects/ai_host.go:149,489-491,586-592,646` | **Confirmed** |

## Open Questions (for quorum / sprint planning)

1. Should `callImageResult` / `callImageWithRefsResult` (file-writing variants returning `Result[string, AIError] ! {AI, FS}`) ship in the same sprint as `callImageBase64Result`, or wait until requested? (Current doc scopes Phase 2 strictly to the base64 variants asked in `#1536`.)
2. For `--ai-route` when a `models.yml` friendly name uses a different provider than `--ai`, should `--ai-route` accept bare provider names using each provider's default model or always require `provider=model`? (This doc requires explicit `provider=model` to avoid hidden default-model drift.)
3. Should `std/embedding.ail` also export non-throwing wrappers named `embed` / `embedMedia` or keep the `ollama` prefix (`ollamaEmbedResult`, `ollamaEmbedMediaResult`) to avoid confusion with `std/ai.embed`? (Recommended: keep `ollama` prefix.)
