# Per-request HTTP timeout (std/net) and SSE response head (std/stream)

**Status**: Planned
**Target**: v1.1.0
**Priority**: P1 (High)
**Estimated**: 3 days (1.5d implementation + 1d tests/goldens + 0.5d docs/examples)
**Dependencies**: None
**Change class**: Additive std surface (`std/net.ail`, `std/stream.ail`, `internal/builtins/`, `internal/effects/`). No parser, type-system, or effect-row changes.

**Issues**: [#2650](https://github.com/sunholo-data/ailang/issues/2650) — [ple-pilot] std/net httpRequest has no per-request timeout · [#2651](https://github.com/sunholo-data/ailang/issues/2651) — [ple-pilot] std/stream ssePost exposes no HTTP status or response headers
**Reporter**: ple-pilot via ailang messages (PLE long-horizon pilot / sunholo/mcp_client, ailang-packages PR #222)

## Rulings (decided — design within, not around)

Both issues were ruled by Mark Edmondson (attended, 2026-12-15; recorded on each issue):

| Issue | Ruling |
|---|---|
| #2650 | A **NEW std/net function** with a per-request timeout **capped at the process-wide `--net-timeout`**. `httpRequest`'s signature is frozen under 1.x; **adding** is allowed. |
| #2651 | A **NEW std/stream accessor** (for example `sseResponse(conn)`) returning the **HTTP status and headers**. `StreamEvent`/`StreamStatus` are frozen 1.x types and must not change. |

Both are **additive std surface**: the implementation plan runs `make verify-stdlib` (goes red until the new exports are frozen) and `make freeze-stdlib` (re-freezes the goldens), per the coordinator directive.

Two places this design goes one step beyond the literal ruling text; both are flagged as human-approved decisions (D2, D3) rather than smuggled in:

- **D2** — the ruling names "a NEW std/net function" (singular); the issue text explicitly names `httpRequestBytes` as having the same gap, so we propose a string-body and a bytes-body twin sharing one mechanism.
- **D3** — the ruled accessor cannot observe a **failed** HTTP response (no `StreamConn` exists when `ssePost` returns `Err`), so the issue's "a 401 must be distinguishable from a stream error" requirement needs one additional additive function (`httpStreamPost`, an opt-in ungated POST stream). Without it, the accessor only serves the success path (`Mcp-Session-Id` on a 200).

## Problem Statement

### #2650 — one global `--net-timeout` bounds every HTTP call

A long-horizon harness mixes calls with very different expected durations in one process: a model step (minutes), a World workspace-exec (≤9s cap), a long-lane workspace-exec-collect (up to 30 min). `httpRequest(method, url, headers, body)` takes exactly four arguments — a fifth fails `TC_ARITY_001` (verified, Verification Log V1) — and the only bound is the process-wide `--net-timeout` (default 30s, `internal/effects/context.go:274`; flag at `cmd/ailang/net_flags.go:32`). One global value is either too short for the long calls or too long to detect a hung short call. `httpRequestBytes` has the same gap (verified, V2).

**Impact**: an MCP client in the PLE pilot cannot give a 9s budget to a workspace-exec call while also allowing a 30-minute model call in the same process. Today it must fork separate processes with different flags, or accept that a hung short call burns the full global timeout.

### #2651 — `ssePost` response status and headers are unreachable

`ssePost(url, body, config)` returns `Result[StreamConn, StreamErrorKind]`; neither the HTTP status nor the response headers are reachable (verified: no accessor exists in `std/stream.ail`, V6). Two MCP Streamable-HTTP consequences:

1. The server issues `Mcp-Session-Id` as a **response header** on initialize — the client cannot read it from a stream connection.
2. `ssePost` rejects any non-200 response (`Err(ConnectionFailed("SSE POST HTTP error: 401 Unauthorized"))`, `internal/effects/stream_sse.go:340-351`) and any non-`text/event-stream` content type — so a 401 is only distinguishable by string-matching the error text, and a `200 + application/json` single-response body cannot be consumed as a stream at all.

So `mcp_client` reads SSE-framed responses through the buffered `httpRequest` and parses the body once it completes. **Consequence: no live progress notifications while a long tool runs (a World long-lane exec, a model call) — the harness sees nothing until the call ends.**

## Goals

**Primary Goal:** an MCP-style client can (a) bound each HTTP call individually, and (b) open a POST stream and read the HTTP response head (status + headers) and the body — live — through `std/stream` alone.

**Success Metrics:**
- `httpRequestWith(..., {timeoutMs: 2000})` fails fast against a hung server even when `--net-timeout 30m`; `timeoutMs` above the process ceiling is clamped (test-proven — see Success Criteria).
- `sseResponse(conn)` returns `{status, headers}` for a live SSE/NDJSON connection; `Mcp-Session-Id` is readable in AILANG without leaving the stream API.
- `httpStreamPost` returns `Ok(conn)` for a 401/JSON response, with the status structured (not string-matched) and the body delivered as events.
- `httpRequest`, `httpRequestBytes`, `ssePost`, `sseConnect`, `ndjsonPost`, `StreamEvent`, `StreamStatus` — byte-for-byte unchanged signatures and behavior (goldens + `make verify-stdlib` prove it for the frozen ones; tests prove behavior).
- `make verify-stdlib` re-frozen and green; `make check-stable-surface` green (additions only).

## High-Impact Decisions

| Decision | Why High Impact | Chosen By | Deadline | Change Cost |
|----------|-----------------|-----------|----------|-------------|
| D1: per-request timeout is `min(timeoutMs, --net-timeout)` — clamp, don't error | This is the capability ceiling; erroring would make the flag the only usable value | human (ruled #2650: "capped") | design | low |
| D2: two new net functions (`httpRequestWith` + `httpRequestBytesWith`), one mechanism | Ruling says "a NEW std/net function" (singular); issue names the bytes twin too | human (design approval) | design | low |
| D3: add `httpStreamPost` (ungated POST stream) so 401/JSON responses are structured, not string-matched | Goes beyond the literal "accessor" ruling; without it half of #2651's stated need is unmet | human (design approval) | design | med |
| D4: opts/config records stay **closed** (no row tail) like every existing builtin | Open-record builtin params would need a `internal/types` builder change (V9); 1.x doctrine is add-don't-change | agent (within ruling) | design | low |
| D5: `sseResponse` charges no budget unit (mirror `status(conn)`, not `ssePost`) | Budget accounting is a compatibility contract | agent | design | low |
| D6: `httpStreamPost` response dispatch: SSE framing when `Content-Type: text/event-stream`, raw-line delivery otherwise | Chooses the read loop per response; deterministic on the response header | agent | design | low |

### Design Freeze

Before implementation begins, these must be resolved:

- [x] D1 — clamp semantics (ruled).
- [ ] D2 — bytes twin ships in the same release (recommended: yes).
- [ ] D3 — `httpStreamPost` ships in the same release (recommended: yes).
- [x] Frozen surfaces: `httpRequest`/`httpRequestBytes` signatures, `StreamEvent`, `StreamStatus` untouched (ruled).
- [x] New-function names: `httpRequestWith`, `httpRequestBytesWith`, `sseResponse`, `httpStreamPost`, `StreamResponse` (all unallocated, V10).

## Deferred Decisions

- Exact `LongDesc`/`Tags` metadata wording for the new builtins — agent may choose.
- Test file organization (one file per feature vs. extending `net_bytes_test.go`-style existing files) — agent may choose.
- Whether the runnable examples hit a live public endpoint or a `--net-allow-localhost` local server — agent may choose (both patterns have precedent, V11).
- Whether `sseConnect`/`ndjsonPost` also get `With`-style timeout variants — **deferred to need**; no consumer has asked (MCP Streamable-HTTP is POST-only for client requests).

## Solution Design

### Part A — `httpRequestWith` / `httpRequestBytesWith` (#2650)

**New std/net surface** (the 4-arg functions are untouched):

```ail
export func httpRequestWith(
  method: string,
  url: string,
  headers: List[{name: string, value: string}],
  body: string,
  opts: { timeoutMs: int }
) -> Result[HttpResponse, NetError] ! {Net}

export func httpRequestBytesWith(
  method: string,
  url: string,
  headers: List[{name: string, value: string}],
  body: bytes,
  opts: { timeoutMs: int }
) -> Result[HttpResponse, NetError] ! {Net}
```

**Semantics** (identical to `httpRequest` except where noted):

| Input | Behavior |
|---|---|
| `timeoutMs > 0` and `≤ --net-timeout` | per-request deadline of `timeoutMs` milliseconds |
| `timeoutMs > --net-timeout` | **clamped** to the process ceiling (ruled D1); documented in the `.ail` doc comment, not surfaced in the result |
| `timeoutMs ≤ 0` | `Err(Transport("httpRequestWith: timeoutMs must be a positive number of milliseconds, got <n>"))` — no silent fallback to the default |
| opts record missing `timeoutMs` / non-int | impossible at the type level (closed record, V9); runtime guard returns the same `Transport` error |
| deadline exceeded | `Err(Transport(...))` carrying the Go `Client.Timeout` message — exactly today's timeout error shape, no new `NetError` variant |

Everything else is byte-identical to the existing path: method whitelist, URL parse + allowlist + lexical authorization, per-hop redirect re-authorization and cross-origin header stripping, header validation, body size limit, `HttpResponse` record shape. This is achieved by construction: the new builtins call the **existing** `buildSecureRequest` + `executeAndBuildResponse` helpers and override `client.Timeout` with the resolved value (`internal/effects/net.go`).

**Timeout resolution helper** (one place, both twins):

```go
// resolveRequestTimeout returns the per-request deadline, clamped to the
// process-wide ceiling (--net-timeout / ctx.Net.Timeout).
func resolveRequestTimeout(ctx *EffContext, opts *eval.RecordValue) (time.Duration, eval.Value, bool)
```

Returns `(deadline, errResult, ok)`; `ok=false` means the caller must return `errResult` (a `Result.Err(Transport(...))`). Go's `http.Client.Timeout` already covers the whole exchange — connect, redirects, headers, and body read — so the per-request deadline has exactly the same semantics as the global one, just narrower.

**Why an opts record and not a 5th `int` arg:** the issue's suggested shape is an options record; a closed record self-documents at every call site (`{timeoutMs: 2000}`) and matches the module's existing config-record idiom (`std/stream`'s `{headers: [...]}`). It does **not** make future option fields possible (closed record, V9) — a future option is a new function under the 1.x doctrine, same as this one.

### Part B — `sseResponse` accessor + `httpStreamPost` (#2651)

**New std/stream surface** (`StreamEvent`/`StreamStatus` untouched — ruled):

```ail
-- The HTTP response head of a stream connection, as received at connect time.
export type StreamResponse = { status: int, headers: List[StreamHeader] }

-- Read the HTTP status and response headers of a live stream connection.
export func sseResponse(conn: StreamConn) -> Result[StreamResponse, StreamErrorKind] ! {Stream}

-- Streaming HTTP POST with no response gate: any status, any Content-Type.
-- SSE framing is used when the server answers text/event-stream; otherwise
-- each non-empty body line is delivered as one SSEData("message", line) event.
-- Choosing this function is the caller's explicit opt-in (ndjsonPost precedent).
export func httpStreamPost(url: string, body: string, config: { headers: [{ name: string, value: string }] }) -> Result[StreamConn, StreamErrorKind] ! {Stream}
```

**`sseResponse(conn)`** — the ruled accessor:

- Returns `Ok({status, headers})` for any **live** connection created by `sseConnect`, `ssePost`, `ndjsonPost`, or `httpStreamPost`. The data is already there: `StreamConnection.httpResp` (`internal/effects/stream.go:41`) retains the `*http.Response` for every HTTP-backed connection — the accessor is a read, no transport change (V5). Headers reuse the existing `makeHeadersList` conversion (order-preserving, multi-valued headers preserved — same shape as `HttpResponse.headers` in std/net, so MCP header scanning code is portable between the two).
- Returns `Err(ProtocolError("..."))` when the handle is unknown/released (`disconnect` removes the connection from the registry) or when the connection is a WebSocket (no `httpResp`). No new `StreamErrorKind` variant — the type is not in the frozen list but adding a constructor would break exhaustive matches; `ProtocolError` already means "the stream protocol/state doesn't support this".
- Charges **no budget unit** (D5): it mirrors `status(conn)`, a state read, not an effectful operation.

**`httpStreamPost(url, body, config)`** — the 401/JSON piece (D3, needs approval):

- Same request construction as `ssePost` (same URL validation, same destination authorizer, same `streamHTTPClient` connect-phase timeout, one `stream.http_stream_post` budget unit) **except**:
  - default `Accept: text/event-stream, application/json` (the MCP Streamable-HTTP client requirement; caller can override via `config.headers`),
  - **no status gate and no content-type gate** — any completed HTTP response becomes `Ok(conn)`.
- Response dispatch (D6) on the response `Content-Type`: `text/event-stream*` → existing `sseReadLoop` (SSE framing); anything else → existing `ndjsonReadLoop` (each non-empty line becomes one `SSEData("message", line)` event). Both loops already exist and are battle-tested; the new function only chooses between them.
- The caller then reads `sseResponse(conn)` for the structured status/headers. A 401 with a JSON body is now: `Ok(conn)` + `sseResponse` → `{status: 401, ...}` + one `SSEData` event with the error body — no string matching, no buffered fallback, no second request.

**Why not relax `ssePost` itself:** returning `Ok` for non-200/non-SSE responses would change the observable behavior of an existing function (its gate is load-bearing for every AI-streaming caller: `std/ai/streaming.ail` and the `--caps Stream` examples all assume `Ok` implies a live SSE stream). The 1.x doctrine this repo enforces with `make check-stable-surface` and `make verify-stdlib` is add-don't-change; the same reasoning produced `ndjsonPost` next to `ssePost` (opt-in framing choice) rather than a config flag on `ssePost`.

**Why not an optional config field on `ssePost`:** AILANG has no defaultable/optional record fields today (V8 — `m-record-defaultable-fields.md` is itself a planned v1.1.0 type-system design), and the config record's builtin type is closed (V9). Either way it would re-type an existing signature — exactly what the rulings freeze.

### MCP Streamable-HTTP client, after this design

```ail
-- One POST for every client request (MCP Streamable-HTTP). The response is
-- either an SSE stream or a single JSON object; both arrive as events.
match httpStreamPost(endpoint, body, {headers: [
  {name: "Authorization", value: "Bearer " ++ token},
  {name: "Mcp-Session-Id", value: sessionId}
]}) {
  Ok(conn) => match sseResponse(conn) {
    Ok(head) => {
      -- initialize: capture the session id the server issued
      -- 401: head.status is structured — engage OAuth, don't string-match
      onEvent(conn, \event. match event {
        SSEData(_, data) => { handleChunk(data); true },
        StreamError(err) => { handleError(err); false },
        Closed(_, _) => false,
        _ => true
      });
      runEventLoop(conn);   -- live progress notifications while the tool runs
      disconnect(conn)
    },
    Err(e) => println("no response head: ${show(e)}")
  },
  Err(e) => println("connect failed: ${show(e)}")
}
```

(Sketch verified against the v1.0.1 type checker with signature-mirroring stubs, V3 — including the nested `match`-in-`Ok` arm, the `\event. match event { ... }` handler lambda, and the `runEventLoop`/`disconnect` tail; the `Ok(...)`-extracting glue follows the existing `examples/runnable/ai_call_stream.ail` pattern.)

And the per-request budget from #2650:

```ail
-- short call: fail fast at 2s even though the process runs --net-timeout 30m
match httpRequestWith("POST", worldExecUrl, [], payload, {timeoutMs: 2000}) {
  Ok(resp) => ...,
  Err(Transport(msg)) => ...   -- hung call detected in 2s, not 30m
}
```

## Files to Modify/Create

**Modified — language surface:**
- `std/net.ail` (+~70 LOC) — `httpRequestWith`, `httpRequestBytesWith` wrappers + doc comments
- `std/stream.ail` (+~80 LOC) — `StreamResponse` type, `sseResponse`, `httpStreamPost` + doc comments

**Modified — runtime (all additive):**
- `internal/effects/net.go` (+~110 LOC) — `NetHTTPRequestWith`, `NetHTTPRequestBytesWith`, `resolveRequestTimeout`; `RegisterOp("Net", "httpRequestWith"|"httpRequestBytesWith", ...)` in `init()`
- `internal/effects/stream_sse.go` or new `internal/effects/stream_http_post.go` (+~120 LOC) — `StreamHTTPStreamPost` (+ `RegisterOp`); response-type dispatch to `sseReadLoop`/`ndjsonReadLoop`
- `internal/effects/stream.go` (+~45 LOC) — `StreamSSEResponse` accessor (+ `RegisterOp("Stream", "sse_response", ...)`); `StreamResponse()` snapshot method on `StreamConnection` guarded by the existing mutex
- `internal/builtins/net.go` (+~110 LOC) — 2 registrations + type builders (`makeHTTPRequestWithType`, `makeHTTPRequestBytesWithType` reusing `httpHeaderType`/`httpResponseType`)
- `internal/builtins/stream.go` (+~130 LOC) — 2 registrations + type builders (`makeStreamSSEResponseType`, `makeStreamHTTPStreamPostType` reusing `streamConfigType`)
- `internal/pipeline/testdata/builtin_types.golden` (+4 lines) — regenerate: `UPDATE_GOLDEN=1 go test ./internal/pipeline -run TestBuiltinTypes_GoldenSnapshot` (V12)
- `.stdlib-golden/net.{json,sha256}`, `.stdlib-golden/stream.{json,sha256}` — regenerate: `make freeze-stdlib` (V13)

**Modified — docs/examples/tests:**
- `docs/docs/reference/effects.md` (+2 rows per table) — Net and Stream function tables
- `docs/docs/guides/streaming.md` (+2 rows + short section) — function table and an MCP-shaped example (fenced AILANG blocks must pass `ailang check` or be tagged — `make check-doc-samples`)
- `changelogs/v0.32-current.md` — `[Unreleased]` entry
- `examples/runnable/http_timeout_request.ail` + `examples/runnable/stream_response_head.ail` (+ manifest entries) — graceful-`Err` pattern so they pass `make verify-examples` with or without network (V11)
- New test files `internal/effects/net_with_test.go`, `internal/effects/stream_sse_response_test.go` (~250 LOC total)

**Untouched (frozen/ruled):** `httpRequest`, `httpRequestBytes`, `sseConnect`, `ssePost`, `ndjsonPost` signatures and behavior; `StreamEvent`, `StreamStatus`, `StreamErrorKind`, `NetError`, `HttpResponse` types; `--net-timeout` flag surface; `internal/types/` (no builder change — D4).

## Examples

**Before (mcp_client today, from the issue):** every MCP call goes through buffered `httpRequest`; status/headers are visible but the harness sees **nothing until the call ends**; a 401 on a streaming call is only distinguishable by parsing `ConnectionFailed` text; per-call duration budgeting is impossible without forking processes.

**After:** the snippet in Solution Design — one `httpStreamPost` per client request, structured status via `sseResponse`, live events via `runEventLoop`, per-call deadlines via `httpRequestWith`/`httpRequestBytesWith`.

**Timeout clamp, end to end:**

```ail
-- process started with --net-timeout 30m (for the 30-minute model lane)
-- this call must NOT inherit it:
httpRequestWith("POST", "https://world.example/exec", [], job, {timeoutMs: 9000})
-- 20 minutes for the model lane — under the ceiling, used as-is:
httpRequestWith("POST", modelUrl, [], prompt, {timeoutMs: 1200000})
-- and 60 minutes requested would clamp to the 30m process ceiling.
```

## Success Criteria

- [ ] `httpRequestWith` bounds a hung request at `timeoutMs` with default `--net-timeout` (test: 300ms server, `timeoutMs: 100`, ceiling 10s → `Err(Transport)` fast)
- [ ] Clamp holds: ceiling 200ms, `timeoutMs: 10000` → request still fails against a 300ms server (test)
- [ ] `timeoutMs ≤ 0` → `Err(Transport(...))` with the got-value in the message (test)
- [ ] `httpRequestWith`/`httpRequestBytesWith` security parity: blocked host, blocked header, body-too-large all produce the same `NetError` variants as the 4-arg path (tests reuse the existing `net_bytes_test.go` fixtures pattern)
- [ ] `sseResponse` returns status + headers (incl. a multi-value header) for `ssePost`, `sseConnect`, `ndjsonPost`, `httpStreamPost` connections (tests)
- [ ] `sseResponse` on a WebSocket connection → `Err(ProtocolError)`; on a released handle → `Err(ProtocolError)` (tests)
- [ ] `httpStreamPost`: 200+SSE → SSE-framed events; 401+JSON → `Ok(conn)`, `sseResponse` status 401, one `SSEData` with the body; MCP default `Accept` header sent (tests)
- [ ] `make verify-stdlib` green after `make freeze-stdlib`; new exports appear in `.stdlib-golden/net.json` + `stream.json`
- [ ] `make check-stable-surface` green (additions only, no overrides.yaml entry needed — V14)
- [ ] `UPDATE_GOLDEN=1` builtin golden regenerated; `go test ./internal/pipeline/...` green
- [ ] All tests passing (`make test`); docs tables and guide updated (`make check-doc-samples` green); changelog entry present
- [ ] Frozen surfaces untouched: `git diff` shows no change to `httpRequest`/`httpRequestBytes`/`ssePost`/`sseConnect`/`ndjsonPost` signatures or to `StreamEvent`/`StreamStatus`

## Conflict Surface

This is a **builtin/stdlib-surface** change, not a parser/typechecker change; the surface is enumerated anyway because the skill asks for it on `internal/effects` touches.

**Positions touched:**
1. Builtin registry namespace (`_net_*`, `_stream_*` in `internal/builtins/{net,stream}.go` `init()`).
2. Effect-op registry namespace (`RegisterOp("Net", ...)`, `RegisterOp("Stream", ...)`).
3. Exported symbol namespace of `std/net` and `std/stream` (frozen-interface modules).

**What else lives there / disambiguation:**
- New builtin names `_net_httpRequestWith`, `_net_httpRequestBytesWith`, `_stream_sseResponse`, `_stream_httpStreamPost` — verified unallocated (V10); they follow the module prefix convention enforced by the builtin validator.
- New exported symbols `httpRequestWith`, `httpRequestBytesWith`, `sseResponse`, `httpStreamPost`, `StreamResponse` — verified absent from `std/` and docs (V10). `StreamResponse` does not collide with the existing `StreamStatus`/`StreamMessage`/`StreamConfig` family.
- Budget op names `stream.http_stream_post` (charged) — free-form strings today, no registry to collide with (V15); `sseResponse` charges nothing (D5).

**Programs that MUST still work (regression fixtures):**
- `std/ai/streaming.ail` — composes `std/stream` SSE primitives for every AI provider; must typecheck and run unchanged.
- `examples/runnable/ai_call_stream.ail` and `examples/runnable/ai_streaming.ail` — `ssePost` + event loop pattern.
- `examples/runnable/http_put_bytes.ail` — `httpRequestBytes` binary upload path.
- `examples/tests/test_net_security.ail` — the Net security fixtures (allowlist, blocked IP, header validation) run through the shared helpers the new twins call.
- `internal/effects/net_bytes_test.go` — pins the shared `buildSecureRequest` behavior the twins must not drift from.

**What deliberately changes:** nothing observable for existing programs. The only intentional additions are the five new exported symbols; no existing function, type, flag, error code, or budget charge changes.

## Testing Strategy

**Unit tests (`internal/effects/`):**
- Timeout: per-request bound honored; clamp to ceiling; `timeoutMs ≤ 0` rejected; both twins.
- `sseResponse`: live SSE/NDJSON conns (headers incl. multi-value), WS conn → `ProtocolError`, released handle → `ProtocolError`.
- `httpStreamPost`: 200+SSE (framed events in order, `Opened` first), 401+JSON (status via accessor, body as one `SSEData`), content-type dispatch, default `Accept` header observed by the test server.
- Security parity: the new net twins route through `buildSecureRequest` — one test each for `DisallowedHost` and `InvalidHeader` proves no drift.

**Integration/goldens:**
- Builtin golden regen + `TestBuiltinTypes_CriticalSignatures` still green (existing critical entries unchanged).
- `make verify-stdlib` after `make freeze-stdlib`; `ailang iface std/net` / `std/stream` show the new exports.
- REPL smoke: new functions callable under `--caps Net` / `--caps Stream`.

**Regression-surface tests:** the five fixtures above run in existing gates (`make verify-examples`, `make test`); no new fixtures needed beyond keeping them green.

**Manual:** run the two new runnable examples with and without network.

## Non-Goals

- **No timeout option on `sseConnect`/`ssePost`/`ndjsonPost`/`httpStreamPost`** — stream lifetimes are bounded by the event loop (`idleTimeout`, `maxDuration`), not a request deadline; no consumer has asked. Revisit if an MCP consumer needs a connect-phase budget.
- **No changes to `httpGet`/`httpPost`** — deprecated wrappers.
- **No open-record/optional-field opts** — that's `m-record-defaultable-fields.md`'s type-system lane (V8/V9).
- **No SSE auto-reconnect** — AILANG determinism axiom; `retry:` fields stay stored-but-inert.
- **No new `NetError`/`StreamErrorKind` constructors** — both would break exhaustive matches; `Transport`/`ProtocolError` cover the new cases.
- **No MCP client code in this repo** — the consumer lives in ailang-packages (`sunholo/mcp_client`); this design only ships the primitives.

## Timeline

**Day 1** (6h): Part A end to end (effects + builtins + std wrappers + timeout tests) — the ruled core of #2650.
**Day 2** (6h): Part B — `sseResponse` accessor + tests; `httpStreamPost` + tests (if D3 approved).
**Day 3** (6h): goldens (`UPDATE_GOLDEN`, `make freeze-stdlib`), docs (effects.md, streaming.md), examples + manifest, changelog, full `make test` + doc gates.

**Total: ~18 hours.** (Estimate is 2× the naive 1-day guess per skill guidance; D3 rejection shrinks Day 2 by ~3h.)

## Risks & Mitigations

| Risk | Impact | Mitigation |
|------|--------|------------|
| Clamp silently hides a misconfigured ceiling from the caller | Medium | Documented in the `.ail` doc comment and reference docs; the ceiling is a capability limit, and surfacing it per-response would require changing frozen `HttpResponse` |
| `httpStreamPost` delivers non-SSE bodies as raw lines; pretty-printed multi-line JSON arrives as several events | Medium | Documented (ndjsonPost already has this contract); MCP error bodies are single-line JSON in practice; caller joins lines |
| Accessor races the read goroutine | Low | `httpResp` is written once before `AcquireConnection` and only read after; guard the snapshot with the existing `sc.mu` |
| Goldens/freeze forgotten → CI red | Low | Explicit success-criteria items; `verify-stdlib-selftest` documents the gate |
| `httpStreamPost` seen as scope creep beyond the ruling | Medium | Isolated as D3 with its own approval checkbox; implementable independently of the accessor; dropping it leaves the accessor fully functional for the 200-SSE path |

## Axiom Compliance

**Canonical reference:** [Design Axioms](/docs/references/axioms)

### Axiom Scoring

| Axiom | Score | Justification |
|-------|-------|---------------|
| A1: Determinism | 0 | No new nondeterminism; the clamp is a pure `min` |
| A2: Replayability | +1 | Same effects, same traces; new surface is record-typed, not stringly |
| A3: Effect Legibility | 0 | New functions carry the existing `! {Net}` / `! {Stream}` rows |
| A4: Explicit Authority | +1 | Per-request timeout **cannot exceed** the granted `--net-timeout` ceiling — the capability limit stays load-bearing |
| A5: Bounded Verification | 0 | No verification-surface change |
| A6: Safe Concurrency | 0 | Reuses the existing single-owner connection model |
| A7: Machines First | +1 | Structured `{status, headers}` replaces string-matching error text — the exact failure mode the pilot reported |
| A8: Minimal Syntax | +1 | No new syntax; five new named functions over existing grammar |
| A9: Cost Visibility | 0 | Budget accounting unchanged (D5 keeps the accessor free; `httpStreamPost` = 1 unit like `ssePost`) |
| A10: Composability | +1 | The accessor works across all four HTTP-backed stream constructors; MCP client composes it with the existing event loop |
| A11: Structured Failure | +1 | 401 becomes a typed record read instead of a parsed error string |
| A12: System Boundary | 0 | Same destination authorizer, same allowlists, same SSRF protections |

**Net Score: +6** → **Decision: Move forward** ✅

### Hard Violation Check

- [x] A1 (Determinism): no implicit nondeterminism introduced
- [x] A3 (Effects): no hidden side effects (`sseResponse` is a state read, like `status`)
- [x] A4 (Authority): no ambient access granted — the clamp *preserves* the `--net-timeout` authority limit
- [x] A7 (Machines First): structured status/headers over string parsing

## Verification Log

Every code/language claim in this doc, checked against origin/dev @ 8414251d9 (2026-12-15, `git fetch --unshallow origin dev`; HEAD == origin/dev):

| # | Claim | Evidence |
|---|-------|----------|
| V1 | `httpRequest` takes exactly 4 args; a 5th fails `TC_ARITY_001` | Live `ailang check` (v1.0.1): `TC_ARITY_001: function expects 4 argument(s), but 5 provided` at the 5-arg call |
| V2 | `httpRequestBytes` has the same 4-arg shape and the same `ctx.Net.Timeout` bound | `std/net.ail:179-187`; `internal/effects/net.go` `NetHTTPRequestBytes` → `buildSecureRequest` (client `Timeout: ctx.Net.Timeout`, net.go:419) |
| V3 | Proposed signatures/shapes typecheck | Live `ailang check` (v1.0.1), two stub modules mirroring the proposed signatures: (a) `httpRequestWith` — closed-record opts param, `{timeoutMs: 2000}` call site, `Result` match; (b) `sseResponse`/MCP sketch — `Result[{status, headers}, ...]`, list-pattern match on headers, nested `match`-in-`Ok` arm, `\event. match event { SSEData(..) => .., Closed(..) => .., _ => .. }` handler lambda, `runEventLoop`/`disconnect` tail: `✓ No errors found!` on both |
| V4 | `--net-timeout` default 30s; flag exists; parsed once at setup | `internal/effects/context.go:274` (`Timeout: 30 * time.Second`); `cmd/ailang/net_flags.go:32`; `internal/runner/handlers.go:234-243` |
| V5 | `StreamConnection` already retains `httpResp` for SSE/NDJSON conns | `internal/effects/stream.go:41` (`httpResp *http.Response // SSE only: HTTP response for body close`), set in `stream_sse.go` and `stream_ndjson.go` — accessor needs no transport change |
| V6 | No existing accessor exposes status/headers on a stream conn | Full read of `std/stream.ail` exports (connect, transmit, transmitBinary, onEvent, runEventLoop, disconnect, status, sourceOfConn, asyncReadStdinLines, selectEvents, asyncExecProcess, cancelProcessSource, defaultConfig, withStream, sseConnect, ssePost, ndjsonPost, withSSE) + `grep -rn "sseResponse\|_stream_sse_response\|responseHead" std/ internal/ cmd/` → empty |
| V7 | `ssePost` rejects non-SSE content-type and non-200 before a conn exists; `ndjsonPost` rejects non-200 | `internal/effects/stream_sse.go:340-351` (content-type check + `if resp.StatusCode != http.StatusOK` → `Err(ConnectionFailed("SSE POST HTTP error: %d %s"))`); `internal/effects/stream_ndjson.go:96` (same status gate) — this is why the 401 case needs D3 |
| V8 | AILANG has no defaultable/optional record fields today | `design_docs/planned/v1_1_0/m-record-defaultable-fields.md` (Planned, "Current State (verified)": record literal missing a field fails against a closed record type) |
| V9 | Builtin record params are closed; extra fields rejected; the builtin type builder has no row tail | Live `ailang check`: `f({timeoutMs: 1, other: 2})` → error "extra fields: other" (the language itself offers open-record syntax `{timeoutMs \| r}`, but) `internal/types/builder.go:128-142` `T.Record` → `Tail: nil, // No row polymorphism yet` — builtins cannot declare open records without a `internal/types` change (hence D4) |
| V10 | Names `httpRequestWith`, `httpRequestBytesWith`, `sseResponse`, `httpStreamPost`, `StreamResponse`, `_stream_sseResponse`, `_stream_http_stream_post`, `_net_httpRequestWith`, `_net_httpRequestBytesWith` are unallocated | `grep -rn` over `std/ internal/ cmd/ docs/docs` → empty; `std/stream.ail` type exports are StreamConn/StreamSource/StreamEvent/StreamErrorKind/StreamMessage/StreamStatus/StreamHeader/StreamConfig |
| V11 | Runnable network examples pass `make verify-examples` by degrading gracefully | `examples/runnable/http_put_bytes.ail` prints `Err(_)` branch on network failure, exit 0; manifest status `working` |
| V12 | Builtin golden regeneration path | `internal/pipeline/builtin_golden_types_test.go:28,63`: `UPDATE_GOLDEN=1 go test ./internal/pipeline -run TestBuiltinTypes_GoldenSnapshot`; the httpRequestBytes precedent updated `internal/pipeline/testdata/builtin_types.golden` the same way (commit c0078de3f) |
| V13 | Freeze mechanics | `tools/freeze-stdlib.sh` + `tools/stdlib-iface-lib.sh` (`GOLDEN_DIR=".stdlib-golden"`, committed: `git ls-files .stdlib-golden` non-empty); `make freeze-stdlib` / `make verify-stdlib` targets at `make/examples.mk:102-108` |
| V14 | Additions pass the stable-surface gate without an overrides entry | `docs/docs/reference/stability.md:68` + `stability/overrides.yaml` header: gate fails on removal/re-type/effect-row change/ctor-add/tier-drop — "New exports, new modules and Experimental → Stable pass"; `overrides: []` |
| V15 | Budget op names are free-form call-site strings, not a central registry | `ctx.RequireCapWithBudget("Stream", "stream.sse_post")` at `stream_sse.go:290`; no enumeration elsewhere (`grep stream.ndjson_post` → only the call site) |
| V16 | `std/net`/`std/stream` are Experimental-tier modules; `httpRequest` is `StabilityStable` builtin metadata, `ssePost` is `StabilityExperimental` | `std/STABILITY.toml` (`"std/net" = "experimental"`, `"std/stream" = "experimental"`); `internal/builtins/net.go` (`Stability: StabilityStable`), `internal/builtins/stream.go:474` (`Stability: StabilityExperimental`) — new builtins mirror their siblings |
| V17 | StreamEvent/StreamStatus/NetError shapes as quoted | `std/stream.ail:53-60`, `std/net.ail:15-19` (full read) |

## References

- **Issues**: #2650, #2651 (rulings recorded by Mark Edmondson, attended 2026-12-15)
- **Consumer**: sunholo/mcp_client, ailang-packages PR #222 (PLE long-horizon pilot)
- **Precedent for additive std surface next to a frozen sibling**: `ndjsonPost` (v0.22.0) — "choosing this function is the caller's explicit opt-in"; `httpRequestBytes` (M-NET-BINARY-BODIES, v0.19.0) — twin function + shared security pipeline + golden/freeze updates
- **Sweep context**: `design_docs/planned/issue-sweep/2026-12-15.md` rows #2650/#2651 (both NEEDS-DECISION at sweep time; decided 2026-12-15)
- **Related planned doc (different lane)**: `design_docs/planned/v1_1_0/m-record-defaultable-fields.md` — would eventually allow optional config fields; this design deliberately does not depend on it
- **Quorum attempt (2026-12-15)**: `ailang design-quorum` was run (3 off-Anthropic seats); all reviewers were absent in this execution environment (quota/unreachable), so the synthesis refused to signal — recorded in `design_docs/v1-mission-log.md`. The controller's in-session verdict is **pass**; independent review therefore still belongs to the human approver of this doc.
- **Axiom reference**: [Design Axioms](/docs/references/axioms)

## Future Work

- If MCP consumers need a connect-phase budget on streams, add `With`-style stream variants (deferred, see Non-Goals).
- Once defaultable record fields land (m-record-defaultable-fields), a future *closed-then-widened* opts record could grow options without new function names — until then the 1.x add-don't-change doctrine applies.
- `sseConnect`/`ndjsonPost` ungated siblings if a GET-stream or NDJSON consumer hits the same 401 wall (`httpStreamGet`).
