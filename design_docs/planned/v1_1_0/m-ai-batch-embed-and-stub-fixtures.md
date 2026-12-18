# M-AI-BATCH-EMBED-AND-STUB-FIXTURES: `std/ai.embedBatch` (True Batch Wire) & Stub Fixture `finish_reason`/Tokens

- **Status**: Planned
- **Target**: v1.1.0
- **Priority**: P1
- **Estimated**: 1.5–2 days
- **Dependencies**: None
- **Origin**: `inbox_1796572156566_90b98395` (`ple-harness`), `inbox_1796887988750_a0baa4fe` (`daneel`)

## Problem

Two focused gaps in `std/ai` and its deterministic test harness slow down corpus indexing and block behavioral testing of truncation fallbacks:

1. **No batch embedding in `std/ai` (and Go `EmbedBatch` is secretly sequential)**:
   - `std/ai.ail:468` exports only `embed(text: string) -> Result[[float], AIError] ! {AI}`.
   - Indexing 3,745 passages on local Ollama (`embeddinggemma`) took 754s in AILANG (~200ms/call) vs 315s in Python with 64-input `/api/embed` calls (~2.4x speedup).
   - **Critical code finding**: `effects.Embedder` (`internal/effects/sharedmem_backend.go:23`) and `messaging.Embedder` (`internal/messaging/embedder.go:19`) already declare `EmbedBatch(texts []string) ([][]float32, error)`, **but** all three implementations (`OllamaEmbedder.EmbedBatch`, `OpenAIEmbedder.EmbedBatch`, `GeminiEmbedder.EmbedBatch`) currently loop sequentially over `e.Embed(text)` one HTTP request at a time! Merely exposing `embedBatch` in `std/ai` without upgrading the Go embedders would yield 0x speedup.
2. **`--ai-stub-fixtures` cannot express `finish_reason` and drops token counts on `Step`**:
   - `internal/effects/ai_stub_fixtures.go:140` enables `dec.DisallowUnknownFields()`, and `fixtureEntry` (lines 78-99) has no `FinishReason` field. A fixture carrying `"finish_reason": "length"` is rejected with `json: unknown field`.
   - `InputTokens` and `OutputTokens` already exist on `fixtureEntry` (lines 88-89) and are wired into `CallMediaResult` (lines 425-426), but `FixtureAIHandler.Step` (line 351) ignores them and hardcodes `FinishReason: "stop"` (or `"tool_calls"`), and `StepWithStream` (line 446) emits zeroed `ai.StreamUsage{}`.
   - Programs with truncation fallback logic (e.g. `daneel` falling back from Neon to Flash when `StepResult.finish_reason == "length"`) cannot be behaviorally tested with `--ai-stub-fixtures`.

## Current Code & Verification Log

| Claim / Premise | Verified Against (`origin/dev` `32b8bce71`) | Result |
|---|---|---|
| `std/ai` is `experimental` | `std/STABILITY.toml:34` (`"std/ai" = "experimental"`) | Confirmed — adding `embedBatch` is non-breaking |
| `std/ai.ail` exports only single-text `embed` | `std/ai.ail:468`; `internal/builtins/ai_embed.go:12`; `internal/effects/ai_embed.go:11` | Confirmed |
| `Embedder.EmbedBatch` exists on `effects.Embedder` | `internal/effects/sharedmem_backend.go:21-24` | Confirmed |
| `OllamaEmbedder.EmbedBatch` loops sequentially | `internal/messaging/embedder.go:450-462` calls `e.Embed(text)` in a `for` loop | Confirmed — must send batch `wire.EmbedRequest{Input: []string}` |
| `wire.EmbedRequest.Input` already accepts `[]string` | `internal/ai/ollama/wire/types.go:108-123` (`Input any`, `Embeddings [][]float32`) | Confirmed |
| `OpenAIEmbedder` & `GeminiEmbedder` `EmbedBatch` also loop sequentially | `internal/messaging/embedder_openai.go:168-178`; `embedder_gemini.go:167-177` | Confirmed — upgrade all three for unified batching |
| Bytecode effect table is append-only | `internal/bytecode/effect_names.go:11-16` (`"__ai_embed"` at index 19) | Confirmed — append `"__ai_embed_batch"` at end |
| `fixtureEntry` lacks `FinishReason`; `Step` ignores token counts | `internal/effects/ai_stub_fixtures.go:78-99,351-358,446` | Confirmed |

