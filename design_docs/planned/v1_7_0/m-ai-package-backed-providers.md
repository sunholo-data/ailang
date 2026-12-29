# M-AI-PACKAGE-BACKED-PROVIDERS: Pure AILANG Wire Codecs over a Host-Keyed, Metered `! {AI}` Transport Seam

**Status**: Partially Implemented — M1, M2, and M4 core shipped in `v1.7.0` (included in `v1.8.0`); M3 (external `ailang-packages`) and runtime package-codec dispatch remaining
**Target**: v1.7.0 (shipped M1/M2 #3009, M4 #3011); M3/follow-up pending in `sunholo-data/ailang-packages` & future release
**Priority**: P1 (High — unblocks GPT-6 Luna `/v1/responses` tool steps, eliminates Go-core release bottlenecks for vendor API shifts, and preserves World secret confinement + telemetry)
**Estimated**: 10–14 days across 4 milestones (M1: 2–3 d; M2: 3–4 d; M3: 2–3 d; M4: 3–4 d)
**Dependencies**: Composes with (does not block) `M-AI-REASONING-EFFORT-OPT-IN` (`v1.6.4` pre-Dec-29 operator opt-in); builds on `M-AI-PROVIDER-CONFIG` (`v0.15.0`), `M-AI-PROVIDER-SURFACE-V1-2` (shipped in `std/ai.ail`), `M-STD-STREAM-PROCESS-LIFECYCLE` (`v1.1.0`), and `--ai-host` / `--ai-route` / `--ai-stub-fixtures` infrastructure.
**Change class**: **Runtime/effect-surface + stdlib + package-manifest extension** (`std/stream.ail`, new `std/ai/transport.ail`, `internal/effects/`, `internal/builtins/`, `internal/iface/`, `internal/pkg/ai_provider.go`, `pkg/ai/configdriven/`, `pkg/ai/openai/`, `cmd/ailang/`). Zero lexer/parser/AST/typechecker syntax changes.
**Source**: [std-ai-tool-steps-openai-responses-api.md](../ailang-core-triage/std-ai-tool-steps-openai-responses-api.md) (`#2996` / [openai-step-tools-gpt6-luna-chat-conflict.md](../ailang-core-triage/openai-step-tools-gpt6-luna-chat-conflict.md)), [ai-reasoning-effort-unverified-model-opt-in.md](../ailang-core-triage/ai-reasoning-effort-unverified-model-opt-in.md) (`#3003`), and [stream-select-events-fold-stateful-handler.md](../ailang-core-triage/stream-select-events-fold-stateful-handler.md).

---

## Problem Statement

Every new LLM vendor API shift currently stalls behind a Go core release because wire encoding, tool-call framing, SSE parsing, and reasoning-capability gating are hardcoded inside Go provider packages (`pkg/ai/*`).

**Current State (verified against HEAD `d6f4bf7b1`, `v1.6.3`):**

1. **Hardcoded Go provider protocols block frontier models:**
   - `pkg/ai/openai/step.go:88,133` (`Client.Step`) and `pkg/ai/openai/streamstep.go` post unconditionally to `c.baseURL + "/chat/completions"`. Only `Generate` (`pkg/ai/openai/client.go:113`) switches on `detectAPIType` (`pkg/ai/openai/client.go:179`), and `detectAPIType` routes only `gpt-5*`, `codex`, `o1*`, and `o3*` to `/responses` — missing `gpt-6*` (unlike `usesMaxCompletionTokens` at `client.go:227-235`, which parses `gptGenerationRe` at `client.go:217`). Result: `gpt-6-luna` tool steps fail with `ProtocolError` on `/chat/completions` (`#2996`).
   - `pkg/ai/openai/responses.go:13,89` implements `generateResponses` for text generation only — no tools, no multi-turn output-item replay.
   - `pkg/ai/chatgpt/client.go:149` (`buildRequest`) emits only `message`, `function_call`, and `function_call_output` items — no `reasoning` items carried across tool turns and zero `encrypted_content`/`include` references (V7). It also assigns `out.OutputTokens = u.OutputTokens` (`client.go:297`), conflating reasoning tokens with `OutputTokens` even though `pkg/ai/provider.go:410-413` documents `ReasonTokens` as disjoint from `OutputTokens`.
   - `pkg/ai/reasoning_capability.go:26-37` contains a single live-verified entry (`openrouter` → `z-ai/glm-5.3-flash` → `{high}`). `checkCapability` (`:49-65`) refuses `deepseek-v4.1-flash:cloud` and `gemini-helium` pre-dispatch with `ErrUnsupportedReasoningEffort` (`#3003`). Measured impact from the `#3003` report: **426 of 90** DeepSeek Flash runs truncated at 32,768 output tokens (**11% of model time**).
2. **`[[ai_provider]]` (`M-AI-PROVIDER-CONFIG`) only parameterizes Go-side HTTP dialects:**
   - `internal/pkg/ai_provider.go:20,52` (`AIProviderSchemaV1 = 1`) recognizes `request_shape` values `openai_chat`, `anthropic_messages`, `simple_completion`, and `custom`. There is no `openai_responses` shape, and `pkg/ai/configdriven/shapes.go` rejects `custom` (`"request_shape=\"custom\" is reserved for schema v2; not implemented in v1"`).
3. **Pure AILANG provider packages already work — proving the codec layer belongs in AILANG:**
   - In the external `sunholo-data/ailang-packages` repository (not directly readable from this sandbox; facts supplied by task brief):
     - `sunholo/openai_responses` (`v0.1.0`): pure `wire.ail` (request/SSE-event/response/refusal codecs with Z3 `ensures` contracts; normalized `Request`, `Native`, `Finished`, `Trouble`, `Piece` types) + `client.ail` (`ask[e](to: Server, r: Request, hear: Piece -> () ! {e}) -> Result[Finished, Trouble] ! {SharedMem, Stream, e}`).
     - `sunholo/anthropic_messages` (`v0.1.0`): matching `wire.ail` and `client.ail` exporting the exact same normalized record shapes (`Request`, `Native`, `Finished`, `Trouble`, `Piece`, `ask`) so harnesses swap providers cleanly.
     - `sunholo/ollama_stream` (`v0.1.0`): streaming NDJSON client over `std/stream` for `/api/generate` and `/api/chat`.
4. **Why packages alone cannot replace `--caps AI` today (the Confinement & Observability Gap):**
   - **Secret & network confinement broken:** `client.ail` takes `Server = { url: string, key: string }` and uses `! {SharedMem, Stream}`, forcing confined World episodes to hold raw `Stream` network authority and raw API keys (via `Env`). This breaks `--ai-key-file` / `--ai-host` secret confinement (`cmd/ailang/ai_setup.go:105-133`), where the host owns provider credentials and outbound network access.
   - **Budget, replay, routing, and telemetry bypassed:** Direct `Stream` bypasses `! {AI}` `@limit` budget enforcement (`ctx.RequireCapWithBudget("AI", "")` at `internal/builtins/ai_step.go:159,...` and `ai_step_usage.go:88,144,202`), `--ai-stub` / `--ai-stub-fixtures` deterministic replay (`internal/effects/ai_stub_fixtures.go`), `--ai-route` / `models.yml` routing (`internal/effects/ai_routes.go`), and OTLP `LLM Generation` spans (`ai.tokens_in`, etc. emitted in `pkg/ai/*`).
   - **Gratuitous `SharedMem` capability:** `std/stream.selectEvents` (`std/stream.ail:156`) and `selectEventsWith` (`std/stream.ail:162`) accept only stateless `StreamEvent -> bool ! {e}` callbacks. Streaming package clients must allocate `SharedMem` solely to accumulate SSE state across frames.

**Impact:**
- Frontier models (`gpt-6-luna`, likely `gpt-6.1-terra`) cannot run tool-calling AILANG harnesses.
- Consumers work around Go-core lag by using raw `Stream` + `Env`, sacrificing confinement, `@limit` budgets, deterministic fixture replay, and telemetry.
- Adding or adjusting provider dialects (e.g., OpenRouter `provider` routing, DeepSeek/Ollama `reasoning_effort`/`think`, `/v1/responses` encrypted reasoning items) requires Go PRs and binary releases instead of versioned package publishes.

---

## Goals

**Primary Goal:** Move provider wire codecs into pure, Z3-verifiable AILANG packages (`! {}`) while keeping Go strictly as the thin, host-keyed, origin-confined, metered, replayable, telemetry-emitting `! {AI}` transport seam — eliminating Go-core release blockers for new vendor APIs without weakening World confinement.

**Success Metrics:**
1. **Zero `Env` or `Stream` cap** required by package-backed AI clients (`sunholo/openai_responses`, `sunholo/anthropic_messages`, `sunholo/openai_chat`) when running in confined World episodes (`! {AI, e}` only).
2. **Zero `SharedMem` cap** required by `std/stream` SSE fold consumers (via `selectEventsFold`).
3. **100% `@limit` budget + fixture replay + OTLP parity:** Every `postJson` / `postSseFold` call charges 1 `AI` budget unit, replays deterministically under `--ai-stub-fixtures`, enforces relative-path origin confinement against the configured route's base URL, and emits a standard OTLP span (`ai.tokens_in`, `ai.tokens_out`, `ai.reasoning_tokens`, `ai.model`, `ai.finish_reason`) when the package reports normalized usage.
4. **GPT-6 Luna `/v1/responses` tool-step unblock:** Tool-calling multi-turn loops (`step`, `stepWithCache`, `stepWithUsage`, `stepWithStreamOptions`) succeed on `gpt-6-luna`, `gpt-5*`, and `o3*` with reasoning-item carry-over and disjoint `OutputTokens`/`ReasonTokens` accounting.
5. **Backwards compatibility:** Zero breaking signature changes to existing `std/ai` (`call*`, `step*`, `runTools`, `callImage*`, `callSpeech*`, `embed*`), `std/stream` (`selectEvents`, `selectEventsWith`), or `[[ai_provider]]` schema v1 manifests.

---

## High-Impact Decisions

| Decision | Why High Impact | Chosen By | Deadline | Change Cost |
|----------|-----------------|-----------|----------|-------------|
| **AILANG owns wire codecs; Go owns credentials, HTTP/SSE transport, origin confinement, budgets, replay, and OTLP** | Establishes the permanent boundary between package cadence and runtime security/accounting | human | design | high |
| **Guest passes relative `path` (e.g. `"/responses"`), never a full URL or API key** | Preserves SSRF / origin confinement and secret isolation under `--ai-key-file` and `--ai-host` | human | design | high |
| **Transport seam lives in new `std/ai/transport` module (reusing `std/ai.AIError`)** | Avoids bloating `std/ai.ail` (572 LOC) and keeps high-level `step*` callers decoupled from raw HTTP/SSE | human | design | med |
| **Add `selectEventsFold` alongside `selectEventsWith` (do not alter existing signatures)** | Removes `SharedMem` from streaming clients with zero breakage to existing callers | agent | design | low |
| **Package-backed `[[ai_provider]]` uses `schema_version = 2` (or additive optional field) with explicit `request_shape = "package"` + codec ref** | Keeps v1 manifest validation (`AIProviderSchemaV1 = 1`) fail-loud and unambiguous | human | design | med |
| **Decouple immediate `v1.6.4` `reasoning_effort` operator opt-in (`M-AI-REASONING-EFFORT-OPT-IN`) from this `v1.7.0` architecture** | Unblocks DeepSeek Flash / Helium before the ~Dec 29 deadline without rushing transport design | human | design | low |
| **VM parity scope for fold callbacks (`selectEventsFold` / `postSseFold`)** | Determines whether strict bytecode supports package-backed streaming in M1/M2 or falls back explicitly until callback bridge lands | agent | compile | med |

### Design Freeze

Before implementation begins, lock these items:

- [x] Relative-path confinement rule: `postJson` / `postSseFold` reject absolute URLs, scheme prefixes, `//`, userinfo, `#` fragments, backslashes, CR/LF, and `..` path traversal with `Err(AIError{code: "SchemaValidation", retryable: false})` (shipped in #3009).
- [x] Header allowlist rule: host always owns and overwrites `Authorization`, `x-api-key`, `x-goog-api-key`, `Host`, `Content-Length`, and proxy/hop-by-hop headers; guest `headers` may pass only non-secret vendor protocol headers (e.g. `anthropic-version`, `anthropic-beta`, `OpenAI-Beta`, `HTTP-Referer`, `X-Title`) (shipped in #3009).
- [x] Fixture replay key format for raw transport (`fixtureKindHttp = "http"` and `fixtureKindSse = "sse"` in `internal/effects/ai_stub_fixtures.go`, shipped in #3009).
- [x] `--ai-host` protocol extension (additive `op: "post_json"` / `"post_sse"`, shipped in #3009).
- [x] `[[ai_provider]]` schema field for package-backed adapters (`request_shape = "package"`, `allowed_paths`, `codec_package`, `codec_module` on schema v2, shipped in #3011).

---

## Deferred Decisions

- Exact naming of `FoldStep` constructors (`Continue`/`Stop` vs `FoldContinue`/`FoldStop`) — agent may choose during M1/M2 if colliding with `std/stream` exports.
- Exact TOML field names for `[ai_provider.transport]` allowed path prefixes and extra headers — agent may propose in M4 sprint plan.
- Whether `sunholo/openai_chat` is one package with dialect options (`openai` / `openrouter` / `deepseek` / `ollama_v1`) or thin re-export submodules — package author decides in M3.
- Automatic response-body usage extraction in Go vs explicit guest `reportUsage` call (recommended: explicit `reportUsage` with optional fallback warning when omitted; finalize in M2).
- Migration timeline for deleting Go `pkg/ai/openai` / `pkg/ai/anthropic` Chat/Messages encoders — human at post-`v1.7.0` review once package-backed parity passes evals.

---

## Solution Design

### Overview

This design splits AI provider integration into **four clean layers** along the AILANG-first boundary:

```
┌──────────────────────────────────────────────────────────────────────┐
│ Layer 4: std/ai (call, step*, runTools) & [[ai_provider]] routing   │
│   Unchanged public signatures; delegates GPT-6 /responses & custom  │
│   package-backed providers to verified AILANG codecs.               │
├──────────────────────────────────────────────────────────────────────┤
│ Layer 3: std/ai/transport (! {AI})  — thin Go host adapter          │
│   Resolves route -> (baseURL, auth, client), confines path/headers, │
│   charges 1 @limit AI unit, replays --ai-stub-fixtures, emits OTLP. │
│   Forwards cleanly over --ai-host (World owns keys & network).      │
├──────────────────────────────────────────────────────────────────────┤
│ Layer 2: std/stream.selectEventsFold (! {Stream, e})                │
│   Pure-accumulator SSE/NDJSON/process multiplexer fold.             │
│   Eliminates SharedMem from direct-stream callers & packages.       │
├──────────────────────────────────────────────────────────────────────┤
│ Layer 1: Pure AILANG wire.ail Codec Packages (! {})                 │
│   sunholo/openai_responses · sunholo/anthropic_messages ·           │
│   sunholo/ollama_stream · sunholo/openai_chat (new)                 │
│   Zero effects; Z3 requires/ensures; deterministic unit tests.      │
└──────────────────────────────────────────────────────────────────────┘
```

### Layer 1 — Pure AILANG Wire Codec Packages (`wire.ail`, `! {}`)

Each provider package separates pure wire logic from transport:

- **`sunholo/openai_responses`** (existing `v0.1.0`, upgraded in M3): pure `/v1/responses` request encoding (including `tools`, `include: ["reasoning.encrypted_content"]`, `store: false`, and multi-turn reasoning-item carry-over), SSE event decoding, refusal handling, normalized `OutputTokens`/`ReasonTokens` separation, and `Finished`/`Trouble`/`Piece` shapes.
- **`sunholo/anthropic_messages`** (existing `v0.1.0`, upgraded in M3): pure `/v1/messages` codec sharing the exact normalized record shapes (`Request`, `Native`, `Finished`, `Trouble`, `Piece`) so harnesses swap providers cleanly.
- **`sunholo/ollama_stream`** (existing `v0.1.0`, upgraded in M3): pure NDJSON line codecs for `/api/generate` and `/api/chat` (including `think` / reasoning fields).
- **`sunholo/openai_chat`** (new in M3): pure OpenAI Chat Completions codec covering OpenAI legacy, OpenRouter (`provider` routing + `reasoning`), DeepSeek (`reasoning_content`, `reasoning_effort`), and Ollama `/v1` (`reasoning`, Hermes `<tool_call>` recovery).

All `wire.ail` functions remain `! {}` (pure): testable without network/keys, Z3-verifiable with `requires`/`ensures` (e.g., non-negative disjoint token accounting, valid relative path invariants), and shippable on package cadence rather than AILANG core releases.

### Layer 2 — Stateful `std/stream` Fold (`selectEventsFold`)

Add alongside `selectEventsWith` (`std/stream.ail:162`), leaving `selectEvents` and `selectEventsWith` untouched:

```ailang
-- Verified with `ailang check` (v1.6.3) in Verification Log V8.
export func selectEventsFold[s, e](
  sources: [StreamSource],
  opts: SelectOptions,
  init: s,
  step: (s, StreamEvent) -> (s, bool) ! {e}
) -> (s, SelectStopReason) ! {Stream, e}
```

- Composes cleanly with the sibling triage ask `stream-terminal-source-timeout-error-and-process-stderr-options.md` when `SelectOptions` is extended (shared options record, no second breaking change).
- Loop in `internal/effects/stream_mux.go` threads the accumulator `s` through `fnCaller` on every delivered event and returns `(finalAcc, stopReason)`.
- On `HandlerError(msg)`, returns the last committed accumulator state `s` alongside `HandlerError(msg)` so partial output is never silently lost.
- Direct-stream packages (`sunholo/ollama_stream`, etc.) drop `! {SharedMem}` immediately.
- **VM parity note:** `selectEvents*` invokes user closures via `ctx.FnCaller` and is not registered in `bytecode.EffectBuiltinNames` (V5). M1 scopes `selectEventsFold` to the evaluator path matching `selectEventsWith` (documented explicitly; strict-bytecode callback bridge remains tracked by `stream-event-loop-strict-bytecode.md`).

### Layer 3 — Host-Keyed, Metered `! {AI}` Transport Seam (`std/ai/transport`)

New stdlib module `std/ai/transport.ail` importing `std/ai (AIError)` and `std/result (Result, Ok, Err)`:

```ailang
-- Verified with `ailang check` (v1.6.3) in Verification Log V8 + V9.
module std/ai/transport

import std/result (Result, Ok, Err)
import std/ai (AIError)

export type AIHttpHeader = { name: string, value: string }
export type AIHttpReply = { status: int, headers: [AIHttpHeader], body: string }
export type SseFrame = SseEvent({ event_type: string, data: string }) | SseLine(string)
export type FoldStep[s] = Continue(s) | Stop(s)

export type AIUsageSummary = {
  model: string,
  input_tokens: int,
  output_tokens: int,
  reasoning_tokens: int,
  cache_read_input_tokens: int,
  cache_creation_input_tokens: int,
  finish_reason: string
}

-- Single-shot JSON HTTP POST against a host-configured route.
export func postJson(
  route: string,
  path: string,
  bodyJson: string,
  headers: [AIHttpHeader]
) -> Result[AIHttpReply, AIError] ! {AI} =
  _ai_transport_post_json(route, path, bodyJson, headers)

-- Streaming SSE or NDJSON HTTP POST folding frames with pure/effectful callback.
export func postSseFold[s, e](
  route: string,
  path: string,
  bodyJson: string,
  headers: [AIHttpHeader],
  init: s,
  onFrame: (s, SseFrame) -> Result[FoldStep[s], AIError] ! {e}
) -> Result[s, AIError] ! {AI, e} =
  _ai_transport_post_sse_fold(route, path, bodyJson, headers, init, onFrame)

-- Report normalized token/model metadata from a pure codec for the enclosing OTLP span.
export func reportUsage(usage: AIUsageSummary) -> () ! {AI} =
  _ai_transport_report_usage(usage)
```

**Host guarantees enforced in Go (never bypassable by guest `.ail` code):**

1. **Route & credential resolution:** `route` is `""` (primary `--ai` handler), a configured `--ai-route` provider name (`openai`, `anthropic`, `openrouter`, `gemini`, `ollama`), or a registered `[[ai_provider]]` name. Unknown routes fail loudly with `Err(AIError{code: "ProviderNotFound", retryable: false})`. The Go host injects `Authorization`, `x-api-key`, `x-goog-api-key`, or Vertex ADC headers in-host; secret bytes never enter `.ail` memory.
2. **Origin & path confinement:** Guest supplies only a relative `path` (e.g. `"/responses"`, `"/messages"`, `"/chat/completions"`, `"/api/chat"`). The host rejects:
   - non-`/` prefixes, `//` protocol-relative URLs, scheme prefixes (`http:`, `https:`), `..` segments, backslashes, or CR/LF characters;
   - paths outside the route's declared allowed path list (when configured via `[[ai_provider]]` or `--ai-host`);
   - HTTP redirects to a different origin (reuses `internal/effects/net_redirect_containment_test.go` invariant).
3. **Header hygiene:** Host strips/rejects guest-supplied auth and framing headers (`authorization`, `proxy-authorization`, `x-api-key`, `x-goog-api-key`, `cookie`, `host`, `content-length`, `transfer-encoding`). Only explicit protocol headers (e.g. `anthropic-version`, `anthropic-beta`, `openai-beta`, `accept`, `http-referer`, `x-title`) pass through.
4. **Effect budget charging:** Both `postJson` and `postSseFold` call `ctx.RequireCapWithBudget("AI", "")` exactly once per HTTP request (matching `internal/builtins/ai_step.go:159` and `ai_step_usage.go:88`), enforcing `@limit` budgets uniformly. `reportUsage` charges 0 units and attaches normalized usage attributes (`ai.model`, `ai.tokens_in`, `ai.tokens_out`, `ai.reasoning_tokens`, `ai.cache_read_input_tokens`, `ai.cache_creation_input_tokens`, `ai.finish_reason`) to the active call span.
5. **Deterministic replay (`--ai-stub-fixtures`):** Extends `internal/effects/ai_stub_fixtures.go` with `fixtureKindHttp = "http"` and `fixtureKindSse = "sse"`, keyed by `sha256` of canonical `{route, path, bodyJson}`. Missing fixture fails loudly — never falls back to a synthetic reply.
6. **`--ai-host` forwarding (World episodes):** Adds optional `HostAITransportHandler` mirroring `AIHandlerWithStreamOptions` (`internal/effects/ai.go:118-122`), forwarding `op: "post_json"` / `op: "post_sse"` (NDJSON frames terminated by final result line) over the Unix domain socket so World owns all credentials, network egress, policy checks, and recording while AILANG retains `! {AI}` and `@limit` accounting.
7. **SSE vs NDJSON framing:** `postSseFold` emits `SseEvent({event_type, data})` when response `Content-Type` matches `text/event-stream*`, and `SseLine(line)` otherwise (reusing `internal/effects/stream_http_post.go` framing rules). HTTP non-2xx responses on `postJson` return `Ok(AIHttpReply{status, headers, body})` so pure codecs decode structured vendor error envelopes without losing details; `postSseFold` returns `Err(AIError)` on pre-stream HTTP errors using `ai.ClassifyHTTPError` with the body preserved in `message`.

### Layer 4 — `std/ai` Compatibility & Gradual Migration

1. **Zero breaks to existing `std/ai` API:** `call*`, `step*`, `stepWithOptions`, `stepWithUsage`, `stepWithStreamOptions*`, `runTools`, `callImage*`, `callSpeech*`, and `embed*` keep identical signatures.
2. **GPT-6 Luna / Responses tool-step fix (`#2996`):**
   - Fix `detectAPIType` (`pkg/ai/openai/client.go:179`) to reuse `gptGenerationRe` (`gen >= 5`), matching `usesMaxCompletionTokens` (`client.go:227-235`).
   - Route OpenAI `Step` / `StreamStep` for Responses-API models (`gpt-5*`, `gpt-6*`, `o1*`, `o3*`, `codex`) through the `/v1/responses` codec (shared with `sunholo/openai_responses` wire fixtures so Go and AILANG agree byte-for-byte), carrying `reasoning` items (`include: ["reasoning.encrypted_content"]`, `store: false`) across tool turns and subtracting `reasoning_tokens` from `OutputTokens` in `pkg/ai/chatgpt/client.go:297` to restore the `pkg/ai/provider.go:410-413` disjointness contract.
3. **Declarative package-backed `[[ai_provider]]` routing:**
   - Extend `internal/pkg/ai_provider.go` (schema v2) so packages can declare:
     ```toml
     [[ai_provider]]
     schema_version = 2
     name = "openai-responses"
     endpoint = "https://api.openai.com/v1"
     allowed_paths = ["/responses"]
     request_shape = "package"
     codec_package = "sunholo/openai_responses"
     codec_module = "sunholo/openai_responses/adapter"
     auth = { type = "bearer", env_var = "OPENAI_API_KEY" }
     ```
   - `pkg/ai/configdriven` executes the declared pure codec module via the runtime (with `! {AI}` restricted solely to `std/ai/transport` on the owning route), shrinking Go `pkg/ai/*` over time toward thin credential + HTTP/SSE adapters.

---

## Phased Milestones (`v1.7.0`)

### M1 — `std/stream` Pure-Accumulator Fold (shipped in `v1.7.0`, #3009)
- [x] Add `selectEventsFold` to `std/stream.ail`, `internal/builtins/stream_mux.go`, `internal/effects/stream_mux.go`, and bytecode VM (`__stream_select_events_fold`, full evaluator + VM parity).
- [x] Add unit & integration tests: pure accumulator, effectful `! {IO}` callback propagation, early stop (`HandlerStopped`), `IdleTimedOut`, and `HandlerError` returning last committed accumulator (`internal/effects/stream_mux_fold_test.go`, `internal/runner/m12_transport_engines_test.go`).
- [ ] Update `sunholo/openai_responses`, `sunholo/anthropic_messages`, and `sunholo/ollama_stream` (external repo) to verify `SharedMem` is no longer needed on direct-stream paths.

### M2 — Host-Keyed, Metered `! {AI}` Transport Seam (shipped in `v1.7.0`, #3009)
- [x] Create `std/ai/transport.ail` (`AIHttpHeader`, `AIHttpReply`, `SseFrame`, `FoldStep`, `AIUsageSummary`, `postJson`, `postSseFold`, `reportUsage`).
- [x] Implement `AITransportHandler` / `HostAITransportHandler` interface in `internal/effects/ai_transport.go`, `internal/effects/ai_host.go`, and builtins in `internal/builtins/ai_transport.go` (plus bytecode VM parity and `SkipBudget` for `reportUsage`).
- [x] Enforce relative-path confinement, header allowlist/denylist, redirect same-origin check, 1-unit `RequireCapWithBudget("AI", "")` charging, and OTLP span enrichment via `reportUsage`.
- [x] Add `fixtureKindHttp` and `fixtureKindSse` deterministic replay to `internal/effects/ai_stub_fixtures.go`.
- [x] Tests covering SSRF/path-traversal rejection, auth-header overwrite/stripping, budget exhaustion (`@limit`), fixture replay hit/miss (fail-loud), and effect-row propagation (`! {AI}` pure vs `! {AI, IO}` callback).

### M3 — `sunholo/openai_chat` & Transport-Backed Provider Packages (external repo, remaining)
- [ ] Author `sunholo/openai_chat` (`wire.ail` + `client.ail`) covering OpenAI Chat Completions, OpenRouter (`provider` routing + `reasoning`), DeepSeek (`reasoning_content`, `reasoning_effort`), and Ollama `/v1` (`reasoning`, Hermes `<tool_call>` recovery).
- [ ] Upgrade `sunholo/openai_responses`, `sunholo/anthropic_messages`, and `sunholo/ollama_stream` to accept `! {AI}` (`std/ai/transport`) with zero `Env`, `Stream`, or `SharedMem` caps in confined World episodes.
- [ ] Add golden wire-equivalence fixtures verified against both AILANG `wire.ail` and Go `pkg/ai/*` parsers (including encrypted reasoning items and disjoint `output_tokens` / `reasoning_tokens`).

### M4 — GPT-6 Responses Tool Steps & Package-Backed `[[ai_provider]]` (core shipped in `v1.7.0`, #3011)
- [x] Fix `detectAPIType` (`pkg/ai/openai/client.go:179`) to parse `gptGenerationRe` (`gen >= 5`).
- [x] Add `/v1/responses` `Step` / `StreamStep` support in `pkg/ai/openai/` with reasoning-item carry-over (`include: ["reasoning.encrypted_content"]`, `store: false`), pin Ollama `/v1` to `APIChatCompletions`, and fix `pkg/ai/chatgpt/client.go:297` disjoint `OutputTokens` accounting.
- [x] Extend `internal/pkg/ai_provider.go` (schema v2: `AIProviderSchemaV2 = 2`, `request_shape = "package"`, `allowed_paths`, `codec_package`, `codec_module`) and `pkg/ai/configdriven/transport.go` (`TransportTarget` propagating `allowed_paths` + `AuthHeaders`, failing explicitly when `request_shape = "package"` lacks a runtime codec adapter).
- [x] Update `docs/docs/guides/custom-ai-providers.md` with Schema v2 documentation.
- [ ] Wire runtime codec execution for `request_shape = "package"` in `pkg/ai/configdriven/` and run live cross-harness smoke once M3 packages ship.

---

## Files to Modify/Create

**New files:**
- `std/ai/transport.ail` (~90 LOC) — public transport types and wrappers (`postJson`, `postSseFold`, `reportUsage`).
- `internal/effects/ai_transport.go` (~320 LOC) — route resolution, path/header confinement, HTTP/SSE fold loop, OTLP span enrichment, `AITransportHandler`.
- `internal/builtins/ai_transport.go` (~180 LOC) — builtin registration + `RequireCapWithBudget("AI", "")` charging + type builders.
- `internal/effects/ai_transport_test.go` (~350 LOC) — confinement, header hygiene, budget, replay, SSE/NDJSON fold tests.
- *(External repo `sunholo-data/ailang-packages`)*: `packages/openai-chat/` (`wire.ail`, `client.ail`, tests) + transport adapters for `openai-responses`, `anthropic-messages`, `ollama-stream`.

**Modified files:**
- `std/stream.ail` (+20 LOC) — export `selectEventsFold`.
- `internal/builtins/stream_mux.go` (+55 LOC) — register `_stream_select_events_fold`.
- `internal/effects/stream_mux.go` (+80/-25 LOC) — extract shared fold-capable loop behind `selectEventsLoop`.
- `internal/effects/ai_stub_fixtures.go` (+110 LOC) — `fixtureKindHttp` and `fixtureKindSse` replay entries.
- `internal/effects/ai_host.go` (+140 LOC) — `op: "post_json"` / `"post_sse"` forwarding on `HostAIHandler`.
- `pkg/ai/openai/client.go` (+10/-6 LOC) — generation-parsed `detectAPIType` (`gptGenerationRe`).
- `pkg/ai/openai/responses.go` + `pkg/ai/openai/step.go` + `pkg/ai/openai/streamstep.go` (+250 LOC) — Responses tool-step dispatch + reasoning-item carry-over.
- `pkg/ai/chatgpt/client.go` (+15/-5 LOC) — subtract `ReasoningTokens` from `OutputTokens` to honor `pkg/ai/provider.go:410-413`.
- `internal/pkg/ai_provider.go` (+60 LOC) — schema v2 `request_shape = "package"` + `allowed_paths` + `codec_package`/`codec_module`.
- `pkg/ai/configdriven/` (+160 LOC) — package-backed adapter dispatch.

---

## Conflict Surface

Touches `internal/effects/`, `internal/builtins/`, `internal/iface/` (verification only — existing `hasRowVarEffects` rule handles `! {Stream, e}` and `! {AI, e}`), `internal/pkg/`, `pkg/ai/configdriven/`, `pkg/ai/openai/`, `pkg/ai/chatgpt/`, and `cmd/ailang/`. Does **not** touch `internal/lexer/`, `internal/parser/`, `internal/ast/`, `internal/types/`, or VM opcodes.

### Positions extended
1. New stdlib module `std/ai/transport` (`AIHttpHeader`, `AIHttpReply`, `SseFrame`, `FoldStep`, `AIUsageSummary`, `postJson`, `postSseFold`, `reportUsage`).
2. New export `selectEventsFold` in `std/stream.ail` beside `selectEventsWith`.
3. New fixture kinds `"http"` and `"sse"` in `internal/effects/ai_stub_fixtures.go` (existing version 1 JSON loader ignores no unknown kinds — must validate cleanly).
4. New `[[ai_provider]]` schema v2 fields (`allowed_paths`, `codec_package`, `codec_module`, `request_shape = "package"`).
5. `pkg/ai/openai/client.go` `detectAPIType` now routes `gpt-6*` (and future `gpt-N*`, `N >= 5`) to `APIResponses`.

### What else lives here & disambiguation
| Position | Existing valid form | Disambiguation |
|---|---|---|
| `std/ai/*` module namespace | `std/ai`, `std/ai/streaming` | Distinct module `std/ai/transport`; zero name overlap with `std/ai` (`StreamChunk`, `AIStreamEvent`) or `std/ai/streaming` (`TokenDelta`) |
| `std/stream` exports | `selectEvents`, `selectEventsWith` | New name `selectEventsFold`; existing functions keep exact signatures and semantics |
| `internal/effects` AI ops | `call*`, `step*`, `callImage*`, `callSpeech*`, `embed*` | New ops registered under `_ai_transport_*`; zero collision (verified V6) |
| `[[ai_provider]]` `schema_version` | `schema_version = 1` (`openai_chat`, `anthropic_messages`, `simple_completion`, `custom`) | `schema_version = 1` validation unchanged; `request_shape = "package"` requires `schema_version = 2` |
| `pkg/ai/openai/client.go` `detectAPIType` | `gpt-5*`, `codex`, `o1*`, `o3*` → `APIResponses`; others → `APIChatCompletions` | Uses existing `gptGenerationRe` (`gen >= 5`), leaving `gpt-4*` / `gpt-3.5*` on Chat Completions |

### Programs & tests that MUST still work (regression fixtures)
1. `internal/effects/stream_mux_test.go` and `internal/effects/stream_mux_closed_source_test.go` — `selectEvents` / `selectEventsWith` semantics unchanged.
2. `internal/builtins/ai_stream_effect_rows_test.go` — `! {AI, e}` row-polymorphism behavior unchanged.
3. `internal/effects/ai_stub_fixtures_test.go` — existing `text`/`image`/`speech`/`media` v1 fixtures unchanged.
4. `internal/effects/ai_host_test.go` — existing `--ai-host` v1 NDJSON ops unchanged.
5. `pkg/ai/openai/step_test.go` and `pkg/ai/openai/cache_usage_test.go` — legacy Chat Completions wire shape byte-identical when no reasoning control or Responses model is selected.

### What deliberately changes
- `pkg/ai/openai`: `gpt-6*` (and future `gpt-N*`, `N >= 5`) route to `/v1/responses` in `Generate`, `Step`, and `StreamStep` instead of `/chat/completions`.
- `pkg/ai/chatgpt`: `out.OutputTokens` excludes `ReasonTokens` (fixes double-billing relative to `pkg/ai/provider.go:410-413`).
- `[[ai_provider]]`: `AIProviderSchemaMax` bumps from `1` to `2` while keeping `schema_version = 1` valid.

---

## Testing Strategy

- **Pure codec tests (`ailang test`):** Zero-cap unit tests for `wire.ail` request encoding, SSE/NDJSON chunk assembly, refusal envelopes, reasoning-item carry-over, and Z3 contract checks (`ailang ai-check`).
- **Transport confinement & hygiene tests (Go):** Reject absolute URLs, `//host`, `..`, query smuggling, cross-origin redirects; verify `Authorization`/`x-api-key`/`Host` are overwritten/stripped; verify `@limit` charges 1 unit per call (and 0 for `reportUsage`).
- **Replay tests:** Record and replay `http` and `sse` fixtures under `--ai-stub --ai-stub-fixtures`; assert missing fixture fails loudly.
- **Effect-row tests:** Positive control (pure callback → `! {AI}`, `! {IO}` callback → `! {AI, IO}`) and negative control (`! {IO}` callback in `! {AI}` signature fails effect checking — mirrors V9).
- **End-to-end provider parity:** Golden request/response fixtures compared across `sunholo/openai_responses` and `pkg/ai/openai` (including `gpt-6-luna` tool turns with reasoning items), `sunholo/anthropic_messages`, and `sunholo/openai_chat`.

---

## Non-Goals

- Removing or breaking existing Go `pkg/ai/*` providers during `v1.7.0` (migration is gradual and opt-in after parity is proven).
- Replacing `M-AI-REASONING-EFFORT-OPT-IN` (`v1.6.4`) — that small operator opt-in ships first to unblock DeepSeek Flash / Helium before ~Dec 29.
- Allowing guest `.ail` code to read API keys or connect to arbitrary URLs via `! {AI}` (explicitly forbidden by design).
- Implementing WASM/Go plugin loading or dynamic native code execution for providers.
- Re-solving `reasoning_tokens` on `StepResultWithUsage` / `AIStreamEvent` (already shipped in `std/ai.ail:270-335` per `M-AI-PROVIDER-SURFACE-V1-2`).

---

## Risks & Mitigations

| Risk | Impact | Mitigation |
|------|--------|-----------|
| Path or header bypass turns `! {AI}` into an ambient HTTP proxy | High | Strict allowlist on relative path + header denylist/overwrite + same-origin redirect check + dedicated negative-control tests |
| Guest codec omits `reportUsage`, creating blind OTLP token metrics | Medium | Emit span warning attribute `ai.usage_reported=false` and surface in `--ai-host`/observatory; enforce in `[[ai_provider]]` adapter contract |
| `selectEventsFold` / `postSseFold` falls back from strict bytecode VM due to `ctx.FnCaller` callbacks | Medium | Document evaluator-path scope explicitly in M1/M2; track VM callback bridge separately in `stream-event-loop-strict-bytecode.md` |
| Go `pkg/ai/chatgpt` `OutputTokens` fix surprises callers that relied on merged totals | Medium | Highlight in release notes; verify `pkg/ai/provider.go:410-413` contract and `pkg/ai/chatgpt/client_test.go` |
| Double-serialization overhead on large SSE streams | Low | Pass raw SSE `data` strings without Go JSON round-tripping; only codecs decode fields they need |

---

## Axiom Compliance

**Canonical reference:** [Design Axioms](/docs/references/axioms)

| Axiom | Score | Justification |
|-------|-------|---------------|
| A1: Determinism | +1 | Pure `wire.ail` codecs (`! {}`) + canonical `sha256` HTTP/SSE replay fixtures |
| A2: Replayability | +1 | `--ai-stub-fixtures` gains raw `http`/`sse` replay; `--ai-host` records/replays exact wire frames |
| A3: Effect Legibility | +1 | Pure codecs declare `! {}`; transport declares `! {AI, e}`; `SharedMem` eliminated from streaming clients |
| A4: Explicit Authority | +2 | Guest code never holds API keys, `Env`, or arbitrary `Stream` egress; host enforces route origin and header confinement |
| A5: Bounded Verification | +1 | Z3 `requires`/`ensures` contracts verify pure provider codecs directly (disjoint token math, valid relative paths) |
| A6: Safe Concurrency | 0 | Single-threaded per-evaluation `EffContext` / `AIContext` contract unchanged |
| A7: Machines First | +2 | Vendor API changes ship as versioned AILANG packages without waiting for Go core releases |
| A8: Minimal Syntax | 0 | Zero grammar/syntax changes; pure stdlib + effect-op additions |
| A9: Cost Visibility | +1 | Restores 1-unit `@limit` budget charging + OTLP token reporting for package-backed providers; fixes `chatgpt` `OutputTokens` double-count |
| A10: Composability | +2 | Normalized `wire.ail` packages swap cleanly across providers and compose with `selectEventsFold` |
| A11: Structured Failure | +1 | Typed `Result[..., AIError]` on transport and `HandlerError` preserving last accumulator state on folds |
| A12: System Boundary | +2 | Explicitly formalizes the AILANG codec ↔ Go credential/network/telemetry boundary |

**Net Score: +14** ✅ Proceed to design review / quorum.

### Hard Violation Check

- [x] A1 (Determinism): pure codecs + deterministic `http`/`sse` fixture replay
- [x] A3 (Effects): `! {}` codecs, `! {Stream, e}` fold, `! {AI, e}` transport; verified negative control V9
- [x] A4 (Authority): strict relative-path confinement and host-owned secrets; zero ambient egress
- [x] A7 (Machines First): decouples provider evolution from Go binary releases

---

## Related Documents & Duplicate/Coverage Gate

Checked all `design_docs/planned/` (`*stream*`, `*provider*`, `ailang-core-triage/*`) and `design_docs/implemented/*provider*`:

- **[M-AI-PROVIDER-CONFIG](../../implemented/v0_15_0/m-ai-provider-config.md)** (shipped `v0.15.0`) — introduced `[[ai_provider]]` schema v1 for Go-side declarative shapes (`openai_chat`, `anthropic_messages`, `simple_completion`). **Distinction:** cannot express arbitrary protocols like `/v1/responses` (`custom` is unimplemented in `pkg/ai/configdriven/shapes.go`); this doc adds schema v2 package-backed adapters over `! {AI}` transport.
- **[M-AI-PROVIDER-SURFACE-V1-2](../v1_2_0/m-ai-provider-surface-v1-2.md)** (status header still `Planned`, core API already shipped in `std/ai.ail:270-335` and `internal/effects/ai_routes.go`) — delivered `StepResultWithUsage`, `AIStreamEvent`, `stepWithUsage`, `stepWithStreamOptions*`, and `--ai-route`. **Distinction:** this doc reuses `--ai-route` and does not re-implement `reasoning_tokens` on `std/ai`.
- **[std-ai-tool-steps-openai-responses-api.md](../ailang-core-triage/std-ai-tool-steps-openai-responses-api.md)** & **[openai-step-tools-gpt6-luna-chat-conflict.md](../ailang-core-triage/openai-step-tools-gpt6-luna-chat-conflict.md)** (`#2996`) — **subsumed** by M3/M4 here (GPT-6 Luna `/v1/responses` tool steps + encrypted reasoning carry-over + `chatgpt` disjoint `OutputTokens`).
- **[ai-reasoning-effort-unverified-model-opt-in.md](../ailang-core-triage/ai-reasoning-effort-unverified-model-opt-in.md)** (`#3003`) — **companion immediate fix** (`v1.6.4` `M-AI-REASONING-EFFORT-OPT-IN`, pre-Dec-29 operator opt-in); not blocked by this `v1.7.0` doc.
- **[stream-select-events-fold-stateful-handler.md](../ailang-core-triage/stream-select-events-fold-stateful-handler.md)** — **subsumed** by M1 (`selectEventsFold`).
- **[M-STD-STREAM-PROCESS-LIFECYCLE](../v1_1_0/m-std-stream-process-lifecycle.md)** (`v1.1.0`) — delivered `selectEventsWith` / `SelectStopReason` / `SelectOptions` which M1 reuses.
- **[M-AI-REASONING-EFFORT-LEVELS](../v1_1_0/m-ai-reasoning-effort-levels.md)** (`v1.1.0`) — established `stepWithOptions` and the live-verified capability table referenced here.

---

## Verification Log

All checks run against `/tmp/ailang-wt-pkg-ai` (branch `work/pkg-ai` from `origin/dev` at `d6f4bf7b1`, `std/VERSION = v1.6.3`) using installed `/Users/voightkampff/go/bin/ailang` (`v1.6.3`, commit `4c31782`).

| # | Claim | Method | Result |
|---|---|---|---|
| V1 | `Client.Step` posts unconditionally to `c.baseURL + "/chat/completions"` | `nl -ba pkg/ai/openai/step.go \| sed -n '88,92p;130,143p'` | **Confirmed** — line 88 (`Step`), line 133 (`URL: c.baseURL + "/chat/completions"`), line 141 (`logAIWire`) |
| V2 | `detectAPIType` misses `gpt-6*` while `usesMaxCompletionTokens` parses `gptGenerationRe` (`gen >= 5`) | `nl -ba pkg/ai/openai/client.go \| sed -n '178,198p;215,235p'` | **Confirmed** — line 189 checks `HasPrefix(lower, "gpt-5")`; lines 217/227-235 parse `^gpt-(\d+)` |
| V3 | `pkg/ai/reasoning_capability.go` holds exactly one entry (`openrouter` → `z-ai/glm-5.3-flash` → `{high}`) | `nl -ba pkg/ai/reasoning_capability.go \| sed -n '25,65p'` | **Confirmed** — lines 35-37; `checkCapability` at lines 49-65 |
| V4 | `[[ai_provider]]` schema v1 has no `openai_responses` shape and `configdriven/shapes.go` rejects `custom` | `git grep -n 'request_shape\|AIProviderSchemaV1' internal/pkg/ai_provider.go` + read `pkg/ai/configdriven/shapes.go:1-120` | **Confirmed** — `AIProviderSchemaV1 = 1` (line 20); valid shapes `openai_chat`, `anthropic_messages`, `simple_completion`, `custom` (line 52); `shapes.go` returns error on `custom` |
| V5 | `selectEvents*` is stateless (`StreamEvent -> bool ! {e}`) and not registered in `bytecode.EffectBuiltinNames` | Read `std/stream.ail:156,162` + `git grep -n 'selectEvents\|EffectBuiltinNames' internal/vm/ internal/builtins/stream_mux.go` | **Confirmed** — stateless signatures confirmed; zero `selectEvents` hits in `internal/vm/` |
| V6 | Proposed names `postJson`, `postSseFold`, `selectEventsFold`, `AIHttpReply`, `SseFrame` are unallocated | `git grep -n 'postJson\|postSseFold\|selectEventsFold\|AIHttpReply\|SseFrame' std/ internal/ pkg/ cmd/` | **Confirmed** — `NO_HITS` |
| V7 | `pkg/ai/chatgpt/client.go` carries no `encrypted_content`/`include` and assigns merged `u.OutputTokens` despite `provider.go:410-413` disjoint contract | `git grep -n 'encrypted_content\|include' pkg/ai/chatgpt/` + read `pkg/ai/chatgpt/client.go:145-195,280-320` + `sed -n '400,425p' pkg/ai/provider.go` | **Confirmed** — `NO_ENCRYPTED_CONTENT_HITS`; line 297 `out.OutputTokens = u.OutputTokens` |
| V8 | All proposed AILANG signatures (`selectEventsFold`, `postJson`, `postSseFold`, `reportUsage`, `AIHttpHeader`, `AIHttpReply`, `SseFrame`, `FoldStep`, `AIUsageSummary`) + pure and `! {IO}` callers compile cleanly | `cd /tmp/ailang-wt-pkg-ai && ailang check $tmpdir/verify_sigs.ail` (temp dir deleted) | **Confirmed** — `✓ No errors found!` (exit 0; note: caught and fixed lambda syntax + `++` vs string interpolation during authoring) |
| V9 | Negative control: `! {IO}` callback passed to `postSseFoldStub` inside `! {AI}` caller is rejected by effect checker | `cd /tmp/ailang-wt-pkg-ai && ailang check $tmpdir/neg_ctrl.ail` (temp dir deleted) | **Confirmed** — exit 1 (`NEG_RC=1`), `Missing effects: IO` |
| V10 | Pure wire-codec contract snippet (`requires`/`ensures` on `normalizeOutputTokens`) compiles cleanly | `cd /tmp/ailang-wt-pkg-ai && ailang check $tmpdir/contract_ctrl.ail` (temp dir deleted) | **Confirmed** — `✓ No errors found!` (exit 0) |
| V11 | `stepWithUsage`, `stepWithStreamOptions`, `stepWithStreamOptionsRecorded` already exist in `std/ai.ail` (`v1.6.3`) and charge `RequireCapWithBudget("AI", "")` | `git grep -n 'stepWithStreamOptions\|stepWithUsage' std/ai.ail internal/effects/ internal/builtins/` + `git grep -n 'RequireCapWithBudget' internal/builtins/ai_step*.go` | **Confirmed** — `std/ai.ail:307,317,327`; `ai_step_usage.go:88,144,202` |
| V12 | External `sunholo-data/ailang-packages` package facts (`openai_responses`, `anthropic_messages`, `ollama_stream`) | Attempted `ls /Users/voightkampff/dev/sunholo-data/ailang-packages/packages/` | **External/Uninspected in sandbox** (`Operation not permitted`) — cited strictly as task-brief facts; re-verify directly during M3 sprint planning |
