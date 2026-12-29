# std/stream: no `sourceOfProcess` bridge — a `ProcessHandle` cannot become a `StreamSource`, so bidirectional request/answer with one child is impossible

- **Date**: 2026-12-27
- **Class**: feature (architectural gap between two process subsystems that were designed independently)
- **Report version**: v1.8.0

- **Recommend**: design-doc
- **Searched**: `grep -ril` over `design_docs/` for: `sourceOfProcess`, `ProcessHandle`, `bidirectional`, `worker_rpc`, `sqlite_worker`, `writeProcessStdin`, `spawnProcess`, `StreamSource` — **no doc rules on bridging a ProcessHandle into a stream source**. Nearest neighbours, read and confirmed distinct: `design_docs/planned/v1_1_0/m-std-stream-process-lifecycle.md` (delivered `asyncExecProcessLines`/`asyncExecProcessStream` + `ProcessExited` — but every constructor spawns a *new* child; no doc covers adopting an existing handle), `design_docs/planned/v1_1_0/m-process-modes.md:248` ("Streaming stdout/stderr callbacks — orthogonal; future Process API extension" — adjacent deferral, not a ruling), sibling triage rows `stream-terminal-source-timeout-error-and-process-stderr-options.md` and `stream-select-events-fold-stateful-handler.md` (reshape `selectEvents`/source options; neither covers handle adoption), `design_docs/implemented/v0_9_0/m-async-io-process.md` (premise doc for stream process sources, self-owned children only).

## Why (verified first-party against this tree)

1. **The handle carries no readable stdout — confirmed, and this is the crux.** `newManagedProcess` (`internal/effects/process_managed.go:49-86`) wires exactly one pipe: `cmd.StdinPipe()` (`:78`). Stdout/stderr are never captured (inherited/discarded — `std/process.ail`'s own doc comment on `spawnProcess`: "Stdout and stderr are discarded"). So `sourceOfProcess` is not a bridge to existing plumbing: it requires changing the spawn path to capture the child's stdout pipe, which changes what `spawnProcess`/`spawnProcessResult` construct.

2. **Two parallel process subsystems with different ownership must be reconciled.** `managedProcess` "owns its child, process group, stdin pipe and writer task" (`process_managed.go:20-22`) with `Join`/`Done`/`RequestStop` reaping semantics and a 256-slot stdin write queue with backpressure (`Write`, `:106`). A stream `processSource` (`internal/effects/stream_process.go`) instead owns its `cmd`, runs its own `cmd.Wait()` in `waitLoop`, and emits `ProcessExited(name, code)` after `<-ps.readerDone` — the lifecycle doc's ordering guarantee (all stdout events strictly before `ProcessExited`). A bridged source must decide: who reaps the child, who emits the exit event (the registry's `Join` or the mux's `waitLoop`), and what `cancelProcess` on the handle does to an adopted source (and vice versa). This is exactly the coordination the lifecycle doc's `ps.done`/`readerDone` dance was built to get right, and it cannot be grafted on safely.

3. **Three acceptable designs — the definition of row 3.** (a) Capture stdout at spawn and add `sourceOfProcess(handle, name, priority) -> StreamSource` as proposed, teaching the worker registry to hand the pipe to the mux; (b) the inverse: give the stream constructors a writable stdin (a `writeProcessStdin`-style op on the `StreamSource` handle), making `asyncExecProcess*` bidirectional and leaving `std/process` untouched; (c) unify the two subsystems' admission (capability story also needs a ruling: `spawnProcess` needs `{Process}` only today, while every source constructor requires `{Stream, Process}` — which row does an adopt-source gate on?). Any of these could be disagreed with.

4. **The demand is real and quantified.** Two packages (`sunholo/worker_rpc` CLI-arg request transport; `sunholo/sqlite_worker` one `sqlite3` process per statement, ~200 spawns ≈ the bulk of 2.3 s in the page-watcher demo) cannot do a request/answer exchange with one child today. The workaround — `spawnProcess` for stdin + a *second* child via `asyncExecProcessLines` for stdout — does not solve it, because the children are distinct processes, not the same child.

## Recommended shape for the doc

One design doc, authored **together with** the two sibling rows above (`stream-terminal-source-…`, `stream-select-events-fold-…`) — all three reshape the same `StreamSource` surface, and designing handle adoption, the options record, and the fold handler in one pass avoids three successive breaking changes to the same signatures. Constraints the doc must inherit:

- The `StreamEvent` ADT ordinal discipline (`ProcessExited` appended last; new constructors appended at the end — lifecycle doc's rule).
- The `ProcessExited` ordering guarantee (stdout events strictly before exit) must hold for an adopted handle too.
- Handle-adoption vs stream-spawn ownership: whichever side `cmd.Wait()`s, the other must observe rather than race it (likely a `readerDone`-style handshake across the two subsystems, mirroring `ps.done`/`ps.readerDone`).
- `selectEvents*` is not in `EffectBuiltinNames` (closure callback via `ctx.FnCaller`) — a new `sourceOfProcess` builtin is an ordinary effect builtin and takes the normal `internal/builtins` + `internal/bytecode/effect_names.go` append path.

Related prior art to cite: `m-std-stream-process-lifecycle.md` (lifecycle/ordering decisions, milestone format), `m-async-io-process.md` (premise doc), `m-process-modes.md` (the deferred streaming-stdout extension), `stdlib-number-naming`/STABILITY.toml (`std/stream` and `std/process` are both `experimental` — source compatibility is not a blocker, but constructor ordinals are).
