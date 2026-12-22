### Changed — Faster grid programs and integer arithmetic on the bytecode VM

- `std/list.range` runs natively on the VM, and `Array.fromList` reuses the storage of a `range` or
  `map` result instead of copying it. A per-cell Game of Life step allocates 45% less.
- Integer arithmetic and comparisons no longer copy their operands. The VM benchmarks run 4–16%
  faster.

### Fixed — Array literals compile to bytecode

- A function containing `#[...]` was refused by `--strict-bytecode`, and under `--bytecode` ran on
  the slower evaluator. It now runs on the VM.
- Design doc: `design_docs/implemented/v1_4_1/m-vm-grid-hotpath.md`.
