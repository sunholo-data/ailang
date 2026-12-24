### Changed — AI steps, HTTP with options, secrets and web search run on the bytecode VM (2026-12-24)

A function that used one of these ran on the slower evaluator. They now run on the default engine, and
`--strict-bytecode` accepts them:

- in `std/ai`: the whole `step` family, with caching, options, usage and streaming, and `callMediaResult`
- `openaiCompatStream` and `anthropicStream` in `std/ai/streaming`
- `httpRequestWith` and `httpRequestBytesWith` in `std/net`
- `secret` in `std/secret`
- `webSearch` and `webFetch` in `std/web`

Output, errors, traces, budgets and policy limits are the same as on the evaluator. A traced program that
uses a secret still runs on the evaluator, because only the evaluator hides labelled values in a trace.
Design: `design_docs/planned/v1_7_0/m-vm-full-coverage.md`, package E.

### Fixed — response headers come in a fixed order (2026-12-24)

The `headers` of an HTTP response had a different order on each run. They are now sorted by name. Several
values of one name keep the order in which the server sent them.

### Fixed — a failed stream callback has the same trace text on both engines (2026-12-24)

The bytecode VM added the function and line to the error in the trace. The trace now has the error alone.
