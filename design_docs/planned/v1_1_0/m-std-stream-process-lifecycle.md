# M-STD-STREAM-PROCESS-LIFECYCLE: Process Exit Events, Low-Latency Output, and Configurable `selectEvents` Limits

**Status**: Planned
**Target**: v1.1.0
**Priority**: P1 (High — unblocks parallel worker orchestration in `ple-harness` without summary-file/wall-clock hacks)
**Estimated**: ~18 hours (3 milestones)
**Source**: `inbox_1796576045563_7816c90f` (2026-12-06, `ple-harness` R6b); triaged in [stream-process-exit-event-late-output-and-timeout-flags.md](../ailang-core-triage/stream-process-exit-event-late-output-and-timeout-flags.md)
**Dependencies**:
- [M-ASYNC-IO-PROCESS](../../implemented/v0_9_0/m-async-io-process.md) (premise doc — fixed-chunk streaming pipe)
- Sibling exit-code taxonomy: [m-process-result-semantics.md](../ailang-core-triage/m-process-result-semantics.md)

## Problem

When an AILANG coordinator spawns N long-running worker processes via `std/stream.asyncExecProcess` and multiplexes them in `selectEvents` (workers running 5–60 minutes, mostly silent, emitting occasional progress lines), three related gaps make process lifecycle observation fragile:

1. **No exit event, no exit code.** When a subprocess exits (even with non-zero status like `exit 3`), `processSource` simply closes its channel without emitting an event. Callers cannot tell success from crash and must fall back to out-of-band summary files.
2. **Output held until a full chunk or EOF.** `processSource.readLoop` uses `io.ReadFull(ps.stdout, buf)` with `chunkSize` (e.g. 4096). Two progress lines written 1s apart (`echo a; sleep 1; echo b`) coalesce into a single `SourceBytes` event only when the process exits.
3. **Fixed 60s idle / 5m max limits with no `ailang run` flag and opaque stop reason.** `StreamContext` hardcodes `IdleTimeout: 60s` and `MaxDuration: 5m`; `serve-api` exposes `--stream-idle-timeout` and `--stream-max-duration`, but `ailang run` does not. Worse, `selectEvents` returns `unit` whether all sources closed, idle timeout fired, max duration elapsed, or the handler returned `false`, forcing callers to infer "all sources ended" from elapsed wall-clock time.

## Current Code & Gaps

Verified against `origin/dev` (`32b8bce71`):

- **`std/stream.ail`** (`experimental` in `std/STABILITY.toml`):
  - `StreamEvent` (line 53): `Message(string) | Binary(string) | Opened(string) | Closed(int, string) | StreamError(StreamErrorKind) | Ping(string) | SSEData(string, string) | SourceText(string, string) | SourceBytes(string, bytes)`. No process exit constructor.
  - `selectEvents(sources: [StreamSource], handler: StreamEvent -> bool ! {e}) -> unit ! {Stream, e}` (line 146).
  - `asyncExecProcess(cmd, args, name, priority, chunkSize) -> StreamSource ! {Stream, Process}` (line 160).
- **`internal/effects/stream_process.go`**:
  - `readLoop` (lines 209–250) calls `io.ReadFull(ps.stdout, buf)` and `defer close(ps.ch)`.
  - `waitLoop` (lines 168–207) calls `ps.cmd.Wait()` and discards the exit code / signal status. Because `readLoop` closes `ps.ch`, `waitLoop` cannot emit a final event.
