### Added — streams run on the default engine (2026-12-24)

All of `std/stream` and `std/stream/bridge` now runs on the bytecode VM. Until now, a program that
called `selectEventsWith`, `runEventLoop`, `ssePost`, `connect` or `bridge` moved partly or wholly to
the slower evaluator. Events, errors, budgets and traces are the same on both engines
([M-VM-FULL-COVERAGE](../../design_docs/planned/v1_7_0/m-vm-full-coverage.md), package D).

### Fixed — `exit()` in a stream handler ends the program (2026-12-24)

`exit(7)` in the handler of `runEventLoop`, `selectEvents` or `selectEventsWith`, or in the step
function of `bridge`, was treated as a handler that failed. The program went on. It now ends with exit
code 7, on both engines.

### Fixed — smaller stream faults (2026-12-24)

- Closing an SSE or NDJSON stream while many events were still waiting left its reader running until the
  process ended.
- `sseResponse` and `httpRequest` returned the response headers in a different order on each run. They
  are now sorted by name.
- A trace shows the state that `bridge` passes to its step function also when the VM runs the program.
  It used to show a placeholder.
