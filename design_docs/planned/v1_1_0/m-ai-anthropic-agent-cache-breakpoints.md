# M-AI-ANTHROPIC-AGENT-CACHE-BREAKPOINTS: Implement `last_user` and `tool_result` Breakpoints (Phase 2)

- **Status**: Planned
- **Target**: v1.1.0
- **Priority**: P1
- **Estimated**: 1–2 days
- **Dependencies**: M-AI-PROMPT-CACHING (v0.18.4, implemented), M-ANTHROPIC-CACHE-HIT-RATE (v0.31.0, implemented)
- **Origin**: `inbox_1796638787292_f0ac3e42` (`ple-harness`), triaged in `design_docs/planned/ailang-core-triage/anthropic-last-user-tool-result-cache-breakpoints.md`

## Problem

Multi-turn agent loops using `std/ai.stepWithCache` re-send the entire conversation history every turn. In the 2026-12-07 `ple-harness` run (202 steps, 5.20M input tokens, 0.32M output), input accounted for 94% of all tokens. That triggers the exact ROI condition under which `m-ai-prompt-caching.md` (v0.18.4) and `m-anthropic-cache-hit-rate.md` (v0.31.0) deferred `last_user` and `tool_result` cache breakpoints to Phase 2.

Today, `std/ai.CacheBreakpoint` already documents `"system" | "last_user" | "tool_result"`, but:
1. **OpenRouter `anthropic/...`** (`internal/ai/openrouter/cache.go:110-144`) stamps `cache_control` ONLY on `role == "system"`. Multi-turn agent loops through OpenRouter get zero rolling history caching.
2. **Anthropic direct** (`internal/ai/anthropic/step.go:179-191,233-235`):
   - `stepContentBlock` has no `CacheControl` field, so explicit `"last_user"` and `"tool_result"` breakpoints are silently ignored.
   - `buildStepRequest` sets top-level automatic `apiReq.CacheControl = {type:"ephemeral"}` only when `len(req.Tools) > 0`; multi-turn non-tool conversations (`len(req.Tools) == 0`) with `last_user` get no rolling cache, and callers cannot explicitly place `tool_result` or `last_user` markers.
3. **Cache-size diagnostic** (`internal/ai/anthropic/cache.go:204-218`): `warnIfCachePrefixTooSmall` checks only `system` and `user_prefix`.

## Current Code & Verification Log

| Claim / Premise | Verified Against (`origin/dev` `32b8bce71`) | Result |
|---|---|---|
| `std/ai.CacheBreakpoint` already accepts `position: string, ttl: string` | `std/ai.ail:126-141` | Confirmed — zero AILANG signature changes needed |
| Anthropic `stepContentBlock` lacks `CacheControl` | `internal/ai/anthropic/step.go:179-191` | Confirmed |
| Anthropic `buildStepRequest` sets top-level `CacheControl` when `len(req.Tools) > 0` | `internal/ai/anthropic/step.go:158-163,226-235` | Confirmed — must coordinate with explicit breakpoints |
| Anthropic `StreamStep` shares `buildStepRequest` | `internal/ai/anthropic/streamstep.go:60` | Confirmed — one fix covers both `Step` and `StreamStep` |
| OpenRouter `stampAnthropicCacheControl` handles `system` only | `internal/ai/openrouter/cache.go:110-144`; called by `step.go:72` & `streamstep.go:75` | Confirmed |
| No Anthropic Bedrock or Vertex client exists in `internal/ai/` | `internal/ai/factory/factory.go` (Vertex routes to Gemini only; no Bedrock package) | Confirmed — scope is Anthropic direct + OpenRouter `anthropic/`, plus fixing stale comments in `provider.go:155` and `std/ai.ail:279` |
| `StepResult.cache_creation_input_tokens` already populated on Anthropic | `internal/ai/anthropic/step.go:94`, `std/ai.ail:155` | Confirmed — verify with regression test, no new plumbing needed |

