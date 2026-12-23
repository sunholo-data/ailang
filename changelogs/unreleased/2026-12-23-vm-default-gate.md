### Added — Gate: both engines must agree (M-VM-DEFAULT, Phases 1 and 2)

- `make vm-parity` runs 372 programs on the evaluator and the bytecode VM, in CI, and compares output, exit code and error text. It also fails when a program, or one function of it, quietly leaves the VM.
- `ailang run --evaluator` asks for the evaluator by name. The default engine is unchanged.
- Traces name the engine that ran: `engine` and `engine_reason` on `module_end`.
- `httpRequest`, `httpRequestBytes`, `getEnv`, `hasEnv`, `sleep`, `now`, `Debug.log` and `Debug.check` run on the VM.

### Changed — VM errors read like the evaluator's

- `vm: stack overflow` is now `RT_REC_003` with its advice, `RT001` names the column, and the `vm:` prefix and instruction details are gone (`--verbose` shows the instruction).

### Fixed — Bytecode VM

- The recursion limit counts the same calls on both engines. The VM stopped one call early, and at half the depth for recursion through `map` and other callbacks.
- `--trace-tier deep` with `--bytecode` recorded no function calls. It now runs on the evaluator and says so.
- `--strict-bytecode` ran a file without a `module` line on the evaluator without a word. It now refuses.
