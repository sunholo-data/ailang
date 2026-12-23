# std/stream: folding selectEvents variant — handlers cannot carry state between events

- **Date**: 2026-12-23
- **Class**: feature
- **Recommend**: design-doc
- **Searched**: `grep -ril` over `design_docs/` for `selectEvents`, `fold` (stream hits: only `m-stdlib-html-streaming.md`, unrelated), `stepWithStreamRecorded`; read `design_docs/planned/v1_1_0/m-std-stream-process-lifecycle.md` (the doc that delivered `selectEventsWith`/`SelectStopReason`) — it rules on stop reasons and per-call limits but says nothing about a state-carrying handler; checked sibling triage rows (`stream-process-exit-event-late-output-and-timeout-flags.md` — the ancestor of the lifecycle doc, also silent on fold). No doc rules on a folding variant. **none found** for the fold ask itself.
- **Estimate**: n/a (design-doc; new exported generic on the public stdlib surface spanning `std/stream.ail`, `internal/builtins/stream_mux.go`, `internal/effects/stream_mux.go`, effect-row registration in `internal/iface/builder.go`, plus docs/examples — far past the 2-line/1-file direct-fix ceiling)

## Why

All report facts verified first-party against this workspace (base bd67451e):

1. **Stateless handler confirmed at the signature.** `std/stream.ail:156` — `selectEvents(sources: [StreamSource], handler: StreamEvent -> bool ! {e}) -> unit ! {Stream, e}`; `std/stream.ail:162` — `selectEventsWith(..., handler: StreamEvent -> bool ! {e}) -> SelectStopReason ! {Stream, e}`. The handler is a pure predicate: it receives one `StreamEvent` and returns `bool`. There is nowhere to put an accumulator; the loop (`selectEventsLoop`, `internal/effects/stream_mux.go`) discards handler output beyond the continue/stop bit.
2. **Precedent pattern confirmed.** `stepWithStreamRecorded` (`std/ai.ail:444`, op `aiStepWithStreamRecorded` at `internal/effects/ai_step.go:433`/`:56`) is exactly this shape of fix: a sibling function added beside `stepWithStream` because the old signature could not return what the caller needed. The report's proposed `selectEventsFold[s, e](sources, opts, init: s, step: (s, StreamEvent) -> (s, bool) ! {e}) -> (s, SelectStopReason) ! {Stream, e}` follows the same doctrine and is plausible, but the *choice* among designs is a real decision.
3. **The workaround cost is real.** Programs that need what arrived (collected tool output, an exit code, a partial line) must route through FS or SharedMem — ohmyailang writes the model worker's result to a file for exactly this reason. A fold variant removes an entire class of temp-file plumbing.

**Row 3/4 of the rubric, clearly.** This is a new public stdlib surface with at least one disagreeable decision per axis:

- Step shape: `(s, StreamEvent) -> (s, bool)` (as proposed) vs. `s -> s` with the stop decision folded into the state (e.g. a `FoldState` ADT) vs. a mutable-ref-based escape hatch. Three acceptable remedies.
- Effect-row threading: the report's `! {Stream, e}` return is right in spirit, but how the handler's row `e` composes with `Stream` in the signature (shared-`e` rule, cf. the comment at `internal/iface/builder.go:82` on stream combinators) needs a type-system ruling, not a guess.
- Whether the fold replaces `selectEventsWith` internally or sits beside it (`selectEvents`/`selectEventsWith` stay unchanged, as the lifecycle doc chose for backwards compatibility).
- Naming: `selectEventsFold` vs. `foldEvents` vs. generalising to `foldSources`.

**One design should cover both this and the sibling message** `inbox_1798050254590_28cc3019` ("terminal source, timeout events, stderr/cwd for streamed processes", 2026-12-23): items 1 (terminal as a `StreamSource` so keys join `selectEvents`) and 3 (process options with stderr/cwd/env — still absent from `std/stream.ail`, grep confirms no `sourceOfTerminal`/stderr options) reshape the same call surface the fold variant extends. Designing the handler state, the source set, and the options record in one doc avoids two breaking changes to the same signatures. Item 2 of that message (stop reasons) is already delivered by `m-std-stream-process-lifecycle.md` and needs no re-litigation.

**One constraint the design must inherit from the lifecycle doc** (`m-std-stream-process-lifecycle.md`, "Note on `selectEvents`/`selectEventsWith`"): `selectEvents*` invokes a user closure via `ctx.FnCaller` and is not in `EffectBuiltinNames`, so it falls back to the evaluator under `--bytecode` and fails under `--strict-bytecode` (see sibling triage on strict-bytecode stream loops). A fold variant deepens the closure dependence (state threaded through callbacks), so the doc must either bridge callbacks in `internal/vm/effects.go` or explicitly scope the fold to the evaluator path.

Related prior art to cite in the design doc: `m-std-stream-process-lifecycle.md` (options/stop-reason decisions, milestones format), `m-parmap-effectful.md` (effectful callback folding precedent), `m-recorded-stream-api.md` (the stepWithStreamRecorded pattern).