## Exact Wire & Placement Design

No new `std/ai` types or functions are required (`std/STABILITY.toml` unaffected). Callers pass `[{position: "system", ttl: "ephemeral"}, {position: "last_user", ttl: "ephemeral"}]` (or `"tool_result"`) to `stepWithCache` / `stepWithStream`.

### 1. Breakpoint Placement Rules

| Position | Anthropic Direct (`internal/ai/anthropic/step.go`) | OpenRouter `anthropic/...` (`internal/ai/openrouter/cache.go`) |
|---|---|---|
| `"system"` | Existing: `system` field promoted to `[{type:"text", text, cache_control}]`. | Existing: `role=="system"` message content promoted to `[{type:"text", text, cache_control}]`. |
| `"last_user"` | Last `stepMessage` in `apiReq.Messages` with `Role == "user"`. Attach `cache_control: {type:"ephemeral"}` to its **last content block**. If its `Content` is a bare JSON string (non-empty), promote to `[{type:"text", text, cache_control}]`. | Last message in `apiReq.Messages` with `Role == "user"`. Attach `cache_control: {type:"ephemeral"}` to its **last content block** (promoting bare string to single-element text array). |
| `"tool_result"` | Last `stepContentBlock` with `Type == "tool_result"` across `apiReq.Messages` (scanning backward). Attach `cache_control: {type:"ephemeral"}` to that block. | Last message in `apiReq.Messages` with `Role == "tool"`. Promote bare string `Content` to `[{type:"text", text, cache_control}]`, or stamp last block if already an array. |

### 2. Edge Cases & Invariants

