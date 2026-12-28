### Added — the bytecode VM checks contracts (2026-12-28)

`ailang run --verify-contracts` now runs on the VM, like any other run. Before, it moved the program to the slower
evaluator, and together with `--bytecode` it was refused with `CTR004`. Both engines report the same violations with
the same text and trace. Without the flag the clauses are not compiled, so they cost nothing.

`CTR004` stays in the list of error codes, but nothing raises it. (#2616,
[design](../../design_docs/planned/m-runtime-contract-parity.md))

### Fixed — memory grew with every contract that held (2026-12-28)

A run with `--verify-contracts` kept a record of each check that passed, and nothing read them. A program with 3
million checked calls used 1.5 GB; it now uses 57 MB.