## Exact API / Schema Design

### Part A: `std/ai.embedBatch` & True Provider Batching

1. **AILANG surface (`std/ai.ail`)**:
   ```ailang
   -- Embed multiple texts in order with the operator-configured provider.
   -- Returns one embedding vector per input text (all-or-nothing on error).
   -- @requires AI capability and a configured embedding provider for Ok.
   export func embedBatch(texts: [string]) -> Result[[[float]], AIError] ! {AI} = _ai_embed_batch(texts)
   ```
2. **Builtin, effect op & bytecode**:
   - `internal/builtins/ai_embed.go`: register `_ai_embed_batch` (`NumArgs: 1`, `Effect: "AI"`, type `list[string] -> Result[list[list[float]], AIError] ! {AI}`).
   - `internal/effects/ai_embed.go`: register `RegisterOp("AI", "embedBatch", aiEmbedBatch)`:
     - Check `ctx.Embedder == nil` first → `Err(AIError{Code: CodeProviderNotFound, ...})` (fail-loud even on `[]`).
     - If `len(texts) == 0`, return `Ok([])` without an HTTP round-trip.
     - Call `vectors, err := ctx.Embedder.EmbedBatch(texts)`. On error, return `Err(classifyOpError(err))`.
     - If `len(vectors) != len(texts)`, return `Err(AIError{Code: CodeProtocolError, ...})`.
     - Convert each `[]float32` to `[float]` and return `Ok(list)`.
   - `internal/bytecode/effect_names.go`: append `"__ai_embed_batch"` at the end of `EffectBuiltinNames`.