- **`internal/effects/stream.go`** (`eventToADT`, lines 494–565): maps `message`, `binary`, `opened`, `closed`, `error`, `ping`, `sse_data`, `source_text`, `source_bytes`.
- **`internal/effects/stream_mux.go`** (`selectEventsLoop`, lines 26–153): returns `error` only; on idle/max timeout it calls `deliverErrorAndReturn` (`StreamError(Timeout(...))`) and returns `nil`, indistinguishable from `allClosed` or `!shouldContinue`.
- **`internal/effects/stream_context.go`** (lines 94–95): defaults `IdleTimeout: 60s`, `MaxDuration: 5m`.
- **`cmd/ailang/serve_api_ws.go`** (lines 33–34): already exposes `--stream-idle-timeout` and `--stream-max-duration` for `serve-api`.
- **`cmd/ailang/main_run.go`** (lines 110–114) & **`internal/runner/handlers.go`** (`StreamOptions`, lines 121–126): only wire `--stream-allow-http`, `--stream-allow-domains`, `--stream-allow-localhost`, `--stream-max-message`.

## Exact API & CLI Design

`std/stream` is `experimental` in `std/STABILITY.toml`. All changes below preserve source compatibility for existing callers and preserve existing ADT constructor ordinals (new constructors appended at the end).

### 1. Process Exit Event (`ProcessExited`)

Append one constructor to `StreamEvent` in `std/stream.ail` (at the end so existing constructor tags in `internal/vm/std_adt.go` are unchanged):

```ailang
export type StreamEvent =
  | Message(string)
  | Binary(string)
  | Opened(string)
  | Closed(int, string)
  | StreamError(StreamErrorKind)
  | Ping(string)
  | SSEData(string, string)
  | SourceText(string, string)
  | SourceBytes(string, bytes)
  | ProcessExited(string, int)
```

- **Fields**: `ProcessExited(sourceName, exitCode)`:
  - `exitCode >= 0`: normal process exit code (`0` = success, `1..255` = non-zero exit).
  - `exitCode < 0`: terminated by POSIX signal (`-int(sig)`, e.g. `-9` for `SIGKILL`, `-15` for `SIGTERM`).
  - Why a dedicated constructor instead of overloading `Closed(int, string)`? `Closed` carries WebSocket close codes + reason string and has no source name; overloading it would break multi-source handlers that need to know *which* worker exited.
- **Causal ordering in `internal/effects/stream_process.go`**:
  - Remove `defer close(ps.ch)` from `readLoop`; `readLoop` only closes `ps.readerDone` on EOF/cancel.
  - `waitLoop` calls `err := ps.cmd.Wait()`, extracts `exitCode` (0 on `nil`, `exitErr.ExitCode()` on normal non-zero exit, `-int(status.Signal())` on signaled `syscall.WaitStatus`), waits for `<-ps.readerDone` (all stdout events already enqueued on `ps.ch`), then—unless `ps.done` was closed by explicit `cancelProcessSource`/shutdown—sends `streamEvent{kind: "process_exited", sourceName: ps.name, code: exitCode}` on `ps.ch` (selecting on `ps.done` to avoid deadlock), and **then** `close(ps.ch)`.
  - Guarantees: every stdout event arrives strictly *before* `ProcessExited(name, code)`, and `ps.ch` closes immediately *after*.
- **`eventToADT` (`internal/effects/stream.go`)**: maps `"process_exited"` to `TaggedValue{ModulePath: "std/stream", TypeName: "StreamEvent", CtorName: "ProcessExited", Fields: [StringValue(evt.sourceName), IntValue(evt.code)]}`.

### 2. Low-Latency Output (`asyncExecProcessLines` + Unbuffered Bytes)

Keep `asyncExecProcess(cmd, args, name, priority, chunkSize)` using `io.ReadFull` so existing fixed-frame binary/PCM callers (and `TestProcessSource_ChunkSize`) keep deterministic chunk boundaries. Add two low-latency constructors sharing the exact same authorization (`RequireCap("Process")`, `Confined` refusal, `Authorize`), worker admission (`BeginWorker`), and `ProcessExited` lifecycle:

