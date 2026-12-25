### Fixed — `println` without an import is in the trace with `--evaluator` too (2026-12-25)

The evaluator's built-in `println` wrote to stdout itself. The call was missing from the trace, and with
`--emit-trace jsonl` its text landed between the events. It now takes the same path as `println` from `std/io`, as on the VM.