3. **True batch HTTP calls in `internal/messaging/`**:
   - **`OllamaEmbedder.EmbedBatch`** (`embedder.go:450`): Send batches of up to 64 short texts (`<= maxChunkChars`) in a single `wire.EmbedRequest{Model: e.model, Input: batch}` POST to `/api/embed`, reading `resp.Embeddings` in order. For any input exceeding `maxChunkChars`, split with `chunkText`, include its chunks in the batch (or embed via batch), and average back to one vector at its original index so output order and length match `texts` 1:1.
   - **`OpenAIEmbedder.EmbedBatch`** (`embedder_openai.go:168`): Send `"input": batch` (chunked at e.g. 128 texts) in one POST to `/v1/embeddings`; place each `item.Embedding` at `results[offset + item.Index]` so order is preserved even if the API returns out-of-order indices.
   - **`GeminiEmbedder.EmbedBatch`** (`embedder_gemini.go:167`): POST to `:batchEmbedContents` with `{"requests": [...]}` (chunked at Gemini's 100-request limit); read `embeddings[i].values` in order.

### Part B: `--ai-stub-fixtures` `finish_reason` and Token Counts

1. **Fixture schema (`internal/effects/ai_stub_fixtures.go`)** — backward-compatible within `"version": 1`:
   ```go
   type fixtureEntry struct {
       // ... existing fields ...
       FinishReason             string `json:"finish_reason,omitempty"`
       InputTokens              int    `json:"input_tokens,omitempty"`
       OutputTokens             int    `json:"output_tokens,omitempty"`
       CacheReadInputTokens     int    `json:"cache_read_input_tokens,omitempty"`
       CacheCreationInputTokens int    `json:"cache_creation_input_tokens,omitempty"`
   }
   ```
   Example fixture entry:
   ```json
   {"kind": "text", "prompt": "long essay", "response": "{\"half\":", "finish_reason": "length", "input_tokens": 420, "output_tokens": 159}
   ```
2. **Validation (`StubFixtures.validate`)**:
   - `finish_reason`: allowed only on non-error `kind == "text"` fixtures; valid values are `"" | "stop" | "tool_calls" | "length" | "error"` (matches `std/ai.ail:148`). Any other value, or presence on `image`/`speech`/`media`/`error` fixtures, fails loudly at `LoadStubFixtures`.
   - Token counts (`input_tokens`, `output_tokens`, `cache_read_input_tokens`, `cache_creation_input_tokens`): must be `>= 0`; rejected on `image`/`speech`/`error` fixtures (`cache_*` tokens allowed on `text` only).
3. **Replay behavior (`FixtureAIHandler`)**:
   - `Step` (line 351):
     - Populate `InputTokens`, `OutputTokens`, `TotalTokens: e.InputTokens + e.OutputTokens`, `CacheReadInputTokens`, `CacheCreationInputTokens`.
     - `FinishReason`: if `e.FinishReason != ""`, use `e.FinishReason` verbatim; otherwise `"tool_calls"` when `len(resp.ToolCalls) > 0`, else `"stop"` (100% backward-compatible with existing fixtures).
   - `StepWithStream` (line 446): pass `resp`'s `InputTokens`, `OutputTokens`, `CacheReadInputTokens`, `CacheCreationInputTokens` into `onChunk(ai.StreamUsage{...})`.

## Conflict Surface

- **Touched layers**: `std/ai.ail`, `internal/builtins/ai_embed.go`, `internal/effects/ai_embed.go`, `internal/effects/ai_stub_fixtures.go`, `internal/bytecode/effect_names.go`, `internal/messaging/embedder*.go`, `internal/pipeline/testdata/builtin_types.golden`.
- **Compatibility**:
  - Adding `embedBatch` is strictly additive (`std/ai` is `experimental`).
  - Appending `"__ai_embed_batch"` preserves all existing bytecode effect indices.
  - Existing version-1 fixture files without `finish_reason` or token counts behave identically.

## Implementation Plan

- **M1 — True Batch Embedders (`internal/messaging/`)**: Upgrade `OllamaEmbedder.EmbedBatch`, `OpenAIEmbedder.EmbedBatch`, and `GeminiEmbedder.EmbedBatch` to issue batch HTTP requests; add `httptest` unit tests asserting 1 HTTP call for N short texts, chunking > batch limit, long-text chunk+average order preservation, and count-mismatch errors.
- **M2 — `std/ai.embedBatch` Wiring**: Add `aiEmbedBatch` (`internal/effects/ai_embed.go`), `_ai_embed_batch` (`internal/builtins/ai_embed.go`), `"__ai_embed_batch"` (`internal/bytecode/effect_names.go`), `embedBatch` (`std/ai.ail`), update `builtin_types.golden`, and add evaluator + strict-VM parity tests.
- **M3 — Stub Fixtures `finish_reason` & Tokens**: Extend `fixtureEntry`, validation, `Step`, and `StepWithStream` in `internal/effects/ai_stub_fixtures.go`; add tests in `ai_stub_fixtures_test.go` and update `docs/docs/guides/ai-effect.mdx`.

## Acceptance Criteria & Tests

- [ ] `OllamaEmbedder.EmbedBatch` sends N <= 64 short texts in 1 `/api/embed` HTTP request (verified with `httptest` request counter) and preserves order when mixing short and chunked long texts.
- [ ] `OpenAIEmbedder.EmbedBatch` and `GeminiEmbedder.EmbedBatch` send batch wire payloads and preserve input order.
- [ ] `std/ai.embedBatch` returns `Ok([[float]])` in order, `Ok([])` on empty input (when embedder configured), `Err(ProviderNotFound)` when unconfigured, and passes on both evaluator and strict bytecode VM.
- [ ] `--ai-stub-fixtures` accepts `"finish_reason": "length"` and token/cache counts on `kind: "text"`, returns them verbatim in `StepResult` and `StreamUsage`, and rejects unknown `finish_reason` values or negative counts at load time.
- [ ] Existing fixture files without `finish_reason` continue returning `"stop"` / `"tool_calls"` identically.
- [ ] `make test` and `make check-boundaries` pass.
