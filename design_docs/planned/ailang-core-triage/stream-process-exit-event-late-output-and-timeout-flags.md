# std/stream process sources: no exit event/code, chunk-held output, fixed 60s/5min limits with no run flag

- **Date**: 2026-12-06
- **Class**: feature (three related defects in one surface, one root cause: process sources were designed as a streaming pipe, not as a lifecycle to be observed)
- **Recommend**: design-doc
- **Searched**: `rg` unavailable in sandbox; used `grep -ril` over `design_docs/` and `docs/` for: `exit event|exit code|SourceBytes|IdleTimeout|MaxDuration|E_STREAM_IDLE`, `std/stream|streamContext|selectEvents|StreamEvent`, `chunk|idle timeout|process exit` — **no doc that rules on these gaps was found**. Nearest neighbours, read and confirmed distinct: `design_docs/implemented/v0_9_0/m-async-io-process.md` (the M-ASYNC-IO premise doc — it *specifies* the `io.ReadFull` blocking read and chunkSize as a latency knob, and has no exit event: "Subprocess is killed when `selectEvents` loop exits", i.e. the process is treated as something the loop outlives, not a source with a status), `design_docs/implemented/v0_9_0/m-async-io-stream.md`, `design_docs/planned/ailang-core-triage/m-process-result-semantics.md` (sibling but a different surface — `std/process.exec` buffered capture and its started/completed/truncated semantics; the exit-code concern rhymes but no ADT, file, or mechanism is shared), `design_docs/rejected/m-stream-serve-api-proxy.md` (rejected proxy doc, not a semantics ruling). `design_docs/planned/ailang-core-backlog.md`: one stream row (`ai-cancellable-provider-context`, AI-effect cancellation — different effect).
- **Estimate**: n/a (design-doc; the three asks touch `std/stream.ail`, `internal/effects/stream_process.go`, `stream_mux.go`, `stream.go` `eventToADT`, plus `cmd/ailang` flag wiring — far past the 2-line/1-file direct-fix ceiling)

## Why

All three claims were verified first-party against this workspace's dev source:

1. **No exit event, no exit code** — confirmed. `internal/effects/stream.go:eventToADT` maps kinds `message|binary|opened|closed|error|ping|sse_data|source_text|source_bytes`; the process source (`internal/effects/stream_process.go`) never emits a `closed`-carrying-exit-code event — `Closed(int, string)` exists in the `StreamEvent` ADT (`std/stream.ail:53`) but is only produced by WS/SSE connections. A process source that ends produces nothing, so a caller cannot distinguish success from crash except by out-of-band files — exactly the summary-file convention ple-harness `waitAll` now carries.
2. **Output held until a full chunk or EOF** — confirmed. `newProcessSource` (`stream_process.go:43-49`) reads stdout with `io.ReadFull` semantics into `chunkSize` buffers; `m-async-io-process.md` itself documents this ("blocks until `chunkSize` bytes are available or the pipe reaches EOF"). Two lines written 1s apart coalesce into one event at process exit, so progress lines cannot be streamed as the reporter measured.
3. **Fixed, unflagged 60s idle / 5min max** — confirmed. `stream_context.go:94-95` defaults `IdleTimeout: 60s, MaxDuration: 5min`; `selectEventsLoop` (`stream_mux.go:26-52`) takes these as bare parameters; `std/stream.ail:146` `selectEvents` exposes no options; the only production caller that sets them is serve-api (grep of `cmd/ailang` shows only test files setting `ctx.Stream.IdleTimeout/MaxDuration` — no CLI flag). And `selectEventsLoop` returns a bare `error`, so the caller cannot distinguish "all sources ended" from idle/max timeout except by wall-clock inference, as the reporter measured.

This is a **public-surface, multi-waypoint semantics change with at least one real decision per ask** (rows 3/4 of the rubric):

- Ask 1: widen the ADT with an `Exited(name, code)` constructor vs emit the existing `Closed(code, reason)` from process sources vs a querying call returning the finished source's status — three acceptable remedies, one could be disagreed with (and the ADT choice inherits the V8 silent-pattern-arity-break risk documented in `m-process-result-semantics.md`).
- Ask 2: deliver-partial vs a line mode vs both — an observable-latency semantics ruling.
- Ask 3: CLI flags vs per-call option record vs a richer `selectEvents` return value (and the stop-reason return is itself an API-shape decision).

Not a duplicate: no existing doc rules on the process-source lifecycle. The right next step is the design-doc-creator gate, cross-referencing `m-async-io-process.md` as the premise and `m-process-result-semantics.md` as the sibling exit-code taxonomy for `std/process`.
