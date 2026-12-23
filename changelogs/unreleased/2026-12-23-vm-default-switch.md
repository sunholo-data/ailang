### Changed — `ailang run` uses the bytecode VM by default (M-VM-DEFAULT, Phase 3)

- Output, exit codes and error text stay the same. Compute-heavy programs run about 6 to 20 times faster; short ones take the same time.
- `--evaluator` runs a program on the old default. `--verify-contracts`, `--trace-tier deep`, traces of labelled values and files without a `module` line still use the evaluator.
- `--bytecode` now only adds the warning that names functions the VM cannot compile. `--strict-bytecode` still refuses them.
- `ailang test`, the REPL, the browser build and `serve-api` have not moved.

### Added — Eval rows name their engine

- AILANG rows carry `engine` (`vm` or `evaluator`), as the graded run itself reported through `AILANG_ENGINE_REPORT`. Rows without it are from before 2026-12-23 and ran on the evaluator: do not compare times, timeouts or `resource_limit` across that date.

### Fixed — The VM computes a module-level value once

- `let table = build(1000)` at module level was computed again on every read. It is now computed on the first read and kept, as on the evaluator.

### Fixed — Two crashes the VM had and the evaluator did not

- `std/ai` calls that return a `Result` (`callResult`, `callJsonSimpleResult`, `callSpeech`, …), `std/stream` events and `ollama` embeddings failed with `bridge: TaggedValue not yet supported` after the call had been made. The host functions left out the type of the value they returned; a test now requires it.
- A function the VM cannot compile that returns a user type inside `Option` or `Result` failed the same way. The program now runs on the evaluator from the start.
- `make vm-parity` now also runs the AI examples, against the offline stub.
