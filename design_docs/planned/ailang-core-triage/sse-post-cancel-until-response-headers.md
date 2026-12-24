# std/stream ssePost cannot be cancelled before response headers arrive

- **Date**: 2026-12-23
- **Class**: bug
- **Recommend**: design-doc
- **Searched**: `ssePost`, `StreamSSEPost`, `cancel` + `stream`, `M-AI-CALL-CONTEXT`; browsed `design_docs/planned/` and the issue sweep (`2026-12-15.md` #2651 is adjacent but different)
- **Verified against**: internal/effects/stream_sse.go on the current working tree (line numbers from direct read, not from the report)

## Why

The report's cause checks out. `StreamSSEPost` (`internal/effects/stream_sse.go`, the `sse_post` op) calls `client.Do(req)` synchronously (report says so; confirmed at `stream_sse.go:334`) and only constructs the `StreamConnection` — the thing `disconnect` takes — after the response headers arrive, setting `status: StreamStatusOpen`. A program's `disconnect(conn)` therefore has no conn to act on until headers arrive; the request does carry `requestContext(ctx)` (so process-level cancel/`EffContext.GoCtx` still fires), but program-level cancellation is dead for the entire connect phase. Measured by the reporter: Escape 1 s after start took effect ~2.1 s in, vs ~50 ms once streaming.

Not a duplicate. `m-ai-call-context.md` is the closest doc but it explicitly scopes to `std/ai`: line 35 states `std/net` and `std/stream` "already honour" `EffContext.GoCtx` via `requestContext` (citing `stream_sse.go:75,328` in the doc's own numbering). That is true and irrelevant to this gap — the doc never considers that the program-facing handle (`StreamConn`) does not exist before headers. `design_docs/planned/v1_1_0/m-net-request-timeout-sse-response.md` is also adjacent: its D3 already notes "no `StreamConn` exists when `ssePost` returns `Err`" and it ruled `StreamEvent`/`StreamStatus` frozen 1.x types — any Connecting-state design must be checked against that ruling, but it did not rule on cancellation.

Why design-doc, not direct-fix:

- **Two acceptable designs, and the report asks for one of them** (row 3): (a) return the conn immediately in `Connecting` state and deliver `Opened`/`StreamError` as events — note `Connecting` already exists in the public `StreamStatus` enum (`std/stream.ail:69`), which makes (a) plausible but raises questions the enum can't answer: does `ssePost` ever return `Err` again, or do all connect failures arrive as `StreamError` events on a live conn? (b) accept an out-of-band cancel handle instead. These are API-shape decisions someone could reasonably disagree with, and the frozen-types ruling above constrains them.
- **Public surface** (row 4): `ssePost`'s `Result[StreamConn, StreamErrorKind]` contract, event ordering (the code already comments that `Opened` must be first in the buffer), and the `susePost`/NDJSON siblings' consistency all change. Estimate if forced to direct-fix would be dozens of lines across `internal/effects/stream_sse.go`, `std/stream.ail`, docs, and tests — well past the 2-line/1-file thresholds, so the estimate itself rules it out.

## Recommendation

Run a design doc (sibling lane to `m-ai-call-context.md`, which covers `std/ai` only — same class of problem, different effect). The doc should pick between the Connecting-state-conn design and the cancel-handle design, reconcile option (a) with the `StreamEvent`/`StreamStatus` frozen-types ruling in `m-net-request-timeout-sse-response.md` D3, and decide whether `sse_connect`/`ndjson` get the same treatment for consistency. The reporter's workaround (`asyncExecProcessLines` + `cancelProcessSource`, ~45 ms even before headers) is documented and works today, so priority is moderate: this is an API-completeness gap with a real workaround, not an unbounded hang like #231/#578 were for `std/ai`.