```ailang
-- Line-buffered subprocess stdout: emits SourceText(name, line) immediately
-- on each '\n' (trailing '\r\n' or '\n' stripped, matching asyncReadStdinLines),
-- capped at StreamContext.MaxMessageSize per line (default 1MB), then ProcessExited.
export func asyncExecProcessLines(
  cmd: string,
  args: [string],
  name: string,
  priority: int
) -> StreamSource ! {Stream, Process} {
  _stream_async_exec_process_lines(cmd, args, name, priority)
}

-- Unbuffered subprocess stdout: delivers bytes as soon as the OS pipe returns
-- (single Read up to maxChunkSize), emitting SourceBytes(name, data) without
-- waiting to fill maxChunkSize, then ProcessExited.
export func asyncExecProcessStream(
  cmd: string,
  args: [string],
  name: string,
  priority: int,
  maxChunkSize: int
) -> StreamSource ! {Stream, Process} {
  _stream_async_exec_process_stream(cmd, args, name, priority, maxChunkSize)
}
```

Internally, `processSource` takes a `readMode` enum (`readFixedChunk`, `readAvailable`, `readLines`) so all three functions share one `newProcessSource` and `waitLoop` implementation.

### 3. Configurable Timeouts & Explicit `SelectStopReason`

**A. `ailang run` CLI flags** (matching `serve-api`'s existing flags in `cmd/ailang/serve_api_ws.go`):
- `--stream-idle-timeout <dur>`: positive Go duration (e.g. `10m`, `1h`; default `60s`). Requires `--caps Stream`. Refused under `--policy` (`cmd/ailang/run_policy.go`).
- `--stream-max-duration <dur>`: positive Go duration (e.g. `1h`, `6h`; default `5m`). Requires `--caps Stream`. Refused under `--policy`.
- Wired through `runner.StreamOptions` (`IdleTimeout`, `MaxDuration`) and `runner.SetupStreamHandler` in `internal/runner/handlers.go` (same error shape as `--stream-max-message`: flag without `--caps Stream` is an error, non-positive or malformed duration is an error).

**B. Per-call options & stop reason (`selectEventsWith`)**:

```ailang
export type SelectStopReason =
  | AllSourcesClosed
  | HandlerStopped
  | IdleTimedOut
  | MaxDurationReached
  | HandlerError(string) deriving (Eq)

export type SelectOptions = {
  idleTimeoutMs: int,   -- 0 = inherit StreamContext.IdleTimeout; < 0 = error
  maxDurationMs: int    -- 0 = inherit StreamContext.MaxDuration; < 0 = error
}

export func selectEventsWith(
  sources: [StreamSource],
  opts: SelectOptions,
  handler: StreamEvent -> bool ! {e}
) -> SelectStopReason ! {Stream, e} {
  _stream_select_events_with(sources, opts, handler)
}
```

- Existing `selectEvents(sources, handler) -> unit` stays unchanged and delegates to `selectEventsLoop`, discarding the returned `SelectStopReason`.
- `selectEventsLoop` returns `(SelectStopReason, error)` directly (still delivering `StreamError(Timeout(...))` to the handler on idle/max timeout for backwards compatibility, while returning `IdleTimedOut` / `MaxDurationReached` so callers can branch cleanly without wall-clock heuristics).

### 4. Evaluator + Bytecode VM Parity

- Append `"__stream_async_exec_process_lines"` and `"__stream_async_exec_process_stream"` to `internal/bytecode/effect_names.go` (append-only).
- Note on `selectEvents` / `selectEventsWith`: neither `_stream_select_events` nor `_stream_select_events_with` is currently in `EffectBuiltinNames` because they invoke a user closure callback via `ctx.FnCaller` (same pattern as `_terminal_withTerminal` in `internal/vm/effects.go:42-80`). If VM support for `selectEvents*` is desired in the same sprint, bridge the closure callback via `vm.CallClosure` in `internal/vm/effects.go`; otherwise document that `selectEvents*` falls back to the evaluator under `--bytecode` (and fails under `--strict-bytecode`) until callback bridging is generalized.

## Implementation Plan

### Milestone 1: `ProcessExited` & `readMode` in `processSource`
- `std/stream.ail`: append `ProcessExited(string, int)` to `StreamEvent`; add `asyncExecProcessLines`, `asyncExecProcessStream`.
- `internal/effects/stream_process.go`: move `close(ps.ch)` from `readLoop` to `waitLoop`; emit `process_exited` after `<-ps.readerDone`; add `readMode` (`readFixedChunk`, `readAvailable`, `readLines` using `bufio.Scanner` with max token `MaxMessageSize`).
- `internal/effects/stream.go`: handle `"process_exited"` in `eventToADT`.
- `internal/effects/stream_async_process.go` + `stream_async_process_js.go`: add `StreamAsyncExecProcessLines`, `StreamAsyncExecProcessStream` (and JS/WASM stubs).
- `internal/builtins/stream.go` + `internal/bytecode/effect_names.go`: register new builtins and append to `EffectBuiltinNames`.

### Milestone 2: `ailang run` Flags (`--stream-idle-timeout`, `--stream-max-duration`)
- `internal/runner/handlers.go`: add `IdleTimeout`, `MaxDuration` to `StreamOptions`; validate & apply in `SetupStreamHandler`.
- `cmd/ailang/main_run.go`, `cmd/ailang/run_policy.go`, `cmd/ailang/help.go`: register flags, refuse under `--policy`, document in help.

### Milestone 3: `selectEventsWith` & `SelectStopReason`
- `std/stream.ail`: add `SelectStopReason`, `SelectOptions`, `selectEventsWith`.
- `internal/effects/stream_mux.go` & `internal/effects/stream_async_ops.go`: return `(SelectStopReason, error)` from `selectEventsLoop`; add `StreamSelectEventsWith`; register `"selectEventsWith"` op and `_stream_select_events_with` builtin.

## Acceptance Criteria & Tests

- **Exit events (`internal/effects/stream_process_test.go`)**:
  - `sh -c "echo hi; exit 3"` delivers `SourceBytes("w", "hi\n")` followed strictly by `ProcessExited("w", 3)`, then closes channel.
  - `sh -c "kill -9 $$"` delivers `ProcessExited("w", -9)`.
  - Explicit `cancelProcessSource` stops cleanly without hanging on `ps.ch`.
  - Update existing `TestProcessSource_EchoOutput`, `TestProcessSource_ChunkSize`, `TestProcessSource_PartialFinalChunk` to expect trailing `process_exited` with `code == 0`.
- **Low-latency output (`internal/effects/stream_process_test.go`)**:
  - `asyncExecProcessLines` on `sh -c "echo a; sleep 0.2; echo b"`: `"a"` arrives before the sleep finishes (<100ms), `"b"` arrives after, followed by `ProcessExited(name, 0)`.
  - `asyncExecProcessStream` on the same command delivers `"a\n"` immediately without waiting for `maxChunkSize` or EOF.
- **Flags & `selectEventsWith` (`internal/effects/stream_mux_test.go`, `internal/runner/handlers_test.go`, `cmd/ailang/run_policy_hardening_test.go`)**:
  - `selectEventsWith` returns `AllSourcesClosed`, `HandlerStopped`, `IdleTimedOut`, `MaxDurationReached`, and `HandlerError(...)` accurately for each termination path.
  - `opts.idleTimeoutMs` / `opts.maxDurationMs` override `StreamContext` defaults; `0` inherits; `< 0` errors.
  - `--stream-idle-timeout` / `--stream-max-duration` work on `ailang run --caps Stream`, fail without `--caps Stream`, reject non-positive durations, and are refused under `--policy`.
- **VM parity (`internal/vm/worker_effect_test.go`)**: `__stream_async_exec_process_lines` and `__stream_async_exec_process_stream` dispatch and cancel identically via `vm.callEffectBuiltin`.