1. **Deduplication (same target block)**: On Anthropic direct, `Role == "tool"` messages are translated into `Role == "user"` messages with a `tool_result` block (`step.go:305-318`). If a caller passes BOTH `"last_user"` and `"tool_result"` and the last `"user"` message IS that `tool_result` message, stamp `cache_control` **once** (idempotent — consumes 1 breakpoint slot, not 2).
2. **Interaction with automatic top-level `apiReq.CacheControl` (`anthropic/step.go:233-235`)**:
   - When `req.CacheBreakpoints` contains `"last_user"` or `"tool_result"`, do **not** also set top-level `apiReq.CacheControl` (explicit message breakpoints supersede the automatic rolling marker so we never waste 1 of Anthropic's 4 breakpoint slots).
   - When `len(req.Tools) > 0` and `req.CacheBreakpoints` has neither `"last_user"` nor `"tool_result"` (e.g. empty or `["system"]` only), preserve the existing top-level `apiReq.CacheControl` behavior unchanged.
3. **4-Breakpoint Budget**: Anthropic caps requests at 4 `cache_control` markers. Because each position (`system`, `user_prefix`, `last_user`, `tool_result`) stamps at most 1 block, total markers are naturally `<= 4`. Duplicate entries of the same position in `req.CacheBreakpoints` collapse to 1 marker.
4. **Missing/Empty Target**: If `"last_user"` has no user message, `"tool_result"` has no tool result, or the target text is empty (Anthropic rejects empty text blocks), treat as a clean no-op — never emit an invalid empty block.
5. **No-op Providers Unchanged**: OpenAI, Gemini, Ollama, and non-`anthropic/` OpenRouter routes keep their existing contract (auto-cache no-op / one-shot warning).
6. **Prefix-Size Warning (`warnIfCachePrefixTooSmall`)**: For `"last_user"` and `"tool_result"`, Anthropic caches the **entire cumulative prefix** (system + tools + all messages up to and including the marked block), not just the last message's text. Do NOT warn on a short final turn (e.g. `"continue"`) when cumulative prefix bytes `>= minCacheablePrefixTokens(model) * 4`. Only warn when the cumulative prefix up to the marked block falls below the model minimum.

### 3. Struct & Helper Changes

- `internal/ai/anthropic/step.go`:
  - Add `CacheControl *cacheControlBlock \`json:"cache_control,omitempty"\`` to `stepContentBlock` (line 191).
  - Add `applyStepMessageBreakpoints(apiReq *stepMessagesRequest, breakpoints []ai.CacheBreakpoint) error` called at the end of `buildStepRequest` (covers both `Step` and `StreamStep`).
  - Gate line 233: `if len(req.Tools) > 0 && !hasMessageBreakpoint(req.CacheBreakpoints) { apiReq.CacheControl = ... }`.
- `internal/ai/openrouter/cache.go`:
  - Extend `stampAnthropicCacheControl` to handle `"system"`, `"last_user"`, and `"tool_result"` via a shared `stampMessageLastBlock(msg *openai.ChatStepMessage) error` helper that handles both JSON-string and JSON-array `Content` (preserving multimodal `image_url` blocks if present).
- Doc comment cleanup:
  - Update `std/ai.ail:126-127,279` and `internal/ai/provider.go:155-157,270` to document `"last_user"` and `"tool_result"` as implemented for Anthropic direct and OpenRouter `anthropic/` and remove stale "Bedrock/Vertex" Anthropic references.

## Conflict Surface

- **Touched layers**: `internal/ai/anthropic/`, `internal/ai/openrouter/`, `internal/ai/provider.go`, `std/ai.ail` (comments only). No parser, typechecker, or effect-op changes.
- **Byte-parity guarantee**: Requests with empty `CacheBreakpoints` or `["system"]` only produce bit-for-bit identical JSON to today (verified by existing `internal/ai/anthropic/cache_test.go` and `internal/ai/openrouter/cache_test.go`).

## Implementation Plan

- **M1 — Anthropic Direct (`internal/ai/anthropic/`)**: Add `CacheControl` to `stepContentBlock`, implement `applyStepMessageBreakpoints` in `cache.go` + wire in `step.go`, coordinate with `apiReq.CacheControl`, update `warnIfCachePrefixTooSmall` for cumulative prefix length, add unit + wire-shape tests in `cache_test.go` (including `Step` and `StreamStep` + `cache_creation_input_tokens` round-trip check).
- **M2 — OpenRouter `anthropic/` (`internal/ai/openrouter/`)**: Extend `stampAnthropicCacheControl` in `cache.go` for `"last_user"` and `"tool_result"` (both string and array `Content`, e.g. vision + text), add tests in `cache_test.go` covering `anthropic/` stamping and non-`anthropic/` no-op regressions (`openai/`, `google/`, `mistralai/`).
- **M3 — Documentation**: Update comments in `internal/ai/provider.go` and `std/ai.ail`.

## Acceptance Criteria & Tests

- [ ] Anthropic direct `Step` and `StreamStep` stamp `cache_control:{type:"ephemeral"}` on the last block of the last user message for `"last_user"` (including non-tool multi-turn loops and multimodal user messages).
- [ ] Anthropic direct stamps the last `tool_result` block for `"tool_result"`; passing both `"last_user"` and `"tool_result"` when the last message is a tool result stamps once without duplicating.
- [ ] Explicit `"last_user"`/`"tool_result"` suppresses duplicate top-level `apiReq.CacheControl`; omitting them with `len(req.Tools) > 0` preserves existing top-level `apiReq.CacheControl`.
- [ ] OpenRouter `anthropic/...` stamps `"system"`, `"last_user"`, and `"tool_result"` on `Step` and `StreamStep`; `openai/...`, `google/...`, and unknown prefixes remain unchanged no-ops.
- [ ] `StepResult.cache_creation_input_tokens` and `cache_read_input_tokens` round-trip accurately in Anthropic `Step` tests.
- [ ] `warnIfCachePrefixTooSmall` uses cumulative prefix length for `"last_user"`/`"tool_result"` (no false warnings on short follow-up turns in long conversations).
- [ ] `make test` passes.